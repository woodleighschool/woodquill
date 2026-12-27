//go:build postgres

package chat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/woodleighschool/goodies/bloby"
	"github.com/woodleighschool/goodies/bloby/pgxstore"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
	"github.com/woodleighschool/woodquill/internal/testutil/testdb"
)

type generate func(context.Context, provider.Request) (provider.Reply, error)

func (g generate) Generate(ctx context.Context, r provider.Request) (provider.Reply, error) {
	return g(ctx, r)
}

type fixture struct {
	chats                  *chat.Service
	store                  sets.Store
	admin, manager, member account.Account
	setID                  int64
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, client generate) fixture {
	t.Helper()
	pool, ctx := testdb.Open(t)
	logger := slog.New(slog.DiscardHandler)
	storage, err := bloby.New(ctx, pgxstore.New(pool), bloby.Config{
		Kind: bloby.KindFile, TransferTTL: time.Minute, ReferencedPrefixes: []string{files.Prefix},
		File: bloby.FileConfig{Root: t.TempDir(), BaseURL: "http://localhost", CapabilityKeyHex: strings.Repeat("cd", 32)},
	}, logger)
	check(t, err)
	fs := files.Service{Pool: pool, Storage: storage}
	models := provider.Models{{Provider: provider.OpenAI, ID: "gpt-6.1-terra", ImageModel: "gpt-image-2.6-flare", Destination: "OpenAI", Vision: true, Client: client}}
	chats := &chat.Service{Pool: pool, Files: fs, Models: models, Instructions: "Instance instructions.", Logger: logger}
	t.Cleanup(chats.Shutdown)
	makeAccount := func(name string, admin bool) account.Account {
		id, err := account.Create(ctx, pool, "https://tenant.example", name, name, "", admin)
		check(t, err)
		return account.Account{ID: id, Name: name, Admin: admin}
	}
	f := fixture{chats: chats, store: sets.Store{Pool: pool, Files: fs, Models: models}, admin: makeAccount("Administrator", true), manager: makeAccount("Editor", false), member: makeAccount("Learner", false)}
	set, err := f.store.Create(ctx, f.admin, sets.SetDetails{Name: "Studio"})
	check(t, err)
	f.setID = set.ID
	_, err = f.store.SetMembership(ctx, f.admin.ID, set.ID, f.manager.ID, sets.Membership{Manager: true})
	check(t, err)
	_, err = f.store.SetMembership(ctx, f.manager.ID, set.ID, f.member.ID, sets.Membership{})
	check(t, err)
	return f
}

func (f fixture) open(t *testing.T, user account.Account, setID, assistantID int64) string {
	t.Helper()
	c, err := f.chats.Open(t.Context(), user.ID, setID, chat.Start{AssistantID: assistantID})
	check(t, err)
	return c.ID
}

func (f fixture) tutor(t *testing.T) int64 {
	t.Helper()
	draft := sets.Draft{Name: "Tutor", Instructions: "Ask questions", Provider: provider.OpenAI, ResourceIDs: []int64{}, Starters: []string{}}
	assistant, err := f.store.SaveAssistant(t.Context(), f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	return assistant.ID
}

func (f fixture) start(t *testing.T) string {
	t.Helper()
	return f.open(t, f.member, f.setID, f.tutor(t))
}

func (f fixture) send(t *testing.T, user account.Account, id string, in chat.Submission) chat.Turn {
	t.Helper()
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	check(t, f.chats.Submit(t.Context(), user.ID, id, in))
	return f.wait(t, user, id, in.ID)
}

func (f fixture) wait(t *testing.T, user account.Account, id, turnID string) chat.Turn {
	t.Helper()
	waitDone(t, f.chats, turnID)
	c, err := f.chats.Get(t.Context(), user.ID, id)
	check(t, err)
	if len(c.Turns) == 0 || c.Turns[len(c.Turns)-1].ID != turnID {
		t.Fatal("latest turn missing")
	}
	return c.Turns[len(c.Turns)-1]
}

func waitDone(t *testing.T, s *chat.Service, id string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		phase, _, change := s.Progress(id)
		if phase == "done" {
			return
		}
		select {
		case <-change:
		case <-deadline:
			t.Fatalf("turn did not complete, phase %q", phase)
		}
	}
}

