// Package provider translates a saved chat into a single, bounded vendor call.
package provider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/woodleighschool/woodquill/internal/config"
)

const (
	OpenAI     = "openai"
	Anthropic  = "anthropic"
	Compatible = "compatible"
	maxOutput  = 4096
)

type Model struct {
	Provider    string `json:"provider" enum:"openai,anthropic,compatible"`
	ID          string `json:"id"`
	ImageModel  string `json:"image_model,omitempty"`
	TitleModel  string `json:"-"`
	Vision      bool   `json:"vision"`
	Destination string `json:"destination"`
	Client      Client `json:"-"`
}

type Models []Model

func New(cfg config.Config) Models {
	models := Models{}
	if cfg.OpenAIKey != "" {
		models = append(models, Model{
			Provider: OpenAI, Vision: true, Destination: "OpenAI", ID: cfg.OpenAIModel,
			ImageModel: cfg.OpenAIImageModel, TitleModel: cfg.OpenAITitleModel, Client: newOpenAI(cfg.OpenAIKey, cfg.OpenAIReasoningEffort),
		})
	}
	if cfg.AnthropicKey != "" {
		models = append(models, Model{
			Provider: Anthropic, Vision: true, Destination: "Anthropic", ID: cfg.AnthropicModel,
			TitleModel: cfg.AnthropicTitleModel, Client: newClaude(cfg.AnthropicKey),
		})
	}
	if cfg.CompatibleURL != "" {
		endpoint, _ := url.Parse(cfg.CompatibleURL)
		var client Client = compatibleClient{url: cfg.CompatibleURL, key: cfg.CompatibleKey, effort: cfg.CompatibleReasoningEffort}
		if cfg.CompatibleModerationKey != "" {
			client = moderatedClient{Client: client, Moderator: newOpenAI(cfg.CompatibleModerationKey, "")}
		}
		models = append(models, Model{
			Provider: Compatible, ID: cfg.CompatibleModel, Vision: cfg.CompatibleVision, Destination: endpoint.Host,
			TitleModel: cmp.Or(cfg.CompatibleTitleModel, cfg.CompatibleModel),
			Client:     client,
		})
	}
	return models
}

func (m Models) Find(name string) (Model, bool) {
	for _, model := range m {
		if model.Provider == name {
			return model, true
		}
	}
	return Model{}, false
}

type Image struct {
	MIME string
	Data []byte
}

type Message struct {
	Assistant bool
	Text      string
	Images    []Image
}

type Request struct {
	Model        string
	Title        bool
	Cache        bool
	ImageModel   string
	Identifier   string
	System       string
	Messages     []Message
	References   int
	OnText       func(string)
	OnImageStart func()
}

func (r Request) outputLimit() int64 {
	if r.Title {
		return 64
	}
	return maxOutput
}

func (r Request) emit(text string) {
	if r.OnText != nil && text != "" {
		r.OnText(text)
	}
}

type Usage struct {
	Input   int64
	Cached  int64
	Written int64
	Output  int64
}

type Reply struct {
	Text  string
	Image []byte
	Usage Usage
}

type Client interface {
	Generate(context.Context, Request) (Reply, error)
}

// Never pass a vendor error body to a log, transcript or browser. Error
// responses can echo prompts and credential fragments.
var (
	ErrRefused     = errors.New("the provider declined this request")
	ErrLimit       = errors.New("the provider's rate or credit limit was reached")
	ErrRejected    = errors.New("the provider could not accept the request")
	ErrUnavailable = errors.New("the provider is unavailable")
	ErrIncomplete  = errors.New("the reply was incomplete")
	ErrContext     = errors.New("the request exceeds the model's context window")
)

type responseError struct {
	status int
	kind   error
}

func (e *responseError) Error() string { return e.kind.Error() }
func (e *responseError) Unwrap() error { return e.kind }

func failure(status int) error {
	kind := ErrUnavailable
	switch status {
	case http.StatusTooManyRequests, http.StatusPaymentRequired:
		kind = ErrLimit
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge:
		kind = ErrRejected
	}
	return &responseError{status: status, kind: kind}
}

// FailureDetails keeps provider payloads and any wrapping error text out of logs.
func FailureDetails(err error) slog.Value {
	if response, ok := errors.AsType[*responseError](err); ok {
		return slog.GroupValue(slog.Int("status", response.status), slog.String("kind", response.kind.Error()))
	}
	for _, kind := range []error{ErrRefused, ErrLimit, ErrRejected, ErrUnavailable, ErrIncomplete, ErrContext, context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, kind) {
			return slog.StringValue(kind.Error())
		}
	}
	return slog.StringValue(fmt.Sprintf("%T", err))
}
