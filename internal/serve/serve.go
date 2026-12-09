package serve

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/kgsaran/trackfw/internal/config"
)

//go:embed static
var staticFiles embed.FS

// ExposureWarningTemplate is the pinned, byte-identical warning printed by all
// three runtimes (Go, Node.js, Python) whenever --host resolves to a
// non-loopback interface. See docs/cli-parity.md "`trackfw serve` —
// endereço de escuta, `--host` e aviso de exposição" for the parity
// convention this follows.
const ExposureWarningTemplate = "WARNING: trackfw serve is binding to %s:%d — the governance chain (ADRs, REQs, roadmaps) will be readable without authentication by any device that can reach it."

// ExposureWarning formats the pinned warning for the given host:port.
func ExposureWarning(host string, port int) string {
	return fmt.Sprintf(ExposureWarningTemplate, host, port)
}

// IsLoopbackHost reports whether host is a loopback address ("127.0.0.1",
// "::1") or the "localhost" name. Any other value is treated as a network
// exposure and triggers ExposureWarning.
func IsLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// rfc1123Label matches a single DNS label per RFC 1123: alphanumeric + hyphens,
// starting and ending with alphanumeric, 1–63 characters.
var rfc1123Label = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?$`)

// IsValidHost reports whether host is an acceptable --host value.
// Accepts: "localhost", valid IPv4, valid IPv6 literal, RFC-1123 hostname.
// Rejects anything else — in particular strings with shell metacharacters.
// Espelha isValidHost do Node.js e _is_valid_host do Python.
func IsValidHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if net.ParseIP(host) != nil {
		return true
	}
	// RFC 1123 hostname
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !rfc1123Label.MatchString(label) {
			return false
		}
	}
	return true
}

// DisplayURL formats the URL to print and open in the browser for the given
// host:port, following the same convention across all three runtimes (Go,
// Node.js, Python): "localhost" is kept only when host is "localhost" or a
// loopback IPv4 address (127.0.0.0/8), so the common case's output does not
// change; IPv6 hosts get bracket notation (RFC 3986); anything else is
// printed as-is. See docs/cli-parity.md "`trackfw serve` — endereço de
// escuta, `--host` e aviso de exposição" (ML-1B).
//
// The IPv4-vs-IPv6 classification is by *literal syntax* (presence of ":"),
// not by decoded address family — this matches Node's net.isIPv6(host) and
// Python's isinstance(ipaddress.ip_address(host), IPv6Address), both of
// which classify "::ffff:127.0.0.1" as IPv6 despite it embedding an IPv4
// address. Classifying by decoded family (net.IP.To4() != nil, which is
// non-nil even for IPv4-mapped IPv6 literals) would make Go print
// "localhost" for that host while Node/Python bracket it — a 3-way
// divergence in shared, pinned-convention logic. That host is declared
// out of scope (see roadmap Notes: none of the 3 runtimes can bind to it),
// so the divergence was unobservable in practice, but the classification
// still needs to agree so ML-1C's parity gate doesn't trip on it.
func DisplayURL(host string, port int) string {
	if host == "localhost" {
		return fmt.Sprintf("http://localhost:%d", port)
	}
	if strings.Contains(host, ":") {
		// IPv6 literal — always bracket, even when loopback (::1) or an
		// IPv4-mapped form (::ffff:127.0.0.1), so the printed/opened URL
		// matches what actually needs brackets to resolve.
		return fmt.Sprintf("http://[%s]:%d", host, port)
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return fmt.Sprintf("http://localhost:%d", port)
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

// hostGuard returns a middleware that accepts requests only when the Host
// header matches a known-safe host: any IP literal (v4 or v6), "localhost"
// (case-insensitive), or bindHost (case-insensitive). Any other value receives
// 403 with a fixed body ("forbidden host\n"), without echoing the Host value.
//
// This defeats DNS-rebinding attacks: an attacker controls a domain name that
// resolves to 127.0.0.1, but that name is not an IP, not "localhost", and not
// the bind host — every request the rebound page sends returns 403.
//
// The Host header format handled:
//   - "host:port"  — net.SplitHostPort succeeds; IPv6 brackets removed by SplitHostPort.
//   - "host"       — SplitHostPort fails (no port); brackets stripped manually for the
//     rare "[ ::1 ]"-style bare host.
func hostGuard(bindHost string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		host, _, err := net.SplitHostPort(h)
		if err != nil {
			// No port component — strip any IPv6 brackets.
			host = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
		}
		if net.ParseIP(host) != nil ||
			strings.EqualFold(host, "localhost") ||
			strings.EqualFold(host, bindHost) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("forbidden host\n"))
	})
}

// newMux builds and returns the HTTP route table for the trackfw serve board.
// It is extracted from newHandler to allow the test suite to verify that the
// bare mux has no host-filtering of its own (bite arm of TestHostGuard_*).
func newMux(cfg config.ProjectConfig) (http.Handler, error) {
	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return nil, fmt.Errorf("serve: sub FS: %w", err)
	}

	mux := http.NewServeMux()

	// Serve static assets from embed.FS
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	// Index — serve index.html for root path only
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := staticFiles.ReadFile("static/index.html")
		if err != nil {
			http.Error(w, "index.html not found", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})

	// API endpoints
	mux.HandleFunc("/api/board", func(w http.ResponseWriter, r *http.Request) {
		boardHandler(w, r, cfg)
	})
	mux.HandleFunc("/api/chain", func(w http.ResponseWriter, r *http.Request) {
		chainHandler(w, r, cfg)
	})
	mux.HandleFunc("/api/metrics", func(w http.ResponseWriter, r *http.Request) {
		metricsHandler(w, r, cfg)
	})
	mux.HandleFunc("/api/file", func(w http.ResponseWriter, r *http.Request) {
		fileHandler(w, r, cfg)
	})
	mux.HandleFunc("/api/attention", func(w http.ResponseWriter, r *http.Request) {
		attentionHandler(w, r, cfg)
	})

	return mux, nil
}

// newHandler builds the production HTTP handler: the route mux wrapped in hostGuard.
// Extracted from Start to allow unit tests to exercise the same handler the server uses,
// without opening a network listener.
func newHandler(cfg config.ProjectConfig, bindHost string) (http.Handler, error) {
	mux, err := newMux(cfg)
	if err != nil {
		return nil, err
	}
	return hostGuard(bindHost, mux), nil
}

// Start registers HTTP routes and starts the server on the given host:port.
// host defaults to "127.0.0.1" (loopback-only) at the caller (see
// internal/commands/serve.go); an explicit non-loopback host is an opt-in
// exposure and prints ExposureWarning to stderr before listening.
func Start(port int, host string) error {
	cfg := config.Load()
	handler, err := newHandler(cfg, host)
	if err != nil {
		return err
	}

	if !IsLoopbackHost(host) {
		fmt.Fprintln(os.Stderr, ExposureWarning(host, port))
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	// Print only after the listener is actually up — never claim to be
	// listening while the bind is still pending or has failed.
	fmt.Printf("trackfw serve — listening on %s\n", DisplayURL(host, port))
	fmt.Println("Press Ctrl+C to stop.")
	return http.Serve(ln, handler)
}
