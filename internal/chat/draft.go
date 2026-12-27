package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
)

type Brief struct {
	Provider string `json:"provider" enum:"openai,anthropic,compatible"`
	Text     string `json:"text" minLength:"1" maxLength:"6000"`
}

const draftInstructions = `Turn the author's brief into an editable assistant definition. Write it in the language of the brief. Do not carry out the assistant's task.
Return just a JSON object with these fields:
"name": a concise topic or activity, under 80 characters.
"description": one sentence about what a person can do, under 180 characters.
"instructions": practical Markdown instructions for the assistant. Define the scope, how to respond, how to use supplied resources, and how to handle uncertainty. Preserve useful examples from the author. Never claim access to files, systems, tools or people.
"opening": a short first message from the assistant if it should start, e.g. the first question for a quiz. Otherwise use an empty string.
"starters": an array of up to 3 short user messages a person can click to begin. If the opening poses a question, use an empty array.
Do not include any other fields or a code fence.`

// DraftAssistant only sees the brief. The editor keeps control of resource
// selection, sharing and saving, including when the provider invents fields.
func (s *Service) DraftAssistant(ctx context.Context, userID, setID int64, brief Brief) (sets.Draft, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var draft sets.Draft
	brief.Text = strings.TrimSpace(brief.Text)
	if brief.Text == "" || strings.ContainsRune(brief.Text, 0) {
		return draft, fmt.Errorf("%w: describe what the assistant should do", fault.ErrInvalidInput)
	}
	if err := s.requireManager(ctx, userID, setID); err != nil {
		return draft, err
	}
	model, ok := s.Models.Find(brief.Provider)
	if !ok {
		return draft, fmt.Errorf("%w: choose an available model", fault.ErrConflict)
	}
	jobID := uuid.NewString()
	job, err := s.reserve(userID, jobID, cancel)
	if err != nil {
		return draft, err
	}
	defer s.release(jobID, job)

	reply, err := s.generateDraft(ctx, userID, setID, brief.Text, model)
	if err != nil {
		return draft, err
	}
	if err := s.requireManager(ctx, userID, setID); err != nil {
		return draft, err
	}
	return parseDraft(reply.Text, model.Provider)
}

func (s *Service) requireManager(ctx context.Context, userID, setID int64) error {
	var allowed bool
	if err := s.Pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM members WHERE set_id=$1 AND account_id=$2 AND manager)", setID, userID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return fault.ErrNotFound
	}
	return nil
}

func (s *Service) generateDraft(ctx context.Context, userID, setID int64, text string, model provider.Model) (provider.Reply, error) {
	req := provider.Request{Model: model.ID, Identifier: identifier(userID), System: draftInstructions, Messages: []provider.Message{{Text: text}}}
	moderator, _ := model.Client.(provider.Moderator)
	if s.Checks != nil {
		ok, err := s.Checks.Input(ctx, req)
		if err != nil {
			return provider.Reply{}, &UnavailableError{Message: "The safety check was unavailable.", Cause: err}
		}
		if !ok {
			return provider.Reply{}, fmt.Errorf("%w: the brief could not be accepted", fault.ErrInvalidInput)
		}
	}
	if moderator != nil {
		flags, err := moderate(ctx, moderator, req.Messages[0])
		if err != nil {
			return provider.Reply{}, &UnavailableError{Message: "The safety check was unavailable.", Cause: err}
		}
		if len(flags) > 0 {
			return provider.Reply{}, fmt.Errorf("%w: the brief could not be accepted", fault.ErrInvalidInput)
		}
	}

	start := time.Now()
	reply, callErr := model.Client.Generate(ctx, req)
	store, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	run := runSpec{provider: model.Provider, setID: setID}
	if err := run.recordUsage(store, s.Pool, "draft", model.ID, reply.Usage, time.Since(start)); err != nil {
		return provider.Reply{}, err
	}
	if callErr != nil {
		var result outcome
		result.providerError(callErr)
		if errors.Is(callErr, provider.ErrRefused) || errors.Is(callErr, provider.ErrRejected) || errors.Is(callErr, provider.ErrContext) {
			return provider.Reply{}, fmt.Errorf("%w: %s", fault.ErrInvalidInput, result.message)
		}
		return provider.Reply{}, &UnavailableError{Message: result.message, Cause: callErr}
	}
	if s.Checks != nil {
		ok, err := s.Checks.Output(ctx, reply)
		if err != nil {
			return provider.Reply{}, &UnavailableError{Message: "The safety check was unavailable.", Cause: err}
		}
		if !ok {
			return provider.Reply{}, fmt.Errorf("%w: the draft could not be accepted", fault.ErrInvalidInput)
		}
	}
	return reply, nil
}

func parseDraft(text, providerName string) (sets.Draft, error) {
	var draft sets.Draft
	body := strings.TrimSpace(text)
	if strings.HasPrefix(body, "```") && strings.HasSuffix(body, "```") {
		_, body, _ = strings.Cut(strings.TrimSuffix(body, "```"), "\n")
	}
	if err := json.Unmarshal([]byte(body), &draft); err != nil || draft.Validate() != nil {
		return sets.Draft{}, fmt.Errorf("%w: the model returned an invalid draft. Try a more specific brief", fault.ErrConflict)
	}
	draft.Provider = providerName
	draft.ResourceIDs = []int64{}
	draft.ShowSources = false
	if draft.Starters == nil {
		draft.Starters = []string{}
	}
	return draft, nil
}
