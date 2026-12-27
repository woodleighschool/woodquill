package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type Service struct {
	Pool         *pgxpool.Pool
	Files        files.Service
	Models       provider.Models
	Instructions string
	Checks       Checks
	Logger       *slog.Logger

	mu       sync.Mutex
	active   map[string]*activity
	stopping bool
	workers  sync.WaitGroup
}

type Submission struct {
	ID      string  `json:"id" format:"uuid"`
	Prompt  string  `json:"prompt,omitempty" maxLength:"8000"`
	Files   []int64 `json:"files,omitempty" maxItems:"4" uniqueItems:"true"`
	Images  []int64 `json:"images,omitempty" maxItems:"4" uniqueItems:"true"`
	RetryOf string  `json:"retry_of,omitempty" format:"uuid"`
}

type runSpec struct {
	chatID     string
	setID      int64
	provider   string
	model      string
	imageModel string
	titleModel string
	client     provider.Client
	turn       Turn
}

// Recover is called before accepting requests in this single-process service.
// Crashing after a paid call must never trigger an automatic second call.
func (s *Service) Recover(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE turns SET status='failed',error='The server restarted before the reply was saved.' WHERE status='running'`)
	return err
}

func (s *Service) Shutdown() {
	s.mu.Lock()
	s.stopping = true
	for _, job := range s.active {
		job.cancel()
	}
	s.mu.Unlock()
	s.workers.Wait()
}

// Submit persists a user turn before acknowledging it. A browser reconnects to
// the same turn by ID and may safely repeat the original request.
func (s *Service) Submit(ctx context.Context, userID int64, chatID string, in Submission) error {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return fmt.Errorf("%w: invalid request ID", fault.ErrInvalidInput)
	}
	in.ID = id.String()
	// A replay may refer to an attachment that the first submission claimed.
	// Resolve duplicate IDs under the chat lock before returning a file error.
	documents, fileErr := s.inspectUploads(ctx, userID, in)
	var run runSpec
	var job *activity
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 150*time.Second)
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var setID int64
		var imageModel, destination string
		var closed, preview bool
		run.chatID = chatID
		err := tx.QueryRow(ctx, `
			SELECT set_id,provider,model,image_model,destination,closed,preview FROM accessible_chats
			WHERE id=$1 AND account_id=$2 FOR UPDATE`, chatID, userID).Scan(&setID, &run.provider, &run.model, &imageModel, &destination, &closed, &preview)
		if err != nil {
			return err
		}
		if closed {
			return fmt.Errorf("%w: a source or assistant was removed. Start a new chat", fault.ErrConflict)
		}
		var duplicate, running, answered bool
		err = tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM turns WHERE chat_id=$1 AND id=$2),
				EXISTS(SELECT 1 FROM turns WHERE chat_id=$1 AND status='running'),
				EXISTS(SELECT 1 FROM turns WHERE chat_id=$1 AND status='complete')`, chatID, in.ID).Scan(&duplicate, &running, &answered)
		if err != nil || duplicate {
			return err
		}
		if running {
			return fmt.Errorf("%w: wait for this reply or stop it first", fault.ErrConflict)
		}
		if fileErr != nil {
			return fileErr
		}
		model, ok := s.Models.Find(run.provider)
		if !ok || model.ID != run.model || model.Destination != destination {
			return fmt.Errorf("%w: the saved model is unavailable. Start a new chat", fault.ErrConflict)
		}
		run.client = model.Client
		if !preview && !answered && model.TitleModel != "off" {
			run.titleModel = model.TitleModel
		}
		run.setID = setID
		turn, err := prepare(ctx, tx, userID, setID, chatID, in)
		if err != nil {
			return err
		}
		if len(turn.Images) > 0 && !model.Vision {
			return fmt.Errorf("%w: this model cannot read images", fault.ErrInvalidInput)
		}
		if model.ImageModel == imageModel {
			run.imageModel = imageModel
		}
		run.turn = turn
		if err := insertTurn(ctx, tx, chatID, turn); err != nil {
			return err
		}

		if err := saveDocuments(ctx, tx, chatID, in, documents); err != nil {
			return err
		}
		job, err = s.reserve(userID, in.ID, cancel)
		return err
	})
	switch {
	case job == nil:
		cancel()
	case err != nil:
		s.release(in.ID, job)
	default:
		go s.generate(work, userID, run, job)
	}
	return postgres.MutationError(err)
}

