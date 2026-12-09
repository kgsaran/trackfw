package serve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kgsaran/trackfw/internal/config"
)

// chdir muda para dir e restaura ao fim do teste.
func chdir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

// buildCfgForDir retorna um ProjectConfig cujo ADRDir aponta para o dir informado.
func buildCfgForDir(adrDir, reqDir, roadmapDir string) config.ProjectConfig {
	return config.ProjectConfig{
		ADRDirs:    []string{adrDir},
		REQDir:     reqDir,
		RoadmapDir: roadmapDir,
	}
}

// TestFileHandler_Valid — path dentro de um dir permitido retorna 200 com conteúdo correto.
func TestFileHandler_Valid(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	wantContent := "# ADR-001\nConteúdo de teste\n"
	filePath := filepath.Join(adrDir, "ADR-001.md")
	if err := os.WriteFile(filePath, []byte(wantContent), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Muda o cwd para base para que os caminhos relativos funcionem.
	chdir(t, base)

	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	// path relativo ao cwd
	relPath := filepath.Join("docs", "adr", "ADR-001.md")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+relPath, nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusOK {
		t.Errorf("esperado status 200, obteve %d; body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != wantContent {
		t.Errorf("conteúdo inesperado: got %q, want %q", got, wantContent)
	}
}

// TestFileHandler_PathTraversal — path com sequência '..' é bloqueado com 403.
func TestFileHandler_PathTraversal(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	chdir(t, base)

	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	req := httptest.NewRequest(http.MethodGet, "/api/file?path=../../../../etc/passwd", nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperado 403, obteve %d", rec.Code)
	}
}

// TestFileHandler_OutsideAllowedDir — path absoluto fora dos dirs permitidos retorna 403.
func TestFileHandler_OutsideAllowedDir(t *testing.T) {
	base := t.TempDir()
	chdir(t, base)

	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	// Tenta acessar /tmp/secret.md — fora de qualquer dir permitido.
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=/tmp/secret.md", nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperado 403, obteve %d", rec.Code)
	}
}

// TestFileHandler_NotFound — path válido mas arquivo inexistente retorna 404.
func TestFileHandler_NotFound(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "docs", "adr")
	if err := os.MkdirAll(adrDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	chdir(t, base)

	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	relPath := filepath.Join("docs", "adr", "nao-existe.md")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+relPath, nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("esperado 404, obteve %d", rec.Code)
	}
}

// TestFileHandler_SymlinkEscape — symlink dentro de docs/req apontando para fora
// deve retornar 403 e NÃO deve vazar o conteúdo do arquivo destino (AC1, AC3, AC5).
//
// Reconciliação: afirma que a contenção física (EvalSymlinks) bloqueia um symlink
// cujo destino físico está fora das raízes autorizadas — conclusão direta do H-01.
func TestFileHandler_SymlinkEscape(t *testing.T) {
	// Diretório do projeto simulado
	base := t.TempDir()
	reqDir := filepath.Join(base, "docs", "req")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll reqDir: %v", err)
	}

	// Arquivo secreto FORA da raiz autorizada
	outsideDir := t.TempDir()
	secretFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("HADES_SECRET_TOKEN_ABC123"), 0644); err != nil {
		t.Fatalf("WriteFile secret: %v", err)
	}

	// Symlink dentro de docs/req apontando para o arquivo secreto externo
	linkPath := filepath.Join(reqDir, "link.md")
	// symlinkOrSkip: guarda de capacidade — distingue "sem privilégio" (skip)
	// de "falhou por outro motivo" (fail). Issue #315, padrão do projeto.
	if !symlinkOrSkip(t, secretFile, linkPath) {
		return
	}

	chdir(t, base)
	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	relPath := filepath.Join("docs", "req", "link.md")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+relPath, nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	// AC3: deve retornar 403
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperado 403, obteve %d; body: %s", rec.Code, rec.Body.String())
	}
	// AC3: corpo NÃO deve conter o segredo
	if body := rec.Body.String(); strings.Contains(body, "HADES_SECRET") {
		t.Errorf("corpo vazou segredo: %s", body)
	}
}

