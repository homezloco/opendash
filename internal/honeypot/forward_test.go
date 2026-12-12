package honeypot_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/opendash-project/opendash/internal/honeypot"
)

// The forwarder is opt-in telemetry for the rootwatch federation endpoint.
// Load-bearing invariants: unset config = nil forwarder = no-op; configured
// = a strictly-shaped POST on a background worker; ANY failure is swallowed
// so the trap's response path can never depend on rootwatch being up.

type capturedPost struct {
	auth string
	body map[string]any
}

func recordTrapEvent(t *testing.T, svc *honeypot.Service) {
	t.Helper()
	r := httptest.NewRequest("POST", "/wp-login.php?a=1", nil)
	r.Header.Set("User-Agent", "sqlmap/1.7")
	sess, _, err := svc.ResolveSession(context.Background(), r, "203.0.113.9", "sqlmap/1.7", honeypot.SurfaceWordpress)
	if err != nil {
		t.Fatal(err)
	}
	svc.RecordEvent(context.Background(), r, sess, honeypot.EventInput{
		Action: "login", Status: 302,
		Body: map[string]string{"log": "admin"},
		Meta: map[string]any{"planted": false},
	})
}

func TestForwarderDisabledWithoutConfig(t *testing.T) {
	if honeypot.NewForwarder("", "rw_tok", time.Second) != nil {
		t.Fatal("expected nil forwarder without a base URL")
	}
	if honeypot.NewForwarder("https://rw.example.com", "", time.Second) != nil {
		t.Fatal("expected nil forwarder without a token")
	}
	// A service with no forwarder records locally without any forwarding.
	svc, _ := openTestService(t)
	recordTrapEvent(t, svc)
}

func TestForwarderPostsFederationShape(t *testing.T) {
	posts := make(chan capturedPost, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		posts <- capturedPost{auth: r.Header.Get("Authorization"), body: body}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	svc, _ := openTestService(t)
	f := honeypot.NewForwarder(srv.URL+"/", "rw_testtoken", 2*time.Second)
	if f == nil {
		t.Fatal("expected a configured forwarder")
	}
	svc.SetForwarder(f)
	recordTrapEvent(t, svc)

	select {
	case got := <-posts:
		if got.auth != "Bearer rw_testtoken" {
			t.Fatalf("bad auth header %q", got.auth)
		}
		ev := got.body
		if ev["sourceApp"] != "opendash" {
			t.Fatalf("bad sourceApp %v", ev["sourceApp"])
		}
		if ev["path"] != "/wp-login.php" {
			t.Fatalf("bad path %v", ev["path"])
		}
		if ev["ip"] != "203.0.113.9" {
			t.Fatalf("raw IP not forwarded: %v", ev["ip"])
		}
		if ev["ua"] != "sqlmap/1.7" || ev["action"] != "login" {
			t.Fatalf("bad ua/action: %v %v", ev["ua"], ev["action"])
		}
		if ev["method"] != "POST" || ev["query"] != "a=1" || ev["surface"] != "wordpress" {
			t.Fatalf("bad method/query/surface: %v %v %v", ev["method"], ev["query"], ev["surface"])
		}
		if ev["status"] != float64(302) {
			t.Fatalf("bad status %v", ev["status"])
		}
		if _, ok := ev["ts"].(float64); !ok {
			t.Fatal("ts missing or not a number")
		}
		// Strict schema: only documented keys may be sent.
		for k := range ev {
			switch k {
			case "sourceApp", "path", "ip", "ua", "method", "query", "surface",
				"action", "status", "body", "headers", "meta", "ts":
			default:
				t.Fatalf("unexpected key %q would 400 upstream", k)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event never reached the federation endpoint")
	}
}

func TestForwarderNeverBlocksTheTrap(t *testing.T) {
	// Point at a listener that was closed — connects fail instantly-ish, but
	// the trap path must return without waiting regardless.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	dead := srv.URL
	srv.Close()

	svc, _ := openTestService(t)
	svc.SetForwarder(honeypot.NewForwarder(dead, "rw_tok", 3*time.Second))

	start := time.Now()
	recordTrapEvent(t, svc)
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("RecordEvent blocked on forwarding: %v", elapsed)
	}
}
