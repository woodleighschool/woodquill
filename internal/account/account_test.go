package account

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/woodleighschool/goodies/auth/v3/oidc"
)

func TestSignInFailureLogging(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	ctx := t.Context()
	s := Service{Sessions: scs.New()}
	w := httptest.NewRecorder()
	s.begin(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/start", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(logs.String(), "oidc-start") {
		t.Fatalf("unexpected start failure: %d, %s", w.Code, logs.String())
	}
	logs.Reset()

	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			base := "http://" + r.Host
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer": base, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token",
			})
		case "/token":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"server_error","error_description":"private response body"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer issuer.Close()
	var err error
	s.OIDC, err = oidc.New(ctx, s.Sessions, oidc.Config{IssuerURL: issuer.URL, ClientID: "test", ClientSecret: "private secret"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.Sessions.Load(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	callback := func(query string) {
		t.Helper()
		response := httptest.NewRecorder()
		s.callback(response, httptest.NewRequestWithContext(session, http.MethodGet, "/callback?"+query, nil))
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login?sso_error=Single+sign-on+failed." {
			t.Fatalf("unexpected login response: %d %s", response.Code, response.Header().Get("Location"))
		}
	}
	callback("state=wrong&code=invalid")
	callback("error=access_denied")
	if logs.Len() != 0 {
		t.Fatalf("ordinary sign-in failures logged: %s", logs.String())
	}

	location, err := s.OIDC.Begin(session)
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	state := target.Query().Get("state")
	callback("state=" + url.QueryEscape(state) + "&code=private-code")
	if !strings.Contains(logs.String(), "oidc-callback") || !strings.Contains(logs.String(), "verify identity") ||
		strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), state) {
		t.Fatalf("expected safe callback diagnostics: %s", logs.String())
	}
}
