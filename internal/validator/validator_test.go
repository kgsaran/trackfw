package validator

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kgsaran/trackfw/internal/config"
	"github.com/kgsaran/trackfw/internal/guardforms"
	"github.com/kgsaran/trackfw/internal/homedir"
)

// writeWriteScopeSettings writes a minimal .claude/settings.json that satisfies
// the write_scope_not_wired validator rule AND the new credential_guard_presence_warning
// rule (D17, REQ-2026-10-25 #619 ML-1A): includes all three required credential guard pairs
// (PreToolUse Bash|PowerShell, Read, Write|Edit) so a "clean" project has zero warnings.
//
// The credential guard entries include the `trackfw guard credential` subcommand, which
// triggers the binary probe (guardBinaryProbeOnce → guardLookupBinary). To avoid
// depending on `trackfw` being present in PATH (which it is not in CI), this helper
// stubs guardLookupBinary and guardRunProbe via stubProbeOK for the duration of the test.
func writeWriteScopeSettings(t *testing.T, dir string) {
	t.Helper()
	stubProbeOK(t)
	settingsDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(settingsDir, 0700); err != nil {
		t.Fatalf("MkdirAll .claude: %v", err)
	}
	credCmd := guardforms.CredentialCurrentPSPOSIX
	settings := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				// write_scope_not_wired rule (ML-3A / E1 REQ-2026-11-24)
				map[string]interface{}{
					"matcher": "Write|Edit|MultiEdit|NotebookEdit",
					"hooks": []interface{}{
						map[string]interface{}{
							"type":    "command",
							"command": guardforms.WriteScopeCurrentPSPOSIX,
						},
					},
				},
				// credential_guard_presence_warning rule (D17 / E2 REQ-2026-11-24) — Bash|PowerShell, Read, Write|Edit|MultiEdit|NotebookEdit
				map[string]interface{}{
					"matcher": "Bash|PowerShell",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": credCmd},
					},
				},
				map[string]interface{}{
					"matcher": "Read",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": credCmd},
					},
				},
				map[string]interface{}{
					"matcher": "Write|Edit|MultiEdit|NotebookEdit",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": credCmd},
					},
				},
			},
		},
	}
	data, err := json.Marshal(settings)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), data, 0600); err != nil {
		t.Fatalf("write settings.json: %v", err)
	}
}

// initGitRepo inicializa um repo git no diretório e cria+faz checkout de uma branch.
func initGitRepo(t *testing.T, dir, branch string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init")
	run("config", "user.email", "test@test.com")
	run("config", "user.name", "test")
	// commit vazio para criar HEAD
	run("commit", "--allow-empty", "-m", "init")
	if branch != "main" && branch != "master" {
		run("checkout", "-b", branch)
	}
}

// helper para criar diretórios de fixtures
func mkdirs(t *testing.T, base string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(base, d), 0755); err != nil {
			t.Fatalf("mkdirs: %v", err)
		}
	}
}

