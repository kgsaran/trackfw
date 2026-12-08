package serve

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kgsaran/trackfw/internal/homedir"
)

// clientFileID compresses a lexical path into a form safe for JSON emission and
// for client-facing id fields (/api/chain nodes/edges and /api/file tilde ids).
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
func clientFileID(lexicalPath string, homes []string) string {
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

// osUserHomeDir is a seam for testing on macOS/Linux, where both homedir.Dir()
// and os.UserHomeDir() read $HOME and therefore always agree.  Tests can
// override this variable to simulate the Windows divergence (HOME ≠ USERPROFILE).
//
// In production this is always os.UserHomeDir and must not be changed.
var osUserHomeDir = os.UserHomeDir

// productionHomes returns the home directory in up to four forms, deduped:
//
//  1. homedir.Dir() — reads $HOME first, then os.UserHomeDir(); matches what
//     config.ExpandPath uses, so ~/... paths written by the user resolve correctly.
//  2. EvalSymlinks(homedir.Dir()) — macOS /var vs /private/var disambiguation.
//  3. osUserHomeDir() — on Windows reads %USERPROFILE% when $HOME is not set;
//     on Unix identical to homedir.Dir().
//  4. EvalSymlinks(osUserHomeDir()) — symlink form of USERPROFILE on Windows.
//
// Using homedir.Dir() first ensures that a path produced by config.ExpandPath
// (which also calls homedir.Dir()) is always matched, regardless of whether
// $HOME and %USERPROFILE% differ (Git Bash on Windows).
//
// Called per-request, never cached, so t.Setenv("HOME", ...) takes effect.
// homedir.Dir() reads the env on every call (no cache).
func productionHomes() []string {
	seen := make(map[string]bool)
	var homes []string
	addIfNew := func(h string) {
		if h == "" || seen[h] {
			return
		}
		seen[h] = true
		homes = append(homes, h)
	}

	// Source 1 & 2: homedir.Dir() (same as config.ExpandPath) + its EvalSymlinks form.
	if h, err := homedir.Dir(); err == nil && h != "" {
		addIfNew(h)
		if real, err := filepath.EvalSymlinks(h); err == nil {
			addIfNew(real)
		}
	}

	// Source 3 & 4: os.UserHomeDir() (reads USERPROFILE on Windows) + its EvalSymlinks form.
	if h, err := osUserHomeDir(); err == nil && h != "" {
		addIfNew(h)
		if real, err := filepath.EvalSymlinks(h); err == nil {
			addIfNew(real)
		}
	}

	if len(homes) == 0 {
		return nil
	}
	return homes
}
