// Package sets owns group membership, assistants and their source libraries.
package sets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type Store struct {
	Pool   *pgxpool.Pool
	Files  files.Service
	Models provider.Models
}

type SetDetails struct {
	Name string `json:"name" minLength:"1" maxLength:"100"`
	Icon string `json:"icon,omitempty" maxLength:"48"`
}

type Set struct {
	Icon       string             `json:"icon,omitempty"`
	ID         int64              `json:"id"`
	Name       string             `json:"name"`
	Manager    bool               `json:"manager"`
	Assistants []AssistantSummary `json:"assistants"`
}

// AssistantSummary identifies a chat destination within a specific set.
type AssistantSummary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Workspace struct {
	Sets      []Set           `json:"sets"`
	Models    provider.Models `json:"models"`
	CanCreate bool            `json:"can_create"`
}

type Library struct {
	Assistants []Assistant `json:"assistants"`
	Resources  []Resource  `json:"resources"`
}

const setQuery = `
	SELECT s.id, s.name, s.icon, m.manager, (
		SELECT coalesce(jsonb_agg(jsonb_build_object('id',a.id,'name',a.name,'description',a.description) ORDER BY a.id), '[]')
		FROM set_assistants sa JOIN assistants a ON a.id=sa.assistant_id
		WHERE sa.set_id=s.id
	) AS assistants
	FROM sets s JOIN members m ON m.set_id=s.id
	WHERE m.account_id=$1`

func (s Store) Workspace(ctx context.Context, user account.Account) (Workspace, error) {
	sets, err := postgres.GetAll[Set](ctx, s.Pool, setQuery+" ORDER BY s.id", user.ID)
	if err != nil {
		return Workspace{}, err
	}
	canCreate := user.Admin
	for _, set := range sets {
		canCreate = canCreate || set.Manager
	}
	return Workspace{Sets: sets, Models: s.Models, CanCreate: canCreate}, nil
}

func (s Store) Create(ctx context.Context, user account.Account, details SetDetails) (Set, error) {
	result := Set{Name: strings.TrimSpace(details.Name), Icon: details.Icon, Manager: true, Assistants: []AssistantSummary{}}
	if result.Name == "" {
		return Set{}, fmt.Errorf("%w: give the set a name", fault.ErrInvalidInput)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO sets (name,icon)
			SELECT $1,$4 WHERE $2 OR EXISTS (SELECT 1 FROM members WHERE account_id=$3 AND manager)
			RETURNING id`, result.Name, user.Admin, user.ID, result.Icon).Scan(&result.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO members (set_id,account_id,manager) VALUES ($1,$2,true)", result.ID, user.ID)
		return err
	})
	return result, setNameError(postgres.MutationError(err))
}

func setNameError(err error) error {
	if errors.Is(err, fault.ErrAlreadyExists) {
		return fmt.Errorf("%w: a set with that name already exists", fault.ErrConflict)
	}
	return err
}

// Serialize membership and library changes so opening a chat observes a
// complete selection, even when a manager is withdrawing a source.
func (s Store) manage(ctx context.Context, userID, setID int64, change func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `
			SELECT s.id FROM sets s JOIN members m ON m.set_id=s.id
			WHERE s.id=$1 AND m.account_id=$2 AND m.manager FOR UPDATE OF s,m`, setID, userID).Scan(&id)
		if err != nil {
			return err
		}
		return change(tx)
	})
	return postgres.MutationError(err)
}

func (s Store) Update(ctx context.Context, userID, setID int64, details SetDetails) (Set, error) {
	name := strings.TrimSpace(details.Name)
	if name == "" {
		return Set{}, fmt.Errorf("%w: give the set a name", fault.ErrInvalidInput)
	}
	var result Set
	err := s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE sets SET name=$1,icon=$2 WHERE id=$3", name, details.Icon, setID); err != nil {
			return err
		}
		var err error
		result, err = postgres.GetOne[Set](ctx, tx, setQuery+" AND s.id=$2", userID, setID)
		return err
	})
	return result, setNameError(err)
}

func (s Store) Library(ctx context.Context, userID, setID int64) (Library, error) {
	var result Library
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var manager bool
		if err := tx.QueryRow(ctx, "SELECT manager FROM members WHERE account_id=$1 AND set_id=$2", userID, setID).Scan(&manager); err != nil {
			return err
		}
		var err error
		result.Assistants, err = postgres.GetAll[Assistant](ctx, tx, assistantQuery+" WHERE sa.set_id=$1 ORDER BY a.id", setID, userID, manager)
		if err != nil {
			return err
		}
		result.Resources, err = postgres.GetAll[Resource](ctx, tx, `
			SELECT `+resourceFields+` FROM current_resources v WHERE v.set_id=$1
			AND EXISTS (SELECT 1 FROM accessible_versions av WHERE av.account_id=$2 AND av.version_id=v.id)
			ORDER BY v.resource_id`, setID, userID)
		return err
	})
	return result, postgres.GetError(err)
}