// helper para escrever arquivo de fixture
func writeFile(t *testing.T, base, rel, content string) {
	t.Helper()
	path := filepath.Join(base, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("writeFile mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
}

// helper para verificar se alguma violation contém substring
func hasViolation(vs []string, substr string) bool {
	for _, v := range vs {
		if strings.Contains(v, substr) {
			return true
		}
	}
	return false
}

// hasWarning verifica se algum warning contém substring
func hasWarning(ws []string, substr string) bool {
	for _, w := range ws {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

// chdir muda para dir e restaura ao fim do teste. Também reseta o singleton de config.Load(),
// já que ele é cacheado por processo e lê trackfw.yaml relativo ao CWD — sem o reset, um teste
// que roda após outro no mesmo pacote herdaria o ProjectConfig da fixture anterior (ML-3A:
// validateWIPLimit/IsLenient passaram a consumir config.Load() em vez de reler o arquivo).
func chdir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	config.Reset()
	t.Cleanup(func() {
		_ = os.Chdir(orig)
		config.Reset()
	})
}

// TestValidate_Clean — estrutura vazia sem nenhuma violação nem warning
func TestValidate_Clean(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/roadmaps/backlog",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
		"docs/req",
		"docs/adr",
	)
	// ML-3A: write_scope_not_wired fires when .claude/settings.json is absent.
	// A clean project has the hook wired — satisfy the rule here.
	writeWriteScopeSettings(t, dir)
	chdir(t, dir)

	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() retornou erro inesperado: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("esperado 0 violations, obteve %d: %v", len(violations), violations)
	}
	if len(warnings) != 0 {
		t.Errorf("esperado 0 warnings, obteve %d: %v", len(warnings), warnings)
	}
}

// TestValidate_WIPMissingREQ — roadmap em wip sem "REQ:" preenchido → 1 violation
// O arquivo DEVE incluir bloco de critérios para não gerar violação adicional.
func TestValidate_WIPMissingREQ(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked", "docs/req", "docs/adr")
	chdir(t, dir)

	// Tem critérios de aceite mas NÃO tem REQ preenchido
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-sem-req.md", `# Roadmap: Sem REQ

## Acceptance Criteria
- [ ] build passa
`)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasViolation(violations, "no linked REQ") {
		t.Errorf("esperado violation 'no linked REQ', obteve: %v", violations)
	}
}

// TestValidate_WIPMissingAcceptanceCriteria — roadmap em wip com REQ mas sem critérios → 1 violation
func TestValidate_WIPMissingAcceptanceCriteria(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked", "docs/req", "docs/adr")
	chdir(t, dir)

	// Tem REQ preenchido mas NÃO tem bloco de critérios
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-sem-criterios.md", `# Roadmap: Sem Criterios

REQ: REQ-001

## Wave 1
Sem criterios de aceite aqui.
`)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasViolation(violations, "no acceptance criteria") {
		t.Errorf("esperado violation 'no acceptance criteria', obteve: %v", violations)
	}
}

// TestValidate_MultipleWIP — 2 roadmaps em wip → 1 warning (independente das violations de REQ)
func TestValidate_MultipleWIP(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked", "docs/req", "docs/adr")
	chdir(t, dir)

	// Ambos os arquivos têm REQ e critérios para isolar o warning de múltiplos WIPs
	for i, name := range []string{"ROADMAP-alpha.md", "ROADMAP-beta.md"} {
		_ = i
		writeFile(t, dir, "docs/roadmaps/wip/"+name, `# Roadmap

REQ: REQ-00X

## Acceptance Criteria
- [ ] build passa
`)
	}

	_, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasWarning(warnings, "roadmaps in wip") {
		t.Errorf("esperado warning 'roadmaps in wip', obteve: %v", warnings)
	}
}

// TestValidate_REQMissingADR — req sem "ADR:" preenchido → violation
// O req DEVE ter Roadmap preenchido para não gerar violation adicional.
func TestValidate_REQMissingADR(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked", "docs/req", "docs/adr")
	chdir(t, dir)

	// Tem Roadmap mas NÃO tem ADR
	writeFile(t, dir, "docs/req/REQ-sem-adr.md", `# REQ: Sem ADR

Roadmap: ROADMAP-001

## Descricao
Sem ADR referenciado.
`)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasViolation(violations, "no linked ADR") {
		t.Errorf("esperado violation 'no linked ADR', obteve: %v", violations)
	}
}

// TestValidate_BlockedMissingREQ — roadmap em blocked sem REQ → violation
func TestValidate_BlockedMissingREQ(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked", "docs/req", "docs/adr")
	chdir(t, dir)

	writeFile(t, dir, "docs/roadmaps/blocked/ROADMAP-bloqueado.md", `# Roadmap: Bloqueado

## Motivo do bloqueio
Sem referencia a REQ.
`)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasViolation(violations, "no linked REQ") {
		t.Errorf("esperado violation 'no linked REQ' para blocked, obteve: %v", violations)
	}
}

// TestValidateREQsNotBlockedByDraftADRs_Violação — REQ Open com ADR Draft → violation
func TestValidateREQsNotBlockedByDraftADRs_Violação(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)

	_ = os.MkdirAll(filepath.Join(dir, "docs", "req"), 0755)
	_ = os.MkdirAll(filepath.Join(dir, "docs", "adr"), 0755)

	// Criar ADR Draft
	adrContent := "# ADR: Auth\n\n> Date: 2026-06-12 | Status: Draft\n\n## Context\n"
	_ = os.WriteFile(filepath.Join(dir, "docs", "adr", "ADR-2026-06-12-authentication-strategy.md"), []byte(adrContent), 0644)

	// Criar REQ Open com ADR Draft vinculado
	reqContent := "# REQ: Login\n\n> Date: 2026-06-12 | Status: Open | Blocked by ADRs: 1\n\n## Motivation\n\n## Acceptance Criteria\n\n## Linked ADR\nADR: \n\n## Blocked by ADRs\n<!-- ADRs in Draft status -->\n- ADR-2026-06-12-authentication-strategy.md (Draft)\n\n## Linked Roadmap\nRoadmap: \n"
	_ = os.WriteFile(filepath.Join(dir, "docs", "req", "REQ-2026-06-12-login.md"), []byte(reqContent), 0644)

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Error("esperava violação para REQ com ADR Draft, não encontrou nenhuma")
	}
}

// TestValidateREQsNotBlockedByDraftADRs_SemViolação — REQ Open com ADR Accepted → sem violation
func TestValidateREQsNotBlockedByDraftADRs_SemViolação(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)

	_ = os.MkdirAll(filepath.Join(dir, "docs", "req"), 0755)
	_ = os.MkdirAll(filepath.Join(dir, "docs", "adr"), 0755)

	// Criar ADR Accepted
	adrContent := "# ADR: Auth\n\n> Date: 2026-06-12 | Status: Accepted\n\n## Context\n"
	_ = os.WriteFile(filepath.Join(dir, "docs", "adr", "ADR-2026-06-12-auth.md"), []byte(adrContent), 0644)

	// REQ com ADR Accepted listado na seção (não é Draft — não deve violar)
	reqContent := "# REQ: Login\n\n> Date: 2026-06-12 | Status: Open | Blocked by ADRs: 1\n\n## Blocked by ADRs\n- ADR-2026-06-12-auth.md (Accepted)\n\n## Linked Roadmap\nRoadmap: \n"
	_ = os.WriteFile(filepath.Join(dir, "docs", "req", "REQ-2026-06-12-login.md"), []byte(reqContent), 0644)

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("não esperava violações, encontrou: %v", violations)
	}
}

// TestValidateREQsNotBlockedByDraftADRs_Retrocompatível — REQ antiga sem seção "Blocked by ADRs" → sem violation
func TestValidateREQsNotBlockedByDraftADRs_Retrocompatível(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)

	_ = os.MkdirAll(filepath.Join(dir, "docs", "req"), 0755)

	// REQ antiga sem seção "Blocked by ADRs"
	reqContent := "# REQ: Old Feature\n\n> Date: 2026-01-01 | Status: Open\n\n## Motivation\nOld req\n\n## Linked ADR\nADR: \n\n## Linked Roadmap\nRoadmap: \n"
	_ = os.WriteFile(filepath.Join(dir, "docs", "req", "REQ-2026-01-01-old.md"), []byte(reqContent), 0644)

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("REQ antiga sem seção Blocked by ADRs não deve gerar violação: %v", violations)
	}
}

// TestGetStatus_REQsBloqueadas — REQ Open com ADR Draft aparece na seção ⏳
func TestGetStatus_REQsBloqueadas(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/req",
		"docs/adr",
		"docs/roadmaps/wip",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
	)
	chdir(t, dir)

	// ADR Draft
	adrContent := "# ADR: Auth\n\n> Date: 2026-06-12 | Status: Draft\n"
	writeFile(t, dir, "docs/adr/ADR-2026-06-12-auth.md", adrContent)

	// REQ bloqueada (Status: Open + seção ## Blocked by ADRs)
	reqContent := "# REQ: Login\n\n> Date: 2026-06-12 | Status: Open | Blocked by ADRs: 1\n\n## Blocked by ADRs\n- ADR-2026-06-12-auth.md (Draft)\n\n## Linked Roadmap\nRoadmap: \n"
	writeFile(t, dir, "docs/req/REQ-2026-06-12-login.md", reqContent)

	output, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus erro: %v", err)
	}
	if !strings.Contains(output, "⏳ REQs blocked by not-accepted ADRs") {
		t.Error("output não contém seção de REQs bloqueadas")
	}
	if !strings.Contains(output, "ADR-2026-06-12-auth.md (Draft)") {
		t.Error("output não menciona o ADR bloqueante com o status Draft")
	}
}

// TestGetStatus_REQsBloqueadasPorADRProposed — REQ Open com ADR Proposed aparece na seção
// ⏳ com o status real "(Proposed)", não o literal "(Draft)". ML-1E (2026-08-01): o resumo
// hardcodava "(Draft)" para qualquer ADR não aceito — corrigido para exibir o status
// resolvido via adrStatusForRule.
func TestGetStatus_REQsBloqueadasPorADRProposed(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/req",
		"docs/adr",
		"docs/roadmaps/wip",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
	)
	chdir(t, dir)

	// ADR Proposed
	adrContent := "# ADR: Auth\n\n> Date: 2026-06-12 | Status: Proposed\n"
	writeFile(t, dir, "docs/adr/ADR-2026-06-12-auth.md", adrContent)

	// REQ bloqueada (Status: Open + seção ## Blocked by ADRs)
	reqContent := "# REQ: Login\n\n> Date: 2026-06-12 | Status: Open | Blocked by ADRs: 1\n\n## Blocked by ADRs\n- ADR-2026-06-12-auth.md (Proposed)\n\n## Linked Roadmap\nRoadmap: \n"
	writeFile(t, dir, "docs/req/REQ-2026-06-12-login.md", reqContent)

	output, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus erro: %v", err)
	}
	if !strings.Contains(output, "⏳ REQs blocked by not-accepted ADRs") {
		t.Error("output não contém seção de REQs bloqueadas")
	}
	if !strings.Contains(output, "ADR-2026-06-12-auth.md (Proposed)") {
		t.Error("output deveria mostrar o status real (Proposed), não (Draft)")
	}
	if strings.Contains(output, "ADR-2026-06-12-auth.md (Draft)") {
		t.Error("output rotulou incorretamente um ADR Proposed como (Draft)")
	}
}

// TestGetStatus_SemREQsBloqueadas — sem REQs bloqueadas, seção ⏳ não aparece
func TestGetStatus_SemREQsBloqueadas(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
	)
	chdir(t, dir)

	output, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus erro: %v", err)
	}
	if strings.Contains(output, "⏳ REQs blocked") {
		t.Error("seção de REQs bloqueadas não deve aparecer quando não há bloqueios")
	}
}

// TestGetStatus_InventoryAnalyzingCount — roadmap discriminante: um roadmap em
// docs/roadmaps/analyzing/ precisa aparecer na contagem "analyzing <n>" do bloco
// 📊 Inventory. Antes desta mudança (ML-1A), analyzing/ não era contado em lugar
// nenhum da saída de `status` — nem no bloco antigo (que só listava wip/blocked/done),
// nem em nenhuma outra seção. Este teste prova que o roadmap em analyzing/ agora é
// contado, o que falsifica esse defeito.
func TestGetStatus_InventoryAnalyzingCount(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/req",
		"docs/adr",
		"docs/roadmaps/backlog",
		"docs/roadmaps/analyzing",
		"docs/roadmaps/wip",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
		"docs/roadmaps/abandoned",
	)
	chdir(t, dir)

	writeFile(t, dir, "docs/roadmaps/analyzing/ROADMAP-em-analise.md", "# Roadmap\n\n> Status: analyzing\n")

	output, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus erro: %v", err)
	}
	if !strings.Contains(output, "📊 Inventory") {
		t.Fatal("output não contém o bloco 📊 Inventory")
	}
	if !strings.Contains(output, "analyzing 1") {
		t.Errorf("output deveria contar 1 roadmap em analyzing/, obtido:\n%s", output)
	}
}

// TestGetStatus_InventoryREQsDiscriminadas — uma REQ Open, uma Done e uma Closed
// devem aparecer discriminadas como "(1 Open · 1 Done · 1 Closed)" — não agrupadas.
func TestGetStatus_InventoryREQsDiscriminadas(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/req",
		"docs/adr",
		"docs/roadmaps/backlog",
		"docs/roadmaps/analyzing",
		"docs/roadmaps/wip",
		"docs/roadmaps/blocked",
		"docs/roadmaps/done",
		"docs/roadmaps/abandoned",
	)
	chdir(t, dir)

	writeFile(t, dir, "docs/req/REQ-open.md", "---\nstatus: Open\n---\n\n# REQ: Open\n")
	writeFile(t, dir, "docs/req/REQ-done.md", "---\nstatus: Done\n---\n\n# REQ: Done\n")
	writeFile(t, dir, "docs/req/REQ-closed.md", "---\nstatus: Closed\n---\n\n# REQ: Closed\n")

	output, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus erro: %v", err)
	}
	if !strings.Contains(output, "(1 Open · 1 Done · 1 Closed)") {
		t.Errorf("output deveria discriminar REQs em (1 Open · 1 Done · 1 Closed), obtido:\n%s", output)
	}
	if !strings.Contains(output, "REQs        3") {
		t.Errorf("output deveria mostrar o total de 3 REQs, obtido:\n%s", output)
	}
}

// TestValidateWIPLimit_ByAgent — by_agent: 2 roadmaps em zeus/wip com limit 1 → 1 warning
func TestValidateWIPLimit_ByAgent(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/zeus/wip",
		"docs/roadmaps/zeus/backlog",
	)
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	yaml := "roadmap_namespacing: by_agent\nagents:\n- zeus\nwip_limit: 1\n"
	if err := os.WriteFile(filepath.Join(dir, "trackfw.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatalf("escrever trackfw.yaml: %v", err)
	}

	writeFile(t, dir, "docs/roadmaps/zeus/wip/ROADMAP-alpha.md", "# Alpha\nREQ: REQ-001\n## Acceptance Criteria\n- [ ] ok\n")
	writeFile(t, dir, "docs/roadmaps/zeus/wip/ROADMAP-beta.md", "# Beta\nREQ: REQ-002\n## Acceptance Criteria\n- [ ] ok\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if !hasWarning(warnings, "zeus") {
		t.Errorf("esperado warning mencionando 'zeus', obteve: %v", warnings)
	}
	if !hasWarning(warnings, "limit: 1") {
		t.Errorf("esperado warning mencionando 'limit: 1', obteve: %v", warnings)
	}
}

// TestValidateWIPLimit_Global_OK — 1 WIP, limit=1 → sem warning
func TestValidateWIPLimit_Global_OK(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	chdir(t, dir)

	writeFile(t, dir, "trackfw.yaml", "wip_limit: 1\nwip_by_squad: false\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "# Roadmap: Alpha\n\nREQ: REQ-001\nsquad: platform\n\n## Acceptance Criteria\n- [ ] build\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("esperado 0 warnings com 1 WIP e limit=1, obteve: %v", warnings)
	}
}

// TestValidateWIPLimit_Global_Exceed — 2 WIPs, limit=1 → 1 warning
func TestValidateWIPLimit_Global_Exceed(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	chdir(t, dir)

	writeFile(t, dir, "trackfw.yaml", "wip_limit: 1\nwip_by_squad: false\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "# Roadmap: Alpha\n\nREQ: REQ-001\nsquad: platform\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-beta.md", "# Roadmap: Beta\n\nREQ: REQ-002\nsquad: platform\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 1 {
		t.Errorf("esperado 1 warning com 2 WIPs e limit=1, obteve %d: %v", len(warnings), warnings)
	}
	if !hasWarning(warnings, "roadmaps in wip/") {
		t.Errorf("warning esperado conter 'roadmaps in wip/', obteve: %v", warnings)
	}
}

// TestValidateWIPLimit_Global_HighLimit — 2 WIPs, limit=3 → sem warning
func TestValidateWIPLimit_Global_HighLimit(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	chdir(t, dir)

	writeFile(t, dir, "trackfw.yaml", "wip_limit: 3\nwip_by_squad: false\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "# Roadmap: Alpha\n\nREQ: REQ-001\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-beta.md", "# Roadmap: Beta\n\nREQ: REQ-002\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("esperado 0 warnings com 2 WIPs e limit=3, obteve: %v", warnings)
	}
}

// TestValidateWIPLimit_BySquad_OK — 2 WIPs de squads diferentes, limit=1 → sem warning
func TestValidateWIPLimit_BySquad_OK(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	chdir(t, dir)

	writeFile(t, dir, "trackfw.yaml", "wip_limit: 1\nwip_by_squad: true\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "# Roadmap: Alpha\n\nREQ: REQ-001\nsquad: platform\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-beta.md", "# Roadmap: Beta\n\nREQ: REQ-002\nsquad: backend\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("esperado 0 warnings com 2 WIPs em squads distintos e limit=1, obteve: %v", warnings)
	}
}

// TestValidateWIPLimit_BySquad_Exceed — 2 WIPs do mesmo squad, limit=1 → 1 warning
func TestValidateWIPLimit_BySquad_Exceed(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	chdir(t, dir)

	writeFile(t, dir, "trackfw.yaml", "wip_limit: 1\nwip_by_squad: true\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "# Roadmap: Alpha\n\nREQ: REQ-001\nsquad: platform\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-beta.md", "# Roadmap: Beta\n\nREQ: REQ-002\nsquad: platform\n")

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 1 {
		t.Errorf("esperado 1 warning com 2 WIPs do mesmo squad e limit=1, obteve %d: %v", len(warnings), warnings)
	}
	if !hasWarning(warnings, "platform") {
		t.Errorf("warning esperado mencionar squad 'platform', obteve: %v", warnings)
	}
}

// TestGetStatus_Empty — diretórios vazios → retorna string de status sem pânico
func TestGetStatus_Empty(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/blocked", "docs/roadmaps/done")
	chdir(t, dir)

	status, err := GetStatus()
	if err != nil {
		t.Fatalf("GetStatus() retornou erro: %v", err)
	}
	if !strings.Contains(status, "trackfw status") {
		t.Errorf("status deveria conter 'trackfw status', obteve: %q", status)
	}
}

// TestResolveREQFilesByAgent — resolveREQFiles deve encontrar arquivos em req_dir/<agente>/<estado>/ quando by_agent.
func TestResolveREQFilesByAgent(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	writeFile(t, dir, "docs/requisicoes/claude/wip/REQ-001.md", `---
req_id: RID-1
---
# REQ-001
`)
	cfg := config.ProjectConfig{
		REQDir:             filepath.Join(dir, "docs/requisicoes"),
		RoadmapNamespacing: config.NamespacingByAgent,
		Agents:             []string{"claude"},
	}

	files, _ := resolveREQFiles(cfg)
	if len(files) != 1 {
		t.Fatalf("esperado 1 arquivo, obteve %d: %v", len(files), files)
	}
	if filepath.Base(files[0]) != "REQ-001.md" {
		t.Errorf("esperado REQ-001.md, obteve %q", filepath.Base(files[0]))
	}
}

// TestTraceIdREQByAgent — par REQ+Roadmap com mesmo req_id em estrutura by_agent não deve gerar traceid_orphan_roadmap.
func TestTraceIdREQByAgent(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	// REQ em req_dir/claude/wip/
	writeFile(t, dir, "docs/requisicoes/claude/wip/REQ-001.md", `---
req_id: RID-1
status: wip
---
# REQ-001
`)
	// Roadmap em roadmap_dir/claude/wip/
	writeFile(t, dir, "docs/roadmaps/claude/wip/ROADMAP-001.md", `---
req_id: RID-1
status: wip
---
# Roadmap 001
`)
	cfg := config.ProjectConfig{
		REQDir:             filepath.Join(dir, "docs/requisicoes"),
		RoadmapDir:         filepath.Join(dir, "docs/roadmaps"),
		RoadmapNamespacing: config.NamespacingByAgent,
		Agents:             []string{"claude"},
		TraceIdField:       "req_id",
	}

	violations, _ := validateTraceId(cfg)
	for _, v := range violations {
		if strings.Contains(v, "traceid_orphan_roadmap") {
			t.Errorf("não esperava traceid_orphan_roadmap, mas obteve: %q", v)
		}
		if strings.Contains(v, "traceid_orphan_req") {
			t.Errorf("não esperava traceid_orphan_req, mas obteve: %q", v)
		}
	}
}

// TestSalvaguardaOneSided — apenas Roadmap com req_id, sem REQ, deve gerar warning com "REQs (0)".
func TestSalvaguardaOneSided(t *testing.T) {
	dir := t.TempDir()
	// Apenas roadmap, sem REQ nenhuma
	writeFile(t, dir, "docs/roadmaps/claude/wip/ROADMAP-001.md", `---
req_id: RID-1
status: wip
---
# Roadmap 001
`)
	cfg := config.ProjectConfig{
		REQDir:             filepath.Join(dir, "docs/requisicoes"),
		RoadmapDir:         filepath.Join(dir, "docs/roadmaps"),
		RoadmapNamespacing: config.NamespacingByAgent,
		Agents:             []string{"claude"},
		TraceIdField:       "req_id",
	}

	_, warnings := validateTraceId(cfg)
	if !hasWarning(warnings, "REQs (0)") {
		t.Errorf("esperado warning contendo 'REQs (0)', obteve: %v", warnings)
	}
}

// TestReqHasADRConfiguravel — req_has_adr pode ser rebaixada para warning ou desativada via rules.
func TestReqHasADRConfiguravel(t *testing.T) {
	// REQ sem ADR preenchido → a severidade deve ser controlada pela regra req_has_adr.
	buildDir := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		mkdirs(t, dir,
			"docs/roadmaps/wip",
			"docs/roadmaps/backlog",
			"docs/roadmaps/blocked",
			"docs/req",
			"docs/adr",
		)
		// REQ com Roadmap preenchido mas SEM ADR — dispara req_has_adr
		writeFile(t, dir, "docs/req/REQ-sem-adr.md", "# REQ: Sem ADR\n\nRoadmap: ROADMAP-001\n")
		return dir
	}

	t.Run("warning", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  req_has_adr: warning\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if hasViolation(violations, "req_has_adr") || hasViolation(violations, "no linked ADR") {
			t.Errorf("com req_has_adr=warning não deve haver violations de ADR, obteve: %v", violations)
		}
		if !hasWarning(warnings, "req_has_adr") && !hasWarning(warnings, "no linked ADR") {
			t.Errorf("com req_has_adr=warning deve haver pelo menos 1 warning de ADR, obteve warnings=%v", warnings)
		}
	})

	t.Run("off", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  req_has_adr: off\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if hasViolation(violations, "no linked ADR") {
			t.Errorf("com req_has_adr=off não deve haver violations de ADR, obteve: %v", violations)
		}
		if hasWarning(warnings, "no linked ADR") {
			t.Errorf("com req_has_adr=off não deve haver warnings de ADR, obteve: %v", warnings)
		}
	})

	t.Run("default_error", func(t *testing.T) {
		dir := buildDir(t)
		// sem trackfw.yaml → default "error"
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, _, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if !hasViolation(violations, "no linked ADR") {
			t.Errorf("sem config (default error) deve gerar violation de ADR, obteve: %v", violations)
		}
	})
}

// TestBlockedHasREQConfiguravel — blocked_has_req pode ser rebaixada para warning ou desativada via rules.
func TestBlockedHasREQConfiguravel(t *testing.T) {
	buildDir := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		mkdirs(t, dir,
			"docs/roadmaps/wip",
			"docs/roadmaps/backlog",
			"docs/roadmaps/blocked",
			"docs/req",
			"docs/adr",
		)
		// Roadmap em blocked SEM REQ — dispara blocked_has_req
		writeFile(t, dir, "docs/roadmaps/blocked/ROADMAP-bloqueado.md", "# Roadmap: Bloqueado\n\n## Motivo\nSem REQ.\n")
		return dir
	}

	t.Run("warning", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  blocked_has_req: warning\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if hasViolation(violations, "blocked_has_req") || hasViolation(violations, "no linked REQ") {
			t.Errorf("com blocked_has_req=warning não deve haver violations de REQ (blocked), obteve: %v", violations)
		}
		if !hasWarning(warnings, "blocked_has_req") && !hasWarning(warnings, "no linked REQ") {
			t.Errorf("com blocked_has_req=warning deve haver pelo menos 1 warning, obteve warnings=%v", warnings)
		}
	})

	t.Run("off", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  blocked_has_req: off\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		// O roadmap bloqueado sem REQ não deve gerar nada quando regra está off
		if hasViolation(violations, "blocked_has_req") || hasViolation(violations, "no linked REQ") {
			t.Errorf("com blocked_has_req=off não deve haver violations, obteve: %v", violations)
		}
		if hasWarning(warnings, "blocked_has_req") || hasWarning(warnings, "no linked REQ") {
			t.Errorf("com blocked_has_req=off não deve haver warnings, obteve: %v", warnings)
		}
	})

	t.Run("default_error", func(t *testing.T) {
		dir := buildDir(t)
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, _, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if !hasViolation(violations, "no linked REQ") {
			t.Errorf("sem config (default error) deve gerar violation de blocked REQ, obteve: %v", violations)
		}
	})
}

// TestReqHasRoadmapConfiguravel — req_has_roadmap pode ser rebaixada para warning ou desativada via rules.
func TestReqHasRoadmapConfiguravel(t *testing.T) {
	buildDir := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		mkdirs(t, dir,
			"docs/roadmaps/wip",
			"docs/roadmaps/backlog",
			"docs/roadmaps/blocked",
			"docs/req",
			"docs/adr",
		)
		// REQ Done com ADR preenchido mas SEM Roadmap — dispara req_has_roadmap.
		// ML-1B: a regra agora só dispara para status: Done; sem esse campo a REQ seria silenciada.
		writeFile(t, dir, "docs/req/REQ-sem-roadmap.md", "---\nstatus: Done\n---\n# REQ: Sem Roadmap\n\nADR: ADR-001\n")
		return dir
	}

	t.Run("warning", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  req_has_roadmap: warning\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if hasViolation(violations, "req_has_roadmap") || hasViolation(violations, "no linked Roadmap") {
			t.Errorf("com req_has_roadmap=warning não deve haver violations, obteve: %v", violations)
		}
		if !hasWarning(warnings, "req_has_roadmap") && !hasWarning(warnings, "no linked Roadmap") {
			t.Errorf("com req_has_roadmap=warning deve haver pelo menos 1 warning, obteve warnings=%v", warnings)
		}
	})

	t.Run("off", func(t *testing.T) {
		dir := buildDir(t)
		writeFile(t, dir, "trackfw.yaml", "rules:\n  req_has_roadmap: off\n")
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, warnings, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if hasViolation(violations, "no linked Roadmap") {
			t.Errorf("com req_has_roadmap=off não deve haver violations, obteve: %v", violations)
		}
		if hasWarning(warnings, "no linked Roadmap") {
			t.Errorf("com req_has_roadmap=off não deve haver warnings, obteve: %v", warnings)
		}
	})

	t.Run("default_error", func(t *testing.T) {
		dir := buildDir(t)
		config.Reset()
		chdir(t, dir)
		t.Cleanup(config.Reset)

		violations, _, err := ValidateUnfiltered()
		if err != nil {
			t.Fatalf("ValidateUnfiltered() erro: %v", err)
		}
		if !hasViolation(violations, "no linked Roadmap") {
			t.Errorf("sem config (default error) deve gerar violation de Roadmap ausente, obteve: %v", violations)
		}
	})
}

// TestValidateADRsAreReferencedByAgent — ADR referenciado em REQ by_agent não deve gerar violation.
func TestValidateADRsAreReferencedByAgent(t *testing.T) {
	dir := t.TempDir()

	// ADR em docs/adr/claude/done/
	writeFile(t, dir, "docs/adr/claude/done/ADR-001.md", `---
name: ADR-001
status: Accepted
---
# ADR-001: Decisão de Exemplo
`)
	// REQ em docs/req/claude/wip/ referenciando ADR-001
	writeFile(t, dir, "docs/req/claude/wip/REQ-001.md", `---
status: Open
---
# REQ-001

ADR: ADR-001.md
Roadmap: ROADMAP-001
`)

	// trackfw.yaml com by_agent
	writeFile(t, dir, "trackfw.yaml", `roadmap_namespacing: by_agent
agents:
  - claude
req_dir: docs/req
adr_dirs:
  - docs/adr
`)

	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateADRsAreReferenced()
	if err != nil {
		t.Fatalf("validateADRsAreReferenced() erro inesperado: %v", err)
	}
	if hasViolation(violations, "ADR-001") {
		t.Errorf("ADR-001 não deveria ser orphan — está referenciado na REQ by_agent; obteve: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_Violation — feat/ sem wip/ roadmap → violation
func TestValidateBranchHasWIPRoadmap_Violation(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/my-feature")
	mkdirs(t, dir, "docs/roadmaps/wip") // wip/ existe mas vazio
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !hasViolation(violations, "no roadmap is in wip/, blocked/ nor done/") {
		t.Errorf("esperava violation de wip/blocked/done vazios, obteve: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_Pass — feat/ com roadmap em wip/ → sem violation
func TestValidateBranchHasWIPRoadmap_Pass(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/my-feature")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-my-feature.md", "REQ: REQ-001\n## Acceptance Criteria\n- [ ] ok\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) > 0 {
		t.Errorf("não esperava violations com roadmap em wip, obteve: %v", violations)
	}
}

func TestValidateBranchHasWIPRoadmap_MismatchedRoadmap(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/my-feature")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-unrelated.md", "REQ: REQ-001\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hasViolation(violations, "no matching roadmap") {
		t.Errorf("expected mismatch violation, got: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_DonePass — feat/ com roadmap em done/ com slug da branch → sem violation (P4: cenário 2)
func TestValidateBranchHasWIPRoadmap_DonePass(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/my-feature")
	// wip/ existe mas vazio; roadmap movido para done/ com slug correspondente
	mkdirs(t, dir, "docs/roadmaps/wip")
	writeFile(t, dir, "docs/roadmaps/done/ROADMAP-my-feature.md", "REQ: REQ-001\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) > 0 {
		t.Errorf("roadmap em done/ com slug correspondente não deve gerar violation, obteve: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_DoneMismatch — feat/ com roadmap em done/ com slug DIFERENTE → violation (P4: cenário 4)
func TestValidateBranchHasWIPRoadmap_DoneMismatch(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/my-feature")
	// roadmap em done/ com slug que NÃO corresponde à branch
	writeFile(t, dir, "docs/roadmaps/done/ROADMAP-outra-coisa.md", "REQ: REQ-001\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !hasViolation(violations, "no matching roadmap in wip/, blocked/ nor done/") {
		t.Errorf("roadmap em done/ com slug diferente deve reprovar, obteve: %v", violations)
	}
}

func TestValidateBranchHasWIPRoadmap_CIBranchEnvironment(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-ci-feature.md", "REQ: REQ-001\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Setenv("TRACKFW_BRANCH", "feat/ci-feature")
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("CI branch environment should match roadmap, got: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_MainBranch — branch main → skip, sem violation
func TestValidateBranchHasWIPRoadmap_MainBranch(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "main") // permanece em main
	mkdirs(t, dir, "docs/roadmaps/wip")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) > 0 {
		t.Errorf("branch main não deve gerar violation, obteve: %v", violations)
	}
}

// TestValidateBranchHasWIPRoadmap_RuleOff — regra desativada via config → silencioso
func TestValidateBranchHasWIPRoadmap_RuleOff(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "fix/something")
	mkdirs(t, dir, "docs/roadmaps/wip")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\nrules:\n  branch_has_wip_roadmap: off\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, warnings, err := ValidateUnfiltered()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	// com regra "off" não deve aparecer nem como violation nem como warning
	if hasViolation(violations, "no roadmap is in wip/, blocked/ nor done/") || hasWarning(warnings, "no roadmap is in wip/, blocked/ nor done/") {
		t.Errorf("regra off deve suprimir a mensagem, obteve violations=%v warnings=%v", violations, warnings)
	}
}

// TestValidate_WithTildeInADRDirs — verifica que adr_dirs com ~/ encontra ADRs no diretório home.
func TestValidate_WithTildeInADRDirs(t *testing.T) {
	// homedir.Dir(), não os.UserHomeDir(): a produção expande `~` pelo mesmo
	// helper, e o TestMain deste pacote isola HOME num tempdir. Com
	// os.UserHomeDir() no Windows o teste escreveria na home REAL enquanto a
	// produção leria a isolada, e o ADR nunca seria encontrado.
	home, err := homedir.Dir()
	if err != nil {
		t.Skipf("homedir.Dir() falhou: %v", err)
	}

	// Criar um diretório temporário dentro do home dir do usuário para simular ~/my-global-adrs
	relativeSubdir := filepath.Join(".trackfw-test-adrs-tmp", "global-adrs")
	globalADRDir := filepath.Join(home, relativeSubdir)
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("mkdir globalADRDir: %v", err)
	}
	defer func() { _ = os.RemoveAll(filepath.Join(home, ".trackfw-test-adrs-tmp")) }()

	// Criar um ADR global no diretório de home
	adrContent := "---\nstatus: Accepted\ndate: 2026-07-20\n---\n# ADR 001 Global\n"
	if err := os.WriteFile(filepath.Join(globalADRDir, "ADR-001-global.md"), []byte(adrContent), 0644); err != nil {
		t.Fatalf("writeFile ADR-001-global: %v", err)
	}

	// Criar projeto local de teste
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/req",
		"docs/adr",
	)

	// trackfw.yaml configurando adr_dirs com ~/
	tildePath := "~/" + relativeSubdir
	yamlContent := "adr_dirs:\n  - " + tildePath + "\n  - docs/adr\n"
	writeFile(t, dir, "trackfw.yaml", yamlContent)

	// REQ referenciando o ADR global por caminho literal com ~/ e roadmap por caminho canônico.
	reqContent := "---\nstatus: Open\ndate: 2026-07-20\n---\n# REQ 001\nADR: " + tildePath + "/ADR-001-global.md\nRoadmap: docs/roadmaps/wip/ROADMAP-001.md\n"
	writeFile(t, dir, "docs/req/REQ-001.md", reqContent)

	// Roadmap linkando REQ
	rmContent := "---\nstatus: WIP\ndate: 2026-07-20\n---\n# Roadmap 001\nREQ: docs/req/REQ-001.md\n## Acceptance Criteria\n- AC1\n"
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-001.md", rmContent)

	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, warnings, err := ValidateUnfiltered()
	if err != nil {
		t.Fatalf("ValidateUnfiltered erro inesperado: %v", err)
	}

	// Não deve haver violation de orphan para ADR-001-global.md
	if hasViolation(violations, "ADR-001-global.md") {
		t.Errorf("ADR em caminho com ~/ não deveria ser considerado órfão. Violations: %v", violations)
	}
	// Não deve haver warning de ref target inexistente para ADR-001-global.md
	if hasWarning(warnings, "ADR-001-global.md") {
		t.Errorf("ADR em caminho com ~/ deveria ser encontrado. Warnings: %v", warnings)
	}
}

// TestValidate_NonExistentADRDirs_WarningByDefault verifica que adr_dirs inexistente emite Warning por padrão (strict_ci_paths: false).
func TestValidate_NonExistentADRDirs_WarningByDefault(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/req",
		"docs/adr",
	)

	nonExistent := filepath.Join(t.TempDir(), "subfolder_that_does_not_exist")
	yamlContent := "strict_ci_paths: false\nadr_dirs:\n  - docs/adr\n  - " + nonExistent + "\n"
	writeFile(t, dir, "trackfw.yaml", yamlContent)

	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, warnings, err := ValidateUnfiltered()
	if err != nil {
		t.Fatalf("ValidateUnfiltered erro inesperado: %v", err)
	}

	// A mensagem de produção (validateADRDirsExist, validator.go) embute o path via "%q", que
	// escapa cada "\" nativo do Windows como "\\" — comparar contra o literal cru nunca bate
	// nesse SO. Comparamos contra a mesma forma escapada que a produção realmente emite.
	nonExistentQuoted := fmt.Sprintf("%q", nonExistent)

	if hasViolation(violations, nonExistentQuoted) {
		t.Errorf("adr_dir inexistente não deveria emitir violation quando strict_ci_paths é false. Violations: %v", violations)
	}

	if !hasWarning(warnings, nonExistentQuoted) {
		t.Errorf("adr_dir inexistente deveria emitir warning quando strict_ci_paths é false. Warnings: %v", warnings)
	}
}

// TestValidate_NonExistentADRDirs_StrictCIPathsError verifica que adr_dirs inexistente emite Error quando strict_ci_paths: true.
func TestValidate_NonExistentADRDirs_StrictCIPathsError(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/req",
		"docs/adr",
	)

	nonExistent := filepath.Join(t.TempDir(), "subfolder_that_does_not_exist")
	yamlContent := "strict_ci_paths: true\nadr_dirs:\n  - docs/adr\n  - " + nonExistent + "\n"
	writeFile(t, dir, "trackfw.yaml", yamlContent)

	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, warnings, err := ValidateUnfiltered()
	if err != nil {
		t.Fatalf("ValidateUnfiltered erro inesperado: %v", err)
	}

	// Ver comentário equivalente em TestValidate_NonExistentADRDirs_WarningByDefault: a mensagem
	// usa "%q", que dobra cada "\" nativo do Windows.
	nonExistentQuoted := fmt.Sprintf("%q", nonExistent)

	if !hasViolation(violations, nonExistentQuoted) {
		t.Errorf("adr_dir inexistente deveria emitir violation quando strict_ci_paths é true. Violations: %v", violations)
	}

	if hasWarning(warnings, nonExistentQuoted) {
		t.Errorf("adr_dir inexistente não deveria emitir warning quando strict_ci_paths é true. Warnings: %v", warnings)
	}
}

// TestValidate_ExternalADROrphanExemption verifica que ADRs localizados fora do CWD são isentos da regra adr_orphan.
func TestValidate_ExternalADROrphanExemption(t *testing.T) {
	externalDir := t.TempDir()
	adrExternalContent := "---\nstatus: Accepted\ndate: 2026-07-20\n---\n# ADR 999 External\n"
	if err := os.WriteFile(filepath.Join(externalDir, "ADR-999-external.md"), []byte(adrExternalContent), 0644); err != nil {
		t.Fatalf("writeFile ADR-999-external: %v", err)
	}

	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip",
		"docs/req",
		"docs/adr",
	)

	yamlContent := "adr_dirs:\n  - docs/adr\n  - " + externalDir + "\n"
	writeFile(t, dir, "trackfw.yaml", yamlContent)

	// ADR local não referenciado (deve gerar adr_orphan)
	adrLocalContent := "---\nstatus: Accepted\ndate: 2026-07-20\n---\n# ADR 001 Local\n"
	writeFile(t, dir, "docs/adr/ADR-001-local.md", adrLocalContent)

	// REQ e Roadmap validos linkando o ADR externo por caminho literal.
	reqContent := "---\nstatus: Open\ndate: 2026-07-20\nadr: " + filepath.Join(externalDir, "ADR-999-external.md") + "\nroadmap: docs/roadmaps/wip/ROADMAP-001.md\n---\n# REQ 001\nRoadmap: docs/roadmaps/wip/ROADMAP-001.md\nADR: " + filepath.Join(externalDir, "ADR-999-external.md") + "\n"
	writeFile(t, dir, "docs/req/REQ-001.md", reqContent)

	rmContent := "---\nstatus: WIP\ndate: 2026-07-20\n---\n# Roadmap 001\nREQ: REQ-001.md\n## Acceptance Criteria\n- AC1\n"
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-001.md", rmContent)

	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, warnings, err := ValidateUnfiltered()
	if err != nil {
		t.Fatalf("ValidateUnfiltered erro inesperado: %v", err)
	}

	// ADR-001-local.md (dentro do CWD) DEVE ser reportado em warnings (pois adr_orphan default é warning)
	if !hasWarning(warnings, "ADR-001-local.md") && !hasViolation(violations, "ADR-001-local.md") {
		t.Errorf("ADR local sem referência deveria ser marcado como órfão. Violations: %v, Warnings: %v", violations, warnings)
	}

	// ADR-999-external.md (fora do CWD) NÃO DEVE ser reportado como órfão em warnings nem violations
	if hasWarning(warnings, "ADR-999-external.md") || hasViolation(violations, "ADR-999-external.md") {
		t.Errorf("ADR externo fora do CWD NÃO deveria ser marcado como órfão. Violations: %v, Warnings: %v", violations, warnings)
	}
}

// TestAnalyzingState_NoFolderStatusViolation — roadmap em analyzing/ com status: analyzing
// não deve gerar folder_status nem traceid_state_mismatch.
func TestAnalyzingState_NoFolderStatusViolation(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/analyzing",
		"docs/roadmaps/wip",
		"docs/roadmaps/backlog",
	)
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	writeFile(t, dir, "docs/roadmaps/analyzing/ROADMAP-em-analise.md", `---
status: analyzing
date: 2026-07-26
---
# Roadmap: Em Análise

## Objetivo
Planejamento sem código ainda.
`)

	warnings, err := validateFolderStatusCoherence()
	if err != nil {
		t.Fatalf("validateFolderStatusCoherence() erro: %v", err)
	}
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-em-analise.md") {
			t.Errorf("roadmap em analyzing/ NÃO deve gerar folder_status warning, obteve: %q", w)
		}
	}
}

// TestAnalyzingState_WipLimitDoesNotCount — roadmap em analyzing/ NÃO deve ser contado pelo wip_limit.
func TestAnalyzingState_WipLimitDoesNotCount(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/analyzing", "docs/roadmaps/wip")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	// limit=1, 1 roadmap em wip e 1 em analyzing → não deve exceder o limite
	writeFile(t, dir, "trackfw.yaml", "wip_limit: 1\nwip_by_squad: false\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-em-wip.md", "# Roadmap: Em WIP\n\nREQ: REQ-001\n")
	writeFile(t, dir, "docs/roadmaps/analyzing/ROADMAP-em-analise.md", `---
status: analyzing
---
# Roadmap: Em Análise
`)

	_, warnings, err := validateWIPLimit()
	if err != nil {
		t.Fatalf("validateWIPLimit() erro: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("wip_limit NÃO deve contar roadmaps em analyzing/ — esperado 0 warnings, obteve: %v", warnings)
	}
}

// ---------------------------------------------------------------------------
// Testes note_orphan
// ---------------------------------------------------------------------------

// TestNoteOrphan_SemVault — projeto sem vault/ não gera nenhum warning.
func TestNoteOrphan_SemVault(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	msgs, err := validateNoteOrphan()
	if err != nil {
		t.Fatalf("validateNoteOrphan() erro: %v", err)
	}
	if len(msgs) != 0 {
		t.Errorf("projeto sem vault/ não deve gerar msgs, obteve: %v", msgs)
	}
}

// TestNoteOrphan_NotaOrfaGeraWarning — nota não linkada no index gera warning por default.
func TestNoteOrphan_NotaOrfaGeraWarning(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "vault/notes")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	// Nota órfã — não referenciada no index
	writeFile(t, dir, "vault/notes/minha-nota-2026-01-01.md", "# Minha nota\n")
	writeFile(t, dir, "vault/notes/index.md", "# Vault\n\n## Índice\n\n")

	msgs, err := validateNoteOrphan()
	if err != nil {
		t.Fatalf("validateNoteOrphan() erro: %v", err)
	}
	if len(msgs) == 0 {
		t.Error("esperado 1 msg para nota órfã, obteve 0")
	}
	// Validate() deve retornar exit 0 (warning por default, não violation)
	_, warnings, err2 := Validate()
	if err2 != nil {
		t.Fatalf("Validate() erro: %v", err2)
	}
	if !hasWarning(warnings, "minha-nota-2026-01-01.md") {
		t.Errorf("esperado warning contendo nota, obteve warnings: %v", warnings)
	}
}

// TestNoteOrphan_ElevadaAError — com rules: {note_orphan: error}, vira violation.
func TestNoteOrphan_ElevadaAError(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "vault/notes")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	writeFile(t, dir, "vault/notes/orfaa-2026-01-01.md", "# Órfã\n")
	writeFile(t, dir, "vault/notes/index.md", "# Vault\n\n## Índice\n\n")
	writeFile(t, dir, "trackfw.yaml", "rules:\n  note_orphan: error\n")

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() erro: %v", err)
	}
	if !hasViolation(violations, "orfaa-2026-01-01.md") {
		t.Errorf("esperado violation com note_orphan:error, obteve violations: %v", violations)
	}
}

// TestNoteOrphan_IndexNaoConta — index.md não é contada como nota órfã.
func TestNoteOrphan_IndexNaoConta(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "vault/notes")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	writeFile(t, dir, "vault/notes/index.md", "# Vault\n\n## Índice\n\n")

	msgs, err := validateNoteOrphan()
	if err != nil {
		t.Fatalf("validateNoteOrphan() erro: %v", err)
	}
	if len(msgs) != 0 {
		t.Errorf("index.md não deve ser contado como órfão, obteve: %v", msgs)
	}
}

// TestNoteOrphan_NotaLinkadaNaoGera — nota linkada no index não gera warning.
func TestNoteOrphan_NotaLinkadaNaoGera(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "vault/notes")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	writeFile(t, dir, "vault/notes/nota-ok-2026-01-01.md", "# Nota OK\n")
	writeFile(t, dir, "vault/notes/index.md", "# Vault\n\n## Índice\n\n- [nota-ok-2026-01-01](nota-ok-2026-01-01.md)\n")

	msgs, err := validateNoteOrphan()
	if err != nil {
		t.Fatalf("validateNoteOrphan() erro: %v", err)
	}
	if len(msgs) != 0 {
		t.Errorf("nota linkada não deve gerar msg, obteve: %v", msgs)
	}
}

// ---------------------------------------------------------------------------
// Testes P2/P3 — adicionados pelo ML-2A (REQ-2026-07-26-robustez-gates)
// ---------------------------------------------------------------------------

// TestContentHasMarker_CRLF_P3 — P3: marcador com campo vazio em arquivo CRLF
// não deve ser tratado como "presente" (gate precisa reprovar).
// Fixture: "REQ: \r\n" — campo vazio com terminação CRLF.
func TestContentHasMarker_CRLF_P3(t *testing.T) {
	t.Run("campo_vazio_crlf_nao_conta_como_presente", func(t *testing.T) {
		content := "# Roadmap\r\nREQ: \r\n## Seção\r\n"
		if contentHasMarker(content, []string{"REQ:"}) {
			t.Error("campo vazio com CRLF não deve ser tratado como marcador presente")
		}
	})
	t.Run("campo_preenchido_crlf_deve_contar", func(t *testing.T) {
		content := "# Roadmap\r\nREQ: REQ-001-titulo.md\r\n## Seção\r\n"
		if !contentHasMarker(content, []string{"REQ:"}) {
			t.Error("campo preenchido com CRLF deve ser tratado como marcador presente")
		}
	})
	t.Run("campo_vazio_lf_nao_conta_como_presente", func(t *testing.T) {
		content := "# Roadmap\nREQ: \n## Seção\n"
		if contentHasMarker(content, []string{"REQ:"}) {
			t.Error("campo vazio com LF não deve ser tratado como marcador presente")
		}
	})
}

// TestContentHasMarkerValue_VinculoEstrutural — ML-2A (REQ-2026-09-05, achado A2 da auditoria
// externa): contentHasMarkerValue deixa de casar o marcador como substring livre do documento
// inteiro e passa a exigir que ele seja a primeira coisa não-branca da LINHA, com um valor que
// não seja vazio nem um comentário HTML sozinho. Cada subteste afirma uma conclusão específica
// deste ML — declarada no comentário logo acima de cada um.
func TestContentHasMarkerValue_VinculoEstrutural(t *testing.T) {
	// Conclusão: um valor real, na forma canônica dos 3 geradores, continua sendo aceito —
	// a reescrita não regride o caso feliz que já funcionava.
	t.Run("valor_real_aceita", func(t *testing.T) {
		content := "## Linked ADR\nADR: docs/adr/ADR-2026-09-05-exemplo.md\n"
		if !contentHasMarkerValue(content, []string{"ADR:"}) {
			t.Error("ADR com valor real (caminho .md) deve ser aceito como vínculo")
		}
	})

	// Conclusão: as 7 grafias de campo vazio medidas no ML-1B (issue #278) continuam recusadas
	// depois da reescrita estrutural — a mudança de substring para linha não reabriu o defeito
	// que o ML-1B fechou.
	t.Run("sete_grafias_de_campo_vazio_recusa", func(t *testing.T) {
		grafias := []string{
			"ADR: \n",   // literal original (1 espaço + LF)
			"ADR:\n",    // sem espaço
			"ADR:  \n",  // dois espaços
			"ADR:   \n", // três espaços
			"ADR:\t\n",  // tab
			"ADR: \r\n", // CRLF com espaço
			"ADR:\r\n",  // CRLF sem espaço
		}
		for _, g := range grafias {
			content := "## Linked ADR\n" + g
			if contentHasMarkerValue(content, []string{"ADR:"}) {
				t.Errorf("grafia vazia %q não deve ser tratada como vínculo", g)
			}
		}
	})

	// Conclusão: achado A2 — um comentário HTML usado como placeholder de "ainda não
	// preenchido" (`ADR: <!-- preencher depois -->`) deixa de contar como vínculo.
	t.Run("comentario_html_placeholder_recusa", func(t *testing.T) {
		content := "## Linked ADR\nADR: <!-- preencher depois -->\n"
		if contentHasMarkerValue(content, []string{"ADR:"}) {
			t.Error("placeholder de comentário HTML não deve ser tratado como vínculo real")
		}
	})

	// Conclusão: achado A2 — prosa que menciona o marcador no meio de uma frase
	// ("veja a secao ADR: mais abaixo") deixa de contar como vínculo, porque o marcador não
	// é a primeira coisa não-branca da linha.
	t.Run("prosa_com_marcador_no_meio_recusa", func(t *testing.T) {
		content := "## Contexto\nveja a secao ADR: mais abaixo para detalhes\n"
		if contentHasMarkerValue(content, []string{"ADR:"}) {
			t.Error("prosa com o marcador no meio da frase não deve ser tratada como vínculo")
		}
	})

	// Conclusão: indentação pura (espaços/tabs) antes do marcador continua sendo tolerada —
	// não é decoração, é a mesma linha estruturalmente.
	t.Run("indentacao_antes_do_marcador_aceita", func(t *testing.T) {
		content := "## Linked ADR\n  \tADR: docs/adr/ADR-2026-09-05-exemplo.md\n"
		if !contentHasMarkerValue(content, []string{"ADR:"}) {
			t.Error("ADR indentado com espaços/tabs (sem outra decoração) deve ser aceito")
		}
	})

	// Conclusão: decoração ENTRE o nome do campo e ":" ("REQ (**reaberta**):") não é a mesma
	// coisa que decoração ANTES do marcador — a literal "REQ:" nem aparece nessa linha, nem por
	// substring nem por prefixo. A ancoragem por linha desta ML não causa nem resolve esse caso;
	// ele é recusado nas duas versões (antes e depois) porque o marcador, tal como configurado,
	// não está presente. É o caso que pegou KG no roadmap do dia anterior a este ML.
	t.Run("decoracao_entre_campo_e_dois_pontos_recusa_nas_duas_versoes", func(t *testing.T) {
		content := "## Context\nREQ (**reaberta**): docs/req/REQ-exemplo.md\n"
		if contentHasMarkerValue(content, []string{"REQ:"}) {
			t.Error("REQ (**reaberta**): não deve casar — a literal REQ: não existe nessa linha")
		}
	})
}

// TestFolderStatus_DiretorioNaoLegivel_P2 — P2: pasta de estado que EXISTE mas não pode ser
// lida (ENOTDIR — criada como arquivo regular) deve gerar warning, não silenciar.
// Vetor: "docs/roadmaps/analyzing" é um arquivo regular, não um diretório.
func TestFolderStatus_DiretorioNaoLegivel_P2(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps")
	// Criar "analyzing" como arquivo regular — os.ReadDir retornará ENOTDIR.
	writeFile(t, dir, "docs/roadmaps/analyzing", "eu sou um arquivo, nao um diretorio")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	warnings, err := validateFolderStatusCoherence()
	if err != nil {
		t.Fatalf("validateFolderStatusCoherence() erro inesperado: %v", err)
	}
	if !hasWarning(warnings, "could not read directory") {
		t.Errorf("esperado warning sobre diretório ilegível, obteve: %v", warnings)
	}
}

// TestFilenameUniqueness_DiretorioNaoLegivel_P2 — P2: pasta de estado que EXISTE mas não pode
// ser lida deve gerar violation, não silenciar (ENOTDIR via arquivo regular).
func TestFilenameUniqueness_DiretorioNaoLegivel_P2(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps")
	// "wip" como arquivo regular — os.ReadDir retornará ENOTDIR.
	writeFile(t, dir, "docs/roadmaps/wip", "eu sou um arquivo, nao um diretorio")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	violations, err := validateFilenameUniqueness()
	if err != nil {
		t.Fatalf("validateFilenameUniqueness() erro inesperado: %v", err)
	}
	if !hasViolation(violations, "could not read directory") {
		t.Errorf("esperado violation sobre diretório ilegível, obteve: %v", violations)
	}
}

// TestFilenameUniqueness_OrdemDeterministica_P3 — P3: mesma roadmap em dois estados
// deve produzir mensagem com estados em ordem alfabética entre execuções.
func TestFilenameUniqueness_OrdemDeterministica_P3(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/done")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-duplicado.md", "# Duplicado\n")
	writeFile(t, dir, "docs/roadmaps/done/ROADMAP-duplicado.md", "# Duplicado\n")
	chdir(t, dir)
	config.Reset()
	t.Cleanup(config.Reset)

	violations, err := validateFilenameUniqueness()
	if err != nil {
		t.Fatalf("validateFilenameUniqueness() erro: %v", err)
	}
	if len(violations) != 1 {
		t.Fatalf("esperado 1 violation, obteve %d: %v", len(violations), violations)
	}
	// Estados devem aparecer em ordem alfabética: [done wip]
	if !strings.Contains(violations[0], "[done wip]") {
		t.Errorf("estados devem estar em ordem alfabética (done antes de wip), obteve: %s", violations[0])
	}
}

// TestValidateBranchHasWIPRoadmap_TruncaMensagem — P3+P4: 4 candidatos devem gerar
// mensagem truncada em 3 + "e mais 1", em ordem alfabética, string exata.
func TestValidateBranchHasWIPRoadmap_TruncaMensagem(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir, "feat/minha-feature")
	// 4 roadmaps sem slug da branch → todos são candidatos, nenhum casa
	mkdirs(t, dir, "docs/roadmaps/wip")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-alpha.md", "REQ: REQ-001\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-bravo.md", "REQ: REQ-002\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-charlie.md", "REQ: REQ-003\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-delta.md", "REQ: REQ-004\n")
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, _, err := validateBranchHasWIPRoadmap()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("esperava violation com 4 candidatos sem slug correspondente")
	}
	// Exato: 3 primeiros em ordem alfabética + ", e mais 1"
	want := "ROADMAP-alpha.md, ROADMAP-bravo.md, ROADMAP-charlie.md, e mais 1"
	if !strings.Contains(violations[0], want) {
		t.Errorf("mensagem truncada esperada contendo %q, obteve: %s", want, violations[0])
	}
}

// ---------------------------------------------------------------------------
// ML-1A — REQ-2026-07-27-convergencia-templates-python
// Testes negativos que provam a cegueira das regras para artefatos Python.
// Estes testes DEVEM FALHAR contra o código atual — a falha é a evidência de P2.
// Reativados no ML-2A após convergência dos templates.
// ---------------------------------------------------------------------------

// TestADRDraft_ValidadorDetectaFormatoCanônico — ML-2A (reativado):
// Após convergência do template Python, ADRs gerados pelo CLI Python emitem
// "> Date: … | Status: Draft" no header. adrIsDraft() deve detectar a string
// e blocked_by_draft_adr deve disparar.
//
// Fixture: ADR no formato canônico Go/Node/Python (após ML-2A) + REQ canônica.
// Resultado esperado: violation disparada.
func TestADRDraft_ValidadorDetectaFormatoCanônico(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	// ADR no formato canônico (produzido pelo gerador Python após ML-2A):
	// header "| Status: Draft" inline — detectado por adrIsDraft().
	adrCanonicoContent := `---
status: Draft
date: 2026-07-27
author: ""
---

# ADR: auth strategy

> Date: 2026-07-27 | Status: Draft

## Context
<!-- What is the situation that motivates this decision? -->

## Decision
<!-- What was decided? -->

## Consequences
<!-- What are the positive and negative consequences of this decision? -->

## Alternatives Considered
<!-- What other options were evaluated and why were they rejected? -->
`
	writeFile(t, dir, "docs/adr/ADR-2026-07-27-auth-strategy.md", adrCanonicoContent)

	// REQ no formato canônico Go/Node: tem "> Date: … | Status: Open"
	// para que a verificação de Open passe, isolando o teste em adrIsDraft.
	reqCanonicalContent := `# REQ: Login

> Date: 2026-07-27 | Status: Open

## Motivation

## Acceptance Criteria

- [ ] criterio

## Linked ADR
ADR:

## Blocked by ADRs
- ADR-2026-07-27-auth-strategy.md (Draft)

## Linked Roadmap
Roadmap:
`
	writeFile(t, dir, "docs/req/REQ-2026-07-27-login.md", reqCanonicalContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	// Pré-condição: o ADR deve ser encontrado
	adrPath := filepath.Join(dir, "docs", "adr", "ADR-2026-07-27-auth-strategy.md")
	if _, err := os.Stat(adrPath); err != nil {
		t.Fatalf("pré-condição: ADR não encontrado em %s: %v", adrPath, err)
	}

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	// DEVE disparar violation — formato canônico contém "Status: Draft" que adrIsDraft detecta
	if len(violations) == 0 {
		t.Errorf("regressão: blocked_by_draft_adr não detectou ADR Draft no formato canônico. "+
			"ADR existe em %s, adrIsDraft() deve retornar true para '>Status: Draft' inline. violations: %v", adrPath, violations)
	}
}

// TestREQOpen_ValidadorDetectaFormatoCanônico — ML-2A (reativado):
// Após convergência do template Python, REQs geradas pelo CLI Python emitem
// "> Date: … | Status: Open" no header. validateREQsNotBlockedByDraftADRs() deve
// detectar a REQ e disparar violation ao encontrar ADR Draft no bloqueio.
//
// Fixture: REQ no formato canônico Go/Node/Python (após ML-2A) + ADR canônico Draft.
// Resultado esperado: violation disparada.
func TestREQOpen_ValidadorDetectaFormatoCanônico(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	// ADR no formato canônico Go/Node: tem "> Date: … | Status: Draft"
	// para que adrIsDraft() o detecte corretamente.
	adrCanonicalContent := `# ADR: Auth

> Date: 2026-07-27 | Status: Draft

## Context
context
`
	writeFile(t, dir, "docs/adr/ADR-2026-07-27-auth-draft.md", adrCanonicalContent)

	// REQ no formato canônico (produzida pelo gerador Python após ML-2A):
	// header "> Date: … | Status: Open" detectado pelo guard inicial.
	reqCanonicoContent := `---
status: Open
date: 2026-07-27
author: ""
adr: ""
roadmap: ""
---

# REQ: login

> Date: 2026-07-27 | Status: Open

## Motivation
<!-- Why is this requirement needed? What problem does it solve? -->

## Acceptance Criteria
- [ ] criterio 1

## Linked ADR
<!-- Reference the ADR that governs this requirement -->
ADR:

## Blocked by ADRs
- ADR-2026-07-27-auth-draft.md (Draft)

## Linked Roadmap
<!-- Reference the roadmap that implements this requirement -->
Roadmap:
`
	writeFile(t, dir, "docs/req/REQ-2026-07-27-login.md", reqCanonicoContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	// Pré-condição: ADR canônico deve ser detectado como Draft
	if !adrIsDraft("ADR-2026-07-27-auth-draft.md") {
		t.Fatalf("pré-condição falhou: adrIsDraft deve retornar true para ADR canônico com '| Status: Draft'")
	}

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	// DEVE disparar violation — formato canônico contém "Status: Open" que o guard detecta
	if len(violations) == 0 {
		t.Errorf("regressão: blocked_by_draft_adr não detectou REQ Open no formato canônico. "+
			"REQ tem '> Date: … | Status: Open' (inline) — deve ser detectada. violations: %v", violations)
	}
}

// TestWIPHasREQ_CRLF_Integracao — P3+P4: roadmap em wip com "REQ: \r\n" (CRLF vazio)
// deve emitir violation de wip_has_req. Testa a integração do contentHasMarker
// com validateWIPHasREQ (leitura de arquivo real, não mock).
func TestWIPHasREQ_CRLF_Integracao(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip")
	// Arquivo com CRLF: REQ: seguido de espaço + \r\n — campo vazio
	content := "REQ: \r\n## Acceptance Criteria\r\n- [ ] ok\r\n"
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-crlf.md", content)
	writeFile(t, dir, "trackfw.yaml", "roadmap_dir: docs/roadmaps\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateWIPHasREQ()
	if err != nil {
		t.Fatalf("validateWIPHasREQ() erro inesperado: %v", err)
	}
	if !hasViolation(violations, "wip but has no linked REQ") {
		t.Errorf("esperava violation de REQ vazio com CRLF, obteve: %v", violations)
	}
}

// ---------------------------------------------------------------------------
// ML-1A — REQ-2026-08-01-detectar-adr-nao-aceito-referenciado-por-req-concluida
// adrStatusIsNotAccepted() (helper canônico) + regra nova adr_accepted_when_req_done
// + correção da cegueira de blocked_by_draft_adr a Status: Proposed.
// ---------------------------------------------------------------------------

// adrFixtureContent monta o conteúdo de um ADR fixture com o status dado, alinhado
// entre frontmatter e cabeçalho (caso canônico bem formado).
func adrFixtureContent(status string) string {
	return "---\n" +
		"status: " + status + "\n" +
		"date: 2026-08-01\n" +
		"author: \"\"\n" +
		"---\n\n" +
		"# ADR: fixture\n\n" +
		"> Date: 2026-08-01 | Status: " + status + "\n\n" +
		"## Context\nctx\n\n" +
		"## Decision\ndecision\n"
}

// reqDoneFixtureContent monta um REQ Done canônico referenciando o basename de ADR
// dado via frontmatter `adr:` e via a seção "## Linked ADR" (mesmo campo "ADR:" que
// extractRefPath e validateRefTargetsExist já leem).
func reqDoneFixtureContent(adrRelPath string) string {
	return "---\n" +
		"status: Done\n" +
		"date: 2026-08-01\n" +
		"author: \"\"\n" +
		"adr: \"" + adrRelPath + "\"\n" +
		"roadmap: \"\"\n" +
		"---\n\n" +
		"# REQ: fixture\n\n" +
		"> Date: 2026-08-01 | Status: Done\n\n" +
		"## Motivation\nmotivo\n\n" +
		"## Acceptance Criteria\n- [x] feito\n\n" +
		"## Linked ADR\nADR: " + adrRelPath + "\n\n" +
		"## Linked Roadmap\nRoadmap:\n"
}

// TestADRAcceptedWhenREQDone_ProposedADR_Violates — REQ Done + ADR Proposed deve
// disparar violation citando os dois artefatos (REQ e ADR).
func TestADRAcceptedWhenREQDone_ProposedADR_Violates(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-proposed-fixture.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))
	writeFile(t, dir, "docs/req/REQ-2026-08-01-done-fixture.md", reqDoneFixtureContent(adrRel))
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("esperava violation para REQ Done com ADR Proposed, obteve nenhuma")
	}
	if !hasViolation(violations, "REQ-2026-08-01-done-fixture.md") {
		t.Errorf("mensagem deve citar a REQ, obteve: %v", violations)
	}
	if !hasViolation(violations, "ADR-2026-08-01-proposed-fixture.md") {
		t.Errorf("mensagem deve citar o ADR, obteve: %v", violations)
	}
}

// TestADRAcceptedWhenREQDone_DraftADR_Violates — REQ Done + ADR Draft também dispara
// (a definição de "não aceito" cobre os dois status, não só Proposed).
func TestADRAcceptedWhenREQDone_DraftADR_Violates(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-draft-fixture.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Draft"))
	writeFile(t, dir, "docs/req/REQ-2026-08-01-done-fixture.md", reqDoneFixtureContent(adrRel))
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("esperava violation para REQ Done com ADR Draft, obteve nenhuma")
	}
}

// TestADRAcceptedWhenREQDone_SupersededADR_SemViolation — "aceito" é por exclusão:
// Superseded não é Draft nem Proposed, então não deve violar mesmo com REQ Done.
func TestADRAcceptedWhenREQDone_SupersededADR_SemViolation(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-superseded-fixture.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Superseded"))
	writeFile(t, dir, "docs/req/REQ-2026-08-01-done-fixture.md", reqDoneFixtureContent(adrRel))
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("não esperava violation para ADR Superseded (aceito por exclusão), obteve: %v", violations)
	}
}

// TestADRAcceptedWhenREQDone_REQOpen_ProposedADR_SemViolationDaRegraNova — a regra
// nova só olha REQs Done; uma REQ Open com ADR Proposed é responsabilidade de
// blocked_by_draft_adr (se estiver na seção "## Blocked by ADRs"), não desta regra.
func TestADRAcceptedWhenREQDone_REQOpen_ProposedADR_SemViolationDaRegraNova(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-proposed-open-fixture.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))

	reqOpenContent := "---\n" +
		"status: Open\n" +
		"date: 2026-08-01\n" +
		"author: \"\"\n" +
		"adr: \"" + adrRel + "\"\n" +
		"roadmap: \"\"\n" +
		"---\n\n" +
		"# REQ: fixture aberta\n\n" +
		"> Date: 2026-08-01 | Status: Open\n\n" +
		"## Motivation\nmotivo\n\n" +
		"## Acceptance Criteria\n- [ ] pendente\n\n" +
		"## Linked ADR\nADR: " + adrRel + "\n\n" +
		"## Linked Roadmap\nRoadmap:\n"
	writeFile(t, dir, "docs/req/REQ-2026-08-01-open-fixture.md", reqOpenContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) != 0 {
		t.Errorf("não esperava violation de adr_accepted_when_req_done para REQ Open, obteve: %v", violations)
	}
}

// TestBlockedByDraftADR_REQOpen_ProposedADR_Violates — corrige a cegueira: antes,
// adrDraftStatusForRule só reconhecia "Status: Draft"; um ADR criado por `adr new`
// (o caminho normal, que emite Status: Proposed) bloqueando uma REQ Open não disparava
// nada. Agora deve disparar via blocked_by_draft_adr (nome da regra preservado).
func TestBlockedByDraftADR_REQOpen_ProposedADR_Violates(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-proposed-blocker.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))

	reqOpenContent := "# REQ: bloqueada por Proposed\n\n" +
		"> Date: 2026-08-01 | Status: Open\n\n" +
		"## Motivation\nmotivo\n\n" +
		"## Acceptance Criteria\n- [ ] pendente\n\n" +
		"## Linked ADR\nADR:\n\n" +
		"## Blocked by ADRs\n- ADR-2026-08-01-proposed-blocker.md (Proposed)\n\n" +
		"## Linked Roadmap\nRoadmap:\n"
	writeFile(t, dir, "docs/req/REQ-2026-08-01-blocked-fixture.md", reqOpenContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	// Pré-condição: sem a correção, o ADR não seria reconhecido como não-aceito.
	if !adrStatusIsNotAccepted(adrFixtureContent("Proposed")) {
		t.Fatalf("pré-condição falhou: adrStatusIsNotAccepted deve retornar true para Status: Proposed")
	}

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("regressão: blocked_by_draft_adr não detectou ADR Proposed bloqueando REQ Open")
	}
	if !hasViolation(violations, "REQ-2026-08-01-blocked-fixture.md") {
		t.Errorf("mensagem deve citar a REQ, obteve: %v", violations)
	}
	if !hasViolation(violations, "ADR-2026-08-01-proposed-blocker.md") {
		t.Errorf("mensagem deve citar o ADR, obteve: %v", violations)
	}
}

// TestBlockedByDraftADR_REQOpen_ProposedADR_CRLF_Violates — ROADMAP-2026-09-06-fecha-o-
// fail-open-do-guard-config-ilegivel-deixa-de-ser-silencio, ML-1H: afirma que uma REQ com CRLF
// (produtor em outro SO, mesmo cenário de ADR-2026-09-04 D1) segue detectando o bloqueio.
// parseBlockedADRs compara "## Blocked by ADRs" por igualdade EXATA de linha; sem
// integrations.NormalizeCRLF na entrada, o "\r" residual que strings.Split(content, "\n") deixa
// colado ao fim dessa linha quebra o match em silêncio -- medido primeiro na porta Python deste
// mesmo algoritmo (Windows ARM64), replicado aqui como o mesmo defeito, nunca antes exercitado em
// Go porque nenhum writeFile deste pacote jamais introduziu CRLF sozinho.
func TestBlockedByDraftADR_REQOpen_ProposedADR_CRLF_Violates(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-proposed-blocker-crlf.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))

	reqOpenContent := "# REQ: bloqueada por Proposed (CRLF)\r\n\r\n" +
		"> Date: 2026-08-01 | Status: Open\r\n\r\n" +
		"## Motivation\r\nmotivo\r\n\r\n" +
		"## Acceptance Criteria\r\n- [ ] pendente\r\n\r\n" +
		"## Linked ADR\r\nADR:\r\n\r\n" +
		"## Blocked by ADRs\r\n- ADR-2026-08-01-proposed-blocker-crlf.md (Proposed)\r\n\r\n" +
		"## Linked Roadmap\r\nRoadmap:\r\n"
	writeFile(t, dir, "docs/req/REQ-2026-08-01-blocked-fixture-crlf.md", reqOpenContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	violations, err := validateREQsNotBlockedByDraftADRs()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("regressão: blocked_by_draft_adr não detectou bloqueio numa REQ com CRLF")
	}
	if !hasViolation(violations, "REQ-2026-08-01-blocked-fixture-crlf.md") {
		t.Errorf("mensagem deve citar a REQ, obteve: %v", violations)
	}
	if !hasViolation(violations, "ADR-2026-08-01-proposed-blocker-crlf.md") {
		t.Errorf("mensagem deve citar o ADR, obteve: %v", violations)
	}
}

// TestADRAcceptedWhenREQDone_FrontmatterStatusVazio_CaiParaCabecalho — REQ com
// `status: ""` no frontmatter (campo presente mas vazio, formato real usado pelos
// geradores para campos não preenchidos) deve cair para o cabeçalho "| Status: Done"
// em vez de ser tratada como "não é Done" por engano.
func TestADRAcceptedWhenREQDone_FrontmatterStatusVazio_CaiParaCabecalho(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-01-proposed-fallback.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))

	reqContent := "---\n" +
		"status: \"\"\n" +
		"date: 2026-08-01\n" +
		"author: \"\"\n" +
		"adr: \"" + adrRel + "\"\n" +
		"roadmap: \"\"\n" +
		"---\n\n" +
		"# REQ: fixture status vazio no frontmatter\n\n" +
		"> Date: 2026-08-01 | Status: Done\n\n" +
		"## Motivation\nmotivo\n\n" +
		"## Acceptance Criteria\n- [x] feito\n\n" +
		"## Linked ADR\nADR: " + adrRel + "\n\n" +
		"## Linked Roadmap\nRoadmap:\n"
	writeFile(t, dir, "docs/req/REQ-2026-08-01-status-vazio-fixture.md", reqContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	if !reqStatusIsDone(reqContent) {
		t.Fatalf("reqStatusIsDone deve cair para o cabeçalho quando frontmatter status está vazio")
	}

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("esperava violation: REQ Done via cabeçalho (frontmatter status vazio) + ADR Proposed")
	}
}

// TestAdrStatusIsNotAccepted_FrontmatterOnly_SemLinhaDeCabecalho — ML-1D, divergência A
// da auditoria de paridade: um ADR pode ter frontmatter `status:` sem nenhuma linha de
// cabeçalho "| Status: X" (ex.: cabeçalho reescrito ou omitido). O resultado deve vir
// do frontmatter, não exigir o cabeçalho como pré-condição. Este é o caso que
// discriminava o Node (que lia só a linha de cabeçalho) do Go e do Python.
func TestAdrStatusIsNotAccepted_FrontmatterOnly_SemLinhaDeCabecalho(t *testing.T) {
	content := "---\nstatus: Proposed\ndate: 2026-08-01\n---\n\n# ADR: sem cabeçalho\n\n## Context\nctx\n"
	if !adrStatusIsNotAccepted(content) {
		t.Error("esperava true a partir do frontmatter mesmo sem linha de cabeçalho '| Status:'")
	}

	acceptedContent := "---\nstatus: Accepted\ndate: 2026-08-01\n---\n\n# ADR: sem cabeçalho\n\n## Context\nctx\n"
	if adrStatusIsNotAccepted(acceptedContent) {
		t.Error("frontmatter Accepted sem linha de cabeçalho não deve ser tratado como não-aceito")
	}
}

// TestAdrStatusIsNotAccepted_HeaderFallback — sem frontmatter, cai para o cabeçalho.
func TestAdrStatusIsNotAccepted_HeaderFallback(t *testing.T) {
	content := "# ADR: legado\n\n> Date: 2026-08-01 | Status: Proposed\n\n## Context\nctx\n"
	if !adrStatusIsNotAccepted(content) {
		t.Error("esperava true via fallback de cabeçalho para ADR sem frontmatter")
	}
}

// TestAdrStatusIsNotAccepted_FrontmatterPrecedeProse — o valor do frontmatter decide;
// uma menção solta a "Status: Draft" na prosa do corpo não deve enganar o helper
// (prova de que não é mais um strings.Contains ingênuo no corpo inteiro).
func TestAdrStatusIsNotAccepted_FrontmatterPrecedeProse(t *testing.T) {
	content := "---\nstatus: Accepted\ndate: 2026-08-01\n---\n\n" +
		"# ADR: x\n\n> Date: 2026-08-01 | Status: Accepted\n\n" +
		"## Context\nEste ADR substitui uma proposta anterior que ficou em Status: Draft por meses.\n"
	if adrStatusIsNotAccepted(content) {
		t.Error("frontmatter Accepted deve prevalecer sobre menção a 'Status: Draft' na prosa")
	}
}

// ---------------------------------------------------------------------------
// ML-1A — REQ-2026-08-02-backticks-em-campos-de-referencia-e-mensagem-de-sucesso-do-validate-no-python
// extractRefPath deve remover backticks, não só aspas, ao extrair o valor do campo
// ADR:/REQ:/Roadmap:. Sem isso, `` ADR: `docs/adr/X.md` (prosa) `` não termina em
// ".md" e a referência fica invisível em silêncio.
// ---------------------------------------------------------------------------

// TestADRAcceptedWhenREQDone_ADREntreBackticksSemFrontmatter_Violates — teste
// discriminante do backtick: REQ Done SEM `adr:` no frontmatter (como as 3 REQs reais
// do repositório), referenciando o ADR só no corpo via "ADR: `caminho` (prosa)". Antes
// da correção do ML-1A, extractRefPath não reconhecia esse valor como .md (o cutset de
// strings.Trim não incluía backtick) e a regra não enxergava a referência — provado
// abaixo por uma simulação inline do cutset antigo. Depois da correção, a mesma fixture
// deve violar adr_accepted_when_req_done porque o ADR está Proposed.
func TestADRAcceptedWhenREQDone_ADREntreBackticksSemFrontmatter_Violates(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/req", "docs/adr")

	adrRel := "docs/adr/ADR-2026-08-02-proposed-backtick-fixture.md"
	writeFile(t, dir, adrRel, adrFixtureContent("Proposed"))

	// REQ Done sem `adr:` no frontmatter (igual às 3 REQs reais afetadas) — a única
	// referência ao ADR está no corpo, entre backticks, seguida de prosa.
	reqContent := "---\n" +
		"status: Done\n" +
		"date: 2026-08-02\n" +
		"author: \"\"\n" +
		"roadmap: \"\"\n" +
		"---\n\n" +
		"# REQ: fixture com ADR entre backticks\n\n" +
		"> Date: 2026-08-02 | Status: Done\n\n" +
		"## Motivation\nmotivo\n\n" +
		"## Acceptance Criteria\n- [x] feito\n\n" +
		"## Linked ADR\nADR: `" + adrRel + "` (P1–P4; esta REQ é referenciada por prosa após o backtick)\n\n" +
		"## Linked Roadmap\nRoadmap:\n"
	writeFile(t, dir, "docs/req/REQ-2026-08-02-backtick-fixture.md", reqContent)
	writeFile(t, dir, "trackfw.yaml", "req_dir: docs/req\nadr_dirs:\n  - docs/adr\n")
	config.Reset()
	chdir(t, dir)
	t.Cleanup(config.Reset)

	// Pré-condição — prova do comportamento ANTES da correção: o cutset antigo de
	// strings.Trim (só aspas) não removia o backtick, então o token não terminava em
	// ".md" e a referência ficava invisível.
	rawField := "`" + adrRel + "`"
	oldTrim := strings.Trim(rawField, `"'`)
	if strings.HasSuffix(oldTrim, ".md") {
		t.Fatalf("pré-condição inválida: cutset antigo (sem backtick) não deveria produzir sufixo .md, obteve %q", oldTrim)
	}

	// Comportamento ATUAL — extractRefPath deve resolver a referência corretamente.
	if got := extractRefPath(reqContent, "ADR"); got != adrRel {
		t.Fatalf("extractRefPath deve resolver %q entre backticks, obteve %q", adrRel, got)
	}

	violations, err := validateADRAcceptedWhenREQDone()
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(violations) == 0 {
		t.Fatal("regressão do ML-1A: ADR entre backticks + prosa não foi detectado como não-aceito")
	}
	if !hasViolation(violations, "REQ-2026-08-02-backtick-fixture.md") {
		t.Errorf("mensagem deve citar a REQ, obteve: %v", violations)
	}
	if !hasViolation(violations, "ADR-2026-08-02-proposed-backtick-fixture.md") {
		t.Errorf("mensagem deve citar o ADR, obteve: %v", violations)
	}
}

// TestExtractRefPath_TresREQsReaisDoRepositorio — as 3 REQs reais do repositório sem
// `adr:` no frontmatter, cujo ADR só é referenciado no corpo entre backticks, devem ter
// o ADR resolvido pelo extrator após a correção do ML-1A.
// TestExtractRefPath_TresREQsReaisDoRepositorio — fixture-based: as 3 REQs reais do
// repositório sem `adr:` no frontmatter (adr: ""), cujo ADR só é referenciado no corpo
// entre backticks, devem ter o ADR resolvido pelo extrator.
//
// Reconciliation (ML-1B + ML-2A): afirma que extractRefPath resolve o ADR citado
// exclusivamente via backtick no corpo, para adr: "" no frontmatter, para cada um dos
// três formatos de REQ reais — e que o resultado é exatamente o caminho esperado
// (docs/adr/ADR-2026-07-26-principios-de-design-de-gates-verificaveis.md), não apenas
// um caminho terminado em .md. A asserção de identidade foi acrescentada no ML-2A
// (Hefesto Q2, 2026-09-22): sem ela, um parser diferentemente-quebrado que retornasse
// qualquer outro .md passaria em silêncio.
// O teste não lê do disco — usa fixtures inline capturadas em 2026-09-22 (ML-1B, REQ #396).
// A fixture preserva o detalhe discriminante: adr: "" com aspas duplas (não bare adr:),
// pois o caminho pelo extrator difere — see extractRefPath em validator.go.
func TestExtractRefPath_TresREQsReaisDoRepositorio(t *testing.T) {
	const adrRef = "docs/adr/ADR-2026-07-26-principios-de-design-de-gates-verificaveis.md"
	fixtures := []struct {
		name    string
		content string
	}{
		{
			name: "REQ-2026-07-27-roadmap-move-sincroniza-o-status-do-artefato.md",
			content: "---\nstatus: Done\ndate: 2026-07-27\nauthor: \"\"\nadr: \"\"\n" +
				"roadmap: \"docs/roadmaps/done/ROADMAP-2026-07-27-roadmap-move-sincroniza-o-status-do-artefato.md\"\n" +
				"---\n\n# REQ: roadmap move sincroniza o status do artefato\n\n" +
				"> Date: 2026-07-27 | Status: Done\n\n" +
				"## Linked ADR\n\nADR: `" + adrRef + "` (P1–P4)\n",
		},
		{
			name: "REQ-2026-07-27-integridade-das-referencias-e-ciclo-de-vida-da-req.md",
			content: "---\nstatus: Done\ndate: 2026-07-27\nauthor: \"\"\nadr: \"\"\n" +
				"roadmap: \"docs/roadmaps/done/ROADMAP-2026-07-27-integridade-das-referencias-e-ciclo-de-vida-da-req.md\"\n" +
				"---\n\n# REQ: integridade das referencias e ciclo de vida da REQ\n\n" +
				"> Date: 2026-07-27 | Status: Done\n\n" +
				"## Linked ADR\n\nADR: `" + adrRef + "` — os dois defeitos são casos de P2\n",
		},
		{
			name: "REQ-2026-07-27-convergencia-dos-templates-de-artefato-do-cli-python.md",
			content: "---\nstatus: Done\ndate: 2026-07-27\nauthor: \"\"\nadr: \"\"\n" +
				"roadmap: \"docs/roadmaps/done/ROADMAP-2026-07-27-convergencia-dos-templates-de-artefato-do-cli-python.md\"\n" +
				"---\n\n# REQ: convergencia dos templates de artefato do CLI Python\n\n" +
				"> Date: 2026-07-27 | Status: Done\n\n" +
				"## Linked ADR\n\nADR: `" + adrRef + "` — esta REQ é um caso de P2\n",
		},
	}

	for _, fix := range fixtures {
		t.Run(fix.name, func(t *testing.T) {
			got := extractRefPath(fix.content, "ADR")
			if got == "" {
				t.Fatalf("extractRefPath não resolveu o ADR de %q — regressão do ML-1A", fix.name)
			}
			if !strings.HasSuffix(got, ".md") {
				t.Errorf("ADR resolvido de %q deveria terminar em .md, obteve %q", fix.name, got)
			}
			// ML-2A (REQ #396): asserção de identidade — um parser diferentemente-quebrado
			// que retornasse qualquer outro caminho .md passaria nas asserções acima em silêncio.
			// O vizinho (validator_test.go:2222) já usava got != adrRel; este teste estava mais
			// fraco (Hefesto Q2, 2026-09-22).
			if got != adrRef {
				t.Errorf("extractRefPath(%q) = %q, want %q", fix.name, got, adrRef)
			}
		})
	}
}

// TestExtractRefPath_CorpusBacktickREF — controle de corpus (não-regressão por arquivo real):
// ao menos 1 REQ real em req_dir/ ainda satisfaz a propriedade de backtick-only ADR ref.
// Skips declarado quando os arquivos não existem (contexto de consumidor); reprova se
// presentes e a propriedade não se mantiver (regressão no upstream).
//
// Reconciliation (ML-1B + ML-2A): afirma que os arquivos de REQ reais neste repositório
// resolvem o ADR para o caminho exato docs/adr/ADR-2026-07-26-principios-de-design-de-
// gates-verificaveis.md — identidade, não apenas sufixo .md (Hefesto Q2, 2026-09-22).
// Controle de não-regressão por corpus, distinto do teste de fixture acima.
func TestExtractRefPath_CorpusBacktickREF(t *testing.T) {
	// Todos os 3 arquivos de corpus citam o mesmo ADR (verificado em 2026-09-23, ML-2A).
	const adrRef = "docs/adr/ADR-2026-07-26-principios-de-design-de-gates-verificaveis.md"

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Skipf("não foi possível resolver raiz do repositório: %v", err)
	}

	reqs := []string{
		"docs/req/REQ-2026-07-27-roadmap-move-sincroniza-o-status-do-artefato.md",
		"docs/req/REQ-2026-07-27-integridade-das-referencias-e-ciclo-de-vida-da-req.md",
		"docs/req/REQ-2026-07-27-convergencia-dos-templates-de-artefato-do-cli-python.md",
	}

	found := 0
	for _, rel := range reqs {
		content, err := os.ReadFile(filepath.Join(repoRoot, rel))
		if err != nil {
			t.Logf("corpus: %q ausente — contexto de consumidor, ignorado", rel)
			continue
		}
		found++
		rel := rel // capture
		t.Run(rel, func(t *testing.T) {
			got := extractRefPath(string(content), "ADR")
			if got == "" {
				t.Errorf("CORPUS REGRESSION: extractRefPath não resolveu o ADR de %q — o arquivo real divergiu da fixture", rel)
			}
			// ML-2A: asserção de identidade — sufixo .md não é suficiente (Hefesto Q2).
			if got != "" && got != adrRef {
				t.Errorf("CORPUS REGRESSION: extractRefPath(%q) = %q, want %q — o caminho resolvido divergiu do esperado", rel, got, adrRef)
			}
		})
	}
	if found == 0 {
		t.Skip("corpus/backtick-ref: nenhum arquivo de REQ real encontrado — contexto de consumidor, skip declarado")
	}
	t.Logf("corpus/backtick-ref: %d/%d arquivos encontrados e verificados", found, len(reqs))
}

