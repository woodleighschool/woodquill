//go:build postgres

package chat_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
)

func TestMessageReviewPages(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	id := f.start(t)
	// Every row has the same person and time. Only sequence breaks the tie.
	_, err := f.chats.Pool.Exec(ctx, `INSERT INTO turns(id,chat_id,prompt,reply,status)
 SELECT gen_random_uuid(),$1,'question '||n, 'answer %_'||n,'complete' FROM generate_series(1,5) n`, id)
	check(t, err)
	in := chat.Search{Query: "%_", Sort: "started_at.asc", PerPage: 2}
	var prompts []string
	for page, size := range []int{2, 2, 1, 0} {
		in.Page = int32(page + 1)
		got, total, err := f.chats.Search(ctx, f.admin, in)
		check(t, err)
		if total != 5 || len(got) != size {
			t.Fatalf("page %d returned %d of %d", in.Page, len(got), total)
		}
		for _, m := range got {
			prompts = append(prompts, m.Prompt)
		}
	}
	if !slices.Equal(prompts, []string{"question 5", "question 4", "question 3", "question 2", "question 1"}) {
		t.Fatalf("tied rows lost or repeated: %v", prompts)
	}
	if _, _, err := f.chats.Search(ctx, f.admin, chat.Search{Sort: "prompt.desc"}); !errors.Is(err, listing.ErrInvalidInput) {
		t.Fatalf("sorting by prompt returned %v, want an invalid sort error", err)
	}
	for _, invalid := range []chat.Search{{PerPage: 101}, {Page: -1}, {Assistants: []string{"bad\x00name"}}} {
		if _, _, err := f.chats.Search(ctx, f.admin, invalid); !errors.Is(err, fault.ErrInvalidInput) {
			t.Errorf("%+v: %v", invalid, err)
		}
	}
}

func TestMessageReviewFilters(t *testing.T) {
	ctx := t.Context()
	f := setup(t, nil)
	if _, err := f.chats.MessageFilters(ctx, f.manager); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("manager could list review filters: %v", err)
	}
	if _, _, err := f.chats.Search(ctx, f.manager, chat.Search{SetIDs: []int64{f.setID}}); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("manager could review messages: %v", err)
	}
	first := f.start(t)
	second, err := f.store.Create(ctx, f.admin, sets.SetDetails{Name: "Workshop"})
	check(t, err)
	draft := sets.Draft{Name: "Quiz", Provider: provider.OpenAI, Instructions: "Ask questions", Starters: []string{}, ResourceIDs: []int64{}}
	assistant, err := f.store.SaveAssistant(ctx, f.admin.ID, second.ID, 0, draft, false)
	check(t, err)
	other := f.open(t, f.admin, second.ID, assistant.ID)
	if filters, err := f.chats.MessageFilters(ctx, f.admin); err != nil || len(filters) > 0 {
		t.Fatalf("empty chats in filters: %v, %v", filters, err)
	}
	_, err = f.chats.Pool.Exec(ctx, `INSERT INTO turns(id,chat_id,prompt,reply,status,reported)
 VALUES(gen_random_uuid(),$1,'one','answer','complete',false),
       (gen_random_uuid(),$2,'two','answer %_','complete',true),
       (gen_random_uuid(),$2,'three','answer','complete',false)`, first, other)
	check(t, err)
	check(t, f.store.RemoveAssistant(ctx, f.admin.ID, second.ID, assistant.ID))
	filters, err := f.chats.MessageFilters(ctx, f.admin)
	check(t, err)
	if !slices.Equal(filters, []chat.MessageFilter{
		{SetID: f.setID, SetName: "Studio", Assistant: "Tutor"},
		{SetID: second.ID, SetName: "Workshop", Assistant: "Quiz"},
	}) {
		t.Fatalf("expected distinct historical choices: %v", filters)
	}
	for _, tc := range []struct {
		in   chat.Search
		want []string
	}{
		{chat.Search{SetIDs: []int64{second.ID}, Assistants: []string{"Tutor"}}, nil},
		{chat.Search{SetIDs: []int64{second.ID}, Assistants: []string{"Quiz", "Tutor"}}, []string{"three", "two"}},
		{chat.Search{SetIDs: []int64{f.setID, second.ID}, NeedsReview: true, Query: "QUIZ"}, []string{"two"}},
		{chat.Search{Query: "%_"}, []string{"two"}},
		{chat.Search{ChatID: first}, []string{"one"}},
		{chat.Search{Query: "learner", Assistants: []string{"Tutor"}}, []string{"one"}},
		{chat.Search{Sort: "set_name.asc"}, []string{"one", "three", "two"}},
	} {
		got, count, err := f.chats.Search(ctx, f.admin, tc.in)
		check(t, err)
		var prompts []string
		for _, m := range got {
			prompts = append(prompts, m.Prompt)
		}
		if len(tc.want) != count || !slices.Equal(prompts, tc.want) {
			t.Errorf("%+v: got %v of %d, want %v", tc.in, prompts, count, tc.want)
		}
	}
}
