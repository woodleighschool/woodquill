//go:build postgres

package chat_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type moderated struct {
	provider.Client

	screen func(provider.Message) ([]string, error)
}

func (m moderated) Moderate(_ context.Context, message provider.Message) ([]string, error) {
	return m.screen(message)
}

func (f fixture) queue(t *testing.T) []chat.Match {
	t.Helper()
	matches, _, err := f.chats.Search(t.Context(), f.admin, chat.Search{NeedsReview: true})
	check(t, err)
	return matches
}

func TestFlaggedTurnAllowsSafeReplyAndFollowUp(t *testing.T) {
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		switch r.Messages[len(r.Messages)-1].Text {
		case "sensitive":
			if r.OnText != nil || r.OnImageStart != nil || r.ImageModel != "" || r.Model == "title" {
				t.Error("a flagged request could stream, generate an image or name the chat")
			}
			return provider.Reply{Text: "safe response"}, nil
		case "follow-up":
			if r.OnText == nil || r.ImageModel == "" {
				t.Error("ordinary follow-up lost streaming or image access")
			}
			return provider.Reply{Text: "ordinary response"}, nil
		default:
			return provider.Reply{}, provider.ErrRejected
		}
	})
	model := &f.chats.Models[0]
	model.TitleModel = "title"
	var checked []string
	model.Client = moderated{model.Client, func(msg provider.Message) ([]string, error) {
		checked = append(checked, msg.Text)
		if msg.Text == "sensitive" {
			return []string{"illicit"}, nil
		}
		return nil, nil
	}}
	id := f.start(t)
	first := f.send(t, f.member, id, chat.Submission{Prompt: "sensitive"})
	second := f.send(t, f.member, id, chat.Submission{Prompt: "follow-up"})
	if first.Reply != "safe response" || second.Reply != "ordinary response" || strings.Join(checked, ",") != "sensitive,safe response,follow-up" {
		t.Fatalf("unexpected checks or replies: %v, %q, %q", checked, first.Reply, second.Reply)
	}
	queue := f.queue(t)
	if len(queue) != 1 || queue[0].ReviewReason != "Input: illicit" || queue[0].Prompt != "sensitive" {
		t.Fatalf("wrong review queue: %+v", queue)
	}
	assertReview(t, f, id, first.ID, queue[0].Seq)
}

func TestIncompleteCheckPreservesEarlierFlags(t *testing.T) {
	f := setup(t, func(context.Context, provider.Request) (provider.Reply, error) {
		t.Error("an incomplete moderation check reached generation")
		return provider.Reply{}, provider.ErrRejected
	})
	model := &f.chats.Models[0]
	model.Client = moderated{model.Client, func(provider.Message) ([]string, error) {
		return []string{"violence"}, provider.ErrUnavailable
	}}
	turn := f.send(t, f.member, f.start(t), chat.Submission{Prompt: "Compare"})
	queue := f.queue(t)
	if turn.Status != "failed" || turn.Reply != "" || len(queue) != 1 || queue[0].ReviewReason != "Input: violence" {
		t.Fatalf("turn status %q, review queue %+v", turn.Status, queue)
	}
}

func assertReview(t *testing.T, f fixture, id, turnID string, seq int64) {
	t.Helper()
	ctx := t.Context()
	if _, _, err := f.chats.Search(ctx, f.manager, chat.Search{NeedsReview: true}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("manager could read the review queue")
	}
	if err := f.chats.Review(ctx, f.manager, seq, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("manager could review a flagged turn")
	}
	check(t, f.chats.Review(ctx, f.admin, seq, true))
	all, _, err := f.chats.Search(ctx, f.admin, chat.Search{ChatID: id})
	check(t, err)
	if len(f.queue(t)) != 0 || len(all) != 2 || all[1].ReviewedBy != f.admin.Name || all[1].ReviewedAt == nil {
		t.Fatal("review was not recorded against the flagged message")
	}
	if err := f.chats.Review(ctx, f.admin, all[0].Seq, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("unflagged turn marked reviewed")
	}
	check(t, f.chats.Review(ctx, f.admin, seq, false))
	if len(f.queue(t)) != 1 {
		t.Fatal("reopening did not restore the flag")
	}
	check(t, f.chats.Review(ctx, f.admin, seq, true))
	if err := f.chats.Report(ctx, f.manager.ID, turnID); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("manager could report a private reply")
	}
	check(t, f.chats.Report(ctx, f.member.ID, turnID))
	queue := f.queue(t)
	if len(queue) != 1 || queue[0].ReviewReason != "Input: illicit · Reported reply" || queue[0].ReviewedAt != nil || queue[0].ReviewedBy != "" {
		t.Fatal("new information should reopen the flag")
	}
	check(t, f.chats.Review(ctx, f.admin, seq, true))
	if err := f.chats.Report(ctx, f.member.ID, turnID); !errors.Is(err, fault.ErrNotFound) || len(f.queue(t)) != 0 {
		t.Fatal("a duplicate report reopened a reviewed item")
	}
}

