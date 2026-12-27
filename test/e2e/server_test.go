//go:build e2e

package e2e

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/woodleighschool/goodies/auth/v2/authn"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/testutil/testdb"
	"github.com/woodleighschool/woodquill/test/e2e/adminapi"
)

type testServer struct {
	Pool    *pgxpool.Pool
	AdminID int64
	BaseURL string
	Client  *http.Client
	API     *adminapi.ClientWithResponses
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func startTestServer(t *testing.T, providerURL string) *testServer {
	t.Helper()
	root := t.TempDir()
	binary := filepath.Join(root, "woodquill")
	ctx := t.Context()
	//nolint:gosec // Only the test temporary directory varies.
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/woodquill")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	dbURL := testdb.Create(t, os.Getenv("WOODQUILL_TEST_DATABASE_URL"))
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	check(t, err)
	addr := listener.Addr().String()
	check(t, listener.Close())
	url := "http://" + addr
	//nolint:gosec // Run the binary just built from this checkout.
	command := exec.CommandContext(ctx, binary)
	command.Dir = root
	command.Env = []string{
		"WOODQUILL_DATABASE_URL=" + dbURL,
		"WOODQUILL_LISTEN=" + addr,
		"WOODQUILL_URL=" + url,
		"COMPATIBLE_BASE_URL=" + providerURL + "/v1",
		"COMPATIBLE_MODEL=fixture",
		"COMPATIBLE_TITLE_MODEL=fixture-title",
	}
	command.Cancel = func() error { return command.Process.Signal(os.Interrupt) }
	command.WaitDelay = 5 * time.Second
	check(t, command.Start())
	t.Cleanup(func() {
		if err := command.Wait(); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("stop server: %v", err)
		}
	})
	jar, err := cookiejar.New(nil)
	check(t, err)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	api, err := adminapi.NewClientWithResponses(url, adminapi.WithHTTPClient(client))
	check(t, err)
	waitForHealth(t, client, url)
	pool, err := pgxpool.New(ctx, dbURL)
	check(t, err)
	t.Cleanup(pool.Close)
	const email = "admin@example.org"
	const password = "local integration fixture"
	hash, err := authn.HashPassword(password)
	check(t, err)
	adminID, err := account.Create(ctx, pool, account.LocalIssuer, email, "Admin", hash, true)
	check(t, err)
	login, err := api.CreateSessionWithResponse(ctx, adminapi.SessionCreateInputBody{Email: email, Password: password})
	check(t, err)
	if login.JSON200 == nil || !login.JSON200.Admin {
		t.Fatalf("login status %d", login.StatusCode())
	}
	return &testServer{Pool: pool, AdminID: adminID, BaseURL: url, Client: client, API: api}
}

func waitForHealth(t *testing.T, client *http.Client, url string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/readyz", nil)
	check(t, err)
	for {
		r, err := client.Do(req)
		if err == nil {
			check(t, r.Body.Close())
			if r.StatusCode == http.StatusOK {
				return
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("server did not become ready")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