// ─────────────────────────────────────────────────────────────────────────────
// ML-3B tests: roadmap_gate_coverage, roadmap_wave0_required, roadmap_duplicate_label
// ─────────────────────────────────────────────────────────────────────────────

// AC11 reconciliation for ML-3B validator tests (one sentence per test):
//
//   TestValidateRoadmapGateCoverage_AC7_ExitOneIntact
//     Affirms: a wip roadmap whose Wave 0 gate is the intact exit 1 placeholder AND has a
//     non-pending ML triggers roadmap_gate_coverage — work has started and the placeholder
//     must be replaced (AC7 arm a with ML-4D discriminant).
//
//   TestValidateRoadmapGateCoverage_AC7_BlockDeleted
//     Affirms: a wip roadmap whose Wave 0 **Gates da wave:** block has been deleted entirely
//     AND has a non-pending ML triggers roadmap_gate_coverage — the naïve discriminant
//     ("is exit 1 present?") would pass here, proving that the correct discriminant
//     (loss of gate coverage) is necessary (AC7 arm b).
//
//   TestValidateRoadmapGateCoverage_AC7_RealGate
//     Affirms: a wip roadmap whose Wave 0 gate contains a real command does NOT trigger
//     roadmap_gate_coverage — a replaced gate is a correct artifact (AC7 counter-arm).
//
//   TestValidateRoadmapGateCoverage_AC7_FreshScaffoldNotCharged
//     Affirms: a freshly scaffolded wip roadmap (all MLs ⬜ Pendente, Wave 0 gate still
//     the template exit 1 placeholder) does NOT trigger roadmap_gate_coverage — the
//     "ciclo limpo" case: roadmap new → move to wip → validate must pass RC=0 because
//     ML-0A has not yet been worked (ML-4D discriminant, REQ #392).
//
//   TestValidateRoadmapGateCoverage_AC7_WorkStartedFiresWithPlaceholder
//     Affirms: when at least one ML is ✅ Concluído and Wave 0 still has the exit 1
//     placeholder gate, roadmap_gate_coverage fires — the early-return for all-pending
//     MLs does not disable the rule for roadmaps where work has started (ML-4D contra-braço).
//
//   TestValidateRoadmapGateCoverage_AC7bis_WipMissingWave0
//     Affirms: a wip roadmap that has no ## Wave 0 heading triggers roadmap_wave0_required —
//     renaming the Wave 0 heading is the AC7-bis tier of the attack surface.
//
//   TestValidateRoadmapGateCoverage_AC7bis_DoneNotCharged
//     Affirms: a done/ roadmap without ## Wave 0 does NOT trigger roadmap_wave0_required —
//     done/ is not reévaluated (154 of 192 done/ roadmaps pre-date the convention;
//     ADR-2026-09-18 decision 8 explicitly rejects retroactive charging).
//
//   TestValidateRoadmapGateCoverage_AC8_DuplicateWaveWip
//     Affirms: a wip roadmap with two ## Wave 0 headings triggers roadmap_duplicate_label —
//     duplicates were silently invisible before; they now fail closed.
//
//   TestValidateRoadmapGateCoverage_AC8bis_BacklogNotCharged
//     Affirms: a backlog/ roadmap carrying the exit 1 placeholder does NOT trigger
//     roadmap_gate_coverage or roadmap_wave0_required — backlog roadmaps legitimately
//     carry the scaffold placeholder (ADR-2026-09-18 decision 6-bis).

