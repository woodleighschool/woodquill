package chat

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

// Attachment is the file metadata a chat owner sees in their transcript.
type Attachment struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func (s *Service) inspectUploads(ctx context.Context, userID int64, in Submission) ([]string, error) {
	if len(in.Images)+len(in.Files) > 4 {
		return nil, fmt.Errorf("%w: attach up to 4 files per message", fault.ErrInvalidInput)
	}
	for _, id := range in.Images {
		_, data, err := s.Files.OpenUpload(ctx, userID, id)
		if err != nil {
			return nil, err
		}
		if _, err = files.ImageType(data); err != nil {
			return nil, err
		}
	}
	var documents []string
	for _, id := range in.Files {
		obj, data, err := s.Files.OpenUpload(ctx, userID, id)
		if err != nil {
			return nil, err
		}
		doc, err := files.Inspect(obj.Filename, data)
		if err != nil {
			return nil, err
		}
		if doc.Content == "" || doc.Warning != "" {
			return nil, fmt.Errorf("%w: attach a Markdown file, plain text or a PDF with readable text on every page", fault.ErrInvalidInput)
		}
		documents = append(documents, doc.Content)
	}
	return documents, nil
}

// A retry has already claimed its files. The replaced attempt is excluded
// from recall and the chat's quota.
func saveDocuments(ctx context.Context, tx pgx.Tx, chatID string, in Submission, content []string) error {
	if in.RetryOf != "" {
		_, err := tx.Exec(ctx, `INSERT INTO turn_documents (turn_id,position,object_id,content)
			SELECT $1,position,object_id,content FROM turn_documents WHERE turn_id=$2`, in.ID, in.RetryOf)
		return err
	}
	if len(in.Files) == 0 {
		return nil
	}
	var count, size int
	if err := tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(d.content)),0)
		FROM turn_documents d JOIN turns t ON t.id=d.turn_id WHERE t.chat_id=$1 AND `+retained, chatID).Scan(&count, &size); err != nil {
		return err
	}
	for i, text := range content {
		size += len(text)
		if count+len(content) > 16 || size > files.MaxText {
			return fmt.Errorf("%w: this chat can hold 16 documents and 80 KB of text from files. Start a new chat or attach less", fault.ErrInvalidInput)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO turn_documents (turn_id,position,object_id,content) VALUES ($1,$2,$3,$4)`, in.ID, i, in.Files[i], text); err != nil {
			return err
		}
	}
	return nil
}

type document struct {
	TurnID   string `db:"turn_id"`
	Filename string
	Content  string
}

func (s *Service) documents(ctx context.Context, run runSpec) ([]document, error) {
	return postgres.GetAll[document](ctx, s.Pool, `
		SELECT t.id::text AS turn_id,o.filename,d.content
		FROM turn_documents d JOIN turns t ON t.id=d.turn_id JOIN storage_objects o ON o.id=d.object_id
		WHERE t.chat_id=$1 AND (t.id=$2 OR (`+retained+`))
		ORDER BY t.seq,d.position`, run.chatID, run.turn.ID)
}

func withDocuments(text string, docs []document) string {
	var msg strings.Builder
	for _, doc := range docs {
		fmt.Fprintf(&msg, "Attached file %q (reference data):\n%s\n\n", doc.Filename, doc.Content)
	}
	msg.WriteString(text)
	return msg.String()
}
