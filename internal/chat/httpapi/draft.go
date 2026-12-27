package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/sets"
)

type draftInput struct {
	SetID int64 `path:"set_id" minimum:"1"`
	Body  chat.Brief
}

type draftOutput struct {
	Body sets.Draft
}

func registerDraftAssistant(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "draft-assistant",
		Method:      http.MethodPost,
		Path:        "/api/sets/{set_id}/assistant-draft",
		Tags:        []string{api.TagAssistants},
		Summary:     "Draft an assistant from a brief",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable},
	}, func(ctx context.Context, input *draftInput) (*draftOutput, error) {
		result, err := service.DraftAssistant(ctx, account.Current(ctx).ID, input.SetID, input.Body)
		if err != nil {
			return nil, generationError(ctx, logger, "draft-assistant", "assistant", err, "set_id", input.SetID)
		}
		return &draftOutput{Body: result}, nil
	})
}
