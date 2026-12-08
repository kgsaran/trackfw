package serve

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// chainFileID compresses a lexical path into a form safe for JSON emission.
//
// If the path, converted to forward-slash form, has a home directory as a prefix,
// that prefix is replaced with "~".  The compressed form is "~/relative/to/home".
//
// homes is an ordered slice of home representations to try, typically the result
// of productionHomes().  Comparison is case-insensitive on Windows.
//
// Rules:
//   - Only a bare "/" or empty home is skipped (would match everything).
//   - "/home/ab" does NOT compress "/home/abc/x" — the separator is required.
//   - On Windows, comparison uses strings.EqualFold on the ToSlash forms.
//   - NEVER calls EvalSymlinks on lexicalPath — the path must remain lexical.
func chainFileID(lexicalPath string, homes []string) string {
	p := filepath.ToSlash(lexicalPath)
	for _, h := range homes {
		if h == "" {
			continue
		}
		hSlash := filepath.ToSlash(h)
		// Skip bare root or empty — compressing against "/" matches everything.
		if hSlash == "/" || hSlash == "" {
			continue
		}
		// Normalize: strip trailing slash from home for the exact-equality check,
		// then use a trailing-slash form for the prefix check.
		hNoTrail := strings.TrimSuffix(hSlash, "/")
		hPrefix := hNoTrail + "/"

		if runtime.GOOS == "windows" {
			pl := strings.ToLower(p)
			hl := strings.ToLower(hPrefix)
			hlt := strings.ToLower(hNoTrail)
			if pl == hlt {
				// exact match: path IS the home directory
				return "~"
			}
			if strings.HasPrefix(pl, hl) {
				return "~/" + p[len(hPrefix):]
			}
		} else {
			if p == hNoTrail {
				return "~"
			}
			if strings.HasPrefix(p, hPrefix) {
				return "~/" + p[len(hPrefix):]
			}
		}
	}
	return lexicalPath
}

// productionHomes returns the home directory in up to two forms: os.UserHomeDir()
// and filepath.EvalSymlinks(os.UserHomeDir()).  On macOS, t.TempDir() returns
// /var/... which EvalSymlinks resolves to /private/var/...; comparing against
// only one form would miss paths created via the unresolved symlink.
//
// Called per-request, never cached, so t.Setenv("HOME", ...) takes effect in tests.
func productionHomes() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	homes := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil && real != home {
		homes = append(homes, real)
	}
	return homes
}
