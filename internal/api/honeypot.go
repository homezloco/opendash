package api

// Honeypot trap — serves fake vulnerable surfaces (wp-login/wp-admin, .env,
// phpinfo, phpMyAdmin, a generic admin console, credential-bait files) for
// unauthenticated probes and records everything they do in SQLite. Wrapped
// around the SPA/static catch-all so only its explicit path allowlist is
// claimed — never a wildcard that could shadow a real route.
//
// HARD invariants (ported from the RootWatch honeypot):
//   - An authenticated real user NEVER sees the trap.
//   - Nothing here executes, reads real data, or authenticates for real.
//     "Log in" always succeeds; uploads are metadata-only.
//   - A trap failure falls through to the real handlers — it must never
//     500 the app.

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/opendash-project/opendash/internal/honeypot"
)

var (
	// wp-content plugin/theme fingerprint targets — charset-constrained
	// slugs echoed back only inside inert text content.
	reWPContentFile = regexp.MustCompile(`(?:^|/)wp-content/(plugins|themes)/([\w][\w.-]{0,80})/([\w.~/-]{1,200})$`)
	reReadmeFile    = regexp.MustCompile(`(?i)^(readme|changelog)\.(txt|md)$`)
)

const (
	trapLimit     = 120
	trapWindow    = 5 * time.Minute
	trapMaxIPKeys = 20_000
)

// trapLimiter bounds trap-path work per client IP — without it a scripted
// flood could turn every fake response into a SQLite write.
type trapLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempt
	now      func() time.Time
}

func newTrapLimiter() *trapLimiter {
	return &trapLimiter{attempts: make(map[string]loginAttempt), now: time.Now}
}

func (l *trapLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.attempts) >= trapMaxIPKeys {
		for candidate, attempt := range l.attempts {
			if !now.Before(attempt.reset) {
				delete(l.attempts, candidate)
			}
		}
		if _, exists := l.attempts[key]; !exists && len(l.attempts) >= trapMaxIPKeys {
			return false
		}
	}
	attempt := l.attempts[key]
	if !now.Before(attempt.reset) {
		attempt = loginAttempt{reset: now.Add(trapWindow)}
	}
	if attempt.count >= trapLimit {
		return false
	}
	attempt.count++
	l.attempts[key] = attempt
	return true
}

// ConfigureHoneypot installs the trap service. A nil service disables the
// trap entirely (the wrapper then passes everything through).
func (h *Handlers) ConfigureHoneypot(service *honeypot.Service) {
	h.honeypot = service
	h.honeypotLimiter = newTrapLimiter()
}

// trapOrStatic claims trap paths before the SPA/static catch-all. Every
// non-matching request (and every authenticated user) falls straight through.
func (h *Handlers) trapOrStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.honeypot == nil {
			next.ServeHTTP(w, r)
			return
		}
		// Defense in depth: never claim real API space even if a trap
		// matcher is added under it later.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		// Real authenticated users never see the trap.
		if h.authEnabled && h.auth != nil {
			if _, err := h.currentSession(r); err == nil {
				next.ServeHTTP(w, r)
				return
			}
		}
		match := honeypot.MatchPath(r.URL.Path)
		if match == nil {
			next.ServeHTTP(w, r)
			return
		}
		ip := h.clientIP(r)
		if h.honeypotLimiter != nil && !h.honeypotLimiter.allow(ip) {
			w.Header().Set("Retry-After", strconv.Itoa(int(trapWindow.Seconds())))
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("Too many requests, please try again later\n"))
			return
		}
		if err := h.serveTrap(w, r, match, ip); err != nil {
			slog.Warn("honeypot trap failed; passing through",
				"error", err, "path", r.URL.Path, "request_id", requestIDFromContext(r.Context()))
			next.ServeHTTP(w, r)
		}
	})
}

// trapCtx carries per-request trap state.
type trapCtx struct {
	h     *Handlers
	w     http.ResponseWriter
	r     *http.Request
	sess  *honeypot.Session
	token string
	seeds *honeypot.Seeds
}

