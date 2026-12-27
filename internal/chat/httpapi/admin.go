package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/chat"
)

type messageFiltersOutput struct {
	Body []chat.MessageFilter
}

type messageSearchInput struct {
	Body chat.Search
}

type messageListOutput struct {
	Body listing.Page[chat.Match]
}

type reviewInput struct {
	Seq  int64 `path:"seq" minimum:"1"`
	Body struct {
		Reviewed bool `json:"reviewed"`
	}
}

func registerMessageFilters(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "message-filters",
		Method:      http.MethodGet,
		Path:        "/api/admin/messages/filters",
		Tags:        []string{api.TagAdministration},
		Summary:     "List message review filters",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, _ *struct{}) (*messageFiltersOutput, error) {
		result, err := service.MessageFilters(ctx, account.Current(ctx))
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "message-filters", "message", err)
		}
		return &messageFiltersOutput{Body: result}, nil
	})
}

func registerSearchMessages(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "search-messages",
		Method:      http.MethodPost,
		Path:        "/api/admin/messages",
		Tags:        []string{api.TagAdministration},
		Summary:     "Search messages for review",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
	}, func(ctx context.Context, input *messageSearchInput) (*messageListOutput, error) {
		rows, count, err := service.Search(ctx, account.Current(ctx), input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "search-messages", "message", err)
		}
		return &messageListOutput{Body: listing.Page[chat.Match]{Items: rows, Count: count}}, nil
	})
}

func registerReviewMessage(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "review-message",
		Method:      http.MethodPut,
		Path:        "/api/admin/messages/{seq}/review",
		Tags:        []string{api.TagAdministration},
		Summary:     "Change the review status of a message",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *reviewInput) (*struct{}, error) {
		if err := service.Review(ctx, account.Current(ctx), input.Seq, input.Body.Reviewed); err != nil {
			return nil, api.ResourceError(ctx, logger, "review-message", "message", err, "seq", input.Seq)
		}
		return &struct{}{}, nil
	})
}