// minimalTrackfwYaml returns a minimal trackfw.yaml for a test fixture.
const minimalTrackfwYaml = `roadmap_dir: docs/roadmaps
req_dir: docs/req
adr_dirs: [docs/adr]
`

// roadmapWithWave0RealGate is a minimal roadmap with a real Wave 0 gate.
const roadmapWithWave0RealGate = `---
status: wip
---
# Roadmap: Gate Test

REQ: docs/req/REQ-test.md

## Status Legend
⬜ Pendente · 🔄 Em andamento · ✅ Concluído · ❌ Bloqueado

## Wave 0 — Threat Model

### ML-0A — Threat model
**Status:** ✅ Concluído

**Gates da wave:**
` + "```bash\n" + `test -f docs/evidence.md || { echo 'missing'; exit 1; }
` + "```\n"

// roadmapWithWave0PlaceholderGate is a minimal roadmap with the exit 1 placeholder intact.
const roadmapWithWave0PlaceholderGate = `---
status: wip
---
# Roadmap: Gate Test

REQ: docs/req/REQ-test.md

## Wave 0 — Threat Model

### ML-0A — Threat model
**Status:** ✅ Concluído

**Gates da wave:**
` + "```bash\n" + `exit 1  # placeholder gate fails closed until ML-0A replaces it — see docs/cli-parity.md
` + "```\n"

