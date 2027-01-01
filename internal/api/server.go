// Package api owns the HTTP surfaces used by the application.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/woodleighschool/goodies/auth/v3/authn"
	"github.com/woodleighschool/goodies/logging"

	"github.com/woodleighschool/woodquill/internal/api/middleware"
	"github.com/woodleighschool/woodquill/internal/config"
	"github.com/woodleighschool/woodquill/internal/webui"
)

//nolint:gochecknoinits // Huma exposes array nullability only through a package global.
func init() {
	huma.DefaultArrayNullable = false //nolint:reassign // No per-API setting exists.
}

type ServerOptions struct {
	Config         config.Config
	Ready          func(context.Context) error
	Version        string
	Logger         *slog.Logger
	WebHandler     *webui.Handler
	SessionManager *scs.SessionManager
	RequireAuth    func(http.Handler) http.Handler
	RegisterRoutes func(AppRoutes)
}

type AppRoutes struct {
	Session       huma.API
	PasswordLogin huma.API
	Protected     huma.API
	Router        chi.Router
	Transfers     chi.Router
}

func NewServer(options ServerOptions) *http.Server {
	return &http.Server{
		Addr:              options.Config.Listen,
		Handler:           routes(options),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       90 * time.Second,
		WriteTimeout:      4 * time.Minute,
		IdleTimeout:       180 * time.Second,
	}
}

func routes(options ServerOptions) http.Handler {
	r := chi.NewRouter()
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.ClientIPFromRemoteAddr)
	r.Use(middleware.SecurityHeaders(""))
	r.Use(middleware.CrossOriginProtection(nil))
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("alive\n"))
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if err := options.Ready(req.Context()); err != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})

	logged := r.With(logging.Requests(options.Logger), noStore)
	ordinary := logged.With(options.SessionManager.LoadAndSave)
	password := logged.With(authn.LimitPasswordLogin, options.SessionManager.LoadAndSave)
	protected := ordinary.With(options.RequireAuth)
	app := newAppRoutes(ordinary, protected, password, options.Version)
	options.RegisterRoutes(app)
	options.WebHandler.RegisterRoutes(r)
	return r
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		next.ServeHTTP(w, r)
	})
}

func newAppRoutes(ordinary, protected, password chi.Router, version string) AppRoutes {
	cfg := humaConfig(version)
	public := humachi.New(ordinary, cfg)
	group := huma.NewGroup(humachi.New(protected, cfg))
	group.UseModifier(func(op *huma.Operation, next func(*huma.Operation)) {
		op.Security = []map[string][]string{{"cookieAuth": {}}}
		op.Errors = append(op.Errors, http.StatusUnauthorized, http.StatusForbidden)
		next(op)
	})
	return AppRoutes{Session: public, PasswordLogin: humachi.New(password, cfg), Protected: group, Router: ordinary, Transfers: protected}
}

// humaConfig returns the Huma config shared by serve and openapi.
func humaConfig(version string) huma.Config {
	cfg := huma.DefaultConfig("API", version)
	cfg.Info.License = &huma.License{Name: "Apache-2.0"}

	// Don't emit docs or schema routes, useless for us.
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil

	// Huma includes the underlying error in unexpected failure responses.
	cfg.Transformers = append(cfg.Transformers, func(_ huma.Context, _ string, body any) (any, error) {
		if problem, ok := body.(*huma.ErrorModel); ok && problem.Status >= http.StatusInternalServerError {
			public := *problem
			public.Errors = nil
			return &public, nil
		}
		return body, nil
	})

	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"cookieAuth": {Type: "apiKey", In: "cookie", Name: "woodquill_session"},
	}
	return cfg
}

func NewSchema(version string) (huma.API, AppRoutes) {
	r := chi.NewRouter()
	app := newAppRoutes(r, r, r, version)
	return app.Session, app
}
