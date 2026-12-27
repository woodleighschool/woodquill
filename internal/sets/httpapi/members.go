package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/sets"
)

const memberPath = setPath + "/members/{id}"

type peopleListInput struct {
	SetInput
	listing.Input

	Available bool `query:"available,omitempty" doc:"List accounts that can be added instead of current members."`
}

type peopleListOutput struct {
	Body listing.Page[sets.Person]
}

type membershipInput struct {
	ItemInput

	Body sets.Membership
}

type memberOutput struct {
	Body sets.Person
}

func registerListPeople(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-people",
		Method:      http.MethodGet,
		Path:        setPath + "/members",
		Tags:        []string{api.TagMembers},
		Summary:     "List set members or available accounts",
		Errors:      []int{http.StatusBadRequest},
	}, func(ctx context.Context, input *peopleListInput) (*peopleListOutput, error) {
		rows, count, err := store.People(ctx, account.Current(ctx).ID, input.SetID, sets.PeopleListParams{ListParams: input.Params(), Available: input.Available})
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "list-people", "member", err, "set_id", input.SetID)
		}
		return &peopleListOutput{Body: listing.Page[sets.Person]{Items: rows, Count: count}}, nil
	})
}

func registerSetMembership(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "set-membership",
		Method:      http.MethodPut,
		Path:        memberPath,
		Tags:        []string{api.TagMembers},
		Summary:     "Add a member or change their role",
		Errors:      []int{http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *membershipInput) (*memberOutput, error) {
		result, err := store.SetMembership(ctx, account.Current(ctx).ID, input.SetID, input.ID, input.Body)
		if err != nil {
			return nil, api.ResourceError(ctx, logger, "set-membership", "member", err, "set_id", input.SetID, "account_id", input.ID)
		}
		return &memberOutput{Body: result}, nil
	})
}

func registerRemoveMember(humaAPI huma.API, store sets.Store, logger *slog.Logger) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "remove-member",
		Method:      http.MethodDelete,
		Path:        memberPath,
		Tags:        []string{api.TagMembers},
		Summary:     "Remove a member",
		Errors:      []int{http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, input *ItemInput) (*struct{}, error) {
		if err := store.RemoveMember(ctx, account.Current(ctx).ID, input.SetID, input.ID); err != nil {
			return nil, api.ResourceError(ctx, logger, "remove-member", "member", err, "set_id", input.SetID, "account_id", input.ID)
		}
		return &struct{}{}, nil
	})
}
