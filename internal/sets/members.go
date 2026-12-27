package sets

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/goodies/listing/pglist"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

type Person struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Manager bool   `json:"manager"`
}

type PeopleListParams struct {
	ListParams listing.Params
	Available  bool
}

// People lists either current members or accounts a manager can add.
func (s Store) People(ctx context.Context, userID, setID int64, params PeopleListParams) ([]Person, int, error) {
	if strings.ContainsRune(params.ListParams.Q, 0) {
		return nil, 0, fault.ErrInvalidInput
	}
	var where pglist.Where
	set := where.Arg(setID)
	where.Addf("EXISTS (SELECT 1 FROM members WHERE set_id="+set+" AND account_id=%s AND manager)", userID)
	if params.Available {
		where.Add("m.account_id IS NULL")
	} else {
		where.Add("m.account_id IS NOT NULL")
	}
	if params.ListParams.Q != "" {
		where.Addf("search_position(a.name, %s) > 0", params.ListParams.Q)
	}
	clause, args := where.Build()
	return pglist.Collect[Person](ctx, s.Pool, pglist.Query{
		SelectSQL: `SELECT a.id, a.name, coalesce(m.manager, false) AS manager
			FROM accounts a LEFT JOIN members m ON m.account_id=a.id AND m.set_id=` + set,
		WhereSQL: clause,
		Args:     args,
		Params:   params.ListParams,
		OrderKeys: map[string]pglist.Order{
			"name":    {SQL: "lower(a.name)"},
			"manager": {SQL: "m.manager"},
		},
		DefaultOrder: []pglist.Order{{SQL: "lower(a.name)"}, {SQL: "a.id"}},
	})
}

type Membership struct {
	Manager bool `json:"manager"`
}

func (s Store) SetMembership(ctx context.Context, userID, setID, personID int64, input Membership) (Person, error) {
	var person Person
	err := s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if personID == userID && !input.Manager {
			if err := requireOtherManager(ctx, tx, setID, userID); err != nil {
				return err
			}
		}
		var err error
		person, err = postgres.GetOne[Person](ctx, tx, `
			WITH updated AS (
				INSERT INTO members (set_id,account_id,manager)
				SELECT $1,id,$3 FROM accounts WHERE id=$2
				ON CONFLICT (set_id,account_id) DO UPDATE SET manager=excluded.manager
				RETURNING account_id,manager
			)
			SELECT a.id,a.name,m.manager FROM updated m JOIN accounts a ON a.id=m.account_id`, setID, personID, input.Manager)
		return err
	})
	return person, err
}

func (s Store) RemoveMember(ctx context.Context, userID, setID, personID int64) error {
	return s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if personID == userID {
			if err := requireOtherManager(ctx, tx, setID, userID); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM members WHERE set_id=$1 AND account_id=$2", setID, personID)
		if err == nil && tag.RowsAffected() == 0 {
			return fault.ErrNotFound
		}
		return err
	})
}

func requireOtherManager(ctx context.Context, tx pgx.Tx, setID, userID int64) error {
	var other bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM members WHERE set_id=$1 AND manager AND account_id<>$2)", setID, userID).Scan(&other)
	if err != nil {
		return err
	}
	if !other {
		return fmt.Errorf("%w: assign another manager first", fault.ErrConflict)
	}
	return nil
}
