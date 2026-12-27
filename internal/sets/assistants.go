package sets

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
	"github.com/woodleighschool/woodquill/internal/provider"
)

type Assistant struct {
	Opening      string   `json:"opening,omitempty"`
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Instructions string   `json:"instructions,omitempty"`
	Starters     []string `json:"starters"`
	Provider     string   `json:"provider" enum:"openai,anthropic,compatible"`
	ShowSources  bool     `json:"show_sources" db:"show_sources"`
	ResourceIDs  []int64  `json:"resource_ids" db:"resource_ids"`
	Author       bool     `json:"author"`
	SetCount     int64    `json:"set_count,omitempty" db:"set_count"`
}

const assistantQuery = `
	SELECT a.id,a.name,a.description,CASE WHEN $3 THEN a.instructions ELSE '' END AS instructions,
		a.starters,a.opening,sa.provider,sa.show_sources,
		ARRAY(SELECT ar.resource_id FROM assistant_resources ar WHERE ($3 OR sa.show_sources) AND ar.set_id=sa.set_id AND ar.assistant_id=a.id ORDER BY ar.resource_id) AS resource_ids,
		$3 AND a.author_id=$2 AS author,
		CASE WHEN $3 THEN (SELECT count(*) FROM set_assistants WHERE assistant_id=a.id) ELSE 0 END AS set_count
	FROM assistants a JOIN set_assistants sa ON sa.assistant_id=a.id`

type Draft struct {
	Opening      string   `json:"opening,omitempty" maxLength:"2000"`
	Name         string   `json:"name" minLength:"1" maxLength:"100"`
	Description  string   `json:"description" maxLength:"500"`
	Instructions string   `json:"instructions" minLength:"1" maxLength:"12000"`
	Starters     []string `json:"starters" maxItems:"6"`
	Provider     string   `json:"provider" enum:"openai,anthropic,compatible"`
	ShowSources  bool     `json:"show_sources,omitempty"`
	ResourceIDs  []int64  `json:"resource_ids" maxItems:"32" uniqueItems:"true"`
}

func (d Draft) Validate() error {
	if strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Instructions) == "" {
		return fmt.Errorf("%w: enter a name and instructions", fault.ErrInvalidInput)
	}
	if utf8.RuneCountInString(d.Name) > 100 || utf8.RuneCountInString(d.Description) > 500 || utf8.RuneCountInString(d.Instructions) > 12000 || utf8.RuneCountInString(d.Opening) > 2000 || len(d.Starters) > 6 || strings.ContainsRune(d.Name+d.Description+d.Opening+d.Instructions, 0) {
		return fmt.Errorf("%w: shorten the assistant details or remove invalid characters", fault.ErrInvalidInput)
	}
	for _, starter := range d.Starters {
		if strings.TrimSpace(starter) == "" || len(starter) > 500 || strings.ContainsAny(starter, "\r\n\x00") {
			return fmt.Errorf("%w: keep each starter between 1 and 500 bytes", fault.ErrInvalidInput)
		}
	}
	return nil
}

type Reusable struct {
	Opening      string   `json:"opening,omitempty"`
	Instructions string   `json:"instructions"`
	Starters     []string `json:"starters"`
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
}

// A former manager may still be the author, but the remaining managers can
// have changed the instructions since the author lost access.
const reusableFrom = `
	FROM assistants a
	WHERE a.author_id=$1 AND EXISTS (
		SELECT 1 FROM set_assistants sa JOIN members m USING (set_id)
		WHERE sa.assistant_id=a.id AND m.account_id=$1 AND m.manager
	)`

func (s Store) Reusable(ctx context.Context, userID, setID int64) ([]Reusable, error) {
	return postgres.GetAll[Reusable](ctx, s.Pool, `
		SELECT a.id,a.name,a.description,a.instructions,a.starters,a.opening`+reusableFrom+`
		AND EXISTS(SELECT 1 FROM members WHERE set_id=$2 AND account_id=$1 AND manager)
		AND NOT EXISTS(SELECT 1 FROM set_assistants WHERE assistant_id=a.id AND set_id=$2)
		ORDER BY a.name,a.id`, userID, setID)
}

type Assignment struct {
	Provider    string  `json:"provider" enum:"openai,anthropic,compatible"`
	ResourceIDs []int64 `json:"resource_ids" maxItems:"32" uniqueItems:"true"`
	ShowSources bool    `json:"show_sources,omitempty"`
}