func (f fixture) upload(t *testing.T, setID, userID int64, name, mime string, data []byte) int64 {
	t.Helper()
	ctx := t.Context()
	obj, err := f.store.Files.Storage.Write(ctx, files.Prefix, name, mime, data)
	check(t, err)
	_, err = f.store.Pool.Exec(ctx, "INSERT INTO uploads (object_id,set_id,account_id) VALUES ($1,$2,$3)", obj.ID, setID, userID)
	check(t, err)
	return obj.ID
}

func TestCleanupReleasesRejectedUploads(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	rejected := f.upload(t, f.setID, f.manager.ID, "empty.md", "text/plain", []byte(" "))
	_, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{UploadID: rejected})
	if !errors.Is(err, fault.ErrInvalidInput) {
		t.Fatalf("expected empty document to fail validation, got %v", err)
	}
	accepted := f.upload(t, f.setID, f.manager.ID, "brief.md", "text/plain", []byte("Brief"))
	_, err = f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{UploadID: accepted})
	check(t, err)
	_, err = f.store.Pool.Exec(ctx, `UPDATE storage_objects SET available_at = now() - interval '2 days'`)
	check(t, err)
	fresh := f.upload(t, f.setID, f.member.ID, "drawing.png", "image/png", smallPNG(t))

	registry := pgxstore.New(f.store.Pool)
	abandoned, err := registry.ListUnreferenced(ctx, []string{files.Prefix}, time.Now().Add(-24*time.Hour), 100)
	check(t, err)
	if len(abandoned) != 1 || abandoned[0].ID != rejected {
		t.Fatalf("cleanup selected %v, want only the rejected upload %d", abandoned, rejected)
	}
	f.store.Files.Storage.DeleteUnreferenced(ctx, rejected)
	if _, _, err := f.store.Files.OpenUpload(ctx, f.manager.ID, rejected); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("expired upload still owned: %v", err)
	}
	_, _, err = f.store.Files.OpenUpload(ctx, f.member.ID, fresh)
	check(t, err)
}

