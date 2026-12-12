package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/opendash-project/opendash/internal/auth"
	"github.com/opendash-project/opendash/internal/honeypot"
	"github.com/opendash-project/opendash/internal/runtime/noop"
	"github.com/opendash-project/opendash/internal/store"
)

func newTrapTestServer(t *testing.T) (*httptest.Server, *http.Client, *store.SQLiteStore) {
	t.Helper()
	s, err := store.OpenSQLite(context.Background(), t.TempDir()+"/opendash.db", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := NewHandlers(s, noop.New())
	h.ConfigureAuth(auth.New(s.DB(), time.Hour), true, false, time.Hour)
	h.ConfigureHoneypot(honeypot.New(s.DB()))
	// No static root: the catch-all 404s, so anything that isn't the trap is
	// visibly "not trap content".
	server := httptest.NewServer(NewRouter(h, 1<<20))
	t.Cleanup(server.Close)
	jar, _ := cookiejar.New(nil)
	client := server.Client()
	client.Jar = jar
	return server, client, s
}

// bootstrapAdmin creates the admin and returns an authenticated client.
func bootstrapAdmin(t *testing.T, server *httptest.Server) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := server.Client()
	client.Jar = jar
	resp := assertStatus(t, client, http.MethodPost, server.URL+"/api/v1/bootstrap",
		`{"username":"admin","password":"correct horse battery staple"}`, "", http.StatusCreated)
	resp.Body.Close()
	return client
}

func TestTrapSecrets(t *testing.T) {
	server, client, _ := newTrapTestServer(t)

	resp := assertStatus(t, client, http.MethodGet, server.URL+"/.env", "", "", http.StatusOK)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "DB_PASSWORD=") || !strings.Contains(string(body), "AWS_SECRET_ACCESS_KEY=") {
		t.Fatal(".env bait missing expected keys")
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("unexpected content type %s", ct)
	}

	for path, marker := range map[string]string{
		"/.git/config":       `[remote "origin"]`,
		"/phpinfo.php":       "PHP Version 8.2.15",
		"/.npmrc":            "_authToken=npm_",
		"/pip.conf":          "extra-index-url",
		"/backup.sql":        "MySQL dump",
		"/error_log":         "PHP Warning",
		"/wp-config.php.bak": "DB_PASSWORD",
	} {
		resp := assertStatus(t, client, http.MethodGet, server.URL+path, "", "", http.StatusOK)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(b), marker) {
			t.Errorf("%s: marker %q not found", path, marker)
		}
	}

	resp = assertStatus(t, client, http.MethodGet, server.URL+"/.aws/credentials", "", "", http.StatusForbidden)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "403 Forbidden") {
		t.Fatal("secrets_403 page missing nginx theatre")
	}
}

func TestTrapWordpressLoginFlow(t *testing.T) {
	server, client, _ := newTrapTestServer(t)
	// Don't follow redirects — check them explicitly.
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }

	resp := assertStatus(t, client, http.MethodGet, server.URL+"/wp-login.php", "", "", http.StatusOK)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `name="log"`) || !strings.Contains(string(body), `name="pwd"`) {
		t.Fatal("wp-login form missing")
	}
	if got := resp.Header.Get("X-Powered-By"); got != "PHP/8.2.15" {
		t.Fatalf("expected fake PHP header, got %q", got)
	}

	// Unauthenticated /wp-admin redirects to wp-login like real WordPress.
	resp = assertStatus(t, client, http.MethodGet, server.URL+"/wp-admin/", "", "", http.StatusFound)
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); !strings.HasPrefix(loc, "/wp-login.php") {
		t.Fatalf("wp-admin did not redirect to login: %q", loc)
	}

	// POST credentials — recorded, never reflected, "login" succeeds.
	form := url.Values{"log": {"admin"}, "pwd": {"supersecret"}, "redirect_to": {"/wp-admin/"}}
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/wp-login.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/wp-admin/" {
		t.Fatalf("expected 302 to /wp-admin/, got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Now "logged in" (hp_auth cookie in the jar) — wp-admin renders.
	resp = assertStatus(t, client, http.MethodGet, server.URL+"/wp-admin/", "", "", http.StatusOK)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "Dashboard") {
		t.Fatal("wp-admin interior page not rendered")
	}

	// open-redirect attempts are confined to same-origin paths.
	form.Set("redirect_to", "https://evil.example/x")
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/wp-login.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "/wp-admin/" {
		t.Fatalf("open redirect not blocked: %q", loc)
	}
}