// roadmapWithWave0NoGateBlock is a Wave 0 that had its **Gates da wave:** block deleted.
const roadmapWithWave0NoGateBlock = `---
status: wip
---
# Roadmap: Gate Test

REQ: docs/req/REQ-test.md

## Wave 0 — Threat Model

### ML-0A — Threat model
**Status:** ✅ Concluído

`

// roadmapWithNoWave0 is a roadmap without any ## Wave 0 heading.
const roadmapWithNoWave0 = `---
status: wip
---
# Roadmap: Gate Test

REQ: docs/req/REQ-test.md

## Wave 1 — Implementation

### ML-1A — Work
**Status:** ✅ Concluído
`

// roadmapWithDuplicateWave0 is a roadmap with two ## Wave 0 headings.
const roadmapWithDuplicateWave0 = `---
status: wip
---
# Roadmap: Duplicate Gate Test

REQ: docs/req/REQ-test.md

## Wave 0 — Threat Model

### ML-0A — Threat model
**Status:** ✅ Concluído

**Gates da wave:**
` + "```bash\n" + `test -f docs/evidence.md || { echo 'missing'; exit 1; }
` + "```\n" + `

## Wave 0 — Threat Model (scaffold residual)

### ML-0A — Threat model (copy)
**Status:** ⬜ Pendente
`

