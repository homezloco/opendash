// Package honeypot implements deceptive trap surfaces for unauthenticated
// probes. The trap serves believable fake applications (wp-login/wp-admin,
// .env, phpinfo, phpMyAdmin, a generic admin console, credential-bait files)
// and records everything the visitor does in SQLite. Nothing here touches
// real auth, real data, or executes anything: it is theatre plus a ledger.
//
// Ported from the RootWatch honeypot design (server/routes/honeypot.ts +
// server/services/honeypot*.ts) and adapted to OpenDash's Go net/http stack
// and single-administrator model.
//
// HARD invariants:
//   - An authenticated real user NEVER sees the trap (checked by the caller).
//   - Only paths in the explicit matchers in match.go are claimed — no prefix
//     wildcards that could shadow a real route added later.
//   - Attacker-submitted bodies are capped at capture time; uploaded file
//     bytes are never persisted — a bounded text sample, sha256, and filename
//     metadata only.
//   - Trap failures must never break the request path — the caller falls
//     through to the real handlers on any error.
package honeypot

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Surface identifies which fake application a trap path belongs to.
type Surface string

const (
	SurfaceWordpress Surface = "wordpress"
	SurfaceAdmin     Surface = "admin"
	SurfaceSecrets   Surface = "secrets"
)

// SurfaceKind narrows a secrets-surface match to the bait file to serve.
type SurfaceKind string

const (
	KindEnv         SurfaceKind = "env"
	KindPHPInfo     SurfaceKind = "phpinfo"
	KindGit         SurfaceKind = "git"
	KindErrorLog    SurfaceKind = "error_log"
	KindWPConfigSrc SurfaceKind = "wp_config_src"
	KindSecrets403  SurfaceKind = "secrets_403"
	KindActuator    SurfaceKind = "actuator"
	KindESCat       SurfaceKind = "es_cat"
	KindSolr        SurfaceKind = "solr"
	KindNpmrc       SurfaceKind = "npmrc"
	KindPipConf     SurfaceKind = "pipconf"
	KindBackupSQL   SurfaceKind = "backup_sql"
)

// Match is the result of matching a request path against the trap allowlist.
type Match struct {
	Surface Surface
	Kind    SurfaceKind
}

const (
	// SessionCookie correlates a returning scanner across requests.
	SessionCookie = "hp_track"
	// AuthCookie marks a "logged in" trap session so interior pages render.
	AuthCookie = "hp_auth"

	sessionAnonWindow = 24 * time.Hour
	// eventCap bounds recorded events per session AND per client IP so a
	// flooding scanner cannot grow the tables unboundedly.
	eventCap = 500

	// BodyCapBytes is the maximum sample of an attacker body persisted.
	BodyCapBytes = 8 * 1024
	// UploadReadCapBytes bounds how much of any request body is read at all.
	UploadReadCapBytes = 256 * 1024

	headerCaptureMax   = 24
	headerCaptureBytes = 4096
	queryCapBytes      = 2048
)

// Seeds are honeytoken credentials planted only inside honeypot content.
// They are generated per deployment and persisted — if one is ever replayed
// at a fake login, the attacker demonstrably read our bait file. They are
// NOT real credentials and work nowhere.
type Seeds struct {
	WPDbUser     string `json:"wpDbUser"`
	WPDbPass     string `json:"wpDbPass"`
	WPAdminUser  string `json:"wpAdminUser"`
	WPEditorUser string `json:"wpEditorUser"`
	EnvDbPass    string `json:"envDbPass"`
	EnvAWSKey    string `json:"envAwsKey"`
	EnvAWSSecret string `json:"envAwsSecret"`
	AdminUser    string `json:"adminUser"`
	AdminPass    string `json:"adminPass"`
	PMAUser      string `json:"pmaUser"`
	NpmToken     string `json:"npmToken"`
	PipToken     string `json:"pipToken"`
	BackupToken  string `json:"backupToken"`
}

// Session is one correlated trail of probe activity.
type Session struct {
	ID              int64     `json:"id"`
	Token           string    `json:"-"`
	IP              string    `json:"ip"`
	UA              string    `json:"ua,omitempty"`
	Surface         Surface   `json:"surface"`
	EventCount      int       `json:"eventCount"`
	IPEventTotal    int       `json:"ipEventTotal"`
	PlantedCredUsed bool      `json:"plantedCredUsed"`
	FirstSeenAt     time.Time `json:"firstSeenAt"`
	LastSeenAt      time.Time `json:"lastSeenAt"`
}

