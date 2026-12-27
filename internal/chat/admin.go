package chat

import (
	"context"
	"strings"
	"time"

	"github.com/woodleighschool/goodies/listing"
	"github.com/woodleighschool/goodies/listing/pglist"
	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

type Search struct {
	Query       string   `json:"query,omitempty" maxLength:"200"`
	ChatID      string   `json:"chat_id,omitempty" format:"uuid"`
	Page        int32    `json:"page,omitempty" minimum:"1"`
	PerPage     int32    `json:"per_page,omitempty" minimum:"1" maximum:"100"`
	Sort        string   `json:"sort,omitempty" maxLength:"64"`
	SetIDs      []int64  `json:"set_ids,omitempty" maxItems:"100" uniqueItems:"true"`
	Assistants  []string `json:"assistants,omitempty" maxItems:"100" uniqueItems:"true"`
	NeedsReview bool     `json:"needs_review,omitempty"`
}

// Match intentionally excludes files, instructions and access to chat actions.
type Match struct {
	Seq          int64      `json:"seq"`
	ChatID       string     `json:"chat_id" db:"chat_id"`
	Name         string     `json:"name"`
	SetName      string     `json:"set_name" db:"set_name"`
	Assistant    string     `json:"assistant"`
	Model        string     `json:"model"`
	Prompt       string     `json:"prompt"`
	Reply        string     `json:"reply"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at" db:"started_at"`
	ReviewReason string     `json:"review_reason,omitempty" db:"review_reason"`
	ReviewedAt   *time.Time `json:"reviewed_at,omitempty" db:"reviewed_at"`
	ReviewedBy   string     `json:"reviewed_by,omitempty" db:"reviewed_by"`
}

// MessageFilter records names as seen in a conversation. A preview or
// retired assistant may no longer have an assignment.
type MessageFilter struct {
	SetID     int64  `json:"set_id" db:"set_id"`
	SetName   string `json:"set_name" db:"set_name"`
	Assistant string `json:"assistant"`
}

func (s *Service) MessageFilters(ctx context.Context, user account.Account) ([]MessageFilter, error) {
	if !user.Admin {
		return nil, fault.ErrNotFound
	}
	return postgres.GetAll[MessageFilter](ctx, s.Pool, `
 SELECT DISTINCT c.set_id,s.name AS set_name,c.assistant_name AS assistant
 FROM chats c JOIN sets s ON s.id=c.set_id
 WHERE EXISTS(SELECT FROM turns t WHERE t.chat_id=c.id)
 ORDER BY set_name,assistant`)
}

func (s *Service) Search(ctx context.Context, user account.Account, in Search) ([]Match, int, error) {
	if !user.Admin {
		return nil, 0, fault.ErrNotFound
	}
	if in.Page < 0 || in.PerPage > 100 || strings.ContainsRune(in.Query, 0) {
		return nil, 0, fault.ErrInvalidInput
	}
	for _, name := range in.Assistants {
		if strings.ContainsRune(name, 0) {
			return nil, 0, fault.ErrInvalidInput
		}
	}
	params := listing.Input{Q: in.Query, Page: in.Page, PerPage: in.PerPage, Sort: in.Sort}.Params()
	var where pglist.Where
	if params.Q != "" {
		where.Addf(`search_position(concat_ws(' ',a.name,t.prompt,t.reply,c.assistant_name,s.name), %s)>0`, params.Q)
	}
	if in.ChatID != "" {
		where.Addf("c.id=%s::uuid", in.ChatID)
	}
	if len(in.SetIDs) > 0 {
		where.Addf("c.set_id=ANY(%s::bigint[])", in.SetIDs)
	}
	if len(in.Assistants) > 0 {
		where.Addf("c.assistant_name=ANY(%s::text[])", in.Assistants)
	}
	if in.NeedsReview {
		where.Add(`(t.review_reason<>'' OR t.reported) AND t.reviewed_at IS NULL AND t.status<>'running'`)
	}
	clause, args := where.Build()
	return pglist.Collect[Match](ctx, s.Pool, pglist.Query{
		SelectSQL: `SELECT t.seq,c.id::text AS chat_id,a.name,s.name AS set_name,c.assistant_name AS assistant,
      c.model,
      t.prompt,t.reply,t.status,t.started_at,
      CASE WHEN t.status='running' THEN '' ELSE
        concat_ws(' · ',nullif(t.review_reason,''),CASE WHEN t.reported THEN 'Reported reply' END)
      END AS review_reason,
      t.reviewed_at,coalesce(reviewer.name,'') AS reviewed_by
    FROM turns t JOIN chats c ON c.id=t.chat_id JOIN accounts a ON a.id=c.account_id JOIN sets s ON s.id=c.set_id
    LEFT JOIN accounts reviewer ON reviewer.id=t.reviewed_by`,
		WhereSQL: clause, Args: args, Params: params,
		OrderKeys: map[string]pglist.Order{
			"name":       {SQL: "lower(a.name)"},
			"set_name":   {SQL: "lower(s.name)"},
			"assistant":  {SQL: "lower(c.assistant_name)"},
			"started_at": {SQL: "t.started_at"},
		},
		DefaultOrder: []pglist.Order{{SQL: "t.seq", Descending: true}},
	})
}

// Report lets the owner flag a reply once. A report that arrives after an
// automatic flag was reviewed is new information for the reviewer.
func (s *Service) Report(ctx context.Context, userID int64, id string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE turns t SET reported=true,reviewed_at=NULL,reviewed_by=NULL
		FROM accessible_chats c
		WHERE t.id=$1 AND c.id=t.chat_id AND c.account_id=$2 AND NOT t.reported AND t.status<>'running'
		AND (t.reply<>'' OR EXISTS (SELECT 1 FROM turn_images i WHERE i.turn_id=t.id AND i.generated))`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return fault.ErrNotFound
	}
	return err
}

func (s *Service) Review(ctx context.Context, user account.Account, seq int64, reviewed bool) error {
	if !user.Admin {
		return fault.ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE turns SET reviewed_at=CASE WHEN $2 THEN coalesce(reviewed_at,now()) END,
			reviewed_by=CASE WHEN $2 THEN coalesce(reviewed_by,$3) END
		WHERE seq=$1 AND (review_reason<>'' OR reported) AND status<>'running'`, seq, reviewed, user.ID)
	if err == nil && tag.RowsAffected() == 0 {
		return fault.ErrNotFound
	}
	return err
}