func (h *Handlers) serveTrap(w http.ResponseWriter, r *http.Request, match *honeypot.Match, ip string) error {
	ctx := r.Context()
	sess, token, err := h.honeypot.ResolveSession(ctx, r, ip, r.Header.Get("User-Agent"), match.Surface)
	if err != nil {
		return err
	}
	// Tarpit: repeat offenders wait progressively longer per request.
	if sess != nil {
		if delay := honeypot.TarpitDelay(sess.IPEventTotal); delay > 0 {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil
			}
		}
	}
	t := &trapCtx{h: h, w: w, r: r, sess: sess, token: token, seeds: h.honeypot.GetSeeds(ctx)}
	switch match.Surface {
	case honeypot.SurfaceSecrets:
		t.handleSecrets(match.Kind)
	case honeypot.SurfaceWordpress:
		t.handleWordpress()
	default:
		t.handleAdmin()
	}
	return nil
}

func (t *trapCtx) setCookies(authed bool) {
	if t.token != "" {
		t.w.Header().Add("Set-Cookie", honeypot.SessionCookie+"="+t.token+"; Path=/; HttpOnly; SameSite=Lax")
	}
	if authed {
		t.w.Header().Add("Set-Cookie", honeypot.AuthCookie+"=1; Path=/; HttpOnly; SameSite=Lax")
	}
}

func (t *trapCtx) record(action string, status int, body any, meta map[string]any) {
	t.h.honeypot.RecordEvent(t.r.Context(), t.r, t.sess, honeypot.EventInput{
		Action: action, Status: status, Body: body, Meta: meta,
	})
}

// sendHTML writes an HTML trap page. php controls whether the deceptive
// X-Powered-By header is attached — the real server sends no such header.
func (t *trapCtx) sendHTML(html string, status int, php bool) {
	if php {
		t.w.Header().Set("X-Powered-By", "PHP/8.2.15")
	}
	t.w.Header().Set("Cache-Control", "no-store")
	t.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	t.w.WriteHeader(status)
	_, _ = t.w.Write([]byte(html))
}

func (t *trapCtx) sendText(body string, status int, contentType string) {
	t.w.Header().Set("Cache-Control", "no-store")
	t.w.Header().Set("Content-Type", contentType)
	t.w.WriteHeader(status)
	_, _ = t.w.Write([]byte(body))
}

// safeRedirectTarget restricts post-login redirects to same-origin paths —
// no open redirects.
func safeRedirectTarget(raw, fallback string) string {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw
	}
	return fallback
}

func (t *trapCtx) redirect(target string) {
	t.w.Header().Set("Location", target)
	t.w.WriteHeader(http.StatusFound)
}

// wantsRawBody reports whether the body is neither JSON nor urlencoded —
// uploads and scanner payloads we capture as bounded samples.
func wantsRawBody(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	ct := r.Header.Get("Content-Type")
	return !strings.Contains(ct, "application/json") &&
		!strings.Contains(ct, "application/x-www-form-urlencoded")
}

// credentialsFromBody extracts the submitted username/password from a
// credentialsFromBody extracts the submitted username/password from a
// captured urlencoded form or a JSON object for honeytoken matching.
func credentialsFromBody(cb *honeypot.CapturedBody, userKeys, passKeys []string) (string, string) {
	if cb.Form != nil {
		return honeypot.FormValue(cb.Form, userKeys...), honeypot.FormValue(cb.Form, passKeys...)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(cb.Sample), &obj); err != nil {
		return "", ""
	}
	pick := func(keys []string) string {
		for _, k := range keys {
			if v, ok := obj[k].(string); ok && v != "" {
				return v
			}
		}
		return ""
	}
	return pick(userKeys), pick(passKeys)
}

func (t *trapCtx) recordedBody(cb *honeypot.CapturedBody) any {
	if cb.Form != nil {
		return cb.Form
	}
	if cb.Sample != "" {
		return cb.Sample
	}
	return nil
}

// --- WordPress ---------------------------------------------------------------

