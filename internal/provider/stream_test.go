package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	claudeoption "github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
)

// Hold the final event until the caller has received the first text. This
// exercises the SDK stream decoders without any vendor calls or credentials.
func streamServer(t *testing.T, path, prefix, suffix string, received <-chan struct{}, inspect func(string)) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != path || !bytes.Contains(body, []byte(`"stream":true`)) {
			t.Error("expected a streaming request on the provider's chat endpoint")
		}
		inspect(string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, prefix)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		select {
		case <-received:
			_, _ = io.WriteString(w, suffix)
		case <-time.After(3 * time.Second):
			t.Error("client waited for completion before releasing the first text")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestOpenAIStreaming(t *testing.T) {
	for _, image := range []bool{false, true} {
		t.Run(fmt.Sprintf("image=%t", image), func(t *testing.T) {
			start := `data: {"type":"response.output_text.delta","delta":"Shelf "}

`
			extra := ""
			if image {
				start += `data: {"type":"response.image_generation_call.in_progress","item_id":"image"}

`
				extra = `,{"type":"image_generation_call","status":"completed","result":"AQID"}`
			}
			end := `data: {"type":"response.output_text.delta","delta":"plan"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Shelf plan"}]}` + extra + `],"usage":{"input_tokens":23,"input_tokens_details":{"cached_tokens":12,"cache_write_tokens":7},"output_tokens":5}}}

`
			received := make(chan struct{})
			server := streamServer(t, "/v1/responses", start, end, received, func(body string) {
				if !strings.Contains(body, `"store":false`) || strings.Contains(body, `"type":"image_generation"`) != image || strings.Contains(body, `"tool_choice":"required"`) {
					t.Error("unexpected storage or image generation settings")
				}
				if !strings.Contains(body, `"effort":"high"`) {
					t.Error("missing chat reasoning effort")
				}
			})
			client := openaiClient{effort: "high", client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
			var deltas string
			var imaging bool
			in := Request{Model: "fixture", System: "Instructions", Messages: []Message{{Text: "Plan a shelf."}},
				OnText: func(text string) {
					if deltas == "" && text == "Shelf " {
						close(received)
					}
					deltas += text
				},
				OnImageStart: func() { imaging = true },
			}
			if image {
				in.ImageModel = "fixture-image"
			}
			result, err := client.Generate(t.Context(), in)
			if err != nil || result.Text != "Shelf plan" || deltas != result.Text || result.Usage != (Usage{Input: 23, Cached: 12, Written: 7, Output: 5}) || imaging != image || bytes.Equal(result.Image, []byte{1, 2, 3}) != image {
				t.Fatalf("unexpected response: %v, events=%q, image=%t, result=%+v", err, deltas, imaging, result)
			}
		})
	}
}

func TestOpenAITitleBudget(t *testing.T) {
	received := make(chan struct{})
	close(received)
	server := streamServer(t, "/v1/responses", "", `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Shelf plan"}]}]}}

`, received, func(body string) {
		if !strings.Contains(body, `"effort":"none"`) || !strings.Contains(body, `"max_output_tokens":64`) {
			t.Error("title received the chat reasoning or output budget")
		}
	})
	client := openaiClient{effort: "high", client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
	reply, err := client.Generate(t.Context(), Request{Model: "gpt-6-luna", Title: true, Messages: []Message{{Text: "Plan a shelf."}}})
	if err != nil || reply.Text != "Shelf plan" {
		t.Fatalf("title failed: %v, %q", err, reply.Text)
	}
}

func TestOpenAITerminalUsage(t *testing.T) {
	for _, tc := range []struct {
		status, detail string
		want           error
	}{
		{"incomplete", `"incomplete_details":{"reason":"max_output_tokens"}`, ErrIncomplete},
		{"incomplete", `"incomplete_details":{"reason":"content_filter"}`, ErrRefused},
		{"failed", `"error":{"code":"context_length_exceeded"}`, ErrContext},
	} {
		received := make(chan struct{})
		close(received)
		events := fmt.Sprintf(`data: {"type":"response.%s","response":{"status":"%s",%s,"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Partial answer"}]}],"usage":{"input_tokens":1500,"input_tokens_details":{"cached_tokens":400},"output_tokens":51}}}

`, tc.status, tc.status, tc.detail)
		server := streamServer(t, "/v1/responses", "", events, received, func(string) {})
		client := openaiClient{client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
		reply, err := client.Generate(t.Context(), Request{Model: "fixture", Messages: []Message{{Text: "Test"}}})
		if !errors.Is(err, tc.want) || reply.Text != "" || reply.Usage != (Usage{Input: 1500, Cached: 400, Output: 51}) {
			t.Fatalf("%s: %+v %v", tc.status, reply, err)
		}
	}
}

func TestClaudeStreaming(t *testing.T) {
	const start = `event: message_start
data: {"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","content":[],"usage":{"input_tokens":27,"cache_read_input_tokens":5000,"cache_creation_input_tokens":145,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Use "}}

`
	const end = `event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"timber."}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4}}

event: message_stop
data: {"type":"message_stop"}

`
	received := make(chan struct{})
	server := streamServer(t, "/v1/messages", start, end, received, func(body string) {
		if strings.Contains(body, "image_generation") || !strings.Contains(body, `"media_type":"image/png"`) {
			t.Error("wrong image settings for Claude")
		}
		type cache struct {
			Type string `json:"type"`
		}
		var params struct {
			Cache    cache `json:"cache_control"`
			Messages []struct {
				Content []struct {
					Cache cache `json:"cache_control"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal([]byte(body), &params); err != nil {
			t.Error(err)
			return
		}
		if params.Cache.Type != "ephemeral" || len(params.Messages) != 2 ||
			len(params.Messages[0].Content) != 2 || params.Messages[0].Content[1].Cache.Type != "ephemeral" ||
			strings.Count(body, `"cache_control"`) != 2 {
			t.Errorf("expected caching at the end of the reference image and conversation: %s", body)
		}
	})
	client := claudeClient{client: anthropic.NewClient(claudeoption.WithoutEnvironmentDefaults(), claudeoption.WithAPIKey("test"), claudeoption.WithBaseURL(server.URL+"/"), claudeoption.WithHTTPClient(server.Client()), claudeoption.WithMaxRetries(0))}
	var deltas string
	result, err := client.Generate(t.Context(), Request{Model: "fixture", System: "Instructions", Cache: true, References: 1,
		Messages: []Message{{Text: "Reference", Images: []Image{{MIME: "image/png", Data: []byte{1, 2, 3}}}}, {Text: "Choose a material."}},
		OnText: func(text string) {
			if deltas == "" && text == "Use " {
				close(received)
			}
			deltas += text
		},
	})
	if err != nil || result.Text != "Use timber." || deltas != result.Text || result.Usage != (Usage{Input: 5172, Cached: 5000, Written: 145, Output: 4}) {
		t.Fatalf("unexpected response: %v, events=%q, result=%+v", err, deltas, result)
	}
}

func TestClaudeInterruptedUsage(t *testing.T) {
	const events = `event: message_start
data: {"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","content":[],"usage":{"input_tokens":17,"cache_read_input_tokens":1111}}}

event: error
data: {"type":"error","error":{"type":"overloaded_error","message":"Internal details"}}

`
	received := make(chan struct{})
	close(received)
	server := streamServer(t, "/v1/messages", "", events, received, func(body string) {
		if strings.Contains(body, "cache_control") {
			t.Error("short title requested a cache write")
		}
	})
	client := claudeClient{client: anthropic.NewClient(claudeoption.WithoutEnvironmentDefaults(), claudeoption.WithAPIKey("test"), claudeoption.WithBaseURL(server.URL+"/"), claudeoption.WithHTTPClient(server.Client()), claudeoption.WithMaxRetries(0))}
	reply, err := client.Generate(t.Context(), Request{Model: "fixture", Title: true, Messages: []Message{{Text: "Test"}}})
	if err == nil || reply.Text != "" || reply.Usage.Input != 1128 || reply.Usage.Cached != 1111 {
		t.Fatalf("lost interrupted usage: %+v %v", reply, err)
	}
}

func TestClaudeRefusal(t *testing.T) {
	const events = `event: message_start
data: {"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","content":[],"usage":{"input_tokens":18}}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"refusal"},"usage":{"output_tokens":1}}

event: message_stop
data: {"type":"message_stop"}

`
	received := make(chan struct{})
	close(received)
	server := streamServer(t, "/v1/messages", "", events, received, func(string) {})
	client := claudeClient{client: anthropic.NewClient(claudeoption.WithoutEnvironmentDefaults(), claudeoption.WithAPIKey("test"), claudeoption.WithBaseURL(server.URL+"/"), claudeoption.WithHTTPClient(server.Client()), claudeoption.WithMaxRetries(0))}
	reply, err := client.Generate(t.Context(), Request{Model: "fixture", Messages: []Message{{Text: "Test"}}})
	if !errors.Is(err, ErrRefused) || reply.Text != "" || reply.Usage.Input != 18 {
		t.Fatalf("unexpected refusal: %+v, %v", reply, err)
	}
}