func (f fixture) brief(t *testing.T, setID, id int64, width string) sets.Resource {
	t.Helper()
	stream := "BT /F1 12 Tf 20 700 Td (Maximum width " + width + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	var pdf, offsets bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	for i, body := range objects {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	fmt.Fprintf(&pdf, "xref\n0 6\n0000000000 65535 f \n%strailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", offsets.String(), pdf.Len())
	upload := f.upload(t, setID, f.manager.ID, "brief.pdf", "application/pdf", pdf.Bytes())
	saved, err := f.store.SaveResource(t.Context(), f.manager.ID, setID, id, sets.Material{UploadID: upload})
	check(t, err)
	if saved.Kind != "pdf" || !saved.Readable {
		t.Fatal("missing PDF text")
	}
	return saved
}

func TestIsolatedChatSnapshots(t *testing.T) {
	ctx := t.Context()
	var sent provider.Request
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		sent = r
		return provider.Reply{Text: "A private reply."}, nil
	})
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Other studio"})
	check(t, err)
	_, err = f.store.SetMembership(ctx, f.manager.ID, other.ID, f.member.ID, sets.Membership{})
	check(t, err)
	first := f.brief(t, f.setID, 0, "420 mm")
	second := f.brief(t, other.ID, 0, "680 mm")
	private, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Key", Content: "Never supply this."})
	check(t, err)
	draft := sets.Draft{Name: "Critique", ShowSources: true, Instructions: "Original teaching approach.", Provider: provider.OpenAI, Starters: []string{}, ResourceIDs: []int64{first.ID}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	if _, err = f.store.Reuse(ctx, f.manager.ID, other.ID, id, sets.Assignment{Provider: draft.Provider, ResourceIDs: draft.ResourceIDs}); !errors.Is(err, fault.ErrInvalidInput) {
		t.Fatalf("cross-set assignment: %v", err)
	}
	_, err = f.store.Reuse(ctx, f.manager.ID, other.ID, id, sets.Assignment{Provider: draft.Provider, ResourceIDs: []int64{second.ID}})
	check(t, err)
	managerChat := f.open(t, f.manager, f.setID, id)
	f.send(t, f.manager, managerChat, chat.Submission{Prompt: "Private manager conversation"})
	a := f.open(t, f.member, f.setID, id)
	b := f.open(t, f.member, other.ID, id)
	for _, tc := range []struct{ chatID, width string }{{a, "420 mm"}, {b, "680 mm"}} {
		const question = "How wide may my shelf be?"
		turn := f.send(t, f.member, tc.chatID, chat.Submission{Prompt: question})
		ref := "Reference: \"brief.pdf\""
		if tc.chatID == a {
			ref += fmt.Sprintf(" (#ref-%d)", first.VersionID)
		}
		if turn.Status != "complete" || len(sent.Messages) != 2 || sent.Messages[0].Text != ref+"\nPage 1\nMaximum width "+tc.width || sent.Messages[1].Text != question {
			t.Fatal("provider did not receive exactly this set's selected brief and the current question")
		}
		if !strings.Contains(sent.System, "Instance instructions.") || strings.Contains(sent.System, f.member.Name) || strings.Contains(sent.System, "Role:") || strings.Contains(sent.System, "Never supply this") {
			t.Fatal("wrong system context")
		}
	}
	t.Run("recent chats", func(t *testing.T) {
		recent, _, err := f.chats.List(t.Context(), f.member.ID, listing.Params{})
		check(t, err)
		if len(recent) != 2 || recent[0].ID != b || recent[0].SetID != other.ID || recent[1].ID != a || recent[1].SetID != f.setID {
			t.Fatal("recent chats must include only this account's chats, newest first across sets")
		}
	})
	t.Run("private history", func(t *testing.T) {
		assertIsolation(t, f, a, first, private, draft)
	})
	replacement := f.brief(t, f.setID, first.ID, "500 mm")
	draft.Instructions = "New teaching approach."
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, id, draft, false)
	check(t, err)
	f.send(t, f.member, a, chat.Submission{Prompt: "Explain."})
	if len(sent.Messages) != 4 || !strings.Contains(sent.System, "Original teaching") || !strings.Contains(sent.Messages[0].Text, "420 mm") || !sent.Messages[2].Assistant || sent.Messages[2].Text != "A private reply." {
		t.Fatal("the original history, source or instructions changed")
	}
	fresh := f.open(t, f.member, f.setID, id)
	f.send(t, f.member, fresh, chat.Submission{Prompt: "Explain."})
	if len(sent.Messages) != 2 || !strings.Contains(sent.System, "New teaching") || !strings.Contains(sent.Messages[0].Text, "500 mm") {
		t.Fatal("new conversation did not use current selection")
	}
	t.Run("withdrawal", func(t *testing.T) { assertWithdrawal(t, f, a, first, replacement) })
}

func assertIsolation(t *testing.T, f fixture, id string, first, private sets.Resource, draft sets.Draft) {
	t.Helper()
	ctx := t.Context()
	if _, err := f.store.Source(ctx, f.member.ID, private.VersionID); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("unselected resource available")
	}
	if _, err := f.store.Source(ctx, f.member.ID, first.VersionID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.chats.Open(ctx, f.member.ID, f.setID, chat.Start{Preview: &draft}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("member could preview arbitrary instructions")
	}
	lib, err := f.store.Library(ctx, f.member.ID, f.setID)
	check(t, err)
	if len(lib.Resources) != 1 || lib.Assistants[0].Instructions != "" {
		t.Fatal("learner saw private material")
	}
	for _, u := range []account.Account{f.manager, f.admin} {
		if _, err := f.chats.Get(ctx, u.ID, id); !errors.Is(err, fault.ErrNotFound) {
			t.Fatal("a different account could read a chat")
		}
		if err := f.chats.Submit(ctx, u.ID, id, chat.Submission{ID: uuid.NewString(), Prompt: "continue"}); err == nil {
			t.Fatal("a different account could continue a chat")
		}
	}
	if _, _, err := f.chats.Search(ctx, f.manager, chat.Search{}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("manager could search messages")
	}
	matches, _, err := f.chats.Search(ctx, f.admin, chat.Search{Query: "HOW WIDE", ChatID: id})
	check(t, err)
	if len(matches) != 1 || matches[0].Name != f.member.Name {
		t.Fatal("missing admin match")
	}
}

