package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/woodleighschool/goodies/bloby"
	blobyhuma "github.com/woodleighschool/goodies/bloby/huma"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

const Prefix = "woodquill"

type Service struct {
	Pool    *pgxpool.Pool
	Storage *bloby.Service
}

type uploadInput struct {
	SetID int64 `path:"set_id" minimum:"1"`
	Body  struct {
		Filename string        `json:"filename" minLength:"1" maxLength:"240"`
		Content  bloby.Content `json:"content"`
	}
}

type Upload struct {
	ID     int64                  `json:"id"`
	Upload blobyhuma.UploadAction `json:"upload"`
}

type uploadOutput struct {
	Body Upload
}

func (s Service) begin(ctx context.Context, input *uploadInput) (*uploadOutput, error) {
	user := account.Current(ctx)
	if input.Body.Content.SizeBytes < 1 || input.Body.Content.SizeBytes > MaxBytes {
		return nil, huma.Error400BadRequest("Choose a non-empty file up to 4 MB.")
	}
	var allowed bool
	if err := s.Pool.QueryRow(ctx, "SELECT true FROM members WHERE set_id=$1 AND account_id=$2", input.SetID, user.ID).Scan(&allowed); err != nil {
		return nil, api.ResourceError(ctx, slog.Default(), "create-upload", "upload", postgres.GetError(err), "set_id", input.SetID)
	}
	obj, action, err := s.Storage.BeginDirect(ctx, Prefix, input.Body.Filename, input.Body.Content)
	if err != nil {
		return nil, api.ResourceError(ctx, slog.Default(), "create-upload", "upload", err, "set_id", input.SetID)
	}
	_, err = s.Pool.Exec(ctx, "INSERT INTO uploads (object_id, set_id, account_id) VALUES ($1,$2,$3)", obj.ID, input.SetID, user.ID)
	if err != nil {
		return nil, api.ResourceError(ctx, slog.Default(), "create-upload", "upload", postgres.MutationError(err), "set_id", input.SetID)
	}
	return &uploadOutput{Body: Upload{ID: obj.ID, Upload: blobyhuma.UploadAction(action)}}, nil
}

// OpenUpload finalizes the owner's upload before starting the application
// transaction. Bloby uses a separate connection to its registry.
func (s Service) OpenUpload(ctx context.Context, userID, id int64) (*bloby.Object, []byte, error) {
	var owned bool
	if err := s.Pool.QueryRow(ctx, "SELECT true FROM uploads WHERE account_id=$1 AND object_id=$2", userID, id).Scan(&owned); err != nil {
		return nil, nil, postgres.GetError(err)
	}
	obj, err := s.Storage.Finalize(ctx, id, Prefix)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.read(ctx, *obj)
	return obj, data, err
}

// Claim binds an upload to one write. A rollback leaves it available to
// the same account for a corrected submission.
func Claim(ctx context.Context, tx pgx.Tx, setID, userID, id int64) error {
	tag, err := tx.Exec(ctx, `DELETE FROM uploads WHERE object_id=$1 AND set_id=$2 AND account_id=$3`, id, setID, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return fault.ErrNotFound
	}
	return err
}

func (s Service) Read(ctx context.Context, id int64) ([]byte, string, error) {
	obj, err := s.Storage.GetByID(ctx, id)
	if err != nil {
		return nil, "", err
	}
	data, err := s.read(ctx, *obj)
	if err != nil {
		return nil, "", err
	}
	return data, http.DetectContentType(data), nil
}

func (s Service) read(ctx context.Context, obj bloby.Object) ([]byte, error) {
	r, err := s.Storage.Open(ctx, obj)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if int64(len(data)) != obj.SizeBytesValue() || len(data) > MaxBytes {
		return nil, io.ErrUnexpectedEOF
	}
	return data, nil
}

func (s Service) put(w http.ResponseWriter, r *http.Request) {
	user := account.Current(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var allowed bool
	if err := s.Pool.QueryRow(r.Context(), `
		SELECT true FROM uploads WHERE object_id=$1 AND account_id=$2`, id, user.ID).Scan(&allowed); err != nil {
		lookupError(w, r, err)
		return
	}
	s.Storage.TransferHandler().ServeHTTP(w, r)
}

func (s Service) download(w http.ResponseWriter, r *http.Request) {
	user := account.Current(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var kind string
	if err := s.Pool.QueryRow(r.Context(), `
		SELECT v.kind FROM accessible_versions a JOIN resource_versions v ON v.id = a.version_id
		WHERE a.account_id=$1 AND v.object_id=$2
		UNION ALL
		SELECT 'image' FROM turn_images i JOIN turns t ON t.id=i.turn_id JOIN accessible_chats c ON c.id=t.chat_id
		WHERE c.account_id=$1 AND i.object_id=$2
		UNION ALL
		SELECT 'document' FROM turn_documents d JOIN turns t ON t.id=d.turn_id JOIN accessible_chats c ON c.id=t.chat_id
		WHERE c.account_id=$1 AND d.object_id=$2 LIMIT 1`, user.ID, id).Scan(&kind); err != nil {
		lookupError(w, r, err)
		return
	}
	obj, err := s.Storage.GetByID(r.Context(), id)
	if err != nil {
		lookupError(w, r, err)
		return
	}
	if kind != "image" {
		obj.ContentType = "application/octet-stream"
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": obj.Filename}))
	}
	_ = s.Storage.Deliver(w, r, *obj, bloby.DeliveryOptions{CacheControl: "private, no-store"})
}

func lookupError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(postgres.GetError(err), fault.ErrNotFound) || errors.Is(err, bloby.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	_ = api.HandlerError(r.Context(), slog.Default(), "lookup-file", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

func (s Service) RegisterAPI(routes api.AppRoutes) {
	huma.Register(routes.Protected, huma.Operation{
		OperationID:   "create-upload",
		Method:        http.MethodPost,
		Path:          "/api/sets/{set_id}/uploads",
		Tags:          []string{api.TagFiles},
		Summary:       "Create an upload",
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict},
	}, s.begin)
	routes.Transfers.Put("/storage/_objects/{id}/*", s.put)
	routes.Transfers.Get("/api/files/{id}", s.download)
}
