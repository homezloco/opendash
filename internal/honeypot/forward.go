package honeypot

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Federation forwarder — ships each recorded trap event to the rootwatch
// endpoint (POST {base}/api/v1/external-honeypot/events) so every ported
// honeypot rolls up into one cross-app view.
//
// HARD invariants:
//   - Disabled unless BOTH HONEYPOT_FORWARD_URL and HONEYPOT_FORWARD_TOKEN
//     resolve to non-empty values (wired through internal/config). A nil
//     Forwarder is a pure no-op — zero behaviour change.
//   - Fire-and-forget: events are queued onto a bounded channel drained by
//     a single worker goroutine. The request path never waits on a POST, a
//     full queue drops rather than blocks, nothing is retried, and every
//     failure is swallowed — a rootwatch outage/DNS failure/slow response
//     can never break, delay, or 500 a trap response.
//   - The local honeypot_events table remains the source of truth —
//     forwarding is best-effort telemetry only.
//   - The RAW attacker IP is sent; rootwatch hashes it centrally.

const (
	forwardSourceApp    = "opendash"
	forwardEndpointPath = "/api/v1/external-honeypot/events"
	// Rootwatch rate-limits ingest at 120 req/min/token; the worker stays
	// comfortably under it via this fixed-window cap.
	forwardMaxPerMinute = 100
	forwardQueueSize    = 256
	forwardMetaCapBytes = 16 * 1024
)

var forwardActionEnum = map[string]bool{
	"view": true, "login": true, "upload": true, "submit": true,
	"download": true, "bait": true, "scan": true,
}

// Forwarder is a goroutine-safe federation client. The zero/nil value is
// valid and disabled.
type Forwarder struct {
	url     string
	token   string
	timeout time.Duration
	client  *http.Client
	ch      chan []byte

	mu           sync.Mutex
	windowMinute int64
	windowCount  int
}

// NewForwarder returns a running forwarder, or nil when either value is
// empty — the disabled state callers must tolerate.
func NewForwarder(baseURL, token string, timeout time.Duration) *Forwarder {
	if baseURL == "" || token == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	f := &Forwarder{
		url:     strings.TrimRight(baseURL, "/") + forwardEndpointPath,
		token:   token,
		timeout: timeout,
		client:  &http.Client{},
		ch:      make(chan []byte, forwardQueueSize),
	}
	go f.work()
	return f
}

// enqueue offers a serialized event to the worker without blocking. A full
// queue drops the event — local storage already holds it.
func (f *Forwarder) enqueue(payload []byte) {
	if f == nil || len(payload) == 0 {
		return
	}
	select {
	case f.ch <- payload:
	default:
	}
}

func (f *Forwarder) underMinuteCap(now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	minute := now.Unix() / 60
	if minute != f.windowMinute {
		f.windowMinute = minute
		f.windowCount = 0
	}
	if f.windowCount >= forwardMaxPerMinute {
		return false
	}
	f.windowCount++
	return true
}

func (f *Forwarder) work() {
	for payload := range f.ch {
		if !f.underMinuteCap(time.Now()) {
			continue
		}
		f.post(payload)
	}
}

func (f *Forwarder) post(payload []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), f.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.url, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.token)
	res, err := f.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
}

// forwardedEvent is the strict federation schema — unknown keys are
// rejected upstream, so the struct must stay exactly in this shape.
type forwardedEvent struct {
	SourceApp string          `json:"sourceApp"`
	Path      string          `json:"path"`
	IP        string          `json:"ip,omitempty"`
	UA        string          `json:"ua,omitempty"`
	Method    string          `json:"method,omitempty"`
	Query     string          `json:"query,omitempty"`
	Surface   string          `json:"surface,omitempty"`
	Action    string          `json:"action"`
	Status    int             `json:"status,omitempty"`
	Body      string          `json:"body,omitempty"`
	Headers   json.RawMessage `json:"headers,omitempty"`
	Meta      json.RawMessage `json:"meta,omitempty"`
	Ts        int64           `json:"ts"`
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// buildForwardPayload serializes one event for the federation endpoint.
// Returns nil for payloads not worth sending. Values are already capped by
// the local capture path; the strict schema limits are re-applied here so
// a future caller can't 400 the whole batch.
func buildForwardPayload(sess *Session, r *http.Request, ev EventInput, path, query, body string, headersJSON, metaJSON []byte) []byte {
	action := ev.Action
	if !forwardActionEnum[action] {
		action = "scan"
	}
	out := forwardedEvent{
		SourceApp: forwardSourceApp,
		Path:      truncate(path, 1024),
		Action:    action,
		Ts:        time.Now().UnixMilli(),
	}
	if out.Path == "" {
		out.Path = "/"
	}
	if sess != nil && sess.IP != "" {
		out.IP = sess.IP
	}
	if ua := r.Header.Get("User-Agent"); ua != "" {
		out.UA = truncate(ua, 300)
	}
	if r.Method != "" {
		out.Method = truncate(r.Method, 16)
	}
	if query != "" {
		out.Query = truncate(query, 2048)
	}
	if sess != nil && sess.Surface != "" {
		out.Surface = truncate(string(sess.Surface), 64)
	}
	if ev.Status >= 100 && ev.Status <= 599 {
		out.Status = ev.Status
	}
	if body != "" {
		out.Body = truncate(body, BodyCapBytes)
	}
	if len(headersJSON) > 0 && string(headersJSON) != "null" {
		out.Headers = headersJSON
	}
	if len(metaJSON) > 0 && len(metaJSON) <= forwardMetaCapBytes {
		out.Meta = metaJSON
	}
	payload, err := json.Marshal(&out)
	if err != nil {
		return nil
	}
	return payload
}
