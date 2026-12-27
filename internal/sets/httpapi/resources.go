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
	resourcesPath = setPath + "/resources"
	resourcePath  = resourcesPath + "/{id}"
)

type sourceInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type sourceOutput struct {
	Body sets.Source
}

type resourceOutput struct {
	Body sets.Resource
}

type resourceCreateInput struct {
	SetInput

	Body sets.Material
}

type resourceReplaceInput struct {
	ItemInput

	Body sets.Material
}

func registerGetSource(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "get-source",
		Method:      http.MethodGet,
		Path:        "/api/versions/{id}",
		Tags:        []string{api.TagResources},
		Summary:     "Get a source version",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *sourceInput) (*sourceOutput, error) {
		result, err := store.Source(ctx, account.Current(ctx).ID, input.ID)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "get-source", "resource", err, "version_id", input.ID)
		}
		return &sourceOutput{Body: result}, nil
	})
}

func registerCreateResource(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "create-resource",
		Method:        http.MethodPost,
		Path:          resourcesPath,
		Tags:          []string{api.TagResources},
		Summary:       "Create a resource",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *resourceCreateInput) (*resourceOutput, error) {
		result, err := store.SaveResource(ctx, account.Current(ctx).ID, input.SetID, 0, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "create-resource", "resource", err, "set_id", input.SetID)
		}
		return &resourceOutput{Body: result}, nil
	})
}

func registerReplaceResource(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "replace-resource",
		Method:      http.MethodPut,
		Path:        resourcePath,
		Tags:        []string{api.TagResources},
		Summary:     "Replace a resource",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *resourceReplaceInput) (*resourceOutput, error) {
		result, err := store.SaveResource(ctx, account.Current(ctx).ID, input.SetID, input.ID, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "replace-resource", "resource", err, "set_id", input.SetID, "resource_id", input.ID)
		}
		return &resourceOutput{Body: result}, nil
	})
}

func registerRemoveResource(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "remove-resource",
		Method:      http.MethodDelete,
		Path:        resourcePath,
		Tags:        []string{api.TagResources},
		Summary:     "Remove a resource",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *ItemInput) (*struct{}, error) {
		if err := store.RemoveResource(ctx, account.Current(ctx).ID, input.SetID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "remove-resource", "resource", err, "set_id", input.SetID, "resource_id", input.ID)
		}
		return &struct{}{}, nil
	})
}