func (t *trapCtx) handleWordpress() {
	r := t.r
	path := strings.ToLower(r.URL.Path)
	class := honeypot.ClassifyWPPath(path)

	if class == honeypot.WPClassXMLRPC {
		// Attackers POST raw XML — content-type varies; capture whatever came.
		captured := honeypot.ReadBody(r)
		t.record("submit", http.StatusOK, t.recordedBody(captured), map[string]any{"xmlrpc": true})
		t.setCookies(false)
		t.sendText(honeypot.XMLRPCResponse(captured.Sample), http.StatusOK, "application/xml; charset=utf-8")
		return
	}

	if class == honeypot.WPClassWPJSON {
		t.record("view", http.StatusOK, nil, nil)
		t.setCookies(false)
		if strings.Contains(path, "/wp/v2/users") {
			t.sendText(honeypot.WPJSONUsers(t.seeds), http.StatusOK, "application/json; charset=utf-8")
			return
		}
		t.sendText(`{"name":"WP Site","description":"Just another WordPress site","url":"https://example.com","gmt_offset":"0"}`,
			http.StatusOK, "application/json; charset=utf-8")
		return
	}

	if class == honeypot.WPClassLogin {
		t.handleWPLogin()
		return
	}

	// admin-ajax.php is THE auth-bypass surface — real WP exposes it without
	// a session, so the trap must too. Unknown actions die with `0` exactly
	// like wp-admin/admin-ajax.php; heartbeat returns a plausible JSON.
	if strings.HasSuffix(path, "admin-ajax.php") {
		captured := honeypot.ReadBody(r)
		action := ""
		if captured.Form != nil {
			action = captured.Form.Get("action")
		}
		if action == "" {
			action = r.URL.Query().Get("action")
		}
		t.record("submit", http.StatusOK, t.recordedBody(captured), map[string]any{"ajaxAction": action})
		t.setCookies(false)
		if action == "heartbeat" {
			t.sendText(`{"success":true,"wp-auth-check":true}`, http.StatusOK, "application/json; charset=utf-8")
		} else {
			t.sendText("0", http.StatusOK, "text/plain; charset=utf-8")
		}
		return
	}

	if class == honeypot.WPClassAdmin {
		// Real WordPress redirects unauthenticated /wp-admin to wp-login.php.
		if !honeypot.IsAuthedSession(r) {
			t.record("scan", http.StatusFound, nil, map[string]any{"unauthenticated": true})
			t.setCookies(false)
			t.redirect("/wp-login.php?redirect_to=" + url.QueryEscape(r.URL.RequestURI()))
			return
		}
		if wantsRawBody(r) {
			captured := honeypot.ReadBody(r)
			t.record("upload", http.StatusFound, captured.Sample, map[string]any{
				"filenames":   captured.Filenames,
				"bytesRead":   captured.BytesRead,
				"sha256":      captured.SHA256,
				"truncated":   captured.Truncated,
				"contentType": r.Header.Get("Content-Type"),
			})
			t.setCookies(true)
			t.redirect("/wp-admin/upload.php")
			return
		}
		if r.Method == http.MethodPost {
			captured := honeypot.ReadBody(r)
			t.record("submit", http.StatusFound, t.recordedBody(captured), nil)
			t.setCookies(true)
			back := "/wp-admin/"
			if ref := r.Header.Get("Referer"); ref != "" {
				if u, err := url.Parse(ref); err == nil && u.Path != "" {
					back = u.Path
				}
			}
			t.redirect(safeRedirectTarget(back, "/wp-admin/"))
			return
		}
		t.record("view", http.StatusOK, nil, nil)
		t.setCookies(true)
		t.sendHTML(honeypot.WPAdminPage(path, t.seeds), http.StatusOK, true)
		return
	}

	// Fingerprint bait before the bare 404 — exploit scanners version-check
	// plugins/themes via readme.txt/changelog.txt/style.css and hit plugin
	// .php endpoints directly. Slugs are charset-constrained and echoed back
	// inertly (readme/style text, never HTML).
	if strings.HasSuffix(path, "/readme.html") || path == "/readme.html" {
		t.record("bait", http.StatusOK, nil, nil)
		t.setCookies(false)
		t.sendHTML(honeypot.WPReadmeHTML(), http.StatusOK, true)
		return
	}
	if strings.HasSuffix(path, "/license.txt") || path == "/license.txt" {
		t.record("bait", http.StatusOK, nil, nil)
		t.setCookies(false)
		t.sendText(honeypot.WPLicenseTxt(), http.StatusOK, "text/plain; charset=utf-8")
		return
	}
	if fp := reWPContentFile.FindStringSubmatch(path); fp != nil {
		kind, slug := fp[1], fp[2]
		file := fp[3]
		if idx := strings.LastIndex(file, "/"); idx >= 0 {
			file = file[idx+1:]
		}
		var baitBody, baitType string
		switch {
		case kind == "plugins" && reReadmeFile.MatchString(file):
			baitBody, baitType = honeypot.PluginReadme(slug), "text/plain; charset=utf-8"
		case kind == "themes" && file == "style.css":
			baitBody, baitType = honeypot.ThemeStyle(slug), "text/css; charset=utf-8"
		case strings.HasSuffix(file, ".php"):
			baitBody, baitType = honeypot.PluginEndpointJSON(slug), "application/json; charset=utf-8"
		}
		if baitBody != "" {
			t.record("bait", http.StatusOK, nil, map[string]any{"fingerprint": kind + "/" + slug + "/" + file})
			t.setCookies(false)
			t.sendText(baitBody, http.StatusOK, baitType)
			return
		}
		// Unknown file type under a plugin/theme dir — falls to the bare 404.
	}

	// wp-content / wp-includes / misc wp-*.php — fingerprint probes get a
	// plausible bare 404, still recorded.
	t.record("scan", http.StatusNotFound, nil, nil)
	t.setCookies(false)
	t.sendText("Not Found\n", http.StatusNotFound, "text/plain; charset=utf-8")
}

