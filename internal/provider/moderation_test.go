package provider

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
)

func TestOpenAIModeration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result string
		flags  []string
		err    error
	}{
		{"clear", `{"flagged":false,"category_scores":{"violence":0.8}}`, nil, nil},
		{"categories", `{"flagged":true,"categories":{"violence":true,"hate":false,"future-category":true}}`, []string{"future-category", "violence"}, nil},
		{"no category", `{"flagged":true,"categories":{}}`, []string{"flagged"}, nil},
		{"missing categories", `{"flagged":true}`, []string{"flagged"}, nil},
		{"missing decision", `{}`, nil, ErrIncomplete},
		{"missing result", "", nil, ErrIncomplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/moderations" {
					t.Errorf("unexpected endpoint %s %s", r.Method, r.URL.Path)
				}
				var body struct {
					Model string `json:"model"`
					Input []struct {
						Type  string `json:"type"`
						Text  string `json:"text"`
						Image struct {
							URL string `json:"url"`
						} `json:"image_url"`
					} `json:"input"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Model != "omni-moderation-latest" || len(body.Input) != 2 || body.Input[0].Text != "Check this" ||
					body.Input[1].Type != "image_url" || body.Input[1].Image.URL != "data:image/png;base64,AQID" {
					t.Error("expected a single multimodal message")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"results":[`+tc.result+`]}`)
			}))
			t.Cleanup(server.Close)
			client := openaiClient{client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
			flags, err := client.Moderate(t.Context(), Message{Text: "Check this", Images: []Image{{MIME: "image/png", Data: []byte{1, 2, 3}}}})
			if !errors.Is(err, tc.err) || !slices.Equal(flags, tc.flags) {
				t.Fatalf("moderation got %v, %v", flags, err)
			}
		})
	}
}

func TestOpenAIModeratesEveryImage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second string
		want   []string
		err    error
	}{
		{"merge", `{"flagged":true,"categories":{"violence":true,"hate":true}}`, []string{"hate", "violence"}, nil},
		{"later check failed", `{}`, []string{"violence"}, ErrIncomplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(chan string, 4)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Input []struct {
						Text  string `json:"text"`
						Image struct {
							URL string `json:"url"`
						} `json:"image_url"`
					} `json:"input"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 2 || body.Input[0].Text != "Compare" {
					t.Error("expected the prompt and 1 image")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				url := body.Input[1].Image.URL
				seen <- url
				result := tc.second
				if url == "data:image/png;base64,AQ==" {
					result = `{"flagged":true,"categories":{"violence":true}}`
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"results":[`+result+`]}`)
			}))
			t.Cleanup(server.Close)
			client := openaiClient{client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
			flags, err := client.Moderate(t.Context(), Message{Text: "Compare", Images: []Image{{MIME: "image/png", Data: []byte{1}}, {MIME: "image/png", Data: []byte{2}}}})
			if !errors.Is(err, tc.err) || !slices.Equal(flags, tc.want) {
				t.Fatalf("moderation got %v, %v", flags, err)
			}
			if len(seen) != 2 || <-seen != "data:image/png;base64,AQ==" || <-seen != "data:image/png;base64,Ag==" {
				t.Fatal("expected both images exactly once")
			}
		})
	}
}

func TestOpenAIRefusalSignals(t *testing.T) {
	for _, event := range []string{
		`{"type":"response.incomplete","response":{"incomplete_details":{"reason":"content_filter"}}}`,
		`{"type":"response.failed","response":{"error":{"code":"content_policy_violation"}}}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"declined"}]}]}}`,
	} {
		received := make(chan struct{})
		close(received)
		server := streamServer(t, "/v1/responses", "", "data: "+event+"\n\n", received, func(string) {})
		client := openaiClient{client: openai.NewClient(option.WithAPIKey("test"), option.WithHTTPClient(server.Client()), option.WithBaseURL(server.URL+"/v1/"), option.WithMaxRetries(0))}
		if _, err := client.Generate(t.Context(), Request{Model: "test", Messages: []Message{{Text: "Test"}}}); !errors.Is(err, ErrRefused) {
			t.Fatalf("missed refusal %s: %v", event, err)
		}
	}
}