func TestValidateRoadmapGateCoverage_AC7_ExitOneIntact(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-gate-placeholder.md", roadmapWithWave0PlaceholderGate)
	chdir(t, dir)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	// #460: a mensagem passou a nomear a causa. Afirmar "is still the placeholder"
	// e mais estrito que o antigo "placeholder or absent", que casava tambem quando
	// a causa era outra — inclusive a posicional, que era o defeito relatado.
	if !hasViolation(violations, "roadmap_gate_coverage") && !hasViolation(violations, "gate_coverage") &&
		!hasViolation(violations, "is still the placeholder") {
		t.Errorf("expected roadmap_gate_coverage violation for exit 1 placeholder, got violations: %v", violations)
	}
}

func TestValidateRoadmapGateCoverage_AC7_BlockDeleted(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-gate-deleted.md", roadmapWithWave0NoGateBlock)
	chdir(t, dir)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	// #460: bloco apagado e causa PROPRIA, e a instrucao dela e escrever o bloco —
	// nao "substituir o exit 1", que era o que a mensagem antiga mandava fazer.
	if !hasViolation(violations, "has no gate block") {
		t.Errorf("expected roadmap_gate_coverage violation for deleted gate block, got violations: %v", violations)
	}
}

func TestValidateRoadmapGateCoverage_AC7_RealGate(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-real-gate.md", roadmapWithWave0RealGate)
	chdir(t, dir)

	// roadmap_gate_coverage is at error severity (absent from ruleDefaults — falls through to
	// violations, not warnings).  Scan both slices so this test cannot be vacuous.
	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, v := range violations {
		// "Wave 0 gate" e o prefixo comum das tres mensagens do #460, entao o
		// negativo continua pegando falso alarme venha pela causa que vier.
		if strings.Contains(v, "Wave 0 gate") && strings.Contains(v, "ROADMAP-real-gate") {
			t.Errorf("roadmap_gate_coverage false alarm on real gate (violations): %q", v)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "Wave 0 gate") && strings.Contains(w, "ROADMAP-real-gate") {
			t.Errorf("roadmap_gate_coverage false alarm on real gate (warnings): %q", w)
		}
	}
}