func (t *trapCtx) handleWPLogin() {
	r := t.r
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		t.record("view", http.StatusOK, nil, nil)
		if t.token != "" {
			t.w.Header().Add("Set-Cookie", honeypot.SessionCookie+"="+t.token+"; Path=/; HttpOnly; SameSite=Lax")
		}
		t.w.Header().Add("Set-Cookie", "wordpress_test_cookie=WP%20Cookie%20check; path=/")
		t.sendHTML(honeypot.WPLoginPage(""), http.StatusOK, true)
		return
	}
	captured := honeypot.ReadBody(r)
	username, password := credentialsFromBody(captured, []string{"log"}, []string{"pwd"})
	planted := t.h.honeypot.PlantedCredMatch(r.Context(), username, password)
	meta := map[string]any{"username": username}
	if planted != "" {
		meta["planted"] = true
		meta["plantedField"] = planted
	}
	redirectTo := "/wp-admin/"
	if captured.Form != nil {
		redirectTo = safeRedirectTarget(captured.Form.Get("redirect_to"), "/wp-admin/")
	}
	t.record("login", http.StatusFound, t.recordedBody(captured), meta)
	t.setCookies(true)
	t.redirect(redirectTo)
}

// --- Secrets / files ---------------------------------------------------------

func (t *trapCtx) handleSecrets(kind honeypot.SurfaceKind) {
	path := strings.ToLower(t.r.URL.Path)
	status := http.StatusOK
	finish := func(body string, contentType string) {
		t.record("bait", status, nil, nil)
		t.setCookies(false)
		t.w.Header().Set("Cache-Control", "no-store")
		if kind == honeypot.KindBackupSQL {
			t.w.Header().Set("Content-Disposition", `attachment; filename="backup.sql"`)
		}
		t.sendText(body, status, contentType)
	}

	switch kind {
	case honeypot.KindEnv:
		finish(honeypot.EnvFile(t.seeds), "text/plain; charset=utf-8")
	case honeypot.KindNpmrc:
		finish(honeypot.NpmrcFile(t.seeds), "text/plain; charset=utf-8")
	case honeypot.KindPipConf:
		finish(honeypot.PipConfFile(t.seeds), "text/plain; charset=utf-8")
	case honeypot.KindBackupSQL:
		finish(honeypot.BackupSQLFile(t.seeds), "application/sql")
	case honeypot.KindGit:
		if strings.HasSuffix(path, "/head") {
			finish("ref: refs/heads/main\n", "text/plain; charset=utf-8")
		} else {
			finish(honeypot.GitConfigFile(), "text/plain; charset=utf-8")
		}
	case honeypot.KindPHPInfo:
		t.record("bait", status, nil, nil)
		t.setCookies(false)
		t.sendHTML(honeypot.PHPInfoPage(), http.StatusOK, true)
	case honeypot.KindErrorLog:
		finish(honeypot.ErrorLogFile(), "text/plain; charset=utf-8")
	case honeypot.KindWPConfigSrc:
		finish(honeypot.WPConfigSource(t.seeds), "text/plain; charset=utf-8")
	case honeypot.KindActuator:
		switch {
		case strings.Contains(path, "/env"):
			finish(`{"activeProfiles":["prod"],"propertySources":[{"name":"applicationConfig","properties":{"spring.datasource.url":"jdbc:mysql://127.0.0.1:3306/app_production","spring.datasource.username":"`+t.seeds.WPDbUser+`","spring.datasource.password":"`+t.seeds.EnvDbPass+`"}},{"name":"systemEnvironment","properties":{"AWS_ACCESS_KEY_ID":"`+t.seeds.EnvAWSKey+`","AWS_SECRET_ACCESS_KEY":"`+t.seeds.EnvAWSSecret+`"}}]}`,
				"application/json; charset=utf-8")
		case path == "/actuator" || path == "/actuator/":
			finish(`{"_links":{"self":{"href":"/actuator"},"health":{"href":"/actuator/health"},"env":{"href":"/actuator/env"},"metrics":{"href":"/actuator/metrics"}}}`,
				"application/json; charset=utf-8")
		default:
			finish(`{"status":"UP"}`, "application/json; charset=utf-8")
		}
	case honeypot.KindESCat:
		finish("health status index        pri rep docs.count store.size\nyellow open   app-logs       5   1      48210      38.2mb\nyellow open   users          1   1       1204       1.1mb\n",
			"text/plain; charset=utf-8")
	case honeypot.KindSolr:
		finish(`{"responseHeader":{"status":0},"core":"app_prod","lucene":{"solr-spec-version":"9.5.0"}}`,
			"application/json; charset=utf-8")
	default: // KindSecrets403 and anything unrecognised
		status = http.StatusForbidden
		t.record("bait", status, nil, nil)
		t.setCookies(false)
		t.sendHTML(`<html><head><title>403 Forbidden</title></head><body><center><h1>403 Forbidden</h1></center><hr><center>nginx/1.24.0</center></body></html>`,
			status, false)
	}
}

