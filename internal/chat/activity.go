package chat

import (
	"context"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

// UnavailableError separates a retryable message from the underlying
// provider or safety check error, which is only for the request log.
type UnavailableError struct {
	Message string
	Cause   error
}

func (e *UnavailableError) Error() string { return e.Message }
func (e *UnavailableError) Unwrap() error { return e.Cause }

// Keep one append-only prefix per running turn. Each subscriber reads at
// its own pace without blocking generation or queuing copies of every token.
type activity struct {
	userID  int64
	cancel  context.CancelFunc
	mu      sync.Mutex
	text    strings.Builder
	phase   string
	changed chan struct{}
}

func (a *activity) update(phase, delta string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.phase = phase
	a.text.WriteString(delta)
	close(a.changed)
	a.changed = make(chan struct{})
}

// Publish progress before committing the running turn, so a client can
// always reconnect after the acknowledgement, even during a fast reply.
func (s *Service) reserve(userID int64, id string, cancel context.CancelFunc) (*activity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping || len(s.active) >= 6 {
		return nil, &UnavailableError{Message: "All chat slots are busy. Try again shortly."}
	}
	active := 0
	for _, job := range s.active {
		if job.userID == userID {
			active++
		}
	}
	if active >= 2 {
		return nil, &UnavailableError{Message: "You already have 2 requests in progress. Try again shortly."}
	}
	if s.active == nil {
		s.active = make(map[string]*activity)
	}

	job := &activity{userID: userID, cancel: cancel, changed: make(chan struct{}), phase: "preparing"}
	s.active[id] = job
	s.workers.Add(1)
	return job, nil
}

func (s *Service) release(id string, job *activity) {
	job.cancel()
	job.update("done", "")
	s.mu.Lock()
	delete(s.active, id)
	s.mu.Unlock()
	s.workers.Done()
}

func (s *Service) Progress(id string) (string, string, <-chan struct{}) {
	s.mu.Lock()
	job := s.active[id]
	s.mu.Unlock()
	if job == nil {
		return "done", "", nil
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.phase, job.text.String(), job.changed
}

func (s *Service) AuthorizeTurn(ctx context.Context, userID int64, id string) error {
	turnID, err := uuid.Parse(id)
	if err != nil {
		return fault.ErrNotFound
	}
	var ok bool
	err = s.Pool.QueryRow(ctx, `SELECT true FROM turns t JOIN accessible_chats c ON c.id=t.chat_id
		WHERE c.account_id=$1 AND t.id=$2`, userID, turnID.String()).Scan(&ok)
	return postgres.GetError(err)
}

func (s *Service) Stop(ctx context.Context, userID int64, id string) error {
	turnID, err := uuid.Parse(id)
	if err != nil {
		return fault.ErrNotFound
	}
	id = turnID.String()
	_, text, _ := s.Progress(id)
	tag, err := s.Pool.Exec(ctx, `
		UPDATE turns SET status='cancelled',error='Stopped',reply=$3
		WHERE id=$1 AND status='running' AND chat_id IN (
			SELECT id FROM accessible_chats WHERE account_id=$2 AND NOT closed
		)`, id, userID, text)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fault.ErrNotFound
	}
	s.mu.Lock()
	if job := s.active[id]; job != nil {
		job.cancel()
	}
	s.mu.Unlock()
	return nil
}