func assertWithdrawal(t *testing.T, f fixture, id string, first, replacement sets.Resource) {
	t.Helper()
	ctx := t.Context()
	if first.ID != replacement.ID || first.VersionID == replacement.VersionID {
		t.Fatal("replacement didn't preserve identity and version history")
	}
	_, err := f.store.Source(ctx, f.member.ID, first.VersionID)
	check(t, err)
	check(t, f.store.RemoveResource(ctx, f.manager.ID, f.setID, first.ID))
	for _, v := range []int64{first.VersionID, replacement.VersionID} {
		if _, err := f.store.Source(ctx, f.member.ID, v); !errors.Is(err, fault.ErrNotFound) {
			t.Fatal("withdrawn file accessible")
		}
	}
	c, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if !c.Closed || len(c.Sources) > 0 {
		t.Fatal("chat with withdrawn sources remained open")
	}
	if err = f.chats.Submit(ctx, f.member.ID, id, chat.Submission{ID: uuid.NewString(), Prompt: "Continue"}); !errors.Is(err, fault.ErrConflict) {
		t.Fatal("could reuse withdrawn material")
	}
}

func TestSharedInstructionsAndLocalCopies(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	if _, err := f.store.Create(ctx, f.member, sets.SetDetails{Name: "Unassigned"}); err == nil {
		t.Fatal("ordinary member created a set")
	}
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Other"})
	check(t, err)
	if err = f.store.RemoveMember(ctx, f.manager.ID, other.ID, f.manager.ID); !errors.Is(err, fault.ErrConflict) {
		t.Fatal("removed last manager")
	}
	note, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Welcome", Content: "Induction information"})
	check(t, err)
	draft := sets.Draft{Name: "Induction", Instructions: "Interviews", Provider: provider.OpenAI, ResourceIDs: []int64{note.ID}, Starters: []string{}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	_, err = f.store.Reuse(ctx, f.manager.ID, other.ID, id, sets.Assignment{Provider: draft.Provider, ResourceIDs: []int64{}})
	check(t, err)
	before := f.open(t, f.member, f.setID, id)
	draft.Instructions = "Role play"
	if _, err = f.store.SaveAssistant(ctx, f.admin.ID, f.setID, id, draft, false); !errors.Is(err, fault.ErrConflict) {
		t.Fatal("non-author changed shared instructions")
	}
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, id, draft, false)
	check(t, err)
	lib, err := f.store.Library(ctx, f.manager.ID, other.ID)
	check(t, err)
	linked := lib.Assistants[0]
	if linked.SetCount != 2 || linked.Instructions != draft.Instructions || len(linked.ResourceIDs) != 0 {
		t.Fatal("reuse should share instructions without sharing resources")
	}
	draft.Instructions = "Separate copy"
	localSaved, err := f.store.SaveAssistant(ctx, f.admin.ID, f.setID, id, draft, true)
	check(t, err)
	local := localSaved.ID
	if local == id {
		t.Fatal("copied over original")
	}
	lib, err = f.store.Library(ctx, f.manager.ID, other.ID)
	check(t, err)
	if lib.Assistants[0].SetCount != 1 || lib.Assistants[0].Instructions != "Role play" {
		t.Fatal("copy changed the other set")
	}
	old, err := f.chats.Get(ctx, f.member.ID, before)
	check(t, err)
	if !old.Closed {
		t.Fatal("chat could use removed assistant")
	}
	active := f.open(t, f.member, f.setID, local)
	draft.ResourceIDs = []int64{}
	_, err = f.store.SaveAssistant(ctx, f.admin.ID, f.setID, local, draft, false)
	check(t, err)
	current, err := f.chats.Get(ctx, f.member.ID, active)
	check(t, err)
	if !current.Closed || len(current.Sources) != 0 {
		t.Fatal("deselected source remained in use")
	}
}

func TestUniqueSetNames(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Y7 Humanities"})
	check(t, err)
	if _, err = f.store.Create(ctx, f.admin, sets.SetDetails{Name: " y7 HUMANITIES "}); !errors.Is(err, fault.ErrConflict) {
		t.Fatalf("duplicate creation: %v", err)
	}
	if _, err = f.store.Update(ctx, f.admin.ID, f.setID, sets.SetDetails{Name: "Y7 humanities"}); !errors.Is(err, fault.ErrConflict) {
		t.Fatalf("duplicate rename: %v", err)
	}
	_, err = f.store.Update(ctx, f.manager.ID, other.ID, sets.SetDetails{Name: "Y7 HUMANITIES"})
	check(t, err)
	_, err = f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Café"})
	check(t, err)
	if _, err = f.store.Create(ctx, f.admin, sets.SetDetails{Name: " CAFÉ "}); !errors.Is(err, fault.ErrConflict) {
		t.Fatalf("duplicate accented name: %v", err)
	}
	_, err = f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Cafe"})
	check(t, err)
}

