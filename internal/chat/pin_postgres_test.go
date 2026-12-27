//go:build postgres

package chat_test

import (
	"context"
	"errors"
	"testing"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
)

func TestPinnedChat(t *testing.T) {
	ctx := t.Context()
	f := setup(t, func(context.Context, provider.Request) (provider.Reply, error) {
		return provider.Reply{Text: "Reply"}, nil
	})
	id := f.start(t)
	f.send(t, f.member, id, chat.Submission{Prompt: "Pin this chat"})
	before, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if _, err = f.chats.Pin(ctx, f.manager.ID, id, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("manager changed another account's pin: %v", err)
	}
	_, err = f.chats.Pin(ctx, f.member.ID, id, true)
	check(t, err)
	list, _, err := f.chats.List(ctx, f.member.ID, listing.Params{})
	check(t, err)
	if len(list) != 1 || list[0].PinnedAt == nil || !list[0].UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("pin missing or chat recency changed")
	}
	_, err = f.chats.Pin(ctx, f.member.ID, id, true)
	check(t, err)
	pinned, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if pinned.PinnedAt == nil || !pinned.PinnedAt.Equal(*list[0].PinnedAt) {
		t.Fatal("pinning twice changed the order")
	}
	_, err = f.chats.Pin(ctx, f.member.ID, id, false)
	check(t, err)
	unpinned, err := f.chats.Get(ctx, f.member.ID, id)
	check(t, err)
	if unpinned.PinnedAt != nil {
		t.Fatal("unpin failed")
	}
	check(t, f.store.RemoveMember(ctx, f.manager.ID, f.setID, f.member.ID))
	if _, err = f.chats.Pin(ctx, f.member.ID, id, true); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("former member could pin a chat: %v", err)
	}
}