// TestFileHandler_SymlinkInsideRoot — symlink dentro de docs/req apontando para
// outro arquivo dentro de docs/req deve continuar funcionando (AC4).
//
// Reconciliação: afirma que um symlink legítimo (destino dentro da raiz autorizada)
// continua retornando 200 com conteúdo — o contra-braço de AC1.
func TestFileHandler_SymlinkInsideRoot(t *testing.T) {
	base := t.TempDir()
	reqDir := filepath.Join(base, "docs", "req")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll reqDir: %v", err)
	}

	// Arquivo real dentro da raiz
	realFile := filepath.Join(reqDir, "REQ-real.md")
	wantContent := "# REQ real\nConteúdo legítimo.\n"
	if err := os.WriteFile(realFile, []byte(wantContent), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Symlink também dentro da raiz, apontando para o arquivo real
	linkPath := filepath.Join(reqDir, "REQ-link.md")
	// symlinkOrSkip: guarda de capacidade — distingue "sem privilégio" (skip)
	// de "falhou por outro motivo" (fail). Issue #315, padrão do projeto.
	if !symlinkOrSkip(t, realFile, linkPath) {
		return
	}

	chdir(t, base)
	cfg := buildCfgForDir("docs/adr", "docs/req", "docs/roadmaps")

	relPath := filepath.Join("docs", "req", "REQ-link.md")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+relPath, nil)
	rec := httptest.NewRecorder()

	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusOK {
		t.Errorf("esperado 200, obteve %d; body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != wantContent {
		t.Errorf("conteúdo inesperado: got %q, want %q", got, wantContent)
	}
}

// ─── Global ADR handler tests: D2 (ADR-2026-12-08) ────────────────────────────

// buildCfgWithGlobalADR returns a ProjectConfig with one relative (local) adr dir
// and one absolute (global) adr dir under homeDir.
func buildCfgWithGlobalADR(base, homeDir string) config.ProjectConfig {
	return config.ProjectConfig{
		ADRDirs: []string{
			filepath.Join(base, "docs", "adr"),    // local
			filepath.Join(homeDir, "canary-adrs"), // global (absolute)
		},
		REQDir:     filepath.Join(base, "docs", "req"),
		RoadmapDir: filepath.Join(base, "roadmaps"),
	}
}

// TestFileHandler_GlobalADR_TildePathServed — /api/file?path=~/canary-adrs/ADR-X.md
// returns 200 with the file content when the file exists in a global adr dir.
//
// Conclusion: D2 (ADR-2026-12-08) — the global ADR branch enumerates WalkADRFilePaths
// per-request and serves the file when the tilde id matches.
func TestFileHandler_GlobalADR_TildePathServed(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	wantContent := "# ADR Global Canary\nContent.\n"
	if err := os.WriteFile(filepath.Join(globalADRDir, "ADR-global-canary.md"), []byte(wantContent), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)

	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/ADR-global-canary.md", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != wantContent {
		t.Errorf("content mismatch: got %q, want %q", got, wantContent)
	}
}

