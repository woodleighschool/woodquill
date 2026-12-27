package sets

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

type Resource struct {
	ID        int64     `json:"id"`
	VersionID int64     `json:"version_id" db:"version_id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Warning   string    `json:"warning,omitempty"`
	URL       string    `json:"url,omitempty"`
	Readable  bool      `json:"readable"`
	Bytes     int64     `json:"bytes"`
	ObjectID  int64     `json:"object_id,omitempty" db:"object_id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

const resourceFields = `v.resource_id AS id, v.id AS version_id, v.name, v.kind, v.warning, CASE WHEN v.kind='link' THEN v.content ELSE '' END AS url,
	(v.content <> '' OR v.kind='image') AS readable, octet_length(v.content) AS bytes,
	coalesce(v.object_id,0) AS object_id, v.created_at`

type Source struct {
	Resource

	Content string `json:"content"`
}

type Material struct {
	URL      string `json:"url,omitempty" maxLength:"2048"`
	Name     string `json:"name,omitempty" maxLength:"240"`
	Content  string `json:"content,omitempty" maxLength:"80000"`
	UploadID int64  `json:"upload_id,omitempty" minimum:"1"`
}

func (s Store) Source(ctx context.Context, userID, versionID int64) (Source, error) {
	return postgres.GetOne[Source](ctx, s.Pool, `
		SELECT `+resourceFields+`, v.content FROM resource_versions v WHERE v.id=$2 AND
		EXISTS(SELECT 1 FROM accessible_versions av WHERE av.account_id=$1 AND av.version_id=v.id)`, userID, versionID)
}

func (s Store) SaveResource(ctx context.Context, userID, setID, id int64, m Material) (Resource, error) {
	name, objID, doc, err := s.material(ctx, userID, setID, m)
	if err != nil {
		return Resource{}, err
	}
	var saved Resource
	err = s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		if objID != nil {
			if err := files.Claim(ctx, tx, setID, userID, *objID); err != nil {
				return err
			}
		}
		if id == 0 {
			if err := tx.QueryRow(ctx, "INSERT INTO resources (set_id) VALUES ($1) RETURNING id", setID).Scan(&id); err != nil {
				return err
			}
		} else if doc.Kind != "image" && doc.Content == "" {
			return fmt.Errorf("%w: no readable text. The previous version was kept", fault.ErrInvalidInput)
		}
		var err error
		saved, err = postgres.GetOne[Resource](ctx, tx, `
			INSERT INTO resource_versions AS v (resource_id,name,kind,content,warning,object_id)
			SELECT id,$3,$4,$5,$6,$7 FROM resources WHERE set_id=$1 AND id=$2
			RETURNING `+resourceFields, setID, id, name, doc.Kind, doc.Content, doc.Warning, objID)
		return err
	})
	return saved, err
}

func (s Store) material(ctx context.Context, userID, setID int64, m Material) (string, *int64, files.Document, error) {
	name := strings.TrimSpace(m.Name)
	if m.URL != "" {
		raw := strings.TrimSpace(m.URL)
		u, err := url.Parse(raw)
		if name == "" || strings.ContainsAny(name, "\r\n[]") || m.UploadID != 0 || m.Content != "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "\\ \r\n\t") {
			return "", nil, files.Document{}, fmt.Errorf("%w: enter a link name and a complete HTTP or HTTPS address without credentials", fault.ErrInvalidInput)
		}
		if port := u.Port(); port != "" {
			if _, err := strconv.ParseUint(port, 10, 16); err != nil {
				return "", nil, files.Document{}, fmt.Errorf("%w: enter a valid port", fault.ErrInvalidInput)
			}
		}
		return name, nil, files.Document{Kind: "link", Content: u.String()}, nil
	}
	if m.UploadID == 0 {
		doc := files.Document{Kind: "note", Content: strings.TrimSpace(m.Content)}
		if name == "" || doc.Content == "" || len(doc.Content) > files.MaxText || strings.ContainsRune(doc.Content, 0) {
			return "", nil, doc, fmt.Errorf("%w: give the note a title and up to 80 KB of text", fault.ErrInvalidInput)
		}
		return name, nil, doc, nil
	}
	if name != "" || m.Content != "" {
		return "", nil, files.Document{}, fmt.Errorf("%w: submit either a note or a file", fault.ErrInvalidInput)
	}
	var manager bool
	if err := s.Pool.QueryRow(ctx, "SELECT true FROM members WHERE account_id=$1 AND set_id=$2 AND manager", userID, setID).Scan(&manager); err != nil {
		return "", nil, files.Document{}, postgres.GetError(err)
	}
	obj, data, err := s.Files.OpenUpload(ctx, userID, m.UploadID)
	if err != nil {
		return "", nil, files.Document{}, err
	}
	doc, err := files.Inspect(obj.Filename, data)
	return obj.Filename, &obj.ID, doc, err
}

func (s Store) RemoveResource(ctx context.Context, userID, setID, id int64) error {
	return s.manage(ctx, userID, setID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE chats SET closed=true WHERE set_id=$1 AND id IN (
				SELECT cs.chat_id FROM chat_sources cs JOIN resource_versions v ON v.id=cs.version_id WHERE v.resource_id=$2
			)`, setID, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM resources WHERE set_id=$1 AND id=$2", setID, id)
		if err == nil && tag.RowsAffected() == 0 {
			return fault.ErrNotFound
		}
		return err
	})
}

func Sources(ctx context.Context, q postgres.Queryer, chatID string) ([]Resource, error) {
	return postgres.GetAll[Resource](ctx, q, `
		SELECT `+resourceFields+` FROM chat_sources s JOIN resource_versions v ON v.id=s.version_id
		JOIN accessible_chats c ON c.id=s.chat_id
		WHERE s.chat_id=$1 AND c.show_sources ORDER BY v.resource_id`, chatID)
}
