package serve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kgsaran/trackfw/internal/config"
)

// newMinimalCfg creates a minimal valid ProjectConfig backed by a t.TempDir().
// All six roadmap state dirs are created so boardHandler returns 200.
func newMinimalCfg(t *testing.T) config.ProjectConfig {
	t.Helper()
	base := t.TempDir()
	for _, d := range []string{"backlog", "analyzing", "wip", "blocked", "done", "abandoned"} {
		if err := os.MkdirAll(filepath.Join(base, "roadmaps", d), 0755); err != nil {
			t.Fatalf("MkdirAll roadmaps/%s: %v", d, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(base, "docs", "adr"), 0755); err != nil {
		t.Fatalf("MkdirAll adr: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(base, "docs", "req"), 0755); err != nil {
		t.Fatalf("MkdirAll req: %v", err)
	}
	return config.ProjectConfig{
		ADRDirs:            []string{filepath.Join(base, "docs", "adr")},
		REQDir:             filepath.Join(base, "docs", "req"),
		RoadmapDir:         filepath.Join(base, "roadmaps"),
		RoadmapNamespacing: config.NamespacingFlat,
	}
}

// TestHostGuard_ForbiddenHostBlocksAllPaths asserts that Host: evil.example:4080 returns 403
// with the exact body "forbidden host\n" on every route: /, /static/app.js, and all five
// /api/* endpoints.
//
// Conclusion: D4 (ADR-2026-12-08) — the hostGuard middleware blocks any request whose Host
// header is not an IP, "localhost", or the bind host, across every path including static assets.
//
// Note on /api/file?path=x — without the guard, fileHandler would itself return 403 with body
// "Forbidden\n" (capital F, no "host"). The body check ("forbidden host\n") is therefore the
// only discriminator on that path: a 403 from the guard has a different body than a 403 from
// the file handler's lexical containment check.
func TestHostGuard_ForbiddenHostBlocksAllPaths(t *testing.T) {
	cfg := newMinimalCfg(t)
	handler, err := newHandler(cfg, "localhost")
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}

	paths := []string{
		"/",
		"/static/app.js",
		"/api/board",
		"/api/chain",
		"/api/file?path=x",
		"/api/metrics",
		"/api/attention",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = "evil.example:4080"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("Host evil.example:4080, path %s: expected 403, got %d", path, rec.Code)
			}
			if body := rec.Body.String(); body != "forbidden host\n" {
				t.Errorf("Host evil.example:4080, path %s: expected body %q, got %q",
					path, "forbidden host\n", body)
			}
		})
	}
}

// TestHostGuard_AllowedHostsReach200OnBoard asserts that localhost:4080, 127.0.0.1:4080,
// [::1]:4080, LOCALHOST:4080 (case-insensitive), and an explicit bindHost all pass the guard
// and get HTTP 200 from /api/board.
//
// Conclusion: D4 (ADR-2026-12-08) — the guard only blocks non-IP, non-localhost, non-bindHost
// names; all legitimate local access patterns continue to work.
func TestHostGuard_AllowedHostsReach200OnBoard(t *testing.T) {
	cfg := newMinimalCfg(t)
	mux, err := newMux(cfg)
	if err != nil {
		t.Fatalf("newMux: %v", err)
	}

	cases := []struct {
		name     string
		bindHost string
		reqHost  string
	}{
		{"localhost:4080", "localhost", "localhost:4080"},
		{"127.0.0.1:4080", "localhost", "127.0.0.1:4080"},
		{"[::1]:4080", "localhost", "[::1]:4080"},
		{"LOCALHOST:4080 (case-insensitive)", "localhost", "LOCALHOST:4080"},
		{"meu-host.lan:4080 as explicit bindHost", "meu-host.lan", "meu-host.lan:4080"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler := hostGuard(c.bindHost, mux)
			req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
			req.Host = c.reqHost
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("Host %q bindHost %q: expected 200, got %d (legitimate access must not be blocked)",
					c.reqHost, c.bindHost, rec.Code)
			}
		})
	}
}

