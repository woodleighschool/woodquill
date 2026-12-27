//go:build postgres

package chat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type checks struct {
	denyInput  bool
	failOutput bool
}

func (c checks) Input(context.Context, provider.Request) (bool, error) {
	return !c.denyInput, nil
}

func (c checks) Output(context.Context, provider.Reply) (bool, error) {
	if c.failOutput {
		return true, errors.New("internal check details")
	}
	return false, nil
}

func smallPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	check(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))))
	return b.Bytes()
}

func TestChecksWithholdAllOutput(t *testing.T) {
	ctx := t.Context()
	img := smallPNG(t)
	const withheld = "content that must never be released"
	calls := 0
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		calls++
		if r.OnText != nil || r.OnImageStart != nil {
			t.Error("checked output must not have a live delivery path")
		}
		reply := provider.Reply{Text: withheld, Usage: provider.Usage{Input: 10, Output: 20}}
		if r.Messages[len(r.Messages)-1].Text == "Make a drawing." {
			reply.Image = img
		}
		return reply, nil
	})
	id := f.start(t)
	for _, tc := range []struct {
		name   string
		policy checks
		want   string
		image  bool
		calls  int
	}{
		{"denied input", checks{denyInput: true}, "blocked", false, 0},
		{"denied text", checks{}, "blocked", false, 1},
		{"denied image", checks{}, "blocked", true, 2},
		{"failed text check", checks{failOutput: true}, "failed", false, 3},
		{"failed image check", checks{failOutput: true}, "failed", true, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.chats.Checks = tc.policy
			prompt := "Tell a story."
			if tc.image {
				prompt = "Make a drawing."
			}
			turn := f.send(t, f.member, id, chat.Submission{Prompt: prompt})
			if calls != tc.calls || turn.Status != tc.want || turn.Reply != "" || turn.Generated != 0 || strings.Contains(turn.Error, "internal check details") {
				t.Fatal("unexpected call count or withheld content exposed")
			}
			if turn.Status == "blocked" {
				if err := f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), RetryOf: turn.ID}); !errors.Is(err, fault.ErrNotFound) {
					t.Fatal("could retry denied turn")
				}
			}
		})
	}
	matches, _, err := f.chats.Search(ctx, f.admin, chat.Search{Query: withheld})
	check(t, err)
	var objects int
	check(t, f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM storage_objects").Scan(&objects))
	if len(matches) != 0 || objects != 0 {
		t.Fatal("withheld output saved to review or storage")
	}
}

func TestCancelAndRetry(t *testing.T) {
	ctx := t.Context()
	started := make(chan struct{})
	stopped := make(chan struct{})
	calls := 0
	f := setup(t, func(ctx context.Context, r provider.Request) (provider.Reply, error) {
		calls++
		switch calls {
		case 1:
			close(started)
			<-ctx.Done()
			close(stopped)
			return provider.Reply{}, ctx.Err()
		case 2:
			return provider.Reply{Text: "partial"}, provider.ErrLimit
		default:
			if len(r.Messages) != 1 || r.Messages[0].Text != "first" {
				return provider.Reply{}, provider.ErrRejected
			}
			return provider.Reply{Text: "finished", Usage: provider.Usage{Input: 100, Output: 10}}, nil
		}
	})
	id := f.start(t)
	in := chat.Submission{ID: uuid.NewString(), Prompt: "first"}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("generation did not start")
	}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	if err := f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), Prompt: "second"}); !errors.Is(err, fault.ErrConflict) {
		t.Fatal("concurrent submission accepted")
	}
	if err := f.chats.Stop(ctx, f.manager.ID, in.ID); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("manager could stop another person's turn")
	}
	check(t, f.chats.Stop(ctx, f.member.ID, in.ID))
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not reach the provider")
	}
	turn := f.wait(t, f.member, id, in.ID)
	if turn.Status != "cancelled" || turn.Reply != "" || calls != 1 {
		t.Fatal("wrong cancellation state")
	}
	failed := f.send(t, f.member, id, chat.Submission{RetryOf: turn.ID})
	if failed.Status != "failed" || failed.Reply != "" || !strings.Contains(failed.Error, "limit") {
		t.Fatal("provider failure not safely retrievable")
	}
	if err := f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), RetryOf: turn.ID}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("could retry stale turn")
	}
	retry := chat.Submission{ID: uuid.NewString(), RetryOf: failed.ID}
	reply := f.send(t, f.member, id, retry)
	check(t, f.chats.Submit(ctx, f.member.ID, id, retry))
	if calls != 3 || reply.Reply != "finished" {
		t.Fatal("retry did not exactly reproduce the original request once")
	}
	check(t, f.chats.Delete(ctx, f.member.ID, id))
	var tokens int
	check(t, f.chats.Pool.QueryRow(ctx, "SELECT sum(output_tokens) FROM usage WHERE set_id=$1 AND turn_id IS NULL", f.setID).Scan(&tokens))
	if tokens != 10 {
		t.Fatal("deletion lost metering")
	}
}

