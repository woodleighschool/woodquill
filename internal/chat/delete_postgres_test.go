//go:build postgres

package chat_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/fault"
)

func TestDeleteWaitsForAcceptedTurn(t *testing.T) {
	f := setup(t, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := f.start(t)

	// Hold the same row lock as Submit until Delete has taken its first
	// statement snapshot. The new turn is invisible in that snapshot.
	tx, err := f.chats.Pool.Begin(ctx)
	check(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	var pid int32
	check(t, tx.QueryRow(ctx, "SELECT pg_backend_pid() FROM accessible_chats WHERE id=$1 AND account_id=$2 FOR UPDATE", id, f.member.ID).Scan(&pid))
	_, err = tx.Exec(ctx, "INSERT INTO turns (id,chat_id,prompt,status) VALUES ($1,$2,'Hello','running')", uuid.New(), id)
	check(t, err)
	deleted := make(chan error, 1)
	go func() { deleted <- f.chats.Delete(ctx, f.member.ID, id) }()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-deleted:
			t.Fatalf("delete returned before submission committed: %v", err)
		case <-ctx.Done():
			t.Fatal("delete never waited for submission")
		case <-tick.C:
		}
		var waiting bool
		check(t, f.chats.Pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database()
				AND $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting))
		if waiting {
			break
		}
	}
	check(t, tx.Commit(ctx))
	if err := <-deleted; !errors.Is(err, fault.ErrConflict) {
		t.Fatalf("expected conflict with the accepted turn, got %v", err)
	}
	if err := f.chats.Delete(ctx, f.manager.ID, id); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("other account learned the chat's state: %v", err)
	}
	_, err = f.chats.Pool.Exec(ctx, "UPDATE turns SET status='cancelled' WHERE chat_id=$1", id)
	check(t, err)
	check(t, f.chats.Delete(ctx, f.member.ID, id))
	if err := f.chats.Delete(ctx, f.member.ID, id); !errors.Is(err, fault.ErrNotFound) {
		t.Fatalf("delete missing chat: %v", err)
	}
}
