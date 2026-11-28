package honeypot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/opendash-project/opendash/internal/honeypot"
	"github.com/opendash-project/opendash/internal/store"
)

func TestMatchPath(t *testing.T) {
	cases := []struct {
		path    string
		surface honeypot.Surface
		kind    honeypot.SurfaceKind
	}{
		{"/.env", honeypot.SurfaceSecrets, honeypot.KindEnv},
		{"/.env.bak", honeypot.SurfaceSecrets, honeypot.KindEnv},
		{"/%2eenv", honeypot.SurfaceSecrets, honeypot.KindEnv},
		{"/%252eenv", honeypot.SurfaceSecrets, honeypot.KindEnv},
		{"/.git/config", honeypot.SurfaceSecrets, honeypot.KindGit},
		{"/.git/HEAD", honeypot.SurfaceSecrets, honeypot.KindGit},
		{"/phpinfo.php", honeypot.SurfaceSecrets, honeypot.KindPHPInfo},
		{"/info.phpinfo", honeypot.SurfaceSecrets, honeypot.KindPHPInfo},
		{"/error_log", honeypot.SurfaceSecrets, honeypot.KindErrorLog},
		{"/wp-config.php.bak", honeypot.SurfaceSecrets, honeypot.KindWPConfigSrc},
		{"/wp-config.txt", honeypot.SurfaceSecrets, honeypot.KindWPConfigSrc},
		{"/.npmrc", honeypot.SurfaceSecrets, honeypot.KindNpmrc},
		{"/pip.conf", honeypot.SurfaceSecrets, honeypot.KindPipConf},
		{"/.pypirc", honeypot.SurfaceSecrets, honeypot.KindPipConf},
		{"/backup.sql", honeypot.SurfaceSecrets, honeypot.KindBackupSQL},
		{"/dump-2024.sql.gz", honeypot.SurfaceSecrets, honeypot.KindBackupSQL},
		{"/.aws/credentials", honeypot.SurfaceSecrets, honeypot.KindSecrets403},
		{"/id_rsa", honeypot.SurfaceSecrets, honeypot.KindSecrets403},
		{"/actuator/env", honeypot.SurfaceSecrets, honeypot.KindActuator},
		{"/_cat/indices", honeypot.SurfaceSecrets, honeypot.KindESCat},
		{"/solr/admin/info/system", honeypot.SurfaceSecrets, honeypot.KindSolr},
		{"/wp-login.php", honeypot.SurfaceWordpress, ""},
		{"/wp-admin/", honeypot.SurfaceWordpress, ""},
		{"/wp-admin/edit.php", honeypot.SurfaceWordpress, ""},
		{"/xmlrpc.php", honeypot.SurfaceWordpress, ""},
		{"/blog/xmlrpc.php", honeypot.SurfaceWordpress, ""},
		{"/blog/wp-login.php", honeypot.SurfaceWordpress, ""},
		{"/wp-json/wp/v2/users", honeypot.SurfaceWordpress, ""},
		{"/wp-content/plugins/akismet/readme.txt", honeypot.SurfaceWordpress, ""},
		{"/readme.html", honeypot.SurfaceWordpress, ""},
		{"/phpmyadmin/", honeypot.SurfaceAdmin, ""},
		{"/pma/index.php", honeypot.SurfaceAdmin, ""},
		{"/adminer.php", honeypot.SurfaceAdmin, ""},
		{"/administrator", honeypot.SurfaceAdmin, ""},
		{"/administrator/users", honeypot.SurfaceAdmin, ""},
		{"/admin/config", honeypot.SurfaceAdmin, ""},
		{"/cgi-bin/luci", honeypot.SurfaceAdmin, ""},
		{"/boaform/admin/formLogin", honeypot.SurfaceAdmin, ""},
		{"/hnap1", honeypot.SurfaceAdmin, ""},
		{"/owa/auth/logon.aspx", honeypot.SurfaceAdmin, ""},
		{"/manager/html", honeypot.SurfaceAdmin, ""},
		{"/wp-admin/install.php", honeypot.SurfaceWordpress, ""},
	}
	for _, tc := range cases {
		m := honeypot.MatchPath(tc.path)
		if m == nil {
			t.Errorf("%s: expected match on %s", tc.path, tc.surface)
			continue
		}
		if m.Surface != tc.surface || m.Kind != tc.kind {
			t.Errorf("%s: got %s/%s, want %s/%s", tc.path, m.Surface, m.Kind, tc.surface, tc.kind)
		}
	}
}

func TestMatchPathPassThrough(t *testing.T) {
	for _, path := range []string{
		"/", "/apps", "/catalog", "/settings", "/admin", "/login",
		"/api/v1/health", "/index.html", "/favicon.ico", "/assets/app.js",
		"/random-file.txt", "/config.json",
	} {
		if m := honeypot.MatchPath(path); m != nil {
			t.Errorf("%s: unexpected trap match %s/%s", path, m.Surface, m.Kind)
		}
	}
}

