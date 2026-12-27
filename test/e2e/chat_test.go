//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/woodleighschool/goodies/bloby"

	"github.com/woodleighschool/woodquill/test/e2e/adminapi"
)

func uploadHandbook(t *testing.T, server *testServer, setID int64) int64 {
	t.Helper()
	ctx := t.Context()
	const text = "Use bay 4."
	digest, err := bloby.Digest(strings.NewReader(text))
	check(t, err)
	begin, err := server.API.CreateUploadWithResponse(ctx, setID, adminapi.UploadInputBody{
		Filename: "Handbook.md",
		Content:  adminapi.Content{SizeBytes: digest.SizeBytes, Sha256: digest.SHA256, Crc64nvme: digest.CRC64NVME},
	})
	check(t, err)
	if begin.JSON201 == nil {
		t.Fatalf("begin upload status %d", begin.StatusCode())
	}
	action, err := begin.JSON201.Upload.AsUploadUpload0()
	check(t, err)
	if action.Strategy != "direct-put" || action.Target.Method != http.MethodPut {
		t.Fatal("expected a direct PUT")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, action.Target.Url, strings.NewReader(text))
	check(t, err)
	response, err := server.Client.Do(req)
	check(t, err)
	check(t, response.Body.Close())
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("upload status %d", response.StatusCode)
	}
	upload := begin.JSON201.Id
	source, err := server.API.CreateResourceWithResponse(ctx, setID, adminapi.Material{UploadId: &upload})
	check(t, err)
	if source.JSON201 == nil || source.JSON201.ObjectId == nil || *source.JSON201.ObjectId != upload {
		t.Fatalf("attach handbook status %d", source.StatusCode())
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL+"/api/files/"+strconv.FormatInt(upload, 10), nil)
	check(t, err)
	download, err := server.Client.Do(req)
	check(t, err)
	data, err := io.ReadAll(download.Body)
	check(t, download.Body.Close())
	check(t, err)
	if download.StatusCode != http.StatusOK || string(data) != text {
		t.Fatalf("handbook download status %d, content %q", download.StatusCode, data)
	}
	return source.JSON201.Id
}

func newChat(t *testing.T, server *testServer) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	api := server.API
	const icon = "🧑🏾‍🔬"
	set, err := api.CreateSetWithResponse(ctx, adminapi.SetDetails{Name: "Facilities", Icon: new(icon)})
	check(t, err)
	if set.JSON201 == nil {
		t.Fatalf("create set status %d", set.StatusCode())
	}
	if set.JSON201.Icon == nil || *set.JSON201.Icon != icon {
		t.Fatal("set icon did not round trip")
	}
	id := set.JSON201.Id
	sourceID := uploadHandbook(t, server, id)
	editor, err := api.CreateAssistantWithResponse(ctx, id, adminapi.Draft{
		Name: "Orientation", Instructions: "Answer from the handbook.", Provider: "compatible",
		Starters: []string{}, ResourceIds: []int64{sourceID},
	})
	check(t, err)
	if editor.JSON201 == nil {
		t.Fatalf("create assistant status %d", editor.StatusCode())
	}
	chat, err := api.CreateChatWithResponse(ctx, id, adminapi.Start{AssistantId: &editor.JSON201.Id})
	check(t, err)
	if chat.JSON201 == nil || chat.JSON201.Model != "fixture" {
		t.Fatalf("create chat status %d", chat.StatusCode())
	}
	return chat.JSON201.Id
}

func streamingProvider(t *testing.T, releaseTitle <-chan struct{}) (*httptest.Server, <-chan struct{}, chan<- struct{}, *atomic.Int32) {
	t.Helper()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		body := string(data)
		if err != nil || r.URL.Path != "/v1/chat/completions" || !strings.Contains(body, `"stream":true`) || r.Header.Get("Authorization") != "" {
			t.Error("unexpected compatible request")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		call := calls.Add(1)
		if call == 2 && strings.Contains(body, `"model":"fixture-title"`) {
			if !strings.Contains(body, "Where do I park?") || strings.Contains(body, "Use bay 4.") || !strings.Contains(body, `"max_tokens":64`) {
				t.Error("title request did not use just the first question and a small output limit")
			}
			select {
			case <-releaseTitle:
				_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"Finding parking"},"finish_reason":"stop"}]}

