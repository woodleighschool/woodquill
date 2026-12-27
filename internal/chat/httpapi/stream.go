package httpapi

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/google/uuid"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/fault"
)

type handler struct {
	s *chat.Service
}

func registerStreamTurn(a huma.API, service *chat.Service) {
	h := handler{s: service}
	sse.Register(a, huma.Operation{
		OperationID: "stream-turn",
		Method:      http.MethodGet,
		Path:        turnPath + "/stream",
		Tags:        []string{api.TagChats},
		Summary:     "Stream turn progress and reply text",
		Errors:      []int{http.StatusNotFound},
		Middlewares: huma.Middlewares{h.authorize(a)},
	}, map[string]any{"progress": Progress{}}, h.stream)
	// The generated fetch client yields each data payload, not Huma's
	// documentation-only array of event envelopes.
	op := a.OpenAPI().Paths[turnPath+"/stream"].Get
	op.Responses["200"].Content["text/event-stream"].Schema = a.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[Progress](), true, "progress")
}

type Progress struct {
	Phase string `json:"phase" enum:"preparing,generating,imaging,checking,answered,done"`
	Delta string `json:"delta,omitempty"`
	Reset bool   `json:"reset,omitempty"`
}

func (h handler) authorize(a huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if err := h.s.AuthorizeTurn(ctx.Context(), account.Current(ctx.Context()).ID, ctx.Param("id")); err != nil {
			if errors.Is(err, fault.ErrNotFound) {
				_ = huma.WriteErr(a, ctx, http.StatusNotFound, "This turn is unavailable.")
			} else {
				_ = api.HandlerError(ctx.Context(), h.s.Logger, "stream-turn", err, "turn_id", ctx.Param("id"))
				_ = huma.WriteErr(a, ctx, http.StatusInternalServerError, "Could not load the turn.")
			}
			return
		}
		ctx.SetHeader("X-Accel-Buffering", "no")
		ctx.SetHeader("Cache-Control", "no-store, no-transform")
		next(ctx)
	}
}

func (h handler) stream(ctx context.Context, in *ChatInput, send sse.Sender) {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return
	}
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	userID := account.Current(ctx).ID
	turnID := id.String()
	offset := 0
	first := true
	for {
		phase, text, changed := h.s.Progress(turnID)
		if phase == "done" {
			_ = send.Data(Progress{Phase: "done"})
			return
		}
		delta := text[offset:]
		// Access to a set or one of its resources can be withdrawn while
		// the connection is open. Recheck before releasing new text.
		if phase == "answered" || (delta != "" && !h.s.CanContinue(ctx, userID, turnID)) {
			// After commit the client reads the saved reply, even if the
			// title is still in progress.
			delta = ""
		}
		if send.Data(Progress{Phase: phase, Delta: delta, Reset: first}) != nil {
			return
		}
		first = false
		offset = len(text)
	wait:
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				// Coalesce fast token bursts into a frame. The first text
				// goes out immediately, and idle streams do no database work.
				if delta != "" {
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Second / 30):
					}
				}
				break wait
			case <-ping.C:
				if send.Comment("keep-alive") != nil {
					return
				}
			}
		}
	}
}
