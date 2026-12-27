//go:build postgres

package chat_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
)

func TestDraftAndOpening(t *testing.T) {
	ctx := t.Context()
	var calls []provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		calls = append(calls, r)
		if len(calls) == 1 {
			return provider.Reply{Text: `{"name":"Timber quiz","description":"Learn about timber","instructions":"Quiz me","opening":"Name a hardwood.","starters":[],"provider":"other","resource_ids":[177],"show_sources":true}`,
				Usage: provider.Usage{Input: 102, Output: 45}}, nil
		}
		return provider.Reply{Text: "Timber types"}, nil
	})
	brief := chat.Brief{Text: "Make a timber quiz", Provider: provider.OpenAI}
	if _, err := f.chats.DraftAssistant(ctx, f.member.ID, f.setID, brief); !errors.Is(err, fault.ErrNotFound) || len(calls) > 0 {
		t.Fatal("a member could request a paid draft")
	}
	draft, err := f.chats.DraftAssistant(ctx, f.manager.ID, f.setID, brief)
	check(t, err)
	if len(calls) != 1 || calls[0].Cache || calls[0].ImageModel != "" || len(calls[0].Messages) != 1 || calls[0].Messages[0].Text != brief.Text || strings.Contains(calls[0].System, "Instance instructions.") {
		t.Fatal("draft used more than its brief or enabled tools")
	}
	if draft.Provider != brief.Provider || draft.ShowSources || len(draft.ResourceIDs) > 0 || draft.Opening != "Name a hardwood." {
		t.Fatalf("model overrode editor settings: %+v", draft)
	}
	library, err := f.store.Library(ctx, f.manager.ID, f.setID)
	check(t, err)
	if len(library.Assistants) != 0 {
		t.Fatal("a generated suggestion was published")
	}
	var drafts int
	check(t, f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM usage WHERE turn_id IS NULL AND set_id=$1 AND purpose='draft' AND input_tokens=102`, f.setID).Scan(&drafts))
	if drafts != 1 {
		t.Fatal("draft usage missing")
	}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	chatID := f.open(t, f.member, f.setID, id)
	draft.Name = "New name"
	draft.Opening = "Different question"
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, id, draft, false)
	check(t, err)
	stored, err := f.chats.Get(ctx, f.member.ID, chatID)
	check(t, err)
	recent, _, err := f.chats.List(ctx, f.member.ID, listing.Params{})
	check(t, err)
	if stored.Opening != "Name a hardwood." || len(stored.Turns) != 0 || len(recent) != 0 || len(calls) != 1 {
		t.Fatal("visiting an opening made a paid request, changed an earlier opening or created a recent chat")
	}
	f.chats.Models[0].TitleModel = "small"
	f.send(t, f.member, chatID, chat.Submission{Prompt: "Oak"})
	if len(calls) != 3 || !calls[1].Cache || calls[2].Cache {
		t.Fatal("expected a cacheable reply followed by an uncached title request")
	}
	assertAssistantContext(t, calls[1].System, stored.Opening, f.member.Name)
	if !calls[2].Title || !strings.Contains(calls[2].Messages[0].Text, stored.Opening) || !strings.Contains(calls[2].Messages[0].Text, "Oak") {
		t.Fatal("title lost the question behind the short answer")
	}
}

func assertAssistantContext(t *testing.T, system, opening, accountName string) {
	t.Helper()
	for _, want := range []string{opening, "Timber quiz", "Woodquill", "OpenAI"} {
		if !strings.Contains(system, want) {
			t.Errorf("assistant context is missing %q", want)
		}
	}
	if strings.Contains(system, accountName) {
		t.Error("assistant received the account name")
	}
}

func TestDraftValidationAndRevocation(t *testing.T) {
	ctx := t.Context()
	var revoke func()
	f := setup(t, func(_ context.Context, _ provider.Request) (provider.Reply, error) {
		if revoke != nil {
			revoke()
			return provider.Reply{Text: `{"name":"Valid","instructions":"Ask questions"}`}, nil
		}
		return provider.Reply{Text: "This is not a draft"}, nil
	})
	brief := chat.Brief{Text: "Create a quiz", Provider: provider.OpenAI}
	_, err := f.chats.DraftAssistant(ctx, f.manager.ID, f.setID, brief)
	if !errors.Is(err, fault.ErrConflict) || strings.Contains(err.Error(), "This is not a draft") {
		t.Fatalf("invalid draft returned: %v", err)
	}
	revoke = func() {
		_, err := f.store.SetMembership(ctx, f.admin.ID, f.setID, f.manager.ID, sets.Membership{})
		check(t, err)
	}
	if _, err = f.chats.DraftAssistant(ctx, f.manager.ID, f.setID, brief); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("lost manager role: %v", err)
	}
}

func TestDraftSharesChatLimit(t *testing.T) {
	ctx := t.Context()
	f := setup(t, func(ctx context.Context, r provider.Request) (provider.Reply, error) {
		if r.Messages[0].Text == "Start" {
			<-ctx.Done()
		}
		return provider.Reply{}, provider.ErrRejected
	})
	other, err := account.Create(ctx, f.chats.Pool, "https://tenant.example", "another", "Another", "", false)
	check(t, err)
	_, err = f.store.SetMembership(ctx, f.manager.ID, f.setID, other, sets.Membership{})
	check(t, err)
	assistantID := f.tutor(t)
	for _, user := range []account.Account{f.member, f.admin, {ID: other}} {
		for range 2 {
			id := f.open(t, user, f.setID, assistantID)
			check(t, f.chats.Submit(ctx, user.ID, id, chat.Submission{ID: uuid.NewString(), Prompt: "Start"}))
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, err = f.chats.DraftAssistant(ctx, f.manager.ID, f.setID, chat.Brief{Provider: provider.OpenAI, Text: "Write a quiz"})
	if _, ok := errors.AsType[*chat.UnavailableError](err); !ok || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("draft bypassed admission: %v", err)
	}
}

func TestNamedLinks(t *testing.T) {
	ctx := t.Context()
	var sent provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		sent = r
		return provider.Reply{Text: "Answer"}, nil
	})
	for _, address := range []string{"javascript:alert(1)", "file:///etc/hosts", "//example.org", "https://owner:password@example.org", "https://example.org\\@unsafe.example", "https://:99", "https://invalid.example:99999/path"} {
		_, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Handbook", URL: address})
		if !errors.Is(err, fault.ErrInvalidInput) {
			t.Errorf("accepted invalid link %q", address)
		}
	}
	first, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Handbook", URL: "https://library.example.org/docs?ref=private"})
	check(t, err)
	draft := sets.Draft{Name: "Policy", Provider: provider.OpenAI, Instructions: "Use policy sources", Starters: []string{}, ResourceIDs: []int64{first.ID}, ShowSources: true}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	chatID := f.open(t, f.member, f.setID, id)
	_, err = f.store.SaveResource(ctx, f.manager.ID, f.setID, first.ID, sets.Material{Name: "New handbook", URL: "https://elsewhere.example.org/"})
	check(t, err)
	f.send(t, f.member, chatID, chat.Submission{Prompt: "Where can I find the handbook?"})
	c, err := f.chats.Get(ctx, f.member.ID, chatID)
	check(t, err)
	if len(c.Sources) != 1 || c.Sources[0].URL != first.URL || len(sent.Messages) != 2 || sent.Messages[0].Text != fmt.Sprintf("Named link: [Handbook](#ref-%d)", first.VersionID) {
		t.Fatalf("the chat did not bind the authorized URL and model reference to the same version")
	}
	draft.ShowSources = false
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, id, draft, false)
	check(t, err)
	c, err = f.chats.Get(ctx, f.member.ID, chatID)
	check(t, err)
	f.send(t, f.member, chatID, chat.Submission{Prompt: "Again"})
	if len(c.Sources) != 0 || sent.References != 0 || strings.Contains(sent.System, "#ref-") {
		t.Fatal("link visibility survived revocation")
	}
	for _, shared := range []bool{false, true} {
		draft.ShowSources = shared
		preview, err := f.chats.Open(ctx, f.manager.ID, f.setID, chat.Start{Preview: &draft})
		check(t, err)
		f.send(t, f.manager, preview.ID, chat.Submission{Prompt: "Where is the handbook?"})
		c, err = f.chats.Get(ctx, f.manager.ID, preview.ID)
		check(t, err)
		if (len(c.Sources) > 0) != shared || (sent.References > 0) != shared || strings.Contains(sent.System, "#ref-") != shared {
			t.Fatalf("preview ignored the draft sharing setting (%t)", shared)
		}
	}
}

func TestDraftCheckFailure(t *testing.T) {
	f := setup(t, func(context.Context, provider.Request) (provider.Reply, error) {
		return provider.Reply{Text: "unchecked draft"}, nil
	})
	f.chats.Checks = checks{failOutput: true}
	_, err := f.chats.DraftAssistant(t.Context(), f.manager.ID, f.setID, chat.Brief{Provider: provider.OpenAI, Text: "Write a quiz"})
	unavailable, ok := errors.AsType[*chat.UnavailableError](err)
	if !ok || unavailable.Cause == nil || strings.Contains(err.Error(), "internal check details") {
		t.Fatalf("expected a temporary failure with a private cause, got %v", err)
	}
}