func TestValidateRoadmapGateCoverage_AC7bis_WipMissingWave0(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-no-wave0.md", roadmapWithNoWave0)
	chdir(t, dir)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if !hasViolation(violations, "Wave 0") {
		t.Errorf("expected roadmap_wave0_required violation for wip roadmap without Wave 0, got violations: %v", violations)
	}
}

func TestValidateRoadmapGateCoverage_AC7bis_DoneNotCharged(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	// done/ roadmap without Wave 0 — must NOT trigger roadmap_wave0_required.
	const doneNoWave0 = `---
status: done
---
# Roadmap: No Wave 0

## Wave 1 — Implementation

### ML-1A — Work
**Status:** ✅ Concluído
`
	writeFile(t, dir, "docs/roadmaps/done/ROADMAP-done-no-wave0.md", doneNoWave0)
	chdir(t, dir)

	// roadmap_wave0_required is at error severity (absent from ruleDefaults — falls through to
	// violations, not warnings).  Scan both slices so this test cannot be vacuous.
	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, v := range violations {
		if strings.Contains(v, "Wave 0") && strings.Contains(v, "ROADMAP-done-no-wave0") {
			t.Errorf("roadmap_wave0_required false alarm on done/ roadmap (violations): %q", v)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "Wave 0") && strings.Contains(w, "ROADMAP-done-no-wave0") {
			t.Errorf("roadmap_wave0_required false alarm on done/ roadmap (warnings): %q", w)
		}
	}
}

func TestValidateRoadmapGateCoverage_AC8_DuplicateWaveWip(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-dup-wave.md", roadmapWithDuplicateWave0)
	chdir(t, dir)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if !hasViolation(violations, "duplicate") {
		t.Errorf("expected roadmap_duplicate_label violation for duplicate ## Wave 0, got violations: %v", violations)
	}
}

