//go:build postgres

package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
)

func TestAutomaticTitle(t *testing.T) {
	ctx := t.Context()
	const prompt = "How can I check the dimensions of this shelf?"
	started, finish := make(chan struct{}), make(chan struct{})
	f := setup(t, func(ctx context.Context, r provider.Request) (provider.Reply, error) {
		if r.Model != "small" {
			return provider.Reply{Text: "Main reply", Usage: provider.Usage{Output: 19}}, nil
		}
		if len(r.Messages) != 1 || r.Messages[0].Text != prompt || len(r.Messages[0].Images) != 0 || strings.Contains(r.System, "Learner") ||
			!r.Title || r.ImageModel != "" || r.OnText != nil {
			t.Error("title request included the wrong context, purpose or tools")
		}
		close(started)
		select {
		case <-finish:
			return provider.Reply{Text: "“Checking shelf dimensions”", Usage: provider.Usage{Output: 4}}, nil
		case <-ctx.Done():
			return provider.Reply{}, ctx.Err()
		}
	})
	f.chats.Models[0].TitleModel = "small"
	id := f.start(t)
	in := chat.Submission{ID: uuid.NewString(), Prompt: prompt}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("title generation did not start")
	}
	phase, _, _ := f.chats.Progress(in.ID)
	c, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if phase != "answered" || !c.TitlePending || c.Title != "How can I check the dimensions of" || len(c.Turns) != 1 || c.Turns[0].Reply != "Main reply" || c.Turns[0].Status != "complete" {
		t.Fatalf("reply was held up by the title: %+v", c)
	}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	f.send(t, f.member, id, chat.Submission{Prompt: "A follow-up before the title returns."})
	close(finish)
	waitDone(t, f.chats, in.ID)
	recent, _, err := f.chats.List(ctx, f.member.ID, listing.Params{})
	check(t, err)
	if len(recent) != 1 || recent[0].Title != "Checking shelf dimensions" {
		t.Fatalf("wrong automatic title: %+v", recent)
	}
	var replies, titles int
	check(t, f.chats.Pool.QueryRow(ctx, `
		SELECT sum(output_tokens) FILTER (WHERE purpose='chat'),sum(output_tokens) FILTER (WHERE purpose='title' AND model='small')
		FROM usage WHERE set_id=$1`, f.setID).Scan(&replies, &titles))
	if replies != 38 || titles != 4 {
		t.Fatalf("wrong token accounting: chat %d, title %d", replies, titles)
	}
}

func TestManualTitleWins(t *testing.T) {
	ctx := t.Context()
	started, finish := make(chan struct{}), make(chan struct{})
	f := setup(t, func(ctx context.Context, r provider.Request) (provider.Reply, error) {
		if r.Model == "small" {
			close(started)
			select {
			case <-ctx.Done():
				return provider.Reply{}, ctx.Err()
			case <-finish:
				return provider.Reply{Text: "Automatic title"}, nil
			}
		}
		return provider.Reply{Text: "Reply"}, nil
	})
	f.chats.Models[0].TitleModel = "small"
	id := f.start(t)
	in := chat.Submission{ID: uuid.NewString(), Prompt: "First message"}
	check(t, f.chats.Submit(ctx, f.member.ID, id, in))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("title generation did not start")
	}
	_, err := f.chats.Rename(ctx, f.member.ID, id, "My title")
	check(t, err)
	close(finish)
	waitDone(t, f.chats, in.ID)
	c, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if c.Title != "My title" || c.TitlePending {
		t.Fatal("manual title overwritten")
	}
}

func TestTitleFallback(t *testing.T) {
	calls := 0
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		if r.Model == "small" {
			calls++
			return provider.Reply{}, provider.ErrLimit
		}
		if r.Model == "off" {
			t.Error("called the provider with automatic titles disabled")
		}
		return provider.Reply{Text: "A reply"}, nil
	})
	f.chats.Models[0].TitleModel = "small"
	id := f.start(t)
	first := f.send(t, f.member, id, chat.Submission{Prompt: "  A   short question  "})
	f.send(t, f.member, id, chat.Submission{Prompt: "Another question"})
	draft := sets.Draft{Name: "Tutor", Instructions: "Test", Provider: provider.OpenAI}
	preview, err := f.chats.Open(t.Context(), f.manager.ID, f.setID, chat.Start{Preview: &draft})
	check(t, err)
	f.send(t, f.manager, preview.ID, chat.Submission{Prompt: "Preview"})
	f.chats.Models[0].TitleModel = "off"
	f.send(t, f.member, f.start(t), chat.Submission{Prompt: "No title call"})
	c, err := f.chats.Get(t.Context(), f.member.ID, id)
	check(t, err)
	if calls != 1 || first.Status != "complete" || first.Reply != "A reply" || c.Title != "A short question" || c.TitlePending {
		t.Fatalf("failed optional title request affected chat, made %d calls: %+v", calls, c)
	}
}
