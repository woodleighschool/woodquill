//go:build postgres

package chat_test

import (
	"context"
	"strings"
	"testing"

	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
)

func TestSearchOwnChats(t *testing.T) {
	ctx := t.Context()
	f := setup(t, func(context.Context, provider.Request) (provider.Reply, error) {
		return provider.Reply{Text: strings.Repeat("abc ", 100) + "Matérial 50%_set"}, nil
	})
	id := f.start(t)
	f.send(t, f.member, id, chat.Submission{Prompt: "First question"})
	last := f.send(t, f.member, id, chat.Submission{Prompt: "A second question"})
	_, err := f.chats.Rename(ctx, f.member.ID, id, "Résumé")
	check(t, err)
	for _, q := range []string{"résumé", "FIRST question", "studio", "tutor", "MATÉRIAL", "50%_set"} {
		results, err := f.chats.SearchChats(ctx, f.member.ID, q)
		check(t, err)
		if len(results) != 1 || results[0].ChatID != id {
			t.Fatalf("search %q: %v", q, results)
		}
		if q == "50%_set" && (results[0].TurnID != last.ID || !strings.Contains(results[0].Excerpt, q)) {
			t.Fatal("search lost the latest matching message or snippet")
		}
	}
	for _, q := range []string{"resume", "50%set", "50%Xset"} {
		results, err := f.chats.SearchChats(ctx, f.member.ID, q)
		check(t, err)
		if len(results) != 0 {
			t.Fatalf("unexpected match for %q: %v", q, results)
		}
	}
	preview, err := f.chats.Open(ctx, f.manager.ID, f.setID, chat.Start{Preview: &sets.Draft{
		Name: "Practice", Instructions: "Ask questions", Provider: provider.OpenAI,
	}})
	check(t, err)
	f.send(t, f.manager, preview.ID, chat.Submission{Prompt: "First question"})
	for _, user := range []int64{f.admin.ID, f.manager.ID} {
		results, err := f.chats.SearchChats(ctx, user, "First question")
		check(t, err)
		if len(results) != 0 {
			t.Fatal("private conversation or preview in search results")
		}
	}
	check(t, f.store.RemoveMember(ctx, f.manager.ID, f.setID, f.member.ID))
	results, err := f.chats.SearchChats(ctx, f.member.ID, "50%_set")
	check(t, err)
	if len(results) != 0 {
		t.Fatal("search retained access after removal")
	}
}