// Event is a single recorded probe action.
type Event struct {
	ID        int64             `json:"id"`
	SessionID int64             `json:"sessionId"`
	Action    string            `json:"action"`
	Surface   Surface           `json:"surface"`
	Method    string            `json:"method"`
	Path      string            `json:"path"`
	Query     string            `json:"query,omitempty"`
	Status    int               `json:"status,omitempty"`
	Body      string            `json:"body,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Meta      map[string]any    `json:"meta,omitempty"`
	CreatedAt time.Time         `json:"createdAt"`
}

// Service persists trap sessions and events to SQLite.
type Service struct {
	db     *sql.DB
	now    func() time.Time
	seeds  *Seeds
	seedsM sync.Mutex
	// forwarder is the optional federation client (nil = disabled). Set via
	// SetForwarder at startup; read-only afterwards.
	forwarder *Forwarder
}

// New returns a Service backed by the application's SQLite handle.
func New(db *sql.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// SetForwarder attaches the federation forwarder. A nil forwarder (the
// default) disables forwarding entirely.
func (s *Service) SetForwarder(f *Forwarder) {
	s.forwarder = f
}

// --- Honeytokens -------------------------------------------------------------

func randToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// GetSeeds returns this deployment's honeytoken credentials, generating and
// persisting them on first use. Seeds ride the existing dashboard_data
// kind/payload table so no extra bookkeeping table is needed.
func (s *Service) GetSeeds(ctx context.Context) *Seeds {
	s.seedsM.Lock()
	defer s.seedsM.Unlock()
	if s.seeds != nil {
		return s.seeds
	}
	var payload []byte
	var seeds Seeds
	if err := s.db.QueryRowContext(ctx,
		"SELECT payload FROM dashboard_data WHERE kind='honeypot_seeds'").Scan(&payload); err == nil {
		if json.Unmarshal(payload, &seeds) == nil && seeds.WPDbPass != "" && seeds.EnvAWSKey != "" {
			s.seeds = &seeds
			return &seeds
		}
	}
	seeds = Seeds{
		WPDbUser:     "wp_svc_" + randToken(3),
		WPDbPass:     "Wp_" + randToken(12),
		WPAdminUser:  "wpbackup_" + randToken(2),
		WPEditorUser: "content_" + randToken(2),
		EnvDbPass:    "db_" + randToken(14),
		EnvAWSKey:    "AKIA" + strings.ToUpper(randToken(8)),
		EnvAWSSecret: randToken(20),
		AdminUser:    "ops_" + randToken(3),
		AdminPass:    "Ops!" + randToken(10),
		PMAUser:      "pma_" + randToken(3),
		NpmToken:     randToken(18),
		PipToken:     randToken(18),
		BackupToken:  randToken(12),
	}
	if payload, err := json.Marshal(&seeds); err == nil {
		_, _ = s.db.ExecContext(ctx,
			"INSERT OR IGNORE INTO dashboard_data(kind,payload) VALUES('honeypot_seeds',?)", payload)
	}
	s.seeds = &seeds
	return &seeds
}

// PlantedCredMatch returns the planted-credential field an attempt replayed,
// or "" when nothing matched.
func (s *Service) PlantedCredMatch(ctx context.Context, username, password string) string {
	if username == "" && password == "" {
		return ""
	}
	seeds := s.GetSeeds(ctx)
	for user, label := range map[string]string{
		seeds.WPAdminUser:  "wp_admin_user",
		seeds.WPEditorUser: "wp_editor_user",
		seeds.WPDbUser:     "wp_db_user",
		seeds.AdminUser:    "admin_user",
		seeds.PMAUser:      "pma_user",
	} {
		if user != "" && username == user {
			return label
		}
	}
	for pass, label := range map[string]string{
		seeds.WPDbPass:  "wp_db_pass",
		seeds.EnvDbPass: "env_db_pass",
		seeds.AdminPass: "admin_pass",
	} {
		if pass != "" && password == pass {
			return label
		}
	}
	return ""
}

// --- Session correlation -----------------------------------------------------

var tokenRE = regexp.MustCompile(`^hp_[a-f0-9]{16,48}$`)

// IsAuthedSession reports whether the request carries the trap "logged in"
// cookie set after a fake login succeeds.
func IsAuthedSession(r *http.Request) bool {
	c, err := r.Cookie(AuthCookie)
	return err == nil && c.Value == "1"
}

func (s *Service) aggregateIPEventTotal(ctx context.Context, ip string) int {
	var total int
	_ = s.db.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(event_count),0) FROM honeypot_sessions WHERE ip=? AND last_seen_at>=?",
		ip, s.now().Add(-sessionAnonWindow).Unix()).Scan(&total)
	return total
}

func (s *Service) scanSession(row *sql.Row) (*Session, error) {
	var sess Session
	var token, ua sql.NullString
	var first, last int64
	var planted int
	err := row.Scan(&sess.ID, &token, &sess.IP, &ua, &sess.Surface, &sess.EventCount, &planted, &first, &last)
	if err != nil {
		return nil, err
	}
	sess.Token = token.String
	sess.UA = ua.String
	sess.PlantedCredUsed = planted != 0
	sess.FirstSeenAt = time.Unix(first, 0).UTC()
	sess.LastSeenAt = time.Unix(last, 0).UTC()
	return &sess, nil
}

const sessionCols = "id,token,ip,ua,surface,event_count,planted_cred_used,first_seen_at,last_seen_at"

// ResolveSession finds or creates the session this request belongs to.
// A planted cookie wins; cookieless scanners correlate on (ip, ua) within a
// 24h window so their hits still form a timeline. The second return value is
// the token to plant via Set-Cookie ("" when none is needed).
func (s *Service) ResolveSession(ctx context.Context, r *http.Request, ip, ua string, surface Surface) (*Session, string, error) {
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if c, err := r.Cookie(SessionCookie); err == nil && tokenRE.MatchString(c.Value) {
		sess, err := s.scanSession(s.db.QueryRowContext(ctx,
			"SELECT "+sessionCols+" FROM honeypot_sessions WHERE token=?", c.Value))
		if err == nil {
			sess.IPEventTotal = s.aggregateIPEventTotal(ctx, sess.IP)
			return sess, "", nil
		}
	}

	// Anonymous correlation on (ip, ua) within the window.
	var row *sql.Row
	if ua != "" {
		row = s.db.QueryRowContext(ctx,
			"SELECT "+sessionCols+" FROM honeypot_sessions WHERE ip=? AND ua=? AND last_seen_at>=? ORDER BY last_seen_at DESC LIMIT 1",
			ip, ua, s.now().Add(-sessionAnonWindow).Unix())
	} else {
		row = s.db.QueryRowContext(ctx,
			"SELECT "+sessionCols+" FROM honeypot_sessions WHERE ip=? AND ua IS NULL AND last_seen_at>=? ORDER BY last_seen_at DESC LIMIT 1",
			ip, s.now().Add(-sessionAnonWindow).Unix())
	}
	if sess, err := s.scanSession(row); err == nil {
		// Attach a token retroactively so a cookie-replaying client upgrades
		// to token correlation.
		if sess.Token == "" {
			sess.Token = "hp_" + randToken(16)
			_, _ = s.db.ExecContext(ctx, "UPDATE honeypot_sessions SET token=? WHERE id=?", sess.Token, sess.ID)
		}
		sess.IPEventTotal = s.aggregateIPEventTotal(ctx, ip)
		return sess, sess.Token, nil
	}

	token := "hp_" + randToken(16)
	now := s.now()
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO honeypot_sessions(token,ip,ua,surface,event_count,planted_cred_used,first_seen_at,last_seen_at) VALUES(?,?,?,?,0,0,?,?)",
		token, ip, nullString(ua), string(surface), now.Unix(), now.Unix())
	if err != nil {
		return nil, "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, "", err
	}
	sess := &Session{ID: id, Token: token, IP: ip, UA: ua, Surface: surface, FirstSeenAt: now, LastSeenAt: now}
	sess.IPEventTotal = s.aggregateIPEventTotal(ctx, ip)
	return sess, token, nil
}

// --- Event recording ---------------------------------------------------------

// EventInput describes what the probe did on the trap.
type EventInput struct {
	Action string // view | login | upload | submit | download | bait | scan
	Status int
	Body   any
	Meta   map[string]any
}

func serializeBody(body any) string {
	if body == nil {
		return ""
	}
	var raw string
	switch v := body.(type) {
	case string:
		raw = v
	case url.Values:
		raw = v.Encode()
	default:
		b, err := json.Marshal(v)
		if err != nil {
			raw = fmt.Sprint(v)
		} else {
			raw = string(b)
		}
	}
	if len(raw) > BodyCapBytes {
		raw = raw[:BodyCapBytes]
	}
	return raw
}

// CaptureHeaders returns a bounded snapshot of request headers for scanner
// fingerprinting — capped at ~4KB / 24 headers so a hostile request can't
// inflate the row.
func CaptureHeaders(r *http.Request) map[string]string {
	out := map[string]string{}
	size, count := 0, 0
	for name, values := range r.Header {
		if count >= headerCaptureMax || size >= headerCaptureBytes {
			break
		}
		v := strings.Join(values, ", ")
		if len(v) > 512 {
			v = v[:512]
		}
		out[strings.ToLower(name)] = v
		size += len(name) + len(v)
		count++
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RecordEvent writes one probe event and updates the session's counters.
// Recording is capped per session and per client IP; at the cap the event is
// silently dropped (the trap still responds).
func (s *Service) RecordEvent(ctx context.Context, r *http.Request, sess *Session, ev EventInput) {
	if sess == nil || sess.EventCount >= eventCap || sess.IPEventTotal >= eventCap {
		return
	}
	query := r.URL.RawQuery
	if len(query) > queryCapBytes {
		query = query[:queryCapBytes]
	}
	headers, _ := json.Marshal(CaptureHeaders(r))
	var meta []byte
	if len(ev.Meta) > 0 {
		meta, _ = json.Marshal(ev.Meta)
	}
	path := r.URL.Path
	if len(path) > 300 {
		path = path[:300]
	}
	body := serializeBody(ev.Body)
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO honeypot_events(session_id,action,surface,method,path,query,status,body,headers,meta,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)",
		sess.ID, ev.Action, string(sess.Surface), r.Method, path, nullString(query),
		nullInt(ev.Status), nullString(body), nullString(string(headers)), nullString(string(meta)), s.now().Unix())
	// Federation forwarder — non-blocking enqueue; nil/disabled is a no-op.
	// The probe happened regardless of whether the local insert landed, so
	// this runs even when err != nil.
	if f := s.forwarder; f != nil {
		f.enqueue(buildForwardPayload(sess, r, ev, path, query, body, headers, meta))
	}
	if err != nil {
		return
	}
	planted := ev.Meta["planted"] == true
	_, _ = s.db.ExecContext(ctx,
		"UPDATE honeypot_sessions SET last_seen_at=?, event_count=event_count+1, planted_cred_used=MAX(planted_cred_used,?) WHERE id=?",
		s.now().Unix(), boolInt(planted), sess.ID)
	sess.EventCount++
	sess.IPEventTotal++
	if planted {
		sess.PlantedCredUsed = true
	}
}

// --- Raw body capture (uploads / non-form posts) -----------------------------

// CapturedBody is a bounded, metadata-first snapshot of a request body. File
// bytes are never persisted — only a text sample, sha256, byte count, and
// any multipart filename= markers.
type CapturedBody struct {
	BytesRead int
	SHA256    string
	Truncated bool
	Sample    string
	Form      url.Values
	Filenames []string
}

var filenameRE = regexp.MustCompile(`filename="([^"]{1,200})"`)

