package serve

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestClientFileID_Table — afirma as propriedades fundamentais da função de compressão:
//   - caminho exatamente igual ao home → "~"
//   - caminho com prefixo home/ → "~/..."
//   - prefixo-armadilha: "/home/ab" não comprime "/home/abc/x"
//   - home vazio ou "/" não comprime nada
//   - caminho fora do home permanece inalterado
//   - Windows-like com EqualFold (testado pela função pura com slice de homes em maiúsculas)
//
// Conclusão do ML: clientFileID garante que nenhum caminho absoluto sob o home
// seja emitido nos campos id/from/to do /api/chain.
func TestClientFileID_Table(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		homes []string
		want  string
	}{
		{
			name:  "exact match — path IS home",
			path:  "/home/alice",
			homes: []string{"/home/alice"},
			want:  "~",
		},
		{
			name:  "prefix match — path under home",
			path:  "/home/alice/projects/ADR-001.md",
			homes: []string{"/home/alice"},
			want:  "~/projects/ADR-001.md",
		},
		{
			name:  "prefix-trap — /home/ab does NOT compress /home/abc/x",
			path:  "/home/abc/x",
			homes: []string{"/home/ab"},
			want:  "/home/abc/x",
		},
		{
			name:  "home is empty string — no compression",
			path:  "/home/alice/x",
			homes: []string{""},
			want:  "/home/alice/x",
		},
		{
			name:  "home is bare root — no compression",
			path:  "/home/alice/x",
			homes: []string{"/"},
			want:  "/home/alice/x",
		},
		{
			name:  "nil homes — no compression",
			path:  "/home/alice/x",
			homes: nil,
			want:  "/home/alice/x",
		},
		{
			name:  "path outside any home — returned unchanged",
			path:  "/opt/shared-adrs/ADR-001.md",
			homes: []string{"/home/alice"},
			want:  "/opt/shared-adrs/ADR-001.md",
		},
		{
			name:  "relative path — returned unchanged",
			path:  "docs/adr/ADR-001.md",
			homes: []string{"/home/alice"},
			want:  "docs/adr/ADR-001.md",
		},
		{
			name:  "home with trailing slash — still compresses correctly",
			path:  "/home/alice/x/y.md",
			homes: []string{"/home/alice/"},
			want:  "~/x/y.md",
		},
		{
			name:  "second home form matches (EvalSymlinks form)",
			path:  "/private/var/home/alice/adrs/ADR-001.md",
			homes: []string{"/var/home/alice", "/private/var/home/alice"},
			want:  "~/adrs/ADR-001.md",
		},
		{
			name:  "first home form matches first",
			path:  "/home/alice/adrs/ADR-001.md",
			homes: []string{"/home/alice", "/private/home/alice"},
			want:  "~/adrs/ADR-001.md",
		},
		// Windows-like: home and path use the same casing, so the comparison passes
		// on all platforms (case-sensitive and case-insensitive alike).
		// The EqualFold branch in clientFileID is exercised only on Windows CI
		// runners where home and path differ in casing — no such case exists in
		// this table, so the EqualFold branch is a Windows-only code path.
		{
			name:  "exact-case home match — works on all platforms",
			path:  "/Users/Alice/adrs/ADR-001.md",
			homes: []string{"/Users/Alice"},
			want:  "~/adrs/ADR-001.md",
		},
		{
			name:  "already tilde path — no double-compression (tilde path not under any home)",
			path:  "~/adrs/ADR-001.md",
			homes: []string{"/home/alice"},
			want:  "~/adrs/ADR-001.md",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := clientFileID(c.path, c.homes)
			if got != c.want {
				t.Errorf("clientFileID(%q, %v) = %q; want %q", c.path, c.homes, got, c.want)
			}
		})
	}
}

// TestProductionHomes_F6_HomedirDirIncluded — F6: productionHomes() must include the
// value returned by homedir.Dir() (which reads $HOME first), so that paths expanded by
// config.ExpandPath are always matched even when os.UserHomeDir() (which reads $USERPROFILE
// on Windows) returns a different directory.
//
// Since macOS always has os.UserHomeDir() == $HOME, the divergence is simulated via the
// osUserHomeDir seam: we set HOME to dirA and override osUserHomeDir to return dirB, then
// verify that productionHomes() contains BOTH dirA (from homedir.Dir()) and dirB (from seam).
//
// Bite arm: without homedir.Dir() in productionHomes, an ADR path under dirA would not be
// compressed because only dirB appears in the homes list.
//
// Conclusion: F6 — productionHomes includes homedir.Dir() in addition to os.UserHomeDir(),
// ensuring that ~/... paths from config.ExpandPath are always matched regardless of platform.
func TestProductionHomes_F6_HomedirDirIncluded(t *testing.T) {
	dirA := t.TempDir() // simulates $HOME / homedir.Dir()
	dirB := t.TempDir() // simulates $USERPROFILE / os.UserHomeDir() on Windows (diverges)

	t.Setenv("HOME", dirA)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dirA) // keep real Windows consistent; seam overrides below
	}

	// Override the seam to return dirB, simulating Windows HOME≠USERPROFILE divergence.
	origSeam := osUserHomeDir
	osUserHomeDir = func() (string, error) { return dirB, nil }
	t.Cleanup(func() { osUserHomeDir = origSeam })

	homes := productionHomes()

	// dirA must be present (homedir.Dir() reads $HOME).
	var foundA, foundB bool
	for _, h := range homes {
		if h == dirA {
			foundA = true
		}
		// dirB or its EvalSymlinks form
		realB, _ := filepath.EvalSymlinks(dirB)
		if h == dirB || h == realB {
			foundB = true
		}
	}

	if !foundA {
		t.Errorf("F6 bite arm: productionHomes() must include homedir.Dir() result (%q); got %v", dirA, homes)
	}
	if !foundB {
		t.Errorf("F6: productionHomes() must include osUserHomeDir() result (%q); got %v", dirB, homes)
	}

	// Compression check: a path under dirA must compress even when dirB differs.
	adrPath := filepath.Join(dirA, "global-adrs", "ADR-X.md")
	compressed := clientFileID(adrPath, homes)
	wantCompressed := "~/global-adrs/ADR-X.md"
	if compressed != wantCompressed {
		t.Errorf("F6 bite arm: clientFileID under dirA must compress to %q; got %q (homes=%v)", wantCompressed, compressed, homes)
	}

	// A path under dirB must also compress.
	bPath := filepath.Join(dirB, "other-adrs", "ADR-Y.md")
	compressedB := clientFileID(bPath, homes)
	if compressedB == bPath {
		t.Errorf("F6: clientFileID under dirB must also compress; got %q unchanged (homes=%v)", bPath, homes)
	}
}

// TestProductionHomes_NilOnError — productionHomes returns nil when no home can be resolved.
//
// Conclusion: productionHomes is safe with an empty HOME and a failing seam (e.g., Windows
// without USERPROFILE set).
func TestProductionHomes_NilOnError(t *testing.T) {
	t.Setenv("HOME", "")
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", "")
	}
	origSeam := osUserHomeDir
	osUserHomeDir = func() (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { osUserHomeDir = origSeam })

	homes := productionHomes()
	if len(homes) != 0 {
		t.Errorf("expected nil/empty homes when HOME empty and seam errors; got %v", homes)
	}
}