func openTestService(t *testing.T) (*honeypot.Service, *store.SQLiteStore) {
	t.Helper()
	s, err := store.OpenSQLite(context.Background(), t.TempDir()+"/opendash.db", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return honeypot.New(s.DB()), s
}

func TestSessionCorrelationAndEvents(t *testing.T) {
	svc, _ := openTestService(t)
	ctx := context.Background()

	r := httptest.NewRequest("GET", "/.env", nil)
	r.RemoteAddr = "203.0.113.7:4321"
	r.Header.Set("User-Agent", "nuclei-test")
	sess, token, err := svc.ResolveSession(ctx, r, "203.0.113.7", "nuclei-test", honeypot.SurfaceSecrets)
	if err != nil {
		t.Fatal(err)
	}
	if sess == nil || token == "" || !strings.HasPrefix(token, "hp_") {
		t.Fatalf("expected new session with token, got %+v token=%q", sess, token)
	}

	// Same ip+ua without a cookie correlates to the same session.
	r2 := httptest.NewRequest("GET", "/.git/config", nil)
	sess2, token2, err := svc.ResolveSession(ctx, r2, "203.0.113.7", "nuclei-test", honeypot.SurfaceSecrets)
	if err != nil {
		t.Fatal(err)
	}
	if sess2.ID != sess.ID || token2 == "" {
		t.Fatalf("anonymous correlation failed: id %d vs %d", sess2.ID, sess.ID)
	}

	// A cookie-carrying request resolves by token regardless of UA.
	r3 := httptest.NewRequest("GET", "/wp-login.php", nil)
	r3.Header.Set("User-Agent", "different-ua")
	r3.AddCookie(&http.Cookie{Name: honeypot.SessionCookie, Value: token})
	sess3, _, err := svc.ResolveSession(ctx, r3, "198.51.100.9", "different-ua", honeypot.SurfaceWordpress)
	if err != nil {
		t.Fatal(err)
	}
	if sess3.ID != sess.ID {
		t.Fatalf("cookie correlation failed: id %d vs %d", sess3.ID, sess.ID)
	}

	svc.RecordEvent(ctx, r, sess, honeypot.EventInput{Action: "bait", Status: 200})
	svc.RecordEvent(ctx, r3, sess, honeypot.EventInput{
		Action: "login", Status: 302,
		Body: map[string]string{"log": "admin", "pwd": "hunter2"},
		Meta: map[string]any{"username": "admin"},
	})

	events, err := svc.ListEvents(ctx, sess.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Action != "bait" || events[1].Action != "login" {
		t.Fatalf("unexpected event order: %+v", events)
	}
	if !strings.Contains(events[1].Body, "hunter2") {
		t.Fatal("credentials not captured in event body")
	}
	if events[1].Headers == nil || events[1].Headers["user-agent"] == "" {
		t.Fatal("headers not captured")
	}

	sessions, err := svc.ListSessions(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].EventCount != 2 {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}
}

func TestPlantedCredentialMatch(t *testing.T) {
	svc, _ := openTestService(t)
	ctx := context.Background()
	seeds := svc.GetSeeds(ctx)
	if seeds.WPAdminUser == "" || seeds.AdminPass == "" {
		t.Fatal("seeds not generated")
	}
	// Stable across calls (persisted).
	if again := svc.GetSeeds(ctx); again.WPAdminUser != seeds.WPAdminUser {
		t.Fatal("seeds not stable")
	}
	if got := svc.PlantedCredMatch(ctx, seeds.WPAdminUser, "whatever"); got != "wp_admin_user" {
		t.Fatalf("expected wp_admin_user match, got %q", got)
	}
	if got := svc.PlantedCredMatch(ctx, "root", seeds.AdminPass); got != "admin_pass" {
		t.Fatalf("expected admin_pass match, got %q", got)
	}
	if got := svc.PlantedCredMatch(ctx, "root", "toor"); got != "" {
		t.Fatalf("unexpected match %q", got)
	}
}

func TestReadBodyCaps(t *testing.T) {
	big := strings.Repeat("A", honeypot.UploadReadCapBytes+4096)
	r := httptest.NewRequest("POST", "/wp-admin/async-upload.php", strings.NewReader(big))
	cb := honeypot.ReadBody(r)
	if !cb.Truncated || cb.BytesRead != honeypot.UploadReadCapBytes {
		t.Fatalf("expected truncation at %d, got %d", honeypot.UploadReadCapBytes, cb.BytesRead)
	}
	if len(cb.Sample) > honeypot.BodyCapBytes {
		t.Fatalf("sample exceeds cap: %d", len(cb.Sample))
	}
	if cb.SHA256 == "" {
		t.Fatal("sha256 missing")
	}
}

func TestReadBodyMultipartFilenames(t *testing.T) {
	body := `--boundary
Content-Disposition: form-data; name="file"; filename="shell.php"
Content-Type: application/octet-stream

<?php echo 1; ?>
--boundary--`
	r := httptest.NewRequest("POST", "/administrator/files", strings.NewReader(body))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
	cb := honeypot.ReadBody(r)
	if len(cb.Filenames) != 1 || cb.Filenames[0] != "shell.php" {
		t.Fatalf("filenames not extracted: %+v", cb.Filenames)
	}
}

func TestTarpitDelay(t *testing.T) {
	if honeypot.TarpitDelay(4) != 0 {
		t.Fatal("delay below threshold")
	}
	if honeypot.TarpitDelay(5) == 0 || honeypot.TarpitDelay(60) == 0 {
		t.Fatal("expected delay at tiers")
	}
	if honeypot.TarpitDelay(60) <= honeypot.TarpitDelay(15) {
		t.Fatal("delay should escalate")
	}
}