// ReadBody consumes the request body once with a hard byte cap.
func ReadBody(r *http.Request) *CapturedBody {
	out := &CapturedBody{}
	if r.Body == nil {
		return out
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, UploadReadCapBytes+1))
	if err == nil {
		if int64(len(data)) > UploadReadCapBytes {
			data = data[:UploadReadCapBytes]
			out.Truncated = true
		}
	}
	out.BytesRead = len(data)
	if len(data) > 0 {
		sum := sha256.Sum256(data)
		out.SHA256 = hex.EncodeToString(sum[:])
	}
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	for _, m := range filenameRE.FindAllSubmatch(head, 10) {
		out.Filenames = append(out.Filenames, string(m[1]))
	}
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
		if form, err := url.ParseQuery(string(data)); err == nil {
			out.Form = form
		}
	}
	isText := true
	probe := data
	if len(probe) > 1024 {
		probe = probe[:1024]
	}
	for _, b := range probe {
		if b == 0 {
			isText = false
			break
		}
	}
	if isText {
		sample := data
		if len(sample) > BodyCapBytes {
			sample = sample[:BodyCapBytes]
		}
		out.Sample = string(sample)
	}
	return out
}

// FormValue looks up the first present of several common credential field
// names in a captured urlencoded form.
func FormValue(form url.Values, keys ...string) string {
	for _, k := range keys {
		if v := form.Get(k); v != "" {
			return v
		}
	}
	return ""
}

