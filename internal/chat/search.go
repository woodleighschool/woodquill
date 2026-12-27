package chat

import (
	"context"
	"strings"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

type SearchResult struct {
	ChatID  string `json:"chat_id" db:"chat_id"`
	TurnID  string `json:"turn_id,omitempty" db:"turn_id"`
	Excerpt string `json:"excerpt,omitempty"`
}

// SearchChats returns the most recent matching exchange in each of the
// caller's chats. The same access rules apply to administrators.
func (s *Service) SearchChats(ctx context.Context, userID int64, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" || strings.ContainsRune(query, 0) {
		return nil, fault.ErrInvalidInput
	}
	return postgres.GetAll[SearchResult](ctx, s.Pool, `
		SELECT c.id::text AS chat_id, coalesce(hit.id::text,'') AS turn_id,
			CASE WHEN search_position(hit.body, $2)>46 THEN '…'||substr(hit.body,search_position(hit.body, $2)-45,200)
				ELSE coalesce(left(hit.body,200),'') END AS excerpt
		FROM accessible_chats c JOIN sets s ON s.id=c.set_id
		LEFT JOIN LATERAL (
			SELECT t.id, CASE WHEN search_position(t.prompt, $2)>0 THEN t.prompt ELSE t.reply END AS body
			FROM turns t WHERE t.chat_id=c.id AND
				(search_position(t.prompt, $2)>0 OR search_position(t.reply, $2)>0)
				AND NOT EXISTS (SELECT 1 FROM turns retry WHERE retry.retry_of=t.id)
			ORDER BY t.seq DESC LIMIT 1
		) hit ON true
		WHERE c.account_id=$1 AND NOT c.preview AND c.title<>''
			AND (hit.id IS NOT NULL OR search_position(c.title, $2)>0
				OR search_position(c.assistant_name, $2)>0 OR search_position(s.name, $2)>0)
		ORDER BY c.updated_at DESC,c.id DESC LIMIT 50`, userID, query)
}
