package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/chat"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type turnSubmitInput struct {
	ChatInput

	Body chat.Submission
}

func generationError(ctx context.Context, logger *slog.Logger, operation, resource string, err error, attrs ...any) error {
	if unavailable, ok := errors.AsType[*chat.UnavailableError](err); ok {
		if unavailable.Cause != nil {
			attrs = append(attrs, "cause", provider.FailureDetails(unavailable.Cause))
		}
		return api.HandlerError(ctx, logger, operation, huma.Error503ServiceUnavailable(unavailable.Message), attrs...)
	}
	return api.ResourceError(ctx, logger, operation, resource, err, attrs...)
}

func registerSubmitTurn(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "submit-turn",
		Method:        http.MethodPost,
		Path:          chatPath + "/turns",
		Tags:          []string{api.TagChats},
		Summary:       "Submit a message",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable},
	}, func(ctx context.Context, input *turnSubmitInput) (*chatOutput, error) {
		userID := account.Current(ctx).ID
		if err := service.Submit(ctx, userID, input.ID, input.Body); err != nil {
			return nil, generationError(ctx, logger, "submit-turn", "turn", err, "chat_id", input.ID)
		}
		result, err := service.Get(ctx, userID, input.ID)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "submit-turn", "turn", err, "chat_id", input.ID)
		}
		return &chatOutput{Body: result}, nil
	})
}

func registerStopTurn(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "stop-turn",
		Method:      http.MethodDelete,
		Path:        turnPath,
		Tags:        []string{api.TagChats},
		Summary:     "Stop a reply",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *ChatInput) (*struct{}, error) {
		if err := service.Stop(ctx, account.Current(ctx).ID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "stop-turn", "turn", err, "turn_id", input.ID)
		}
		return &struct{}{}, nil
	})
}

func registerReportTurn(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "report-turn",
		Method:      http.MethodPost,
		Path:        turnPath + "/report",
		Tags:        []string{api.TagChats},
		Summary:     "Report a reply",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *ChatInput) (*struct{}, error) {
		if err := service.Report(ctx, account.Current(ctx).ID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "report-turn", "turn", err, "turn_id", input.ID)
		}
		return &struct{}{}, nil
	})
}
