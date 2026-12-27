//go:build postgres

package chat_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/provider"
)

func TestPrivateDocuments(t *testing.T) {
	ctx := t.Context()
	var sent provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		sent = r
		return provider.Reply{Text: "OK"}, nil
	})
	id, other := f.start(t), f.start(t)
	upload := func(text string) int64 {
		return f.upload(t, f.setID, f.member.ID, "plan.md", "text/markdown", []byte(text))
	}
	const contents = "Bound to my first conversation only"
	file := upload(contents)
	sub := chat.Submission{ID: uuid.NewString(), Prompt: "Read the plan", Files: []int64{file}}
	got := f.send(t, f.member, id, sub)
	if got.Status != "complete" || len(got.Files) != 1 || got.Files[0].Name != "plan.md" || got.Files[0].ID != file || got.Files[0].Bytes != int64(len(contents)) {
		t.Fatalf("missing metadata: %+v", got)
	}
	if len(sent.Messages) != 1 || !strings.Contains(sent.Messages[0].Text, contents) || !strings.HasSuffix(sent.Messages[0].Text, sub.Prompt) {
		t.Fatal("the current document and question must be one input for safety checks")
	}
	check(t, f.chats.Submit(ctx, f.member.ID, id, sub))
	sub.ID = uuid.NewString()
	if err := f.chats.Submit(ctx, f.member.ID, other, sub); err == nil {
		t.Fatal("accepted a file from another chat")
	}
	f.send(t, f.member, other, chat.Submission{Prompt: "What did I send?"})
	if len(sent.Messages) != 1 || strings.Contains(sent.Messages[0].Text, contents) {
		t.Fatal("another chat received the private file")
	}
	_, err := f.chats.Pool.Exec(ctx, `INSERT INTO turns (id,chat_id,prompt,reply,status) SELECT gen_random_uuid(),$1,'Later','OK','complete' FROM generate_series(1,24)`, id)
	check(t, err)
	c, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if c.ContextBoundary != got.ID {
		t.Fatal("the transcript did not identify the last omitted turn")
	}
	f.send(t, f.member, id, chat.Submission{Prompt: "Recall the plan"})
	var text strings.Builder
	for _, msg := range sent.Messages {
		text.WriteString(msg.Text)
	}
	if strings.Contains(text.String(), sub.Prompt) || strings.Count(text.String(), contents) != 1 || len(sent.Messages) != 50 {
		t.Fatal("expected one private document, 24 prior exchanges and the new question")
	}
	large := upload(strings.Repeat("x", files.MaxText))
	sub = chat.Submission{ID: uuid.NewString(), Files: []int64{large}}
	if err = f.chats.Submit(ctx, f.member.ID, id, sub); !errors.Is(err, fault.ErrInvalidInput) {
		t.Fatalf("total document size: %v", err)
	}
	if turn := f.send(t, f.member, other, sub); turn.Status != "complete" {
		t.Fatal("failed claim was not rolled back")
	}
}

func TestRetryDocuments(t *testing.T) {
	var calls int
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		calls++
		if calls == 1 {
			return provider.Reply{}, provider.ErrContext
		}
		var matches int
		for _, m := range r.Messages {
			matches += strings.Count(m.Text, "Private material")
		}
		if matches != 1 {
			t.Errorf("sent document %d times", matches)
		}
		return provider.Reply{Text: "Thanks"}, nil
	})
	id := f.start(t)
	file := f.upload(t, f.setID, f.member.ID, "brief.txt", "text/plain", []byte("Private material"))
	first := f.send(t, f.member, id, chat.Submission{Files: []int64{file}})
	if first.Status != "failed" || !strings.Contains(first.Error, "context window") || calls != 1 {
		t.Fatal("context exhaustion must be actionable, without a paid retry")
	}
	retry := f.send(t, f.member, id, chat.Submission{RetryOf: first.ID})
	if retry.Status != "complete" || len(retry.Files) != 1 || retry.Files[0].ID != file {
		t.Fatal("lost attachment on retry")
	}
	f.send(t, f.member, id, chat.Submission{Prompt: "Continue"})
}

func TestIndependentHistoryLimits(t *testing.T) {
	ctx := t.Context()
	var sent provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		sent = r
		return provider.Reply{Text: "Output", Image: smallPNG(t)}, nil
	})
	id := f.start(t)
	var images []int64
	for range 4 {
		images = append(images, f.upload(t, f.setID, f.member.ID, "drawing.png", "image/png", smallPNG(t)))
	}
	first := f.send(t, f.member, id, chat.Submission{Prompt: "First drawing", Images: images})
	c, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if first.Generated == 0 || c.OmittedImages != 1 || c.ContextBoundary != "" {
		t.Fatalf("wrong context for 4 uploads and one result: %+v", c)
	}
	f.send(t, f.member, id, chat.Submission{Prompt: "Change the width"})
	if len(sent.Messages) != 4 || sent.Messages[0].Text != "First drawing" || len(sent.Messages[0].Images) != 3 || len(sent.Messages[2].Images) != 1 || sent.Messages[1].Text != "Output" {
		t.Fatal("image count dropped a whole exchange")
	}
}