// --- Read API for the dashboard ----------------------------------------------

// ListSessions returns recent trap sessions, most recent first.
func (s *Service) ListSessions(ctx context.Context, limit int) ([]Session, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+sessionCols+" FROM honeypot_sessions ORDER BY last_seen_at DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var sess Session
		var token, ua sql.NullString
		var first, last int64
		var planted int
		if err := rows.Scan(&sess.ID, &token, &sess.IP, &ua, &sess.Surface, &sess.EventCount, &planted, &first, &last); err != nil {
			return nil, err
		}
		sess.UA = ua.String
		sess.PlantedCredUsed = planted != 0
		sess.FirstSeenAt = time.Unix(first, 0).UTC()
		sess.LastSeenAt = time.Unix(last, 0).UTC()
		out = append(out, sess)
	}
	return out, rows.Err()
}

// ListEvents returns recorded events — for one session when sessionID > 0 —
// most recent first.
func (s *Service) ListEvents(ctx context.Context, sessionID int64, limit int) ([]Event, error) {
	if limit < 1 || limit > 1000 {
		limit = 200
	}
	var rows *sql.Rows
	var err error
	if sessionID > 0 {
		rows, err = s.db.QueryContext(ctx,
			"SELECT id,session_id,action,surface,method,path,query,status,body,headers,meta,created_at FROM honeypot_events WHERE session_id=? ORDER BY id LIMIT ?",
			sessionID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx,
			"SELECT id,session_id,action,surface,method,path,query,status,body,headers,meta,created_at FROM honeypot_events ORDER BY id DESC LIMIT ?",
			limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var ev Event
		var query, body, headers, meta sql.NullString
		var status sql.NullInt64
		var created int64
		if err := rows.Scan(&ev.ID, &ev.SessionID, &ev.Action, &ev.Surface, &ev.Method, &ev.Path, &query, &status, &body, &headers, &meta, &created); err != nil {
			return nil, err
		}
		ev.Query = query.String
		ev.Status = int(status.Int64)
		ev.Body = body.String
		if headers.Valid {
			_ = json.Unmarshal([]byte(headers.String), &ev.Headers)
		}
		if meta.Valid {
			_ = json.Unmarshal([]byte(meta.String), &ev.Meta)
		}
		ev.CreatedAt = time.Unix(created, 0).UTC()
		out = append(out, ev)
	}
	return out, rows.Err()
}

// --- Tarpit ------------------------------------------------------------------
// Progressive response delay for repeat offenders. Delay scales with the
// session's event count: a one-shot crawler never notices, a scripted
// brute-forcer burns real time. Tiers stay under the server's WriteTimeout
// (10s default) so the delay can't trigger a write timeout mid-response.

// TarpitDelay returns how long to stall this request, based on the client
// IP's aggregate event count (UA rotation can't reset the clock).
func TarpitDelay(eventTotal int) time.Duration {
	switch {
	case eventTotal >= 60:
		return 5 * time.Second
	case eventTotal >= 30:
		return 3 * time.Second
	case eventTotal >= 15:
		return 1500 * time.Millisecond
	case eventTotal >= 5:
		return 400 * time.Millisecond
	}
	return 0
}

// --- small helpers -----------------------------------------------------------

func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}

func nullInt(v int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(v), Valid: v != 0}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
