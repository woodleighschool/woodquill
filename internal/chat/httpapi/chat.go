// Package httpapi mounts private conversations, progress events and admin review.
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

const (
	chatPath = "/api/chats/{id}"
	turnPath = "/api/turns/{id}"
)

type ChatInput struct {
	ID string `path:"id" format:"uuid"`
}

type chatListOutput struct {
	Body listing.Page[chat.Summary]
}

type chatOutput struct {
	Body chat.Conversation
}

type summaryOutput struct {
	Body chat.Summary
}

type chatCreateInput struct {
	SetID int64 `path:"set_id" minimum:"1"`
	Body  chat.Start
}

type chatSearchInput struct {
	Body struct {
		Query string `json:"query" minLength:"1" maxLength:"150"`
	}
}

type chatSearchOutput struct {
	Body []chat.SearchResult
}

type renameInput struct {
	ChatInput

	Body struct {
		Title string `json:"title" minLength:"1" maxLength:"120"`
	}
}

type pinInput struct {
	ChatInput

	Body struct {
		Pinned bool `json:"pinned"`
	}
}

// RegisterAPI mounts chat and message review endpoints.
func RegisterAPI(routes api.AppRoutes, service *chat.Service) {
	logger := service.Logger
	registerListChats(routes.Protected, service, logger)
	registerSearchChats(routes.Protected, service, logger)
	registerCreateChat(routes.Protected, service, logger)
	registerGetChat(routes.Protected, service, logger)
	registerRenameChat(routes.Protected, service, logger)
	registerPinChat(routes.Protected, service, logger)
	registerDeleteChat(routes.Protected, service, logger)
	registerSubmitTurn(routes.Protected, service, logger)
	registerStopTurn(routes.Protected, service, logger)
	registerReportTurn(routes.Protected, service, logger)
	registerDraftAssistant(routes.Protected, service, logger)
	registerMessageFilters(routes.Protected, service, logger)
	registerSearchMessages(routes.Protected, service, logger)
	registerReviewMessage(routes.Protected, service, logger)
	registerStreamTurn(routes.Protected, service)
}

func registerListChats(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-chats",
		Method:      http.MethodGet,
		Path:        "/api/chats",
		Tags:        []string{api.TagChats},
		Summary:     "List your chats",
		Errors:      []int{http.StatusBadRequest},
	}, func(ctx context.Context, input *listing.Input) (*chatListOutput, error) {
		rows, count, err := service.List(ctx, account.Current(ctx).ID, input.Params())
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "list-chats", "chat", err)
		}
		return &chatListOutput{Body: listing.Page[chat.Summary]{Items: rows, Count: count}}, nil
	})
}

func registerSearchChats(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "search-chats",
		Method:      http.MethodPost,
		Path:        "/api/chats/search",
		Tags:        []string{api.TagChats},
		Summary:     "Search your chats",
		Errors:      []int{http.StatusBadRequest},
	}, func(ctx context.Context, input *chatSearchInput) (*chatSearchOutput, error) {
		result, err := service.SearchChats(ctx, account.Current(ctx).ID, input.Body.Query)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "search-chats", "chat", err)
		}
		return &chatSearchOutput{Body: result}, nil
	})
}

func registerCreateChat(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "create-chat",
		Method:        http.MethodPost,
		Path:          "/api/sets/{set_id}/chats",
		Tags:          []string{api.TagChats},
		Summary:       "Create a chat",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *chatCreateInput) (*chatOutput, error) {
		result, err := service.Open(ctx, account.Current(ctx).ID, input.SetID, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "create-chat", "chat", err, "set_id", input.SetID)
		}
		return &chatOutput{Body: result}, nil
	})
}

func registerGetChat(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "get-chat",
		Method:      http.MethodGet,
		Path:        chatPath,
		Tags:        []string{api.TagChats},
		Summary:     "Get a chat",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *ChatInput) (*chatOutput, error) {
		result, err := service.Get(ctx, account.Current(ctx).ID, input.ID)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "get-chat", "chat", err, "chat_id", input.ID)
		}
		return &chatOutput{Body: result}, nil
	})
}

func registerRenameChat(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "rename-chat",
		Method:      http.MethodPut,
		Path:        chatPath,
		Tags:        []string{api.TagChats},
		Summary:     "Rename a chat",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound},
	}, func(ctx context.Context, input *renameInput) (*summaryOutput, error) {
		result, err := service.Rename(ctx, account.Current(ctx).ID, input.ID, input.Body.Title)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "rename-chat", "chat", err, "chat_id", input.ID)
		}
		return &summaryOutput{Body: result}, nil
	})
}

func registerPinChat(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "pin-chat",
		Method:      http.MethodPut,
		Path:        chatPath + "/pin",
		Tags:        []string{api.TagChats},
		Summary:     "Pin or unpin a chat",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *pinInput) (*summaryOutput, error) {
		result, err := service.Pin(ctx, account.Current(ctx).ID, input.ID, input.Body.Pinned)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "pin-chat", "chat", err, "chat_id", input.ID)
		}
		return &summaryOutput{Body: result}, nil
	})
}

func registerDeleteChat(humaAPI huma.API, service *chat.Service, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "delete-chat",
		Method:      http.MethodDelete,
		Path:        chatPath,
		Tags:        []string{api.TagChats},
		Summary:     "Delete a chat",
		Errors:      []int{http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *ChatInput) (*struct{}, error) {
		if err := service.Delete(ctx, account.Current(ctx).ID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "delete-chat", "chat", err, "chat_id", input.ID)
		}
		return &struct{}{}, nil
	})
}