// TestHostGuard_NoPrefixMatch asserts that meu-host.lan.evil.example:4080 receives 403
// when bindHost is "meu-host.lan", and that localhost.evil.example:4080 receives 403
// when bindHost is "localhost".  Both probe that the guard uses exact EqualFold comparison
// and not prefix or substring matching.
//
// Conclusion: D4 (ADR-2026-12-08) — an attacker cannot bypass the guard by prefixing the
// bind host name or "localhost" in a domain they control.
// F5: localhost.evil.example:4080 must be blocked (M2b survivant — HasPrefix("localhost")
// would pass this, EqualFold("localhost") must not).
func TestHostGuard_NoPrefixMatch(t *testing.T) {
	cases := []struct {
		name     string
		bindHost string
		reqHost  string
	}{
		{
			name:     "bindHost-prefix: meu-host.lan.evil.example blocked",
			bindHost: "meu-host.lan",
			reqHost:  "meu-host.lan.evil.example:4080",
		},
		{
			// F5: localhost.evil.example must be blocked; a HasPrefix("localhost") check
			// would incorrectly allow it because the host starts with "localhost".
			name:     "localhost-prefix: localhost.evil.example:4080 blocked",
			bindHost: "localhost",
			reqHost:  "localhost.evil.example:4080",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := newMinimalCfg(t)
			handler, err := newHandler(cfg, c.bindHost)
			if err != nil {
				t.Fatalf("newHandler: %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
			req.Host = c.reqHost
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("Host %q bindHost %q: expected 403, got %d (prefix matching must not occur)",
					c.reqHost, c.bindHost, rec.Code)
			}
		})
	}
}

// TestHostGuard_NoCORSHeaderOnAPIEndpoints asserts that no /api/* endpoint sets
// Access-Control-Allow-Origin when reached through the production handler with a valid host.
//
// Conclusion: D3 (ADR-2026-12-08) — setCORSHeaders has been removed from all five API
// handlers; no request to any /api/* endpoint returns a CORS header.
func TestHostGuard_NoCORSHeaderOnAPIEndpoints(t *testing.T) {
	cfg := newMinimalCfg(t)
	handler, err := newHandler(cfg, "localhost")
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}

	for _, path := range []string{
		"/api/board",
		"/api/chain",
		"/api/file?path=x",
		"/api/metrics",
		"/api/attention",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = "localhost:4080"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("path %s: unexpected Access-Control-Allow-Origin: %q (setCORSHeaders must have been removed)",
					path, got)
			}
		})
	}
}

// TestHostGuard_BiteArm_MuxAloneDoesNotBlockEvilHost asserts that the bare mux (without
// hostGuard) returns HTTP 200 for evil.example:4080 on /api/board.
//
// This is the "before" state. TestHostGuard_ForbiddenHostBlocksAllPaths is the "after".
// If this test ever fails (the bare mux itself returned 403), it would mean the guard logic
// had leaked into the mux — making it untestable in isolation and defeating the layered design.
//
// The bite arm is measured by temporarily reverting newHandler to skip hostGuard:
//
//	func newHandler(cfg config.ProjectConfig, bindHost string) (http.Handler, error) {
//	    return newMux(cfg)         // ← guard removed
//	}
//
// With that edit, TestHostGuard_ForbiddenHostBlocksAllPaths fails on every sub-test because
// the bare mux returns 200 (not 403) for evil.example:4080. See the report for the FAIL output.
//
// Conclusion: D4 (ADR-2026-12-08) — without hostGuard, the serve mux does not validate the
// Host header; DNS rebinding succeeds because evil.example:4080 reaches boardHandler normally.
func TestHostGuard_BiteArm_MuxAloneDoesNotBlockEvilHost(t *testing.T) {
	cfg := newMinimalCfg(t)
	mux, err := newMux(cfg)
	if err != nil {
		t.Fatalf("newMux: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/board", nil)
	req.Host = "evil.example:4080"
	rec := httptest.NewRecorder()
	// No hostGuard — the mux serves the request unconditionally.
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("bite arm: bare mux must return 200 for evil.example:4080 (guard must not be baked into the mux); got %d",
			rec.Code)
	}
}