func TestRevocationDuringGeneration(t *testing.T) {
	ctx := t.Context()
	started, release := make(chan struct{}), make(chan struct{})
	f := setup(t, func(ctx context.Context, _ provider.Request) (provider.Reply, error) {
		close(started)
		select {
		case <-ctx.Done():
			return provider.Reply{}, ctx.Err()
		case <-release:
			return provider.Reply{Text: "no longer available"}, nil
		}
	})
	id := f.start(t)
	in := chat.Submission{ID: uuid.NewString(), Prompt: "go"}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("generation did not start")
	}
	check(t, f.store.RemoveMember(ctx, f.manager.ID, f.setID, f.member.ID))
	close(release)
	waitDone(t, f.chats, in.ID)
	if _, err := f.chats.Get(ctx, f.member.ID, id); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("could reopen after removal")
	}
	if err := f.chats.AuthorizeTurn(ctx, f.member.ID, in.ID); err == nil {
		t.Fatal("could subscribe after removal")
	}
	if err := f.chats.Submit(ctx, f.member.ID, id, in); err == nil {
		t.Fatal("could replay after removal")
	}
	if err := f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), RetryOf: in.ID}); err == nil {
		t.Fatal("could retry after removal")
	}
	matches, _, err := f.chats.Search(ctx, f.admin, chat.Search{ChatID: id})
	check(t, err)
	if len(matches) != 1 || matches[0].Status != "cancelled" || matches[0].Reply != "" {
		t.Fatal("released a reply after removal")
	}
}

func TestImageOwnershipAndIdempotency(t *testing.T) {
	ctx := t.Context()
	img := smallPNG(t)
	calls := 0
	var sent provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		calls++
		sent = r
		if calls == 1 {
			return provider.Reply{Image: img, Text: "Drawing ready."}, nil
		}
		return provider.Reply{Text: "done"}, nil
	})
	id := f.start(t)
	upload := f.upload(t, f.setID, f.manager.ID, "other.png", "image/png", img)
	if err := f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), Images: []int64{upload}}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("claimed someone else's attachment")
	}
	upload = f.upload(t, f.setID, f.member.ID, "drawing.png", "image/png", img)
	in := chat.Submission{ID: uuid.NewString(), Prompt: "draw", Images: []int64{upload}}
	generated := f.send(t, f.member, id, in)
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	if generated.Generated == 0 || calls != 1 || sent.Model != f.chats.Models[0].ID || sent.ImageModel != f.chats.Models[0].ImageModel || len(sent.Messages[0].Images) != 1 {
		t.Fatal("image generation did not use the pinned model and attachment exactly once")
	}
	data, kind, err := f.store.Files.Read(ctx, generated.Generated)
	check(t, err)
	if kind != "image/png" || !bytes.Equal(data, img) {
		t.Fatal("generated file changed")
	}
	f.send(t, f.member, id, chat.Submission{Prompt: "describe the result"})
	if calls != 2 || len(sent.Messages) != 4 || sent.Messages[1].Text != "Drawing ready." || len(sent.Messages[2].Images) != 1 || !bytes.Equal(sent.Messages[2].Images[0].Data, img) {
		t.Fatal("missing generated image from follow-up")
	}
}