func TestValidateRoadmapGateCoverage_AC8bis_BacklogNotCharged(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	// backlog/ roadmap with exit 1 placeholder — legitimately unstarted, must NOT fire.
	const backlogWithPlaceholder = `---
status: backlog
---
# Roadmap: Backlog Gate Test

## Wave 0 — Threat Model

### ML-0A — Threat model
**Status:** ⬜ Pendente

**Gates da wave:**
` + "```bash\n" + `exit 1  # placeholder gate fails closed until ML-0A replaces it — see docs/cli-parity.md
` + "```\n"
	writeFile(t, dir, "docs/roadmaps/backlog/ROADMAP-backlog-placeholder.md", backlogWithPlaceholder)
	chdir(t, dir)

	// roadmap_gate_coverage and roadmap_wave0_required are at error severity (absent from
	// ruleDefaults); scan both violations and warnings to avoid a vacuous counter-arm.
	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, v := range violations {
		if (strings.Contains(v, "Wave 0 gate") || strings.Contains(v, "Wave 0")) &&
			strings.Contains(v, "ROADMAP-backlog-placeholder") {
			t.Errorf("AC8-bis: false alarm on backlog/ roadmap (violations): %q", v)
		}
	}
	for _, w := range warnings {
		if (strings.Contains(w, "Wave 0 gate") || strings.Contains(w, "Wave 0")) &&
			strings.Contains(w, "ROADMAP-backlog-placeholder") {
			t.Errorf("AC8-bis: false alarm on backlog/ roadmap (warnings): %q", w)
		}
	}
}

// TestValidateRoadmapGateCoverage_AC7_FreshScaffoldNotCharged affirms: a freshly
// scaffolded wip roadmap (all MLs ⬜ Pendente, Wave 0 gate still the template exit 1
// placeholder) does NOT trigger roadmap_gate_coverage.  This is the "ciclo limpo"
// case: roadmap new → roadmap move wip → validate must return RC=0, because ML-0A
// has not yet been worked and the placeholder is legitimate.  (ML-4D discriminant,
// REQ #392 — closes the ADR-2026-07-31 regression reintroduced via ML-4C.)
func TestValidateRoadmapGateCoverage_AC7_FreshScaffoldNotCharged(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	const freshScaffold = `---
status: wip
---
# Roadmap: Fresh Roadmap

REQ: docs/req/REQ-test.md

## Acceptance Criteria
- [ ] item 1

## Wave 0 — Threat Model

### ML-0A — Threat model for this roadmap
**Status:** ⬜ Pendente

**Gates da wave:**
` + "```bash\n" + `exit 1  # placeholder gate fails closed until ML-0A replaces it — see docs/cli-parity.md
` + "```\n" + `
## Wave 1 — Implementation

### ML-1A — First task
**Status:** ⬜ Pendente
`
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-fresh-scaffold.md", freshScaffold)
	chdir(t, dir)

	// roadmap_gate_coverage is at error severity; scan both slices to avoid vacuity.
	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, v := range violations {
		if strings.Contains(v, "Wave 0 gate") && strings.Contains(v, "ROADMAP-fresh-scaffold") {
			t.Errorf("roadmap_gate_coverage false alarm on fresh scaffold with all-pending MLs (violations): %q", v)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "Wave 0 gate") && strings.Contains(w, "ROADMAP-fresh-scaffold") {
			t.Errorf("roadmap_gate_coverage false alarm on fresh scaffold with all-pending MLs (warnings): %q", w)
		}
	}
}

// TestValidateRoadmapGateCoverage_AC7_WorkStartedFiresWithPlaceholder affirms: a wip
// roadmap where at least one ML has moved past pending (✅ Concluído) AND Wave 0 still
// has the exit 1 placeholder gate DOES trigger roadmap_gate_coverage.  This is the
// contra-braço of the ML-4D discriminant: the early-return on all-pending must not
// disable the rule for roadmaps where work has started.
func TestValidateRoadmapGateCoverage_AC7_WorkStartedFiresWithPlaceholder(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	const workStarted = `---
status: wip
---
# Roadmap: Work Started

REQ: docs/req/REQ-test.md

## Wave 0 — Threat Model

### ML-0A — Threat model for this roadmap
**Status:** ⬜ Pendente

**Gates da wave:**
` + "```bash\n" + `exit 1  # placeholder gate fails closed until ML-0A replaces it — see docs/cli-parity.md
` + "```\n" + `
## Wave 1 — Implementation

### ML-1A — First task (already done)
**Status:** ✅ Concluído
`
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-work-started.md", workStarted)
	chdir(t, dir)

	violations, _, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if !hasViolation(violations, "is still the placeholder") {
		t.Errorf("expected roadmap_gate_coverage violation when work has started and gate is still placeholder, got violations: %v", violations)
	}
}

// TestValidateRoadmapGateCoverage_AC7bis_BlockedNotCharged asserts CONCLUSION: a
// blocked/ roadmap without ## Wave 0 does NOT trigger roadmap_wave0_required.
// Retroactivity argument: same as done/ — blocked/ roadmaps may pre-date the
// Wave 0 convention (ADR-2026-09-18 decision 8 + ML-4B narrowing; see
// validator_roadmap_gates.go header for the measured 1-roadmap justification).
func TestValidateRoadmapGateCoverage_AC7bis_BlockedNotCharged(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing", "docs/req", "docs/adr")
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYaml)
	const blockedNoWave0 = `---
status: blocked
---
# Roadmap: Blocked No Wave 0

## Wave 1 — Implementation

### ML-1A — Work
**Status:** ❌ Bloqueado
`
	writeFile(t, dir, "docs/roadmaps/blocked/ROADMAP-blocked-no-wave0.md", blockedNoWave0)
	chdir(t, dir)

	violations, warnings, err := Validate()
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, v := range violations {
		if strings.Contains(v, "Wave 0") && strings.Contains(v, "ROADMAP-blocked-no-wave0") {
			t.Errorf("roadmap_wave0_required false alarm on blocked/ roadmap (violations): %q", v)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "Wave 0") && strings.Contains(w, "ROADMAP-blocked-no-wave0") {
			t.Errorf("roadmap_wave0_required false alarm on blocked/ roadmap (warnings): %q", w)
		}
	}
}

// ---------------------------------------------------------------------------
// ML-1A + ML-1B (REQ-2026-09-28): Roadmap→REQ classifica stale/ambíguo/inexistente
// ---------------------------------------------------------------------------

// Fixture YAML mínimo (flat) para os testes de ref_targets_exist.
const minimalTrackfwYamlForRefTargets = `roadmap_dir: docs/roadmaps
req_dir: docs/req
adr_dirs: [docs/adr]
`

// TestRefTargetsExist_ReqStale_HefestoDir — ML-1A: roadmap aponta para
// docs/req/hefesto/REQ-X.md, mas o arquivo real está em docs/req/REQ-X.md
// (layout flat). Deve emitir "stale path", não "does not exist".
//
// Frase de Reconciliação (Regra Dura): este teste afirma que o predicado
// filepath.Dir(ref) != "." entra no fallback para refs com componente de
// agente ("hefesto") — caso motivador do #452. Se o predicado fosse
// isStaleRoadmapStateRef (o mirror literal), "hefesto" não estaria em
// agentNamespaceStateNames e o fallback não rodaria; o teste produziria
// "does not exist" e falharia.
func TestRefTargetsExist_ReqStale_HefestoDir(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	// REQ existe no layout flat (docs/req/REQ-...md).
	writeFile(t, dir, "docs/req/REQ-2026-09-28-hefesto-stale-fixture.md", "# REQ\n")
	// Roadmap aponta para o caminho com subdirectório "hefesto/" (que não existe).
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-hefesto-stale.md",
		`req: "docs/req/hefesto/REQ-2026-09-28-hefesto-stale-fixture.md"
# Roadmap: test hefesto stale
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasStale := false
	hasNotExist := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-hefesto-stale.md") {
			if strings.Contains(w, "stale path") {
				hasStale = true
			}
			if strings.Contains(w, "does not exist") {
				hasNotExist = true
			}
		}
	}

	if !hasStale {
		t.Errorf("esperado aviso de stale path para ref com dir 'hefesto/', mas não apareceu. warnings=%v", warnings)
	}
	if hasNotExist {
		t.Errorf("não esperado 'does not exist' para REQ que existe por basename; o predicado isStaleRoadmapStateRef teria falhado aqui. warnings=%v", warnings)
	}
}

// TestRefTargetsExist_ReqDeleted — ML-1A: REQ não existe em lugar nenhum →
// violação "does not exist" (comportamento preservado).
//
// Frase de Reconciliação: este teste afirma que referências para REQs
// genuinamente ausentes (nenhum arquivo de mesmo basename) continuam
// produzindo "does not exist".
func TestRefTargetsExist_ReqDeleted(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-req-deleted.md",
		`req: "docs/req/hefesto/REQ-2026-09-28-deleted.md"
# Roadmap: test req deleted
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasNotExist := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-req-deleted.md") && strings.Contains(w, "does not exist") {
			hasNotExist = true
		}
	}
	if !hasNotExist {
		t.Errorf("esperado 'does not exist' para REQ ausente, mas não apareceu. warnings=%v", warnings)
	}
}

// TestRefTargetsExist_ReqBareName — ML-1A: ref sem componente de diretório
// ("REQ-flag-source.md") deve produzir "does not exist" mesmo que um arquivo
// com esse basename exista — análogo ao Cenário 25 de check-gates-falsify.sh.
//
// Frase de Reconciliação: este teste afirma que o predicado
// filepath.Dir(ref) == "." bloqueia o fallback por basename para referências
// sem diretório, preservando a garantia do Cenário 25.
func TestRefTargetsExist_ReqBareName(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	// REQ existe no layout flat, mas o roadmap aponta só pelo basename (sem diretório).
	writeFile(t, dir, "docs/req/REQ-flag-source.md", "# REQ\n")
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-bare-ref.md",
		`req: "REQ-flag-source.md"
# Roadmap: test bare ref
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasNotExist := false
	hasStale := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-bare-ref.md") {
			if strings.Contains(w, "does not exist") {
				hasNotExist = true
			}
			if strings.Contains(w, "stale path") {
				hasStale = true
			}
		}
	}
	if !hasNotExist {
		t.Errorf("esperado 'does not exist' para ref sem diretório (Cenário 25), mas não apareceu. warnings=%v", warnings)
	}
	if hasStale {
		t.Errorf("não esperado stale path para ref sem diretório; o fallback deve ser bloqueado. warnings=%v", warnings)
	}
}

// TestRefTargetsExist_ReqAmbiguous — ML-1A: dois arquivos com o mesmo
// basename em localizações diferentes → aviso "ambiguous".
//
// Usa o layout por-estado legado (docs/req/wip/ e docs/req/done/) que é
// lido pelo resolveREQFiles em modo flat via o caso 2 (req_dir/<estado>/).
//
// Frase de Reconciliação: este teste afirma que, quando o basename de um
// ref de REQ aparece em mais de um arquivo descoberto por resolveREQFiles,
// o validador emite "ambiguous" em vez de resolver silenciosamente.
func TestRefTargetsExist_ReqAmbiguous(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/req/wip", "docs/req/done",
		"docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	// Dois arquivos com mesmo basename em estados diferentes (layout por-estado legado).
	writeFile(t, dir, "docs/req/wip/REQ-2026-09-28-dup.md", "# REQ wip\n")
	writeFile(t, dir, "docs/req/done/REQ-2026-09-28-dup.md", "# REQ done\n")
	// Roadmap aponta para caminho que não existe (mas basename existe em dois lugares).
	writeFile(t, dir, "docs/roadmaps/wip/ROADMAP-ambiguous-req.md",
		`req: "docs/req/backlog/REQ-2026-09-28-dup.md"
# Roadmap: test ambiguous req
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasAmbiguous := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-ambiguous-req.md") && strings.Contains(w, "ambiguous") {
			hasAmbiguous = true
		}
	}
	if !hasAmbiguous {
		t.Errorf("esperado aviso 'ambiguous' para basename com duas ocorrências, mas não apareceu. warnings=%v", warnings)
	}
}

// TestRefTargetsExist_BacklogScanned — ML-1B: roadmap em backlog/ com
// referência de REQ quebrada deve agora gerar violação (antes, backlog não
// era varrido e o defeito passava silencioso).
//
// Frase de Reconciliação: este teste afirma que a expansão do dirs para
// incluir backlog faz refs quebradas em roadmaps de backlog serem detectadas.
func TestRefTargetsExist_BacklogScanned(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	writeFile(t, dir, "docs/roadmaps/backlog/ROADMAP-backlog-broken-req.md",
		`req: "docs/req/REQ-2026-09-28-backlog-missing.md"
# Roadmap: test backlog scanned
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasViolation := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-backlog-broken-req.md") && strings.Contains(w, "does not exist") {
			hasViolation = true
		}
	}
	if !hasViolation {
		t.Errorf("esperado violation para REQ inexistente em roadmap de backlog/, mas não apareceu (ML-1B: backlog deve ser varrido). warnings=%v", warnings)
	}
}

// TestRefTargetsExist_AnalyzingScanned — ML-1B: roadmap em analyzing/ com
// referência de REQ quebrada deve gerar violação.
//
// Frase de Reconciliação: este teste afirma que a expansão do dirs para
// incluir analyzing faz refs quebradas em roadmaps de analyzing serem detectadas.
func TestRefTargetsExist_AnalyzingScanned(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir,
		"docs/roadmaps/wip", "docs/roadmaps/backlog", "docs/roadmaps/blocked",
		"docs/roadmaps/done", "docs/roadmaps/analyzing",
		"docs/req", "docs/adr",
	)
	writeFile(t, dir, "trackfw.yaml", minimalTrackfwYamlForRefTargets)
	writeFile(t, dir, "docs/roadmaps/analyzing/ROADMAP-analyzing-broken-req.md",
		`req: "docs/req/REQ-2026-09-28-analyzing-missing.md"
# Roadmap: test analyzing scanned
`)
	chdir(t, dir)

	warnings, err := validateRefTargetsExist()
	if err != nil {
		t.Fatalf("validateRefTargetsExist() error: %v", err)
	}

	hasViolation := false
	for _, w := range warnings {
		if strings.Contains(w, "ROADMAP-analyzing-broken-req.md") && strings.Contains(w, "does not exist") {
			hasViolation = true
		}
	}
	if !hasViolation {
		t.Errorf("esperado violation para REQ inexistente em roadmap de analyzing/, mas não apareceu (ML-1B: analyzing deve ser varrido). warnings=%v", warnings)
	}
}
