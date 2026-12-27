package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/sets"
)

const (
	assistantsPath = setPath + "/assistants"
	assistantPath  = assistantsPath + "/{id}"
)

type reusableListOutput struct {
	Body []sets.Reusable
}

type assistantOutput struct {
	Body sets.Assistant
}

type assistantCreateInput struct {
	SetInput

	Body sets.Draft
}

type assistantUpdateInput struct {
	ItemInput

	Copy bool `query:"copy"`
	Body sets.Draft
}

type assistantReuseInput struct {
	ItemInput

	Body sets.Assignment
}

func registerListReusableAssistants(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-reusable-assistants",
		Method:      http.MethodGet,
		Path:        assistantsPath,
		Tags:        []string{api.TagAssistants},
		Summary:     "List assistants available to reuse",
	}, func(ctx context.Context, input *SetInput) (*reusableListOutput, error) {
		result, err := store.Reusable(ctx, account.Current(ctx).ID, input.SetID)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "list-reusable-assistants", "assistant", err, "set_id", input.SetID)
		}
		return &reusableListOutput{Body: result}, nil
	})
}

func registerCreateAssistant(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "create-assistant",
		Method:        http.MethodPost,
		Path:          assistantsPath,
		Tags:          []string{api.TagAssistants},
		Summary:       "Create an assistant",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *assistantCreateInput) (*assistantOutput, error) {
		result, err := store.SaveAssistant(ctx, account.Current(ctx).ID, input.SetID, 0, input.Body, false)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "create-assistant", "assistant", err, "set_id", input.SetID)
		}
		return &assistantOutput{Body: result}, nil
	})
}

func registerReuseAssistant(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "reuse-assistant",
		Method:        http.MethodPost,
		Path:          assistantPath,
		Tags:          []string{api.TagAssistants},
		Summary:       "Assign an existing assistant to a set",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *assistantReuseInput) (*assistantOutput, error) {
		result, err := store.Reuse(ctx, account.Current(ctx).ID, input.SetID, input.ID, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "reuse-assistant", "assistant", err, "set_id", input.SetID, "assistant_id", input.ID)
		}
		return &assistantOutput{Body: result}, nil
	})
}

func registerUpdateAssistant(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "update-assistant",
		Method:      http.MethodPut,
		Path:        assistantPath,
		Tags:        []string{api.TagAssistants},
		Summary:     "Update an assistant",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *assistantUpdateInput) (*assistantOutput, error) {
		result, err := store.SaveAssistant(ctx, account.Current(ctx).ID, input.SetID, input.ID, input.Body, input.Copy)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "update-assistant", "assistant", err, "set_id", input.SetID, "assistant_id", input.ID)
		}
		return &assistantOutput{Body: result}, nil
	})
}

func registerRemoveAssistant(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "remove-assistant",
		Method:      http.MethodDelete,
		Path:        assistantPath,
		Tags:        []string{api.TagAssistants},
		Summary:     "Remove an assistant from a set",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *ItemInput) (*struct{}, error) {
		if err := store.RemoveAssistant(ctx, account.Current(ctx).ID, input.SetID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "remove-assistant", "assistant", err, "set_id", input.SetID, "assistant_id", input.ID)
		}
		return &struct{}{}, nil
	})
}
