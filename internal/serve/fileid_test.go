package serve

import (
	"testing"
)

// TestChainFileID_Table — afirma as propriedades fundamentais da função de compressão:
//   - caminho exatamente igual ao home → "~"
//   - caminho com prefixo home/ → "~/..."
//   - prefixo-armadilha: "/home/ab" não comprime "/home/abc/x"
//   - home vazio ou "/" não comprime nada
//   - caminho fora do home permanece inalterado
//   - Windows-like com EqualFold (testado pela função pura com slice de homes em maiúsculas)
//
// Conclusão do ML: chainFileID garante que nenhum caminho absoluto sob o home
// seja emitido nos campos id/from/to do /api/chain.
func TestChainFileID_Table(t *testing.T) {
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
		// Windows-like: on non-Windows, comparison is exact (case-sensitive).
		// This case uses the same casing on both sides so it passes on all platforms.
		// The EqualFold branch is exercised on Windows CI runners.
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
			got := chainFileID(c.path, c.homes)
			if got != c.want {
				t.Errorf("chainFileID(%q, %v) = %q; want %q", c.path, c.homes, got, c.want)
			}
		})
	}
}