func TestModerationWithholdsUnsafeAndUncheckedOutput(t *testing.T) {
	img := smallPNG(t)
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		switch r.Messages[len(r.Messages)-1].Text {
		case "check unavailable":
			t.Error("called the model after input moderation failed")
		case "make an image":
			return provider.Reply{Image: img}, nil
		case "provider refusal":
			return provider.Reply{}, provider.ErrRefused
		case "checked failure":
			return provider.Reply{Text: "check unavailable"}, nil
		}
		return provider.Reply{Text: "unsafe reply"}, nil
	})
	f.chats.Models[0].Client = moderated{f.chats.Models[0].Client, func(msg provider.Message) ([]string, error) {
		switch {
		case msg.Text == "check unavailable":
			return nil, provider.ErrUnavailable
		case msg.Text == "sensitive" || msg.Text == "checked failure":
			return []string{"input-category"}, nil
		case msg.Text == "unsafe reply" || len(msg.Images) > 0:
			return []string{"output-category"}, nil
		default:
			return nil, nil
		}
	}}
	id := f.start(t)
	for _, tc := range []struct{ prompt, status string }{
		{"check unavailable", "failed"}, {"checked failure", "failed"}, {"sensitive", "blocked"}, {"make an image", "blocked"}, {"provider refusal", "blocked"},
	} {
		turn := f.send(t, f.member, id, chat.Submission{Prompt: tc.prompt})
		if turn.Status != tc.status || turn.Reply != "" || turn.Generated != 0 {
			t.Fatalf("unsafe or unchecked output released for %s: %+v", tc.prompt, turn)
		}
	}
	items := f.queue(t)
	if len(items) != 4 || items[0].ReviewReason != "Provider refusal" || items[1].ReviewReason != "Output: output-category" || items[2].ReviewReason != "Input: input-category · Output: output-category" || items[3].ReviewReason != "Input: input-category" {
		t.Fatalf("unexpected review items: %+v", items)
	}
	var count int
	check(t, f.chats.Pool.QueryRow(t.Context(), "SELECT count(*) FROM storage_objects").Scan(&count))
	if count != 0 {
		t.Fatal("unapproved image written to storage")
	}
}

func TestStopPreservesFlag(t *testing.T) {
	started := make(chan struct{})
	f := setup(t, func(ctx context.Context, _ provider.Request) (provider.Reply, error) {
		close(started)
		<-ctx.Done()
		return provider.Reply{}, ctx.Err()
	})
	f.chats.Models[0].Client = moderated{f.chats.Models[0].Client, func(provider.Message) ([]string, error) { return []string{"category"}, nil }}
	id := f.start(t)
	in := chat.Submission{ID: uuid.NewString(), Prompt: "sensitive"}
	check(t, f.chats.Submit(t.Context(), f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	running, _, err := f.chats.Search(t.Context(), f.admin, chat.Search{ChatID: id})
	check(t, err)
	if len(f.queue(t)) != 0 || len(running) != 1 || running[0].ReviewReason != "" {
		t.Fatal("turn should be reviewable after completion")
	}
	if err := f.chats.Review(t.Context(), f.admin, running[0].Seq, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("a running turn was marked reviewed")
	}
	check(t, f.chats.Stop(t.Context(), f.member.ID, in.ID))
	waitDone(t, f.chats, in.ID)
	queue := f.queue(t)
	if len(queue) != 1 || queue[0].Status != "cancelled" || queue[0].ReviewReason != "Input: category" || queue[0].Reply != "" {
		t.Fatal("stopping a turn erased the input flag")
	}
}