// TestFileHandler_GlobalADR_NonADRFilename404 — ~/canary-adrs/notes.txt exists on disk
// but is NOT an ADR-*.md file, so WalkADRFilePaths does not enumerate it → 404.
//
// Conclusion: D2 (ADR-2026-12-08) — only files enumerated by WalkADRFilePaths (ADR-*.md)
// can be served from a global adr dir; arbitrary files are rejected with 404.
func TestFileHandler_GlobalADR_NonADRFilename404(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// notes.txt exists, but is not an ADR-*.md file — must NOT be served.
	if err := os.WriteFile(filepath.Join(globalADRDir, "notes.txt"), []byte("secret"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/notes.txt", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

// TestFileHandler_GlobalADR_TildeTraversal404 — ~/../../etc/passwd-like path → 404.
// The request begins with ~/ so it enters serveGlobalADR, which only matches exact
// ids built by WalkADRFilePaths; a traversal path never appears in that map.
//
// Conclusion: D2 (ADR-2026-12-08) — the per-request enumeration approach inherently
// rejects path traversal: only paths that clientFileID produces from actual file paths
// can match.
func TestFileHandler_GlobalADR_TildeTraversal404(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/../etc/passwd", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

// TestFileHandler_GlobalADR_SymlinkOutsideADRDir404 — ADR-link.md symlink inside
// the global adr dir pointing to a file OUTSIDE the dir → 404.
//
// Conclusion: D2 (ADR-2026-12-08) — EvalSymlinks containment check rejects symlinks
// whose physical target lies outside EvalSymlinks(adrDir), even if their name passes
// the ADR-*.md filter.
func TestFileHandler_GlobalADR_SymlinkOutsideADRDir404(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Target file OUTSIDE the global adr dir
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("SECRET_CONTENT"), 0644); err != nil {
		t.Fatalf("WriteFile secret: %v", err)
	}

	// Symlink inside global adr dir pointing outside — ADR-*.md name passes WalkADRFilePaths
	// but EvalSymlinks containment must block it.
	linkPath := filepath.Join(globalADRDir, "ADR-link.md")
	if !symlinkOrSkip(t, outsideFile, linkPath) {
		return // symlink privilege not available — skip
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/ADR-link.md", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SECRET_CONTENT") {
		t.Error("body must not contain secret content")
	}
}

// TestFileHandler_GlobalADR_IntraSubdirTraversal404 — F4: a canary ADR outside the
// configured adr_dir global (but inside the same home) must NOT be reachable via a
// traversal id like ~/canary-adrs/../ADR-secret.md, even when such a path could resolve
// to a valid ADR file on disk.
//
// Conclusion: D2 (ADR-2026-12-08) — serveGlobalADR enumerates WalkADRFilePaths(adrDir);
// a traversal path is never produced by WalkADRFilePaths so it never matches, even when
// an M5-fiel fallback (prefix-based) would have served it.
func TestFileHandler_GlobalADR_IntraSubdirTraversal404(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	// adr_dir is ~/canary-adrs
	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll globalADRDir: %v", err)
	}
	// Canary: a valid ADR file OUTSIDE canary-adrs (at homeDir root) with a secret payload.
	// If traversal ~/canary-adrs/../ADR-secret.md were allowed, its content would be leaked.
	canaryContent := "CANARY_SECRET_CONTENT_INTRA_HOME"
	if err := os.WriteFile(filepath.Join(homeDir, "ADR-secret.md"), []byte(canaryContent), 0644); err != nil {
		t.Fatalf("WriteFile canary: %v", err)
	}
	// A legitimate ADR inside the configured dir.
	if err := os.WriteFile(filepath.Join(globalADRDir, "ADR-legit.md"), []byte("# ADR legit\n"), 0644); err != nil {
		t.Fatalf("WriteFile legit: %v", err)
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)
	// traversal id that would resolve to homeDir/ADR-secret.md if cleaned
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/../ADR-secret.md", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), canaryContent) {
		t.Error("body must not contain canary content — traversal must be rejected")
	}
}

// TestFileHandler_GlobalADR_M05_HomeAsRootIntraSymlinkBlocked — M-05: when adr_dirs = [homeDir]
// (the entire home as ADR root), an ADR-*.md symlink pointing to a sensitive file WITHIN the
// home (e.g., .ssh/id_rsa) must return 404.  Before the M-05 fix, containment passed because
// the target is inside the containment root.
//
// Conclusion: M-05 (ADR-2026-12-08) — the resolved target must be a regular file whose
// basename passes validator.IsADRFileName; this prevents intra-root symlink escalation when home is root.
func TestFileHandler_GlobalADR_M05_HomeAsRootIntraSymlinkBlocked(t *testing.T) {
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	// Create a fake .ssh directory with a "sensitive" file inside home.
	sshDir := filepath.Join(homeDir, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatalf("MkdirAll .ssh: %v", err)
	}
	secretContent := "FAKE_SSH_KEY_CONTENT"
	secretPath := filepath.Join(sshDir, "id_rsa")
	if err := os.WriteFile(secretPath, []byte(secretContent), 0600); err != nil {
		t.Fatalf("WriteFile id_rsa: %v", err)
	}

	// ADR-escape.md → homeDir/.ssh/id_rsa (intra-home symlink)
	escapeLinkPath := filepath.Join(homeDir, "ADR-escape.md")
	if !symlinkOrSkip(t, secretPath, escapeLinkPath) {
		return
	}

	// adr_dirs = [homeDir] — entire home as ADR root
	cfg := config.ProjectConfig{
		ADRDirs:    []string{homeDir},
		REQDir:     filepath.Join(homeDir, "req"),
		RoadmapDir: filepath.Join(homeDir, "roadmaps"),
	}

	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/ADR-escape.md", nil)
	rec := httptest.NewRecorder()
	chdir(t, homeDir)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusNotFound {
		t.Errorf("M-05: expected 404, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secretContent) {
		t.Error("M-05: body must not contain secret content — intra-home symlink must be blocked")
	}
}

// TestFileHandler_GlobalADR_M05_IntraDirSymlinkAllowed — M-05 counter-arm:
// an ADR-a.md symlink pointing to ADR-b.md in the SAME adr_dir must still return 200,
// because the target is a regular ADR file within the dir.
//
// Conclusion: M-05 (ADR-2026-12-08) — the basename and regular-file check do not block
// legitimate intra-dir symlinks whose target is itself a valid ADR-*.md file.
func TestFileHandler_GlobalADR_M05_IntraDirSymlinkAllowed(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll globalADRDir: %v", err)
	}

	// ADR-b.md is a real regular file
	bContent := "# ADR B\nContent of B.\n"
	bPath := filepath.Join(globalADRDir, "ADR-b.md")
	if err := os.WriteFile(bPath, []byte(bContent), 0644); err != nil {
		t.Fatalf("WriteFile ADR-b.md: %v", err)
	}

	// ADR-a.md → ADR-b.md (intra-dir symlink — both are valid ADR files in the same dir)
	aPath := filepath.Join(globalADRDir, "ADR-a.md")
	if !symlinkOrSkip(t, bPath, aPath) {
		return
	}

	cfg := buildCfgWithGlobalADR(base, homeDir)

	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/ADR-a.md", nil)
	rec := httptest.NewRecorder()
	chdir(t, base)
	fileHandler(rec, req, cfg)

	if rec.Code != http.StatusOK {
		t.Errorf("M-05 counter-arm: expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != bContent {
		t.Errorf("M-05 counter-arm: content mismatch: got %q, want %q", got, bContent)
	}
}

// TestFileHandler_GlobalADR_RelativeAdrDirSkipped — F11: when adr_dirs contains a
// relative path that happens to begin with "~/", serveGlobalADR skips it via the
// !filepath.IsAbs guard and returns 404.
//
// Conclusion: D2 (ADR-2026-12-08) — the !filepath.IsAbs(adrDir) continue guard is
// discriminating: a relative dir that looks like a tilde path is not served as a global
// ADR dir; only absolute paths reach the WalkADRFilePaths loop.
func TestFileHandler_GlobalADR_RelativeAdrDirSkipped(t *testing.T) {
	base := t.TempDir()
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	// Create a relative "~/canary-adrs" directory inside base (literal tilde dir).
	tildeDirInBase := filepath.Join(base, "~", "canary-adrs")
	if err := os.MkdirAll(tildeDirInBase, 0755); err != nil {
		t.Fatalf("MkdirAll tilde dir: %v", err)
	}
	// Put an ADR file inside the literal tilde dir.
	if err := os.WriteFile(filepath.Join(tildeDirInBase, "ADR-local.md"), []byte("# ADR local\n"), 0644); err != nil {
		t.Fatalf("WriteFile ADR-local.md: %v", err)
	}

	// adr_dirs has only the relative "~/canary-adrs" (not absolute) — should be skipped.
	cfg := config.ProjectConfig{
		ADRDirs:    []string{"~/canary-adrs"},
		REQDir:     filepath.Join(base, "req"),
		RoadmapDir: filepath.Join(base, "roadmaps"),
	}

	chdir(t, base)
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=~/canary-adrs/ADR-local.md", nil)
	rec := httptest.NewRecorder()
	fileHandler(rec, req, cfg)

	// The relative dir is skipped by !filepath.IsAbs; no match → 404.
	if rec.Code != http.StatusNotFound {
		t.Errorf("F11: expected 404 for relative adr_dir starting with ~/; got %d; body: %s",
			rec.Code, rec.Body.String())
	}
}
