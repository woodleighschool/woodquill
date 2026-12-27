package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	authoidc "github.com/woodleighschool/goodies/auth/v2/oidc"
	"github.com/woodleighschool/goodies/bloby"
	blobstore "github.com/woodleighschool/goodies/bloby/pgxstore"
	"github.com/woodleighschool/goodies/logging"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/api"
	"github.com/woodleighschool/woodquill/internal/buildinfo"
	"github.com/woodleighschool/woodquill/internal/chat"
	chatapi "github.com/woodleighschool/woodquill/internal/chat/httpapi"
	"github.com/woodleighschool/woodquill/internal/config"
	"github.com/woodleighschool/woodquill/internal/files"
	"github.com/woodleighschool/woodquill/internal/postgres"
	"github.com/woodleighschool/woodquill/internal/provider"
	"github.com/woodleighschool/woodquill/internal/sets"
	setsapi "github.com/woodleighschool/woodquill/internal/sets/httpapi"
	"github.com/woodleighschool/woodquill/internal/webui"
	webdist "github.com/woodleighschool/woodquill/web"
)

const gracefulShutdownTimeout = 15 * time.Second

func main() {
	if err := rootCommand().ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "woodquill",
		Short:         "Chat with assistants and shared resources",
		Version:       buildinfo.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.Context())
		},
	}

	root.AddCommand(userCommand())
	root.AddCommand(openAPICommand())
	return root
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger, err := logging.New(os.Stdout, cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("parse log level: %w", err)
	}
	slog.SetDefault(logger)
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()

	sessions, sessionStore := newSessions(pool, cfg, logger)
	defer sessionStore.StopCleanup()
	accounts, err := newAccounts(ctx, cfg, pool, sessions)
	if err != nil {
		return fmt.Errorf("configure accounts: %w", err)
	}

	storage, err := bloby.New(ctx, blobstore.New(pool), bloby.Config{
		Kind: bloby.KindFile, TransferTTL: 15 * time.Minute, ReferencedPrefixes: []string{files.Prefix},
		File: bloby.FileConfig{Root: cfg.StorageFileRoot, BaseURL: cfg.ServerURL, CapabilityKeyHex: cfg.StorageCapabilityKey},
	}, logger.With("component", "storage"))
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}
	fileService := files.Service{Pool: pool, Storage: storage}
	models := provider.New(cfg)
	chats := &chat.Service{Pool: pool, Files: fileService, Models: models, Instructions: cfg.Instructions, Logger: logger.With("component", "chat")}

	server := api.NewServer(api.ServerOptions{
		Config: cfg, Ready: pool.Ping, Logger: logger, Version: buildinfo.Version, SessionManager: sessions, RequireAuth: accounts.RequireAuth,
		WebHandler:     webui.NewHandler(webui.HandlerOptions{FS: webdist.DistDirFS, Version: buildinfo.Version, ServerURL: cfg.ServerURL, Logger: logger}),
		RegisterRoutes: func(routes api.AppRoutes) { register(routes, accounts, fileService, chats) },
	})
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", server.Addr, err)
	}
	defer func() { _ = listener.Close() }()
	if err := chats.Recover(ctx); err != nil {
		return fmt.Errorf("recover interrupted turns: %w", err)
	}
	defer chats.Shutdown()
	cleanupCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); storage.RunCleanup(cleanupCtx) }()
	defer func() { cancel(); <-done }()

	logger.InfoContext(parent, "starting woodquill", "operation", "start", "addr", server.Addr, "server_url", cfg.ServerURL, "version", buildinfo.Version)
	return runServer(ctx, server, listener, chats)
}

func register(routes api.AppRoutes, accounts account.Service, storage files.Service, chats *chat.Service) {
	accounts.RegisterAPI(routes)
	storage.RegisterAPI(routes)
	setsapi.RegisterAPI(routes, sets.Store{Pool: storage.Pool, Files: storage, Models: chats.Models}, slog.Default())
	chatapi.RegisterAPI(routes, chats)
}

func runServer(ctx context.Context, server *http.Server, listener net.Listener, chats *chat.Service) error {
	errc := make(chan error, 1)
	go func() { errc <- server.Serve(listener) }()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gracefulShutdownTimeout)
		defer cancel()
		chats.Shutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
		if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
	}
	return nil
}

func newAccounts(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, sessions *scs.SessionManager) (account.Service, error) {
	accounts := account.Service{Pool: pool, Sessions: sessions, Issuer: cfg.OIDCIssuerURL}
	var err error
	if cfg.OIDCIssuerURL != "" {
		accounts.OIDC, err = authoidc.New(ctx, sessions, authoidc.Config{
			IssuerURL: cfg.OIDCIssuerURL, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret, RedirectURL: cfg.ServerURL + "/api/auth/sso/callback",
		})
	}
	return accounts, err
}

func newSessions(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) (*scs.SessionManager, *pgxstore.PostgresStore) {
	store := pgxstore.New(pool)

	sessions := scs.New()
	sessions.ErrorFunc = func(w http.ResponseWriter, r *http.Request, err error) {
		logging.RequestError(r.Context(), logger, "session persistence failed", err, "operation", "session")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
	sessions.Store = store
	sessions.HashTokenInStore = true
	sessions.Lifetime = config.SessionLifetime
	sessions.Cookie.Name = "woodquill_session"
	sessions.Cookie.Path = "/"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.Secure = strings.HasPrefix(cfg.ServerURL, "https://")
	sessions.Cookie.SameSite = http.SameSiteLaxMode
	sessions.Cookie.Persist = true

	return sessions, store
}