func prepare(ctx context.Context, tx pgx.Tx, userID, setID int64, chatID string, in Submission) (Turn, error) {
	if in.RetryOf != "" {
		if in.Prompt != "" || len(in.Images)+len(in.Files) != 0 {
			return Turn{}, fmt.Errorf("%w: retry the original request unchanged", fault.ErrInvalidInput)
		}
		old, err := postgres.GetOne[Turn](ctx, tx, "SELECT "+turnFields+`
			WHERE t.chat_id=$1 AND t.id=$2 AND t.status IN ('failed','cancelled')
			AND t.seq=(SELECT max(seq) FROM turns WHERE chat_id=$1)`, chatID, in.RetryOf)
		if err != nil {
			return Turn{}, err
		}
		return Turn{ID: in.ID, RetryOf: old.ID, Prompt: old.Prompt, Images: old.Images}, nil
	}
	text := strings.TrimSpace(in.Prompt)
	if text == "" {
		switch {
		case len(in.Files) > 0:
			text = "Summarise the attached files."
		case len(in.Images) > 0:
			text = "Describe this image."
		default:
			return Turn{}, fmt.Errorf("%w: type a message or attach a file", fault.ErrInvalidInput)
		}
	}
	if utf8.RuneCountInString(text) > 8000 || strings.ContainsRune(text, 0) {
		return Turn{}, fmt.Errorf("%w: shorten your message and try again", fault.ErrInvalidInput)
	}
	for _, id := range slices.Concat(in.Images, in.Files) {
		if err := files.Claim(ctx, tx, setID, userID, id); err != nil {
			return Turn{}, err
		}
	}
	return Turn{ID: in.ID, Prompt: text, Images: in.Images}, nil
}

func insertTurn(ctx context.Context, tx pgx.Tx, chatID string, turn Turn) error {
	_, err := tx.Exec(ctx, `INSERT INTO turns (id,chat_id,prompt,status,retry_of) VALUES ($1,$2,$3,'running',nullif($4,'')::uuid)`, turn.ID, chatID, turn.Prompt, turn.RetryOf)
	if err != nil {
		return err
	}
	for i, id := range turn.Images {
		if _, err := tx.Exec(ctx, "INSERT INTO turn_images (turn_id,generated,position,object_id) VALUES ($1,false,$2,$3)", turn.ID, i, id); err != nil {
			return err
		}
	}
	words := strings.Fields(turn.Prompt)
	_, err = tx.Exec(ctx, `UPDATE chats SET title=CASE WHEN title='' THEN left($2,60) ELSE title END,updated_at=now() WHERE id=$1`, chatID, strings.Join(words[:min(7, len(words))], " "))
	return err
}

