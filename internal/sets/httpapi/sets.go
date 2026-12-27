// Package httpapi exposes set management and resource selection.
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
	setsPath = "/api/sets"
	setPath  = setsPath + "/{set_id}"
)

type SetInput struct {
	SetID int64 `path:"set_id" minimum:"1"`
}

type ItemInput struct {
	SetInput

	ID int64 `path:"id" minimum:"1"`
}

type setCreateInput struct {
	Body sets.SetDetails
}

type setUpdateInput struct {
	SetInput

	Body sets.SetDetails
}

type workspaceOutput struct {
	Body sets.Workspace
}

type setOutput struct {
	Body sets.Set
}

type libraryOutput struct {
	Body sets.Library
}

// RegisterAPI mounts set management endpoints.
func RegisterAPI(routes api.AppRoutes, store sets.Store, logger *slog.Logger) {
	registerListSets(routes.Protected, store, logger)
	registerCreateSet(routes.Protected, store, logger)
	registerGetSet(routes.Protected, store, logger)
	registerUpdateSet(routes.Protected, store, logger)
	registerListPeople(routes.Protected, store, logger)
	registerSetMembership(routes.Protected, store, logger)
	registerRemoveMember(routes.Protected, store, logger)
	registerListReusableAssistants(routes.Protected, store, logger)
	registerCreateAssistant(routes.Protected, store, logger)
	registerReuseAssistant(routes.Protected, store, logger)
	registerUpdateAssistant(routes.Protected, store, logger)
	registerRemoveAssistant(routes.Protected, store, logger)
	registerGetSource(routes.Protected, store, logger)
	registerCreateResource(routes.Protected, store, logger)
	registerReplaceResource(routes.Protected, store, logger)
	registerRemoveResource(routes.Protected, store, logger)
}

func registerListSets(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-sets",
		Method:      http.MethodGet,
		Path:        setsPath,
		Tags:        []string{api.TagSets},
		Summary:     "List accessible sets and assistants",
	}, func(ctx context.Context, _ *struct{}) (*workspaceOutput, error) {
		result, err := store.Workspace(ctx, account.Current(ctx))
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "list-sets", "set", err)
		}
		return &workspaceOutput{Body: result}, nil
	})
}

func registerCreateSet(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID:   "create-set",
		Method:        http.MethodPost,
		Path:          setsPath,
		Tags:          []string{api.TagSets},
		Summary:       "Create a set",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *setCreateInput) (*setOutput, error) {
		result, err := store.Create(ctx, account.Current(ctx), input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "create-set", "set", err)
		}
		return &setOutput{Body: result}, nil
	})
}

func registerGetSet(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "get-set",
		Method:      http.MethodGet,
		Path:        setPath,
		Tags:        []string{api.TagSets},
		Summary:     "Get a set library",
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, input *SetInput) (*libraryOutput, error) {
		result, err := store.Library(ctx, account.Current(ctx).ID, input.SetID)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "get-set", "set", err, "set_id", input.SetID)
		}
		return &libraryOutput{Body: result}, nil
	})
}

func registerUpdateSet(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "update-set",
		Method:      http.MethodPut,
		Path:        setPath,
		Tags:        []string{api.TagSets},
		Summary:     "Update a set",
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *setUpdateInput) (*setOutput, error) {
		result, err := store.Update(ctx, account.Current(ctx).ID, input.SetID, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "update-set", "set", err, "set_id", input.SetID)
		}
		return &setOutput{Body: result}, nil
	})
}
