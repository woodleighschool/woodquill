// Package account admits provisioned OIDC identities and owns browser sessions.
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/alexedwards/scs/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/woodleighschool/goodies/auth/v3/oidc"
	"github.com/woodleighschool/goodies/logging"

	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

const LocalIssuer = "urn:woodquill:local"

type Account struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

type Service struct {
	Pool     *pgxpool.Pool
	Sessions *scs.SessionManager
	OIDC     *oidc.Client
	Issuer   string
}

type principalKey struct{}

// Current returns the principal established by RequireAuth.
func Current(ctx context.Context) Account {
	user, _ := ctx.Value(principalKey{}).(Account)
	return user
}

func (s Service) lookup(ctx context.Context) (Account, error) {
	id := s.Sessions.GetInt64(ctx, "account_id")
	if id == 0 {
		return Account{}, fault.ErrNotFound
	}
	return postgres.GetOne[Account](ctx, s.Pool, `
		SELECT id, name, admin FROM accounts WHERE id = $1 AND issuer IN ($2, $3)`, id, s.Issuer, LocalIssuer)
}

func (s Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.lookup(r.Context())
		if errors.Is(err, fault.ErrNotFound) {
			http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
			return
		}
		if err != nil {
			_ = api.HandlerError(r.Context(), slog.Default(), "authenticate", err)
			http.Error(w, "Could not load account.", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, user)))
	})
}

type SessionBody struct {
	User       *Account `json:"user,omitempty"`
	SSOEnabled bool     `json:"sso_enabled"`
}

type sessionOutput struct {
	Body SessionBody
}

func (s Service) session(ctx context.Context, _ *struct{}) (*sessionOutput, error) {
	state := SessionBody{SSOEnabled: s.OIDC != nil}
	user, err := s.lookup(ctx)
	if err == nil {
		state.User = &user
	} else if !errors.Is(err, fault.ErrNotFound) {
		return nil, api.HandlerError(ctx, slog.Default(), "get-session", err)
	}
	return &sessionOutput{Body: state}, nil
}

func (s Service) start(ctx context.Context, id int64) error {
	if err := s.Sessions.RenewToken(ctx); err != nil {
		return err
	}
	s.Sessions.Put(ctx, "account_id", id)
	return nil
}

func (s Service) begin(w http.ResponseWriter, r *http.Request) {
	location, err := s.OIDC.Begin(r.Context())
	if err != nil {
		logging.RequestError(r.Context(), slog.Default(), "oidc start failed", err, "operation", "oidc-start")
		http.Error(w, "Sign-in unavailable.", http.StatusServiceUnavailable)
		return
	}

	http.Redirect(w, r, location, http.StatusFound)
}

func (s Service) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()
	const failed = "/login?sso_error=Single+sign-on+failed."
	state, code := query.Get("state"), query.Get("code")
	if query.Get("error") != "" || state == "" || code == "" {
		http.Redirect(w, r, failed, http.StatusSeeOther)
		return
	}
	identity, err := s.OIDC.Complete(ctx, state, code)
	if err != nil {
		if !errors.Is(err, oidc.ErrStateMismatch) && !errors.Is(err, oidc.ErrNonceMismatch) {
			logCallbackError(ctx, "verify identity", err)
		}
		http.Redirect(w, r, failed, http.StatusSeeOther)
		return
	}
	if err := s.admit(ctx, *identity); err != nil {
		if !errors.Is(err, fault.ErrNotFound) {
			logCallbackError(ctx, "admit account", err)
		}
		http.Redirect(w, r, failed, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logCallbackError(ctx context.Context, step string, err error) {
	// OAuth errors can contain the entire token response.
	switch {
	case errors.Is(err, context.Canceled):
		err = context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		err = context.DeadlineExceeded
	default:
		if cause := errors.Unwrap(err); cause != nil {
			err = cause
		}
		err = fmt.Errorf("%s failed (%T)", step, err)
	}
	logging.RequestError(ctx, slog.Default(), "oidc callback failed", err, "operation", "oidc-callback", "step", step)
}

func (s Service) admit(ctx context.Context, identity oidc.Identity) error {
	if identity.Issuer != s.Issuer || identity.Subject == "" {
		return fault.ErrNotFound
	}
	var id int64
	err := s.Pool.QueryRow(ctx, "SELECT id FROM accounts WHERE issuer = $1 AND subject = $2", identity.Issuer, identity.Subject).Scan(&id)
	if err != nil {
		return postgres.GetError(err)
	}
	return s.start(ctx, id)
}

const sessionPath = "/api/session"

func (s Service) RegisterAPI(routes api.AppRoutes) {
	huma.Register(routes.Session, huma.Operation{
		OperationID: "get-session",
		Method:      http.MethodGet,
		Path:        sessionPath,
		Tags:        []string{api.TagSession},
		Summary:     "Get session",
	}, s.session)
	huma.Register(routes.Session, huma.Operation{
		OperationID:   "delete-session",
		Method:        http.MethodDelete,
		Path:          sessionPath,
		Tags:          []string{api.TagSession},
		Summary:       "Delete session",
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if err := s.Sessions.Destroy(ctx); err != nil {
			return nil, api.HandlerError(ctx, slog.Default(), "delete-session", err)
		}
		return &struct{}{}, nil
	})
	huma.Register(routes.PasswordLogin, huma.Operation{
		OperationID: "create-session",
		Method:      http.MethodPost,
		Path:        sessionPath,
		Tags:        []string{api.TagSession},
		Summary:     "Create a session",
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests},
	}, s.login)
	if s.OIDC != nil {
		routes.Router.Get("/api/auth/sso/start", s.begin)
		routes.Router.Get("/api/auth/sso/callback", s.callback)
	}
}

func Create(ctx context.Context, db postgres.Queryer, issuer, subject, name, passwordHash string, admin bool) (int64, error) {
	row, err := postgres.GetOne[struct{ ID int64 }](ctx, db, `
		INSERT INTO accounts (issuer, subject, name, admin, password_hash)
		VALUES ($1, $2, $3, $4, nullif($5, '')) RETURNING id`, issuer, subject, name, admin, passwordHash)
	if err != nil {
		return 0, fmt.Errorf("create account: %w", err)
	}
	return row.ID, nil
}