func TestTrapAdminAndPMA(t *testing.T) {
	server, client, _ := newTrapTestServer(t)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }

	resp := assertStatus(t, client, http.MethodGet, server.URL+"/administrator", "", "", http.StatusOK)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "Admin Console") {
		t.Fatal("admin login page missing")
	}

	resp = assertStatus(t, client, http.MethodGet, server.URL+"/phpmyadmin/", "", "", http.StatusOK)
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "phpMyAdmin") {
		t.Fatal("pma login page missing")
	}

	form := url.Values{"pma_username": {"root"}, "pma_password": {"mysql123"}}
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/phpmyadmin/index.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), "/phpmyadmin/") {
		t.Fatalf("pma login did not redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestTrapSkipsAuthenticatedAdmin(t *testing.T) {
	server, _, _ := newTrapTestServer(t)
	admin := bootstrapAdmin(t, server)

	// An authenticated real user must never see the trap — the request falls
	// through to the real handlers (404 here since no static root).
	resp := assertStatus(t, admin, http.MethodGet, server.URL+"/wp-login.php", "", "", http.StatusNotFound)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), "Powered by WordPress") {
		t.Fatal("authenticated user was served the trap")
	}
}

func TestTrapPassThroughAndAPIIsolation(t *testing.T) {
	server, client, _ := newTrapTestServer(t)

	// Non-trap paths fall through to the real catch-all.
	resp := assertStatus(t, client, http.MethodGet, server.URL+"/some/spa/route", "", "", http.StatusNotFound)
	resp.Body.Close()

	// Real API space is never claimed by the trap.
	resp = assertStatus(t, client, http.MethodGet, server.URL+"/api/v1/health", "", "", http.StatusOK)
	resp.Body.Close()
	// /api/... paths that look trap-ish still belong to the API surface.
	resp = assertStatus(t, client, http.MethodGet, server.URL+"/api/.env", "", "", http.StatusNotFound)
	resp.Body.Close()
}

func TestTrapRecordsAndReadAPI(t *testing.T) {
	server, client, s := newTrapTestServer(t)

	resp := assertStatus(t, client, http.MethodGet, server.URL+"/.env", "", "", http.StatusOK)
	resp.Body.Close()
	form := url.Values{"log": {"admin"}, "pwd": {"password1"}}
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/wp-login.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "sqlmap/1.7")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// Unauthenticated callers can't read the ledger.
	resp = assertStatus(t, client, http.MethodGet, server.URL+"/api/v1/honeypot/sessions", "", "", http.StatusUnauthorized)
	resp.Body.Close()

	admin := bootstrapAdmin(t, server)
	resp = assertStatus(t, admin, http.MethodGet, server.URL+"/api/v1/honeypot/sessions", "", "", http.StatusOK)
	var listing struct {
		Sessions []honeypot.Session `json:"sessions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(listing.Sessions) == 0 {
		t.Fatal("no sessions recorded")
	}
	sess := listing.Sessions[0]
	if sess.EventCount < 2 {
		t.Fatalf("expected >=2 events, got %d", sess.EventCount)
	}

	resp = assertStatus(t, admin, http.MethodGet, server.URL+"/api/v1/honeypot/sessions/"+strconv.FormatInt(sess.ID, 10), "", "", http.StatusOK)
	var detail struct {
		Events []honeypot.Event `json:"events"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	var sawLogin bool
	for _, ev := range detail.Events {
		if ev.Action == "login" {
			sawLogin = true
			if !strings.Contains(ev.Body, "password1") {
				t.Fatal("posted credentials not recorded")
			}
			if ev.Headers["user-agent"] != "sqlmap/1.7" {
				t.Fatalf("UA header not captured: %+v", ev.Headers)
			}
		}
	}
	if !sawLogin {
		t.Fatal("login event not recorded")
	}
	if sess.IP == "" {
		t.Fatal("client IP not recorded on session")
	}
	_ = s
}

func TestPlantedCredentialFlag(t *testing.T) {
	server, client, s := newTrapTestServer(t)
	svc := honeypot.New(s.DB())
	seeds := svc.GetSeeds(context.Background())

	client.CheckRedirect = func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
	form := url.Values{"log": {seeds.WPAdminUser}, "pwd": {"x"}}
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/wp-login.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	var used int
	if err := s.DB().QueryRow("SELECT planted_cred_used FROM honeypot_sessions LIMIT 1").Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 1 {
		t.Fatal("planted credential replay not flagged")
	}
}

func TestTrapDisabled(t *testing.T) {
	s, err := store.OpenSQLite(context.Background(), t.TempDir()+"/opendash.db", false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := NewHandlers(s, noop.New())
	h.ConfigureAuth(auth.New(s.DB(), time.Hour), true, false, time.Hour)
	// No ConfigureHoneypot — trap off.
	server := httptest.NewServer(NewRouter(h, 1<<20))
	defer server.Close()
	resp := assertStatus(t, server.Client(), http.MethodGet, server.URL+"/.env", "", "", http.StatusNotFound)
	resp.Body.Close()
}