func TestStopPreservesVisibleText(t *testing.T) {
	ctx := t.Context()
	started := make(chan struct{})
	const partial = "The width is"
	calls := 0
	f := setup(t, func(ctx context.Context, r provider.Request) (provider.Reply, error) {
		calls++
		if calls == 1 {
			r.OnText(partial)
			close(started)
			<-ctx.Done()
			return provider.Reply{}, ctx.Err()
		}
		if len(r.Messages) != 3 || !strings.Contains(r.Messages[0].Text, "Opening width: 420 mm") || r.Messages[1].Text != partial || !r.Messages[1].Assistant {
			return provider.Reply{}, provider.ErrRejected
		}
		return provider.Reply{Text: "420 mm"}, nil
	})
	id := f.start(t)
	file := f.upload(t, f.setID, f.member.ID, "brief.md", "text/markdown", []byte("Opening width: 420 mm"))
	in := chat.Submission{ID: uuid.NewString(), Prompt: "Explain the dimensions.", Files: []int64{file}}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no first token")
	}
	phase, text, _ := f.chats.Progress(in.ID)
	if phase != "generating" || text != partial {
		t.Fatal("partial reply not visible to the subscriber")
	}
	check(t, f.chats.Stop(ctx, f.member.ID, in.ID))
	turn := f.wait(t, f.member, id, in.ID)
	if turn.Status != "cancelled" || turn.Reply != partial {
		t.Fatal("stop discarded visible text")
	}
	reply := f.send(t, f.member, id, chat.Submission{Prompt: "Continue."})
	if reply.Reply != "420 mm" {
		t.Fatal("follow-up did not include the stopped reply")
	}
}

func TestProviderFailureLog(t *testing.T) {
	f := setup(t, func(context.Context, provider.Request) (provider.Reply, error) {
		return provider.Reply{}, fmt.Errorf("private provider payload: %w", provider.ErrLimit)
	})
	var log strings.Builder
	f.chats.Logger = slog.New(slog.NewJSONHandler(&log, nil))
	turn := f.send(t, f.member, f.start(t), chat.Submission{Prompt: "private prompt"})
	if turn.Status != "failed" || strings.Contains(log.String(), "private") || strings.Count(log.String(), "\n") != 1 {
		t.Fatalf("unexpected failure log: %s", log.String())
	}
	for _, field := range []string{turn.ID, f.chats.Models[0].ID, provider.OpenAI, provider.ErrLimit.Error()} {
		if !strings.Contains(log.String(), field) {
			t.Errorf("log missing %q: %s", field, log.String())
		}
	}
}

func TestConcurrentRequestsPerAccount(t *testing.T) {
	release := make(chan struct{})
	f := setup(t, func(ctx context.Context, _ provider.Request) (provider.Reply, error) {
		select {
		case <-release:
			return provider.Reply{Text: "Done"}, nil
		case <-ctx.Done():
			return provider.Reply{}, ctx.Err()
		}
	})
	ctx := t.Context()
	assistantID := f.tutor(t)
	start := func() string { return f.open(t, f.member, f.setID, assistantID) }
	first, second, third := start(), start(), start()
	submit := func(id string, userID int64) (string, error) {
		in := chat.Submission{ID: uuid.NewString(), Prompt: "Question"}
		return in.ID, f.chats.Submit(ctx, userID, id, in)
	}
	a, err := submit(first, f.member.ID)
	check(t, err)
	b, err := submit(second, f.member.ID)
	check(t, err)
	_, err = submit(third, f.member.ID)
	if _, ok := errors.AsType[*chat.UnavailableError](err); !ok {
		t.Fatalf("third concurrent request: %v", err)
	}
	c, err := f.chats.Get(ctx, f.member.ID, third)
	check(t, err)
	if len(c.Turns) != 0 {
		t.Fatal("refused request persisted a running turn")
	}
	other := f.open(t, f.manager, f.setID, assistantID)
	d, err := submit(other, f.manager.ID)
	check(t, err)
	close(release)
	for _, id := range []string{a, b, d} {
		waitDone(t, f.chats, id)
	}
	f.send(t, f.member, third, chat.Submission{Prompt: "Again"})
}