func (s *Service) generate(ctx context.Context, userID int64, run runSpec, job *activity) {
	defer s.release(run.turn.ID, job)
	start := time.Now()
	result := outcome{status: "failed", message: "The request failed. Try again."}
	s.respond(ctx, userID, run, job, &result)
	switch ctx.Err() {
	case context.Canceled:
		result.status, result.message = "cancelled", "Generation stopped."
	case context.DeadlineExceeded:
		result.status, result.message = "failed", "The provider took too long to respond."
		result.cause = ctx.Err()
	}
	// Retain only text that was already available to live subscribers.
	if result.status == "failed" || result.status == "cancelled" {
		_, result.text, _ = s.Progress(run.turn.ID)
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.finish(finish, userID, run, result, time.Since(start)); err != nil {
		s.Logger.ErrorContext(ctx, "could not save turn", "operation", "finish", "turn_id", run.turn.ID, "error_type", fmt.Sprintf("%T", err))
		_, _ = s.Pool.Exec(finish, `UPDATE turns SET status='failed',error='Could not save the reply.' WHERE id=$1 AND status='running'`, run.turn.ID)
		return
	}
	if result.status == "failed" && result.cause != nil {
		s.Logger.WarnContext(ctx, "chat request failed", "operation", result.operation, "turn_id", run.turn.ID,
			"provider", run.provider, "model", run.model, "cause", provider.FailureDetails(result.cause))
	}
	if result.status == "complete" && result.review == "" && run.titleModel != "" {
		job.update("answered", "")
		s.title(ctx, userID, run)
	}
}

func (s *Service) respond(ctx context.Context, userID int64, run runSpec, job *activity, result *outcome) {
	defer func() {
		if value := recover(); value != nil {
			s.Logger.ErrorContext(ctx, "unable to process turn", "operation", result.operation, "turn_id", run.turn.ID,
				"provider", run.provider, "model", run.model, "panic_type", fmt.Sprintf("%T", value))
			result.cause = nil
			result.status, result.message = "failed", "The request could not be completed."
		}
	}()
	result.operation = "prepare"
	request, err := s.request(ctx, userID, run)
	if err != nil {
		result.cause = err
		result.message = "The chat or one of its files is no longer available."
		return
	}
	moderator, _ := run.client.(provider.Moderator)
	result.operation = "check_input"
	if !s.checkInput(ctx, moderator, run.turn.ID, &request, result) {
		return
	}
	if !s.CanContinue(ctx, userID, run.turn.ID) {
		return
	}
	job.update("generating", "")
	// A configured output check must see the entire reply before any part
	// of it can be sent to a subscriber.
	if s.Checks == nil && result.review == "" {
		request.OnText = func(delta string) { job.update("generating", delta) }
		request.OnImageStart = func() { job.update("imaging", "") }
	}
	result.operation = "generate"
	reply, err := run.client.Generate(ctx, request)
	result.usage = reply.Usage
	if err != nil {
		result.providerError(err)
		return
	}
	result.operation = "check_output"
	if !s.checkOutput(ctx, moderator, job, reply, result) {
		return
	}
	if ctx.Err() != nil || !s.CanContinue(ctx, userID, run.turn.ID) {
		return
	}
	result.operation = "complete"
	s.complete(ctx, run, reply, result)
}

func (s *Service) complete(ctx context.Context, run runSpec, reply provider.Reply, result *outcome) {
	if len(reply.Image) != 0 {
		kind, fileErr := files.ImageType(reply.Image)
		if run.imageModel == "" || fileErr != nil || kind != "image/png" {
			result.cause = provider.ErrIncomplete
			result.message = "The provider did not return a readable PNG."
			return
		}
		object, writeErr := s.Files.Storage.Write(ctx, files.Prefix, "generated.png", kind, reply.Image)
		if writeErr != nil {
			result.cause = writeErr
			result.message = "Could not store the generated image."
			return
		}
		result.imageID = object.ID
	} else if strings.TrimSpace(reply.Text) == "" {
		result.cause = provider.ErrIncomplete
		result.message = "The model returned no text."
		return
	}
	result.status, result.message, result.text = "complete", "", reply.Text
}

type outcome struct {
	operation string
	cause     error
	status    string
	message   string
	text      string
	imageID   int64
	usage     provider.Usage
	review    string
}

func (r *outcome) providerError(err error) {
	r.cause = err
	switch {
	case errors.Is(err, provider.ErrRefused):
		if r.review == "" {
			r.review = "Provider refusal"
		}
		r.status, r.message = "blocked", "The provider declined this request."
	case errors.Is(err, provider.ErrLimit):
		r.message = "The provider's rate or credit limit was reached. Try again later."
	case errors.Is(err, provider.ErrContext):
		r.message = "This conversation exceeds the model's context window. Start a new chat or use fewer files."
	case errors.Is(err, provider.ErrRejected):
		r.message = "The provider could not accept the request. Check the files and model."
	case errors.Is(err, provider.ErrIncomplete):
		r.message = "The reply was incomplete. Try a shorter request."
	default:
		r.message = "The selected provider is unavailable. Check the model or credentials."
	}
}

func (s *Service) CanContinue(ctx context.Context, userID int64, id string) bool {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT true FROM turns t JOIN accessible_chats c ON c.id=t.chat_id
		WHERE t.id=$1 AND c.account_id=$2 AND NOT c.closed AND t.status='running'`, id, userID).Scan(&ok)
	return err == nil && ok
}

func (run runSpec) recordUsage(ctx context.Context, tx postgres.Queryer, purpose, model string, u provider.Usage, elapsed time.Duration) error {
	// A chat can be deleted while an optional title request is in flight.
	_, err := tx.Exec(ctx, `
		INSERT INTO usage (turn_id,purpose,provider,model,input_tokens,cached_tokens,cache_write_tokens,output_tokens,duration_ms,set_id)
		VALUES ((SELECT id FROM turns WHERE id=nullif($1,'')::uuid),$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		run.turn.ID, purpose, run.provider, model, u.Input, u.Cached, u.Written, u.Output, elapsed.Milliseconds(), run.setID)
	return err
}

func (s *Service) finish(ctx context.Context, userID int64, run runSpec, r outcome, elapsed time.Duration) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := run.recordUsage(ctx, tx, "chat", run.model, r.usage, elapsed); err != nil {
			return err
		}
		var allowed bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM accessible_chats WHERE id=$1 AND account_id=$2 AND NOT closed FOR SHARE)`, run.chatID, userID).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed {
			r.status, r.message = "cancelled", "This chat is no longer available."
		}
		if !allowed || r.status == "blocked" {
			r.text = ""
		}
		if r.status != "complete" {
			r.imageID = 0
		}
		tag, err := tx.Exec(ctx, `UPDATE turns SET status=$1,error=$2,reply=$3,review_reason=$4
			WHERE id=$5 AND status='running'`, r.status, r.message, r.text, r.review, run.turn.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if r.imageID != 0 {
			_, err = tx.Exec(ctx, `INSERT INTO turn_images (turn_id,generated,position,object_id) VALUES ($1,true,0,$2)`, run.turn.ID, r.imageID)
		}
		return err
	})
}