func TestSetManagersCanEditLocalInstructions(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Other"})
	check(t, err)
	draft := sets.Draft{Name: "Critique", Description: "Discuss a design", Instructions: "Ask why", Provider: provider.OpenAI, Starters: []string{}, ResourceIDs: []int64{}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	_, err = f.store.SetMembership(ctx, f.manager.ID, f.setID, f.member.ID, sets.Membership{Manager: true})
	check(t, err)
	draft.Instructions = "Ask for a design rationale"
	edited, err := f.store.SaveAssistant(ctx, f.member.ID, f.setID, id, draft, false)
	check(t, err)
	if edited.ID != id {
		t.Fatal("co-manager edit replaced the assistant")
	}
	available, err := f.store.Reusable(ctx, f.manager.ID, other.ID)
	check(t, err)
	if len(available) != 1 || available[0].Instructions != draft.Instructions {
		t.Fatal("author could not see the co-manager's changes")
	}
	check(t, f.store.RemoveMember(ctx, f.member.ID, f.setID, f.manager.ID))
	available, err = f.store.Reusable(ctx, f.manager.ID, other.ID)
	check(t, err)
	if len(available) > 0 {
		t.Fatal("former manager could still read instructions")
	}
	if _, err := f.store.Reuse(ctx, f.manager.ID, other.ID, id, sets.Assignment{Provider: draft.Provider}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("reuse by former manager: %v", err)
	}
}

func TestWorkspaceAssistantAccess(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Second studio"})
	check(t, err)
	draft := sets.Draft{Name: "Critique", Description: "Discuss a design", Instructions: "Ask why", Provider: provider.OpenAI, Starters: []string{}, ResourceIDs: []int64{}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	_, err = f.store.Reuse(ctx, f.manager.ID, other.ID, id, sets.Assignment{Provider: draft.Provider, ResourceIDs: []int64{}})
	check(t, err)
	draft.Name = "Second studio only"
	localSaved, err := f.store.SaveAssistant(ctx, f.manager.ID, other.ID, 0, draft, false)
	check(t, err)
	local := localSaved.ID

	workspace := func() []sets.Set {
		t.Helper()
		w, err := f.store.Workspace(ctx, f.member)
		check(t, err)
		return w.Sets
	}
	_, err = f.store.SetMembership(ctx, f.manager.ID, other.ID, f.member.ID, sets.Membership{})
	check(t, err)
	both := workspace()
	if len(both) != 2 || both[0].ID != f.setID || both[1].ID != other.ID {
		t.Fatalf("unexpected sets: %+v", both)
	}
	shared := sets.AssistantSummary{ID: id, Name: "Critique", Description: draft.Description}
	if !slices.Equal(both[0].Assistants, []sets.AssistantSummary{shared}) ||
		!slices.Equal(both[1].Assistants, []sets.AssistantSummary{shared, {ID: local, Name: draft.Name, Description: draft.Description}}) {
		t.Fatalf("incorrect assistant destinations: %+v", both)
	}
	check(t, f.store.RemoveMember(ctx, f.manager.ID, other.ID, f.member.ID))
	if remaining := workspace(); len(remaining) != 1 || remaining[0].ID != f.setID || len(remaining[0].Assistants) != 1 {
		t.Fatalf("revoked set or assistant is still visible: %+v", remaining)
	}
}

func TestSelectionLimitsAreAtomic(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	a, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Manual", Content: strings.Repeat("A", files.MaxText)})
	check(t, err)
	b, err := f.store.SaveResource(ctx, f.manager.ID, f.setID, 0, sets.Material{Name: "Appendix", Content: "B"})
	check(t, err)
	draft := sets.Draft{Name: "Tutor", ShowSources: true, Instructions: "Use the selected materials", Provider: provider.OpenAI, ResourceIDs: []int64{a.ID}, Starters: []string{}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	id := assistant.ID
	draft.ResourceIDs = append(draft.ResourceIDs, b.ID)
	if _, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, id, draft, false); !errors.Is(err, fault.ErrInvalidInput) || !strings.Contains(err.Error(), "Appendix") {
		t.Fatal("oversized selection must identify the excess source")
	}
	if _, err = f.chats.Open(ctx, f.manager.ID, f.setID, chat.Start{Preview: &draft}); !errors.Is(err, fault.ErrInvalidInput) {
		t.Fatal("preview did not apply the same limit")
	}
	c, err := f.chats.Open(ctx, f.member.ID, f.setID, chat.Start{AssistantID: id})
	check(t, err)
	if len(c.Sources) != 1 || c.Sources[0].ID != a.ID {
		t.Fatal("unsuccessful edit changed the live selection")
	}
}

func TestSourceSharingIsPerSetAndRevocable(t *testing.T) {
	ctx := t.Context()
	var prompt string
	f := setup(t, func(_ context.Context, r provider.Request) (provider.Reply, error) {
		prompt = r.Messages[0].Text
		return provider.Reply{Text: "Answer"}, nil
	})
	brief := f.brief(t, f.setID, 0, "410 mm")
	draft := sets.Draft{Name: "Studio", Provider: provider.OpenAI, Instructions: "Use the brief.", ResourceIDs: []int64{brief.ID}, Starters: []string{}}
	assistant, err := f.store.SaveAssistant(ctx, f.manager.ID, f.setID, 0, draft, false)
	check(t, err)
	other, err := f.store.Create(ctx, f.manager, sets.SetDetails{Name: "Other"})
	check(t, err)
	_, err = f.store.SetMembership(ctx, f.manager.ID, other.ID, f.member.ID, sets.Membership{})
	check(t, err)
	second := f.brief(t, other.ID, 0, "530 mm")
	_, err = f.store.Reuse(ctx, f.manager.ID, other.ID, assistant.ID, sets.Assignment{Provider: draft.Provider, ResourceIDs: []int64{second.ID}, ShowSources: true})
	check(t, err)
	chatID := f.open(t, f.member, f.setID, assistant.ID)
	assertAccess := func(want bool) {
		t.Helper()
		lib, err := f.store.Library(ctx, f.member.ID, f.setID)
		check(t, err)
		session, err := f.chats.Get(ctx, f.member.ID, chatID)
		check(t, err)
		if len(lib.Assistants) != 1 || lib.Assistants[0].Instructions != "" || (len(lib.Resources) == 1) != want || (len(lib.Assistants[0].ResourceIDs) == 1) != want || (len(session.Sources) == 1) != want {
			t.Fatal("incorrect library or chat source visibility")
		}
		_, err = f.store.Source(ctx, f.member.ID, brief.VersionID)
		if (want && err != nil) || (!want && !errors.Is(err, fault.ErrNotFound)) {
			t.Fatalf("incorrect access by version ID: %v", err)
		}
		var allowed bool
		check(t, f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accessible_versions a JOIN resource_versions v ON v.id=a.version_id WHERE a.account_id=$1 AND v.object_id=$2)`, f.member.ID, brief.ObjectID).Scan(&allowed))
		if allowed != want {
			t.Fatal("original file access diverged from extracted text")
		}
		if _, err = f.store.Source(ctx, f.member.ID, second.VersionID); err != nil {
			t.Fatal("changing sharing affected the other set")
		}
	}
	assertAccess(false)
	if _, err = f.store.Source(ctx, f.manager.ID, brief.VersionID); err != nil {
		t.Fatal("manager lost source access")
	}
	f.send(t, f.member, chatID, chat.Submission{Prompt: "How wide?"})
	if !strings.Contains(prompt, "410 mm") {
		t.Fatal("hidden source missing from generation")
	}
	draft.ShowSources = true
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, assistant.ID, draft, false)
	check(t, err)
	assertAccess(true)
	replacement := f.brief(t, f.setID, brief.ID, "600 mm")
	assertAccess(true)
	draft.ShowSources = false
	_, err = f.store.SaveAssistant(ctx, f.manager.ID, f.setID, assistant.ID, draft, false)
	check(t, err)
	assertAccess(false)
	if _, err = f.store.Source(ctx, f.member.ID, replacement.VersionID); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("current file remained accessible")
	}
}
