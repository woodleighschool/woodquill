package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/woodleighschool/woodquill/internal/config"
)

func TestProvidersAreIndependent(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "not-a-compatible-key")
	t.Setenv("ANTHROPIC_API_KEY", "not-a-compatible-key")
	if models := New(config.Config{}); len(models) != 0 {
		t.Fatal("unconfigured provider enabled")
	}
	for _, tc := range []struct {
		name  string
		cfg   config.Config
		image bool
	}{
		{OpenAI, config.Config{OpenAIKey: "test", OpenAIModel: "chat", OpenAIImageModel: "image"}, true},
		{Anthropic, config.Config{AnthropicKey: "test", AnthropicModel: "chat"}, false},
		{Compatible, config.Config{CompatibleURL: "http://127.0.0.1:11434/v1", CompatibleModel: "chat"}, false},
	} {
		models := New(tc.cfg)
		m, ok := models.Find(tc.name)
		if !ok || len(models) != 1 || m.ID != "chat" || m.Client == nil || (m.ImageModel != "") != tc.image || m.Vision != (tc.name != Compatible) {
			t.Errorf("incorrect capabilities for %s", tc.name)
		}
	}
}

func TestCompatibleModerationIsExplicit(t *testing.T) {
	cfg := config.Config{
		OpenAIKey: "for-hosted-chat", CompatibleURL: "http://127.0.0.1:11434/v1", CompatibleModel: "local",
	}
	local, ok := New(cfg).Find(Compatible)
	if _, enabled := local.Client.(Moderator); !ok || enabled {
		t.Fatal("enabling hosted chat must not send local messages to a moderator")
	}
	cfg.OpenAIKey = ""
	cfg.CompatibleModerationKey = "for-moderation"
	models := New(cfg)
	local, ok = models.Find(Compatible)
	if _, enabled := local.Client.(Moderator); !ok || !enabled || len(models) != 1 {
		t.Fatal("moderation must work without enabling hosted chat")
	}
}

func TestCompatibleDelivery(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "not-for-this-host")
	t.Setenv("OPENAI_PROJECT_ID", "not-for-this-host")
	for _, tc := range []struct {
		name, key, effort string
		status            int
		body              string
		want              error
	}{
		{"ok", "", "none", 200, `{"choices":[{"delta":{"content":"ready"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":4}}`, nil},
		{"invalid key", "", "", 401, "private response", ErrUnavailable},
		{"model not found", "", "", 404, "private response", ErrUnavailable},
		{"server error", "", "", 500, "private response", ErrUnavailable},
		{"server limit", "local-only", "", 429, "unexpected content", ErrLimit},
		{"truncated", "", "", 200, `{"choices":[{"delta":{"content":"partial"},"finish_reason":"length"}]}`, ErrIncomplete},
		{"declined", "", "", 200, `{"choices":[{"delta":{"content":"withheld"},"finish_reason":"content_filter"}]}`, ErrRefused},
		{"premature EOF", "", "", 200, `{"choices":[{"delta":{"content":"partial"}}]}`, ErrIncomplete},
		{"malformed", "", "", 200, `{"choices":[`, ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				checkCompatibleRequest(t, r, tc.key, tc.effort)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", tc.body)
			}))
			t.Cleanup(server.Close)
			client := compatibleClient{url: server.URL + "/v1/", key: tc.key, effort: tc.effort}
			result, err := client.Generate(t.Context(), Request{Model: "fixture", System: "Context", Messages: []Message{{Text: "Hi", Images: []Image{{MIME: "image/png", Data: []byte{1, 2, 3}}}}}})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.status >= 400 {
				var log strings.Builder
				slog.New(slog.NewJSONHandler(&log, nil)).Warn("request failed", "cause", FailureDetails(fmt.Errorf("private: %w", err)))
				if !strings.Contains(log.String(), fmt.Sprintf(`"status":%d`, tc.status)) || strings.Contains(log.String(), "private") {
					t.Fatalf("unexpected provider log: %s", log.String())
				}
			}
			if tc.want != nil && result.Text != "" {
				t.Fatal("incomplete or withheld content released")
			}
			if tc.want == nil && (result.Text != "ready" || result.Usage.Input != 7 || result.Usage.Output != 4) {
				t.Fatal("wrong compatible result")
			}
		})
	}
}

func checkCompatibleRequest(t *testing.T, r *http.Request, key, expectedEffort string) {
	t.Helper()
	auth := ""
	if key != "" {
		auth = "Bearer " + key
	}
	if r.Header.Get("Authorization") != auth || r.Header.Get("Openai-Project") != "" || r.URL.Path != "/v1/chat/completions" {
		t.Error("unexpected vendor header or path")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || !strings.Contains(string(body), "data:image/png;base64,AQID") || !strings.Contains(string(body), `"role":"system"`) || !strings.Contains(string(body), `"stream":true`) {
		t.Error("missing image or system content")
	}
	var payload map[string]json.RawMessage
	if err = json.Unmarshal(body, &payload); err != nil {
		t.Error(err)
	}
	effort, present := payload["reasoning_effort"]
	if present != (expectedEffort != "") || present && string(effort) != `"`+expectedEffort+`"` {
		t.Errorf("unexpected reasoning effort: %s", effort)
	}
}