data: [DONE]

`)
			case <-r.Context().Done():
				t.Error("title generation did not finish")
			}
			return
		}
		if call != 1 {
			t.Error("resubmission repeated a provider call")
			w.WriteHeader(http.StatusConflict)
			return
		}
		if !strings.Contains(body, "Use bay 4.") {
			t.Error("chat request is missing the handbook")
		}
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"Use bay "}}]}

`)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		close(started)
		select {
		case <-release:
			_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"4."},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":48,"completion_tokens":6}}

data: [DONE]

`)
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
			t.Error("test did not release provider")
		}
	}))
	t.Cleanup(backend.Close)
	return backend, started, release, &calls
}

func TestProgressAndResume(t *testing.T) {
	releaseTitle := make(chan struct{})
	backend, started, release, calls := streamingProvider(t, releaseTitle)
	server := startTestServer(t, backend.URL)
	id := newChat(t, server)
	ctx := t.Context()
	in := adminapi.Submission{Id: uuid.New(), Prompt: new("Where do I park?")}
	for range 2 {
		ack, err := server.API.SubmitTurnWithResponse(ctx, id, in)
		check(t, err)
		if ack.JSON202 == nil || len(ack.JSON202.Turns) != 1 || ack.JSON202.Turns[0].Status != "running" {
			t.Fatalf("submit status %d", ack.StatusCode())
		}
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider was not called")
	}
	url := server.BaseURL + "/api/turns/" + in.Id.String() + "/stream"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	check(t, err)
	req.Header.Set("Accept", "text/event-stream")
	anon, err := http.DefaultClient.Do(req)
	check(t, err)
	check(t, anon.Body.Close())
	if anon.StatusCode != http.StatusUnauthorized {
		t.Fatal("anonymous subscription succeeded")
	}
	// Closing the first stream must leave the generation alive.
	for attempt := range 2 {
		response, err := server.Client.Do(req)
		check(t, err)
		if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") || response.Header.Get("X-Accel-Buffering") != "no" {
			_ = response.Body.Close()
			t.Fatalf("unexpected event stream response %d", response.StatusCode)
		}
		events := readPrefix(t, response)
		if attempt == 1 {
			partial, err := server.API.GetChatWithResponse(ctx, id)
			check(t, err)
			if partial.JSON200 == nil || partial.JSON200.Turns[0].Reply != "" {
				t.Fatal("partial reply persisted")
			}
			close(release)
			assertTitleProgress(t, server.API, id, events, releaseTitle)
		}
		check(t, response.Body.Close())
	}
	got, err := server.API.GetChatWithResponse(ctx, id)
	check(t, err)
	if got.JSON200 == nil || len(got.JSON200.Turns) != 1 || got.JSON200.Turns[0].Reply != "Use bay 4." || got.JSON200.Title != "Finding parking" || calls.Load() != 2 {
		t.Fatal("reply or automatic title missing or duplicated")
	}
	assertReport(t, server.API, in.Id)
}

func assertTitleProgress(t *testing.T, api *adminapi.ClientWithResponses, id uuid.UUID, events *bufio.Scanner, releaseTitle chan<- struct{}) {
	t.Helper()
	ctx := t.Context()
	for event := nextEvent(t, events); event.Phase != "answered"; event = nextEvent(t, events) {
		if event.Reset || event.Phase != "generating" || (event.Delta != "4." && event.Delta != "") {
			t.Fatalf("unexpected delta: %+v", event)
		}
	}
	answered, err := api.GetChatWithResponse(ctx, id)
	check(t, err)
	c := answered.JSON200
	if c == nil || c.Title != "Where do I park?" || c.TitlePending == nil || !*c.TitlePending || c.Turns[0].Reply != "Use bay 4." {
		t.Fatal("the saved reply should be available before the title")
	}
	close(releaseTitle)
	if event := nextEvent(t, events); event.Phase != "done" || event.Delta != "" {
		t.Fatalf("unexpected event after title generation: %+v", event)
	}
}

func assertReport(t *testing.T, api *adminapi.ClientWithResponses, turnID uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	report, err := api.ReportTurnWithResponse(ctx, turnID)
	check(t, err)
	if report.StatusCode() != http.StatusNoContent {
		t.Fatalf("report status %d", report.StatusCode())
	}
	filters, err := api.MessageFiltersWithResponse(ctx)
	check(t, err)
	if filters.JSON200 == nil || len(*filters.JSON200) != 1 {
		t.Fatalf("message filters status %d, expected one option", filters.StatusCode())
	}
	option := (*filters.JSON200)[0]
	if option.SetName != "Facilities" || option.Assistant != "Orientation" {
		t.Fatalf("unexpected filter: %+v", option)
	}
	queued := func() []adminapi.Match {
		result, err := api.SearchMessagesWithResponse(ctx, adminapi.Search{
			NeedsReview: new(true), SetIds: &[]int64{option.SetId}, Assistants: &[]string{option.Assistant},
			Page: new(int32(1)), PerPage: new(int32(25)), Sort: new("started_at.desc"),
		})
		check(t, err)
		if result.JSON200 == nil {
			t.Fatalf("queue status %d", result.StatusCode())
		}
		if result.JSON200.Count != int64(len(result.JSON200.Items)) {
			t.Fatal("review count ignored the active filters")
		}
		return result.JSON200.Items
	}
	matches := queued()
	if len(matches) != 1 || matches[0].Reply != "Use bay 4." {
		t.Fatal("reported reply missing from review")
	}
	review, err := api.ReviewMessageWithResponse(ctx, matches[0].Seq, adminapi.ReviewInputBody{Reviewed: true})
	check(t, err)
	if review.StatusCode() != http.StatusNoContent || len(queued()) != 0 {
		t.Fatal("reviewed message still in queue")
	}
}

func readPrefix(t *testing.T, response *http.Response) *bufio.Scanner {
	t.Helper()
	events := bufio.NewScanner(response.Body)
	first := nextEvent(t, events)
	if !first.Reset || first.Phase != "generating" {
		t.Fatalf("unexpected initial event: %+v", first)
	}
	if first.Delta == "" {
		first = nextEvent(t, events)
	}
	if first.Delta != "Use bay " {
		t.Fatal("in-progress reply missing before provider release")
	}
	return events
}

type progress struct {
	Phase string `json:"phase"`
	Delta string `json:"delta"`
	Reset bool   `json:"reset"`
}

func nextEvent(t *testing.T, scanner *bufio.Scanner) progress {
	t.Helper()
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data:") {
			var event progress
			check(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &event))
			return event
		}
	}
	t.Fatalf("event stream ended early: %v", scanner.Err())
	return progress{}
}

func TestManageChat(t *testing.T) {
	ctx := t.Context()
	server := startTestServer(t, "http://127.0.0.1:1")
	id := newChat(t, server)
	api := server.API
	renamed, err := api.RenameChatWithResponse(ctx, id, adminapi.RenameInputBody{Title: "  Parking guide "})
	check(t, err)
	if chat := renamed.JSON200; chat == nil || chat.Id != id || chat.Title != "Parking guide" {
		t.Fatalf("rename chat: %s", renamed.Body)
	}
	pinned, err := api.PinChatWithResponse(ctx, id, adminapi.PinInputBody{Pinned: true})
	check(t, err)
	if chat := pinned.JSON200; chat == nil || chat.Id != id || chat.PinnedAt == nil || chat.Title != "Parking guide" {
		t.Fatalf("pin chat: %s", pinned.Body)
	}
	list, err := api.ListChatsWithResponse(ctx, &adminapi.ListChatsParams{Q: new("PARK"), PerPage: new(int32(1))})
	check(t, err)
	if page := list.JSON200; page == nil || page.Count != 1 || len(page.Items) != 1 || page.Items[0].Id != id || page.Items[0].PinnedAt == nil {
		t.Fatalf("list chats: %s", list.Body)
	}
	deleted, err := api.DeleteChatWithResponse(ctx, id)
	check(t, err)
	if deleted.StatusCode() != http.StatusNoContent {
		t.Fatalf("delete chat: %d", deleted.StatusCode())
	}
	list, err = api.ListChatsWithResponse(ctx, nil)
	check(t, err)
	if page := list.JSON200; page == nil || page.Count != 0 || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("expected an empty page: %s", list.Body)
	}
}