// Reuse assigns only the new set’s explicitly selected resources and model.
func (s Store) Reuse(ctx context.Context, userID, setID, id int64, link Assignment) (Assistant, error) {
	var saved Assistant
	err := s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if err := s.validateSelection(ctx, tx, setID, link.ResourceIDs, link.Provider); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO set_assistants (set_id,assistant_id,provider,show_sources)
			SELECT $2,a.id,$3,$4`+reusableFrom+` AND a.id=$5`, userID, setID, link.Provider, link.ShowSources, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fault.ErrNotFound
		}
		saved, err = assignSources(ctx, tx, userID, setID, id, link.ResourceIDs)
		return err
	})
	return saved, err
}

func (s Store) validateSelection(ctx context.Context, tx pgx.Tx, setID int64, ids []int64, name string) error {
	model, ok := s.Models.Find(name)
	if !ok {
		// Allow authors to prepare material before the first key is configured.
		if len(s.Models) > 0 || (name != provider.OpenAI && name != provider.Anthropic) {
			return fmt.Errorf("%w: choose a configured provider", fault.ErrConflict)
		}
		model.Vision = true
	}
	_, err := Selection(ctx, tx, setID, ids, model)
	return err
}

func (s Store) SaveAssistant(ctx context.Context, userID, setID, id int64, draft Draft, localCopy bool) (Assistant, error) {
	var saved Assistant
	if err := draft.Validate(); err != nil {
		return Assistant{}, err
	}
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Opening = strings.TrimSpace(draft.Opening)
	err := s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if err := s.validateSelection(ctx, tx, setID, draft.ResourceIDs, draft.Provider); err != nil {
			return err
		}
		if id != 0 {
			if err := editAssistant(ctx, tx, userID, setID, id, draft, localCopy); err != nil {
				return err
			}
			if localCopy {
				id = 0
			}
		}
		if id == 0 {
			err := tx.QueryRow(ctx, `
				INSERT INTO assistants (author_id,name,description,instructions,starters,opening) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
				userID, draft.Name, draft.Description, draft.Instructions, draft.Starters, draft.Opening).Scan(&id)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO set_assistants (set_id,assistant_id,provider,show_sources) VALUES($1,$2,$3,$4)
			ON CONFLICT (set_id,assistant_id) DO UPDATE SET provider=excluded.provider,show_sources=excluded.show_sources`,
			setID, id, draft.Provider, draft.ShowSources)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE chats c SET closed=true
			WHERE c.set_id=$1 AND c.assistant_id=$2 AND NOT c.closed AND EXISTS (
				SELECT 1 FROM chat_sources cs JOIN resource_versions v ON v.id=cs.version_id
				WHERE cs.chat_id=c.id AND NOT (v.resource_id = ANY($3::bigint[])))`, setID, id, draft.ResourceIDs)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM assistant_resources WHERE set_id=$1 AND assistant_id=$2", setID, id); err != nil {
			return err
		}
		saved, err = assignSources(ctx, tx, userID, setID, id, draft.ResourceIDs)
		return err
	})
	return saved, err
}

func assignSources(ctx context.Context, tx pgx.Tx, userID, setID, id int64, ids []int64) (Assistant, error) {
	_, err := tx.Exec(ctx, `INSERT INTO assistant_resources (set_id,assistant_id,resource_id)
		SELECT $1,$2,unnest($3::bigint[])`, setID, id, ids)
	if err != nil {
		return Assistant{}, err
	}
	return postgres.GetOne[Assistant](ctx, tx, assistantQuery+" WHERE sa.set_id=$1 AND a.id=$4", setID, userID, true, id)
}

func editAssistant(ctx context.Context, tx pgx.Tx, userID, setID, id int64, draft Draft, localCopy bool) error {
	if localCopy {
		return removeAssistant(ctx, tx, setID, id)
	}
	old, err := postgres.GetOne[Assistant](ctx, tx, assistantQuery+" WHERE sa.set_id=$1 AND a.id=$4 FOR UPDATE OF a", setID, userID, true, id)
	if err != nil {
		return err
	}
	if old.Name == draft.Name && old.Description == draft.Description && old.Instructions == draft.Instructions && old.Opening == draft.Opening && slices.Equal(old.Starters, draft.Starters) {
		return nil
	}
	// Check sharing after taking the assistant lock. A concurrent reuse may
	// have committed while we were waiting for it.
	tag, err := tx.Exec(ctx, `
		UPDATE assistants SET name=$1,description=$2,instructions=$3,starters=$4,opening=$8
		WHERE id=$5 AND (author_id=$6 OR NOT EXISTS (
			SELECT 1 FROM set_assistants WHERE assistant_id=$5 AND set_id<>$7
		))`, draft.Name, draft.Description, draft.Instructions, draft.Starters, id, userID, setID, draft.Opening)
	if err == nil && tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: make a separate copy to edit shared instructions", fault.ErrConflict)
	}
	return err
}

func removeAssistant(ctx context.Context, tx pgx.Tx, setID, id int64) error {
	tag, err := tx.Exec(ctx, "DELETE FROM set_assistants WHERE set_id=$1 AND assistant_id=$2", setID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fault.ErrNotFound
	}
	_, err = tx.Exec(ctx, "UPDATE chats SET closed=true WHERE set_id=$1 AND assistant_id=$2", setID, id)
	return err
}

func (s Store) RemoveAssistant(ctx context.Context, userID, setID, id int64) error {
	return s.manage(ctx, userID, setID, func(tx pgx.Tx) error { return removeAssistant(ctx, tx, setID, id) })
}

// Selection validates the whole selection before pinning any source. The
// available context is deliberately smaller than either provider's window.
func Selection(ctx context.Context, tx pgx.Tx, setID int64, ids []int64, model provider.Model) ([]Resource, error) {
	resources, err := postgres.GetAll[Resource](ctx, tx, `SELECT `+resourceFields+` FROM current_resources v
		WHERE v.set_id=$1 AND v.resource_id=ANY($2::bigint[]) ORDER BY v.resource_id`, setID, ids)
	if err != nil {
		return nil, err
	}
	if len(resources) != len(ids) {
		return nil, fmt.Errorf("%w: a selected resource is unavailable in this set", fault.ErrInvalidInput)
	}
	var text, images int64
	for _, r := range resources {
		if !r.Readable {
			return nil, fmt.Errorf("%w: %s has no readable text. Replace it or remove it from the selection", fault.ErrInvalidInput, r.Name)
		}
		if r.Kind == "image" {
			if !model.Vision {
				return nil, fmt.Errorf("%w: %s is an image. Change the model or selection", fault.ErrInvalidInput, r.Name)
			}
			images++
		}
		text += r.Bytes
		if text > files.MaxText || images > 4 {
			return nil, fmt.Errorf("%w: adding %s exceeds 80 KB of text or 4 images. Select fewer sources", fault.ErrInvalidInput, r.Name)
		}
	}
	return resources, nil
}
