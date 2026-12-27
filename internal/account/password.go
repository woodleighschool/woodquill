package account

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/woodleighschool/goodies/auth/v2/authn"

	"github.com/woodleighschool/woodquill/internal/api"
)

type SessionCreateInput struct {
	Body struct {
		Email    string `json:"email" format:"email" maxLength:"254"`
		Password string `json:"password" maxLength:"256"`
	}
}

type sessionUserOutput struct {
	Body Account
}

func (s Service) login(ctx context.Context, in *SessionCreateInput) (*sessionUserOutput, error) {
	var user Account
	var hash string
	err := s.Pool.QueryRow(ctx, `SELECT id,name,admin,password_hash FROM accounts WHERE issuer=$1 AND subject=$2`, LocalIssuer, strings.ToLower(strings.TrimSpace(in.Body.Email))).Scan(&user.ID, &user.Name, &user.Admin, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, api.HandlerError(ctx, slog.Default(), "create-session", err)
	}
	ok, err := authn.VerifyPassword(in.Body.Password, hash)
	if err != nil {
		return nil, api.HandlerError(ctx, slog.Default(), "create-session", err)
	}
	if !ok {
		return nil, huma.Error401Unauthorized("Invalid email or password.")
	}
	if err := s.start(ctx, user.ID); err != nil {
		return nil, api.HandlerError(ctx, slog.Default(), "create-session", err)
	}
	return &sessionUserOutput{Body: user}, nil
}