// --- Generic admin console (includes the phpMyAdmin family) -------------------

var adminLoginPaths = map[string]bool{
	"/administrator": true, "/administrator/": true,
	"/admin/config": true, "/admin/setup": true, "/admin/login": true,
	"/debug":      true,
	"/phpmyadmin": true, "/phpmyadmin/": true, "/phpmyadmin/index.php": true,
	"/adminer.php": true, "/pma": true, "/myadmin": true, "/websql": true,
	"/dbadmin": true, "/sqladmin": true,
}

func isPMAPath(path string) bool {
	for _, prefix := range []string{"/phpmyadmin", "/pma", "/myadmin", "/adminer", "/dbadmin", "/sqladmin", "/websql"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (t *trapCtx) handleAdmin() {
	r := t.r
	path := strings.ToLower(r.URL.Path)

	if isPMAPath(path) {
		if r.Method == http.MethodPost {
			captured := honeypot.ReadBody(r)
			username, password := credentialsFromBody(captured,
				[]string{"pma_username", "username"}, []string{"pma_password", "password"})
			planted := t.h.honeypot.PlantedCredMatch(r.Context(), username, password)
			meta := map[string]any{"username": username, "tool": "phpmyadmin"}
			if planted != "" {
				meta["planted"] = true
				meta["plantedField"] = planted
			}
			t.record("login", http.StatusFound, t.recordedBody(captured), meta)
			t.setCookies(true)
			t.redirect("/phpmyadmin/index.php")
			return
		}
		if honeypot.IsAuthedSession(r) {
			t.record("view", http.StatusOK, nil, map[string]any{"tool": "phpmyadmin"})
			t.setCookies(true)
			t.sendHTML(honeypot.PMAMainPage(t.seeds), http.StatusOK, true)
			return
		}
		t.record("view", http.StatusOK, nil, map[string]any{"tool": "phpmyadmin"})
		t.setCookies(false)
		t.sendHTML(honeypot.PMALoginPage(""), http.StatusOK, true)
		return
	}

	// Generic admin console: login wall on the entry paths; interior pages
	// (users/files/database/settings/logs) require the post-login cookie —
	// matching how a real panel behaves.
	if adminLoginPaths[path] || (!honeypot.IsAuthedSession(r) && r.Method == http.MethodGet) {
		if r.Method == http.MethodPost {
			captured := honeypot.ReadBody(r)
			username, password := credentialsFromBody(captured,
				[]string{"username", "user", "log"}, []string{"password", "pass", "pwd"})
			planted := t.h.honeypot.PlantedCredMatch(r.Context(), username, password)
			meta := map[string]any{"username": username}
			if planted != "" {
				meta["planted"] = true
				meta["plantedField"] = planted
			}
			t.record("login", http.StatusFound, t.recordedBody(captured), meta)
			t.setCookies(true)
			t.redirect("/administrator/")
			return
		}
		t.record("view", http.StatusOK, nil, nil)
		t.setCookies(false)
		t.sendHTML(honeypot.AdminLoginPage(""), http.StatusOK, false)
		return
	}

	if !honeypot.IsAuthedSession(r) {
		t.record("scan", http.StatusFound, nil, map[string]any{"unauthenticated": true})
		t.setCookies(false)
		t.redirect("/administrator")
		return
	}

	if wantsRawBody(r) {
		captured := honeypot.ReadBody(r)
		t.record("upload", http.StatusFound, captured.Sample, map[string]any{
			"filenames":   captured.Filenames,
			"bytesRead":   captured.BytesRead,
			"sha256":      captured.SHA256,
			"truncated":   captured.Truncated,
			"contentType": r.Header.Get("Content-Type"),
		})
		t.setCookies(true)
		t.redirect("/administrator/files")
		return
	}

	if r.Method == http.MethodPost {
		captured := honeypot.ReadBody(r)
		t.record("submit", http.StatusFound, t.recordedBody(captured), nil)
		t.setCookies(true)
		t.redirect(path)
		return
	}

	t.record("view", http.StatusOK, nil, nil)
	t.setCookies(true)
	t.sendHTML(honeypot.AdminPage(path, t.seeds), http.StatusOK, false)
}

// --- Read API (authenticated admin) ------------------------------------------

// HoneypotSessions lists recent trap sessions for the dashboard.
func (h *Handlers) HoneypotSessions(w http.ResponseWriter, r *http.Request) {
	if h.honeypot == nil {
		RespondError(w, http.StatusNotFound, "not_found", "resource not found")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	sessions, err := h.honeypot.ListSessions(r.Context(), limit)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "store_error", "unable to list honeypot sessions")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

// HoneypotEvents lists recorded probe events — for one session when the
// {id} route value or ?session= query is present.
func (h *Handlers) HoneypotEvents(w http.ResponseWriter, r *http.Request) {
	if h.honeypot == nil {
		RespondError(w, http.StatusNotFound, "not_found", "resource not found")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var sessionID int64
	if raw := r.PathValue("id"); raw != "" {
		sessionID, _ = strconv.ParseInt(raw, 10, 64)
	} else {
		sessionID, _ = strconv.ParseInt(r.URL.Query().Get("session"), 10, 64)
	}
	events, err := h.honeypot.ListEvents(r.Context(), sessionID, limit)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "store_error", "unable to list honeypot events")
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{"events": events})
}
