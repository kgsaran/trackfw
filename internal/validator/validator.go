package validator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kgsaran/trackfw/internal/config"
	"github.com/kgsaran/trackfw/internal/integrations"
	"github.com/kgsaran/trackfw/internal/pathguard"
	"github.com/kgsaran/trackfw/internal/translog"
)

// BaselineFile representa o conteúdo de .trackfw-baseline.json
type BaselineFile struct {
	Created    string   `json:"created"`
	Violations []string `json:"violations"`
	Warnings   []string `json:"warnings"`
}

const baselineFileName = ".trackfw-baseline.json"

// LoadBaseline lê .trackfw-baseline.json do CWD. Retorna nil se não existir.
func LoadBaseline() (*BaselineFile, error) {
	data, err := readRegularFile(baselineFileName)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bf BaselineFile
	if err := json.Unmarshal(data, &bf); err != nil {
		return nil, fmt.Errorf("error reading baseline: %w", err)
	}
	return &bf, nil
}

// SaveBaseline salva violations e warnings atuais em .trackfw-baseline.json.
func SaveBaseline(violations, warnings []string) error {
	bf := BaselineFile{
		Created:    time.Now().UTC().Format(time.RFC3339),
		Violations: violations,
		Warnings:   warnings,
	}
	data, err := json.MarshalIndent(bf, "", "  ")
	if err != nil {
		return err
	}
	// Guard before write: baselineFileName is relative to CWD (= project root).
	// Root: EvalSymlinks(Getwd()) — macOS /tmp→/private/tmp invariant.
	// Guard precedes WriteFile so a refused destination creates no stray file.
	// Fail closed: if Getwd() fails we cannot verify containment, so we refuse the write.
	cwd, cwdErr := getwdFn()
	if cwdErr != nil {
		return pathguard.RefuseUnverifiableRoot(baselineFileName, cwdErr)
	}
	baselineRoot := cwd
	if resolved, resolveErr := filepath.EvalSymlinks(cwd); resolveErr == nil {
		baselineRoot = resolved
	}
	absBaseline := filepath.Join(baselineRoot, baselineFileName)
	if guardErr := pathguard.RejectAndReport(baselineRoot, absBaseline); guardErr != nil {
		return guardErr
	}
	// write-containment-allowed: guarded by pathguard.RejectSymlinks above (fail-closed on Getwd error)
	return os.WriteFile(baselineFileName, data, 0644)
}

const staleWIPDays = 7

var staleWIPNow = time.Now

func inspectionDiagnostic(rule, target string, err error) string {
	return fmt.Sprintf("%s: could not inspect %q: %v", rule, target, err)
}

func listDirForRule(rule, dir string, msgs *[]string) []string {
	entries, err := listDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			*msgs = append(*msgs, inspectionDiagnostic(rule, dir, err))
		}
		return nil
	}
	return entries
}

func readFileForRule(rule, path string, msgs *[]string) ([]byte, bool) {
	content, err := readRegularFile(path)
	if err != nil {
		*msgs = append(*msgs, inspectionDiagnostic(rule, path, err))
		return nil, false
	}
	return content, true
}

// contentHasMarker retorna true se content contém algum dos marcadores com valor não-vazio.
// P3: verifica tanto "\n" quanto "\r\n" para detectar campos vazios em arquivos CRLF.
// Um marcador seguido de " \n" ou " \r\n" é tratado como "sem valor" (campo vazio).
//
// Usada apenas para markers de "existência de bloco" (ex: AcceptanceMarkers, um heading de
// seção) — não para markers de link (REQ:/ADR:/Roadmap:), que usam contentHasMarkerValue.
func contentHasMarker(content string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(content, marker) &&
			!strings.Contains(content, marker+" \n") &&
			!strings.Contains(content, marker+" \r\n") {
			return true
		}
	}
	return false
}

// contentHasMarkerValue retorna true se, em alguma LINHA de content, um dos marcadores aparece
// logo após espaços/tabs de indentação (nunca no meio de uma frase) e é seguido de um valor
// substantivo na mesma linha — não vazio e não um comentário HTML disfarçado de valor.
//
// issue #278 (achado A2 da auditoria externa, 2026-09-05): a versão anterior buscava o marcador
// como SUBSTRING em qualquer lugar do conteúdo. Isso produzia dois defeitos medidos no acervo
// mergeado:
//  1. prosa que menciona o marcador no meio de uma frase contava como vínculo real
//     ("veja a secao ADR: mais abaixo" → true, sem nenhum vínculo).
//  2. um comentário HTML usado como placeholder contava como valor
//     ("ADR: <!-- preencher depois -->" → true, campo de fato vazio).
//
// Ambos se resolvem tratando a detecção por LINHA em vez de por substring do documento inteiro:
// o marcador só conta quando é a primeira coisa não-branca da linha (tolera espaços/tabs à
// esquerda, não tolera qualquer outra decoração — "> ", "- ", "# ", "**" não contam como início).
// Medido antes de decidir (não assumido): nas quatro pastas realmente varridas por estas 4
// regras (REQ files para ADR:/Roadmap:; roadmaps de wip/blocked para REQ:), a contagem de linhas
// com decoração diferente de espaço em branco antes do marcador é ZERO — os três geradores
// canônicos sempre emitem o marcador no início da linha. Restringir a espaço/tab não introduz
// falso-positivo novo neste acervo.
//
// NÃO resolve (fora de escopo desta ML): "REQ (**reaberta**):" — decoração ENTRE o nome do
// campo e ":", não ANTES do marcador. A literal "REQ:" não aparece nessa linha nem por
// substring nem por prefixo; ancorar por linha não causa nem cura esse caso. A forma que
// funciona hoje é "REQ: docs/req/x.md (reaberta)" — o marcador intacto, a anotação depois.
//
// "none", "TBD", "N/A", "-" continuam sendo tratados como VALOR (não como placeholder). Nenhum
// dos quatro casos exigidos por esta ML os menciona, e "none" é usado deliberadamente em
// scripts/check-gates-falsify.sh como placeholder inofensivo — para dizer "sem vínculo real,
// de propósito" nos fixtures que testam OUTRA regra — sem ficar vazio nem virar comentário
// HTML. Bloqueá-los moveria a contagem do acervo por um motivo alheio ao achado A2 e quebraria
// cenários de falsificação que dependem desse contrato.
//
// issue #278 (ML-1B): 5 de 7 grafias naturais de campo vazio escapavam da checagem anterior
// por literal — esta função decide por VALOR (TrimSpace do resto da linha), o que já cobre as 7
// grafias medidas na triagem original.
// 🔴 ML-1E (2026-09-26): esta função não tem mais chamador de PRODUÇÃO — as três últimas regras que a
// usavam (req_has_adr, wip_has_req, blocked_has_req) migraram para contentHasStructuredRefValue. Os
// chamadores restantes são testes de unidade. Ver o comentário de contentHasStructuredRefValue para o
// porquê de ela ter sido mantida em vez de removida.
func contentHasMarkerValue(content string, markers []string) bool {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		leading := strings.TrimLeft(line, " \t")
		for _, marker := range markers {
			if !strings.HasPrefix(leading, marker) {
				continue
			}
			rest := strings.TrimSpace(leading[len(marker):])
			if rest == "" {
				continue
			}
			if isHTMLCommentOnlyValue(rest) {
				continue
			}
			return true
		}
	}
	return false
}

// isHTMLCommentOnlyValue retorna true se value (já sem espaços nas duas pontas) é inteiramente
// um comentário HTML — "<!-- ... -->" do início ao fim, sem nada fora dele. É a forma medida no
// achado A2: "ADR: <!-- preencher depois -->" é sintaticamente um valor, mas semanticamente um
// placeholder de "ainda não preenchido" — mesma intenção de um campo vazio, só que disfarçado.
func isHTMLCommentOnlyValue(value string) bool {
	return strings.HasPrefix(value, "<!--") && strings.HasSuffix(value, "-->")
}

// ruleDefaults mapeia regras cujo default NÃO é "error".
// Regras ausentes deste mapa usam "error" como default.
var ruleDefaults = map[string]string{
	"note_orphan": "warning",
	// D4 (ADR-2026-10-02): warning para .md sem prefixo ADR- com status reconhecível.
	// Nunca "error": o arquivo pode ser documento auxiliar legítimo; o aviso existe para
	// o caso em que é um ADR mal nomeado. "off" silencia normalmente, como qualquer regra.
	"adr_file_without_prefix": "warning",
	// ROADMAP-2026-08-12-deteccao-de-adulteracao-do-credential-guard-regra-de-validate, ML-1A,
	// ADR-2026-08-12 Emenda 3: the script carries no version marker, so this rule cannot tell
	// legitimate drift (trackfw not updated yet) from tampering — kept a warning, never an error.
	// credential_guard_mode_downgrade is deliberately absent from this map: it falls through to
	// ruleSeverity's "error" default (see validator_credential_guard_integrity.go for why).
	"credential_guard_script_integrity": "warning",
	// ROADMAP-2026-08-15-trackfw-validate-deve-detectar-scripts-de-hook-ausentes-ou-
	// desatualizados, ML-1A: same rationale as credential_guard_script_integrity above —
	// scripts/trackfw-git-branch-guard.sh carries no version marker either, so this rule cannot
	// tell legitimate drift from tampering. git_branch_guard_hook_resolvable is deliberately
	// absent from this map (falls through to "error"), mirroring credential_guard_hook_resolvable.
	"git_branch_guard_script_integrity": "warning",
	// ML-4A (REQ-2026-08-29, achado 1 do parecer hades-tf 2026-08-30): namespace oculto/ambíguo
	// (nome iniciado por ".") é sinal de baixo ruído por natureza — pode ser um namespace legítimo
	// escolhido deliberadamente, não um defeito de configuração como agent_namespace_undeclared
	// (que fica "error"). Nunca "off" por default: silêncio total é exatamente o defeito que esta
	// REQ existe para fechar.
	"agent_namespace_hidden": "warning",
	// ML-1A (AC9, REQ nasce órfã): divergência entre frontmatter `roadmap:` e corpo `Roadmap:`
	// quando ambos estão preenchidos mas apontam para basenames diferentes. Estado diferente
	// (wip→done após roadmap move) não dispara esta regra. Default "warning" porque a divergência
	// pode ser transitória (frontmatter já atualizado, body ainda com path antigo).
	"req_roadmap_sync": "warning",
	// roadmap_wave0_required, roadmap_gate_coverage, roadmap_duplicate_label are absent:
	// they fall through to "error" (ML-4A, REQ #392 — all pre-existing sítios sanitized).
	// ML-1A (REQ-2026-11-02, #660): changed from "error" to "warning" — projects with more
	// than one roadmap in wip/ must not be broken by default (they already exist). To block
	// excess WIP, set rules.wip_limit: error. Mirrors config.go defaults() change.
	"wip_limit": "warning",
	// ML-1A (REQ-2026-11-02, #659): ADR or REQ whose mandatory sections contain only model
	// content (HTML comments, bare checkboxes, whitespace) emits a warning. Default "warning":
	// many existing ADRs and REQs have partially filled sections. "off" silences; "error" blocks.
	"adr_req_has_content": "warning",
	// D4 (ADR-2026-10-04, REQ #514 ML-1B): new rule, born as warning — endure in "error" is a
	// future decision. Corte retroativo proibido (113 REQs Done com caixa aberta, pré-corte).
	"req_done_open_criteria": "warning",
	// ML-3A (ADR-2026-10-23 D3): warning (not error) until next major version per contract item 7.
	// Detects absence of PreToolUse[Write|Edit|NotebookEdit] with write-scope guard in .claude/settings.json.
	"write_scope_not_wired": "warning",
	// ML-2C (REQ-2026-11-13): always-warning D18 migration notice for write-scope hook.
	// Emitted when the hook has a WriteScopeLegacyPSPOSIX form (exits 127 under inherited
	// errexit/nounset). Routed exclusively via applyRuleWarnOnly — never a violation.
	// Kept "warning" (not absent-from-defaults/"error") so that "off" silences it cleanly.
	"write_scope_guard_hook_resolvable": "warning",
	// D4 (ADR-2026-10-14, REQ-2026-09-01 ML-1B): HOME ≠ USERPROFILE on Windows —
	// informative-only diagnostic, never blockable. Routed via applyRuleWarnOnly.
	"home_divergence_windows": "warning",
	// D2/D3 (ADR-2026-10-16-no-windows-o-validate-avisa-..., REQ-2026-09-03 ML-W2b'):
	// project root or .trackfw\ grants write to a foreign SID on Windows —
	// informative-only, never blockable. Routed via applyRuleWarnOnly.
	"project_foreign_write_windows": "warning",
	// REQ-IMP-9 (REQ-2026-11-15 ML-3D): sh absent from PATH on Windows — the .sh
	// convenience artifacts generated by trackfw init will not execute without a
	// POSIX shell. Guards are excluded: they run as Go subcommands. Always-warning,
	// never blockable. Routed via applyRuleWarnOnly.
	"windows_sh_missing": "warning",
	// R1 (REQ-2026-09-02 ML-3C): gitignore pattern covering .trackfw-log-entries/ or
	// docs/agents-working-context/ means transition history is silently lost on clone.
	// Default "warning" — the pattern may be intentional in some projects.
	"log_entries_dir_gitignored": "warning",
	// D7 (ADR-2026-11-18, ML-3C): Gemini CLI is legacy for individual accounts since 2026-06-18.
	// When a project has a Gemini CLI guard but no Antigravity guard, emit a warning.
	// ALWAYS a warning — routed via applyRuleWarnOnly, never overrideable to "error".
	"gemini_cli_legacy": "warning",
	// D8 (ADR-2026-11-18, ML-4E): Antigravity IDE ignores project hooks; only global guard protects.
	// When a project has an Antigravity guard, the IDE is installed, and the global lacks a guard,
	// emit a warning. ALWAYS a warning — routed via applyRuleWarnOnly, never overrideable to "error".
	"antigravity_ide_global_guard": "warning",
	// ML-1A (REQ-2026-10-24): ci_trigger: manual — gate will not run automatically on PR.
	// Default "warning": the project may have deliberately chosen manual dispatch.
	// ci_trigger_invalid is absent (defaults to "error" via the fallthrough).
	"ci_trigger_manual": "warning",
	// D17 (ADR-2026-10-04 adendo 2026-10-25, REQ-2026-10-25 #619): warning-only presence check
	// for the 6 CLIs that have no violation-grade rule (Claude, Codex, Gemini, Cursor, Copilot,
	// Kiro). Never "error": the decision to keep it a warning was explicit (opção b). Windsurf
	// and Amazon Q are handled by credential_guard_hook_resolvable with violation severity.
	"credential_guard_presence_warning": "warning",
}

// ruleSeverity retorna a severidade configurada para a regra.
// Prioridade (quando anchor disponível): stricter-of(origin/main, disk) > ruleDefaults > "error".
// Prioridade (quando anchor ausente/inaplicável): trackfw.yaml rules: > ruleDefaults > "error".
//
// ADR-2026-09-17 ML-1A: ancoragem generalizada de origin/main para TODAS as regras, via
// currentOriginMain (set at top of each Validate* call by loadOriginMainAnchor). Substitui o
// padrão HEAD-vs-disco anterior (ADR-2026-08-12), que era vácuo em CI (HEAD == disco para edições
// commitadas, medido na Wave 0).
//
// Quatro estados de currentOriginMain — regras de comportamento:
//
//   originAnchorNotSet / originAnchorNoGit / originAnchorNoRemote / originAnchorFileAbsent:
//     disk only — diskRuleSeverity, idêntico ao comportamento pré-ADR-2026-08-12 para todas as
//     ~38 regras. "Not set" é o valor zero, válido fora de Validate* (e.g. testes que chamam
//     ruleSeverity diretamente).
//
//   originAnchorRefUnreadable:
//     FAIL CLOSED — ignora o bloco rules: do disco inteiramente, retorna o default built-in da
//     regra (credentialGuardDefaultSeverity). Previne bypass via `rules: {<regra>: off}` commitado
//     quando o âncora não pode ser verificada. Uma única mensagem de violação é emitida no topo de
//     ValidateUnfiltered / validateUnfilteredTagged — não aqui, para evitar N mensagens.
//
//   originAnchorOK:
//     stricter-wins — stricter of(origin/main severity, disk severity). A mais estrita vence;
//     subir a severidade no disco É respeitado (o critério é "mais estrita vence", não
//     "origin/main sempre vence").
func ruleSeverity(name string) string {
	switch currentOriginMain.state {
	case originAnchorRefUnreadable:
		// ML-1B (Defect 3): return stricter of built-in default and disk (not default-only).
		// Disk can strengthen (raise severity above default), but cannot weaken below default.
		// This allows a repo to escalate a rule from "warning" to "error" even when the anchor
		// is absent, while still preventing bypass via `rules: {<name>: off}` in the same commit.
		return credentialGuardStricterSeverity(credentialGuardDefaultSeverity(name), diskRuleSeverity(name))
	case originAnchorOK:
		diskSev := diskRuleSeverity(name)
		mainSev, ok := currentOriginMain.rules[name]
		if !ok {
			// Rule absent in origin/main's rules: block — use built-in default, which is
			// already the strictest value diskRuleSeverity would fall back to, so disk can
			// only equal or lose this comparison, never win it against the default alone.
			mainSev = credentialGuardDefaultSeverity(name)
		}
		return credentialGuardStricterSeverity(mainSev, diskSev)
	default:
		// originAnchorNotSet, originAnchorNoGit, originAnchorNoRemote, originAnchorFileAbsent:
		// disk only — same as pre-ADR-2026-08-12 for all rules.
		return diskRuleSeverity(name)
	}
}

// diskRuleSeverity is the ordinary, disk-only resolution used by every rule except the 3
// credential-guard rules in credentialGuardAnchoredRules: trackfw.yaml rules: (CWD) > ruleDefaults
// > "error". This is the entire body ruleSeverity had before ADR-2026-08-12 introduced the
// HEAD-anchored branch above — unchanged behavior, only renamed so both callers can share it.
func diskRuleSeverity(name string) string {
	cfg := config.Load()
	if s, ok := cfg.Rules[name]; ok {
		return s
	}
	if d, ok := ruleDefaults[name]; ok {
		return d
	}
	return "error"
}

// scopeRedirectViolations implements the ML-2C scope-redirect guard (AC5 and AC8(c) of
// REQ-2026-09-17-leniencia-sem-prazo). ML-2C replaces the ML-2B discriminant ("disk dir is
// empty") with "coverage loss": artifacts committed in origin/main under the anchor path that
// are no longer visible in any disk governance scope.
//
// Why coverage loss instead of emptiness (ML-2B finding):
// An attacker can create a facade file in the redirected directory (one line, any name) to
// defeat an emptiness check. The correct signal is: did a PR make previously-committed
// governance artifacts invisible to the validation engine? That question can only be answered
// by comparing against the git tree, not the working tree at the anchor path.
//
// Baseline — git tree, not disk at anchor path:
// mdBasenamesInGitTree(ref, anchorDir) reads origin/main's committed files via
// `git ls-tree -r --name-only <ref> -- <dir>`. This is the only source that survives
// "delete-and-redirect": an attacker who removes the original files from disk AND creates a
// facade still loses — origin/main still lists the deleted basenames.
//
// Disk side — union of ALL disk governance scopes:
// A legitimate restructuring (e.g. merging docs/req and docs/adr into docs/governance/) must
// not fire. The test is "visible anywhere in governance", not "visible at the new path of the
// same kind". Union of diskCfg.REQDir ∪ diskCfg.RoadmapDir ∪ diskCfg.ADRDirs provides this.
//
// Known narrow case (declared here, not hidden):
// A PR that legitimately DELETES an artifact AND changes paths in the same commit will fire.
// The violation names the deleted artifact; the remedy is either "don't rename dirs when also
// deleting artifacts" or "accept the named violation via baseline".
//
// State mapping (unchanged from ML-1A/ML-2B):
//   - originAnchorOK: compare git-tree basenames vs disk union; lost basenames → violation.
//   - all other states: no baseline → no violation.
//
// Violations are appended DIRECTLY (not via applyRule/applyRuleTagged) so they cannot be
// silenced by rules: {<name>: off} in the same PR.
func scopeRedirectViolations(diskCfg *config.ProjectConfig) []string {
	if currentOriginMain.state != originAnchorOK || currentOriginMain.dirs == nil {
		return nil
	}
	anchor := currentOriginMain.dirs
	ref := currentOriginMain.ref

	// Item 4 (ML-2C hardening): ref must be non-empty to run git ls-tree. This path is
	// theoretically unreachable (state == originAnchorOK guarantees deriveOriginDefaultBranch
	// returned ok == true), but an explicit guard prevents silent pass-through if invariants
	// ever change — empty ref would silently produce zero anchor basenames, passing every check.
	if ref == "" {
		return nil
	}

	// Collect all anchor governance dirs: used to filter the disk-side union (see below).
	allAnchorDirs := []string{anchor.reqDir, anchor.roadmapDir}
	allAnchorDirs = append(allAnchorDirs, anchor.adrDirs...)

	// Build the disk-side union once: every .md file visible in any disk governance scope.
	// Roots that are strict ancestors of any anchor dir are EXCLUDED from the walk — see
	// mdBasenamesOnDisk for the rationale (defends against roadmap_dir: . and similar).
	diskUnionRoots := make([]string, 0, 2+len(diskCfg.ADRDirs))
	diskUnionRoots = append(diskUnionRoots, diskCfg.REQDir, diskCfg.RoadmapDir)
	diskUnionRoots = append(diskUnionRoots, diskCfg.ADRDirs...)
	diskBasenames := mdBasenamesOnDisk(diskUnionRoots, allAnchorDirs)

	const maxNamed = 5 // max artifact names per violation message; report count for the rest
	var out []string

	// req_dir: check coverage when the configured path changed.
	if filepath.Clean(diskCfg.REQDir) != filepath.Clean(anchor.reqDir) {
		anchorBasenames := mdBasenamesInGitTree(ref, anchor.reqDir)
		if lost := scopeLostArtifacts(anchorBasenames, diskBasenames); len(lost) > 0 {
			named, suffix := formatLostArtifacts(lost, maxNamed)
			out = append(out, fmt.Sprintf(
				"scope redirect: req_dir changed from %q (origin/main) to %q (disk) — "+
					"%d artifact(s) committed in origin/main under the original path are no "+
					"longer visible in any governance directory on disk: %s%s. "+
					"Move the artifacts to the new path before changing req_dir, "+
					"or revert the path change.",
				anchor.reqDir, diskCfg.REQDir, len(lost), named, suffix))
		}
	}

	// roadmap_dir: check coverage when the configured path changed.
	if filepath.Clean(diskCfg.RoadmapDir) != filepath.Clean(anchor.roadmapDir) {
		anchorBasenames := mdBasenamesInGitTree(ref, anchor.roadmapDir)
		if lost := scopeLostArtifacts(anchorBasenames, diskBasenames); len(lost) > 0 {
			named, suffix := formatLostArtifacts(lost, maxNamed)
			out = append(out, fmt.Sprintf(
				"scope redirect: roadmap_dir changed from %q (origin/main) to %q (disk) — "+
					"%d artifact(s) committed in origin/main under the original path are no "+
					"longer visible in any governance directory on disk: %s%s. "+
					"Move the artifacts to the new path before changing roadmap_dir, "+
					"or revert the path change.",
				anchor.roadmapDir, diskCfg.RoadmapDir, len(lost), named, suffix))
		}
	}

	// adr_dirs: check coverage when the set of configured paths changed.
	if !stringSlicesSameSet(anchor.adrDirs, diskCfg.ADRDirs) {
		anchorBasenames := make(map[string]bool)
		for _, d := range anchor.adrDirs {
			for k := range mdBasenamesInGitTree(ref, d) {
				anchorBasenames[k] = true
			}
		}
		if lost := scopeLostArtifacts(anchorBasenames, diskBasenames); len(lost) > 0 {
			named, suffix := formatLostArtifacts(lost, maxNamed)
			out = append(out, fmt.Sprintf(
				"scope redirect: adr_dirs changed from %v (origin/main) to %v (disk) — "+
					"%d artifact(s) committed in origin/main under the original paths are no "+
					"longer visible in any governance directory on disk: %s%s. "+
					"Move the artifacts to the new paths before changing adr_dirs, "+
					"or revert the path change.",
				anchor.adrDirs, diskCfg.ADRDirs, len(lost), named, suffix))
		}
	}

	return out
}

// mdBasenamesInGitTreeWithError returns the set of .md file basenames committed in the given git
// ref under the given directory prefix, and any error from git ls-tree.
//
// A1 (ADR-2026-10-01): uses `-z` (NUL-delimited output) and bytes.Split so that filenames with
// non-ASCII or special characters are never quoted by git's core.quotepath mechanism. Without `-z`,
// a roadmap named "ROADMAP-2026-09-01-com-ç-teste.md" would appear quoted in the output and
// filepath.Base would return the escaped form, causing the file to appear absent from the base tree
// and triggering a spurious "moved by this branch" acceptance.
//
// RN1 (ML-3C, 2026-10-01): passes `--literal-pathspecs` as a git global option before the
// subcommand so that pathspec magic tokens in roadmap_dir (e.g. ":(exclude)", ":(icase)", "[x]")
// are never interpreted as patterns by git. Without it, a dir named ":(exclude)rm" or "[x]rm"
// causes ls-tree to return rc=0 with an empty stdout and a fatal on stderr — D3 never fires,
// the base tree silently appears empty, and the roadmap is accepted as "moved by this branch".
func mdBasenamesInGitTreeWithError(ref, dirPrefix string) (map[string]bool, error) {
	out, err := gitCommand(".", "--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", ref, "--", dirPrefix).Output()
	set := make(map[string]bool)
	if err != nil {
		return set, err
	}
	for _, entry := range bytes.Split(out, []byte{0}) {
		line := string(entry)
		if line == "" {
			continue
		}
		if filepath.Ext(line) == ".md" {
			set[filepath.Base(line)] = true
		}
	}
	return set, nil
}

// mdBasenamesInGitTree returns the set of .md file basenames committed in the given git ref
// under the given directory prefix. Uses the same gitCommand wrapper as originMainTrackfwYAML.
// Returns an empty (non-nil) set on error so callers can do set subtraction safely.
// Uses mdBasenamesInGitTreeWithError internally (A1: -z, NUL-delimited).
func mdBasenamesInGitTree(ref, dirPrefix string) map[string]bool {
	set, _ := mdBasenamesInGitTreeWithError(ref, dirPrefix)
	return set
}

// mdBasenamesOnDisk returns the union of .md file basenames found by recursively walking the
// provided root directories on the local disk. Missing or unreadable directories are skipped.
//
// Roots are expanded via config.ExpandPath (handles ~/... prefixes in adr_dirs).
//
// Ancestor filter (ML-2C hardening): a disk root that is a STRICT ancestor of any anchor dir
// is excluded from the walk. Without this, an attacker who sets `roadmap_dir: .` causes
// WalkDir(".") to reach the original governance files (docs/req/*, etc.), making all anchor
// basenames appear "visible" in the disk union and defeating the coverage-loss check entirely.
// The filter uses strict ancestry (rel != "." prevents excluding roots equal to anchor dirs).
func mdBasenamesOnDisk(roots []string, anchorDirs []string) map[string]bool {
	set := make(map[string]bool)
	for _, root := range roots {
		expanded := config.ExpandPath(root)
		eClean := filepath.Clean(expanded)
		// Exclude roots that are strict ancestors of any anchor dir.
		isStrictAncestor := false
		for _, aDir := range anchorDirs {
			aClean := filepath.Clean(config.ExpandPath(aDir))
			rel, err := filepath.Rel(eClean, aClean)
			if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				isStrictAncestor = true
				break
			}
		}
		if isStrictAncestor {
			continue
		}
		_ = filepath.WalkDir(expanded, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if filepath.Ext(d.Name()) == ".md" {
				set[d.Name()] = true
			}
			return nil
		})
	}
	return set
}

// scopeLostArtifacts returns basenames present in anchorSet but absent from diskSet,
// as a sorted slice for deterministic violation messages.
func scopeLostArtifacts(anchorSet, diskSet map[string]bool) []string {
	var lost []string
	for name := range anchorSet {
		if !diskSet[name] {
			lost = append(lost, name)
		}
	}
	sort.Strings(lost)
	return lost
}

// formatLostArtifacts formats the first max names from lost into a comma-separated string,
// appending a " (and N more)" suffix when len(lost) > max.
func formatLostArtifacts(lost []string, max int) (named, suffix string) {
	if len(lost) <= max {
		return strings.Join(lost, ", "), ""
	}
	return strings.Join(lost[:max], ", "), fmt.Sprintf(" (and %d more)", len(lost)-max)
}

// stringSlicesSameSet returns true if a and b contain the same elements after filepath.Clean,
// ignoring order and duplicates. Used by tests to compare adr_dirs sets.
func stringSlicesSameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	setA := make(map[string]bool, len(a))
	for _, s := range a {
		setA[filepath.Clean(s)] = true
	}
	for _, s := range b {
		if !setA[filepath.Clean(s)] {
			return false
		}
	}
	return true
}

// applyRule distribui msgs conforme severidade da regra.
// "off" → silencioso; "warning" → warnings; default ("error") → violations.
func applyRule(ruleName string, msgs []string, violations, warnings *[]string) {
	if len(msgs) == 0 {
		return
	}
	switch ruleSeverity(ruleName) {
	case "off":
		// silencioso
	case "warning":
		*warnings = append(*warnings, msgs...)
	default:
		*violations = append(*violations, msgs...)
	}
}

// applyRuleTagged é idêntico a applyRule mas acumula TaggedMsg (rule+msg) em vez de []string.
// Usado por ValidateTagged para propagar o nome da regra até o BuildResultTagged.
func applyRuleTagged(ruleName string, msgs []string, violations, warnings *[]TaggedMsg) {
	if len(msgs) == 0 {
		return
	}
	tagged := make([]TaggedMsg, len(msgs))
	for i, m := range msgs {
		tagged[i] = TaggedMsg{Rule: ruleName, Msg: m}
	}
	switch ruleSeverity(ruleName) {
	case "off":
		// silencioso
	case "warning":
		*warnings = append(*warnings, tagged...)
	default:
		*violations = append(*violations, tagged...)
	}
}

// applyRuleWarnOnly (ML-4B) roteia mensagens que NUNCA devem virar violation, mesmo
// quando a severidade da regra é "error": o braço pré-corte de req_has_roadmap e o
// aviso de contagem do grandfathering. `off` continua silenciando — quem desliga a
// regra não deve receber o aviso dela.
func applyRuleWarnOnly(ruleName string, msgs []string, warnings *[]string) {
	if len(msgs) == 0 || ruleSeverity(ruleName) == "off" {
		return
	}
	*warnings = append(*warnings, msgs...)
}

// applyRuleWarnOnlyTagged é applyRuleWarnOnly no domínio TaggedMsg.
func applyRuleWarnOnlyTagged(ruleName string, msgs []string, warnings *[]TaggedMsg) {
	if len(msgs) == 0 || ruleSeverity(ruleName) == "off" {
		return
	}
	for _, m := range msgs {
		*warnings = append(*warnings, TaggedMsg{Rule: ruleName, Msg: m})
	}
}

// lenientCarveoutRules is the named, closed set of rules that lenient mode never silences.
// Criterion: the rule detects a contradiction between live artifacts (not a historical absence).
// These rules signal active inconsistency in the governance chain — suppressing them defeats
// the purpose of governance even during a transition period.
//
// Calibration (2026-09-17): req_roadmap_lifecycle + ref_targets_exist = 8 active violations
// in this repo / 0 historical. All other rules = 0 active / 169 historical.
// A rule is added here only when its violations cannot be historical debt.
var lenientCarveoutRules = map[string]bool{
	"req_roadmap_lifecycle": true,
	"ref_targets_exist":     true,
	// ML-1A (REQ-2026-09-02, ADR-2026-10-10 D5): guard_wiring_removed detects removal of live
	// guard wiring anchored in origin/main — never historical debt, always a live contradiction.
	"guard_wiring_removed": true,
}

// applyLenientWithCarveout moves non-carve-out violations to warnings (lenient mode) while
// keeping carve-out violations as violations. Rules in lenientCarveoutRules detect contradictions
// between live artifacts and must not be silenced during lenient transitions.
// Violations tagged with Rule "" (e.g. frontmatter_presence) are not in the carve-out and move
// to warnings — this is correct because they represent structural gaps, not live contradictions.
func applyLenientWithCarveout(violations, warnings []TaggedMsg) ([]TaggedMsg, []TaggedMsg) {
	var kept []TaggedMsg
	for _, v := range violations {
		if lenientCarveoutRules[v.Rule] {
			kept = append(kept, v)
		} else {
			warnings = append(warnings, v)
		}
	}
	return kept, warnings
}

// WIPConfig armazena configuração de WIP limit derivada do config.ProjectConfig já carregado.
type WIPConfig struct {
	Limit   int  // default 1
	BySquad bool // default false
}

// wipConfigFrom deriva WIPConfig a partir do ProjectConfig já normalizado por config.Load() —
// nenhuma releitura de trackfw.yaml acontece aqui. cfg.WipLimit já traz o default 1 aplicado
// pelo loader quando o campo está ausente ou é <= 0 (config.parseInt cai no default nesse caso).
func wipConfigFrom(cfg config.ProjectConfig) WIPConfig {
	return WIPConfig{Limit: cfg.WipLimit, BySquad: cfg.WipBySquad}
}

// parseSquadFromFrontmatter lê um arquivo markdown e extrai o valor da linha "squad: <valor>".
// Retorna string vazia se o campo está ausente ou vazio.
func parseSquadFromFrontmatter(path string) string {
	content, err := readRegularFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "squad:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "squad:"))
			return val
		}
	}
	return ""
}

// validateWIPLimit verifica o WIP limit — por agente, por squad ou global — conforme trackfw.yaml.
func validateWIPLimit() (violations []string, warnings []string, err error) {
	projectCfg := config.Load()

	if projectCfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(projectCfg, projectCfg.RoadmapDir)
		wipCfg := wipConfigFrom(projectCfg)
		for _, agent := range agents {
			// ML-4A (achado 2): agent vem do disco (resolveAgentNamespaces), não de config — usa
			// ListMDFiles em vez de filepath.Glob para não interpretar o nome como padrão.
			files := ListMDFiles(filepath.Join(projectCfg.RoadmapDir, agent, "wip"))
			if len(files) > wipCfg.Limit {
				warnings = append(warnings, fmt.Sprintf(
					"%d roadmaps in wip/ for agent %q (limit: %d) — consider focusing",
					len(files), agent, wipCfg.Limit,
				))
			}
		}
		return
	}

	files, globErr := filepath.Glob(filepath.Join(projectCfg.RoadmapDir, "wip", "*.md"))
	if globErr != nil {
		return nil, nil, globErr
	}

	wipCfg := wipConfigFrom(projectCfg)

	if !wipCfg.BySquad {
		if len(files) > wipCfg.Limit {
			warnings = append(warnings, fmt.Sprintf(
				"%d roadmaps in wip/ (limit: %d) — consider focusing",
				len(files), wipCfg.Limit,
			))
		}
		return
	}

	bySquad := map[string][]string{}
	for _, f := range files {
		squad := parseSquadFromFrontmatter(f)
		if squad == "" {
			squad = "(no squad)"
		}
		bySquad[squad] = append(bySquad[squad], filepath.Base(f))
	}
	for squad, items := range bySquad {
		if len(items) > wipCfg.Limit {
			warnings = append(warnings, fmt.Sprintf(
				"squad %q has %d roadmaps in wip/ (limit: %d)",
				squad, len(items), wipCfg.Limit,
			))
		}
	}
	return
}

// GovernanceMode armazena o modo de governança lido do trackfw.yaml.
type GovernanceMode struct {
	Mode         string    // "strict" (default) ou "lenient"
	LenientUntil time.Time // zero se strict ou sem data definida
}

// governanceModeFrom deriva GovernanceMode a partir do ProjectConfig já normalizado por
// config.Load() — nenhuma releitura de trackfw.yaml acontece aqui. cfg.GovernanceMode chega
// como o valor bruto do campo (string vazia se ausente); lenient_until chega como a data literal
// (ex.: "2026-08-02"), convertida aqui para time.Time.
func governanceModeFrom(cfg config.ProjectConfig) GovernanceMode {
	gm := GovernanceMode{Mode: "strict"}
	if cfg.GovernanceMode != "" {
		gm.Mode = cfg.GovernanceMode
	}
	if cfg.LenientUntil != "" {
		if t, err := time.Parse("2006-01-02", cfg.LenientUntil); err == nil {
			gm.LenientUntil = t
		}
	}
	return gm
}

// isLenientFor is the pure, clock-injectable core of the leniency check. It is the single
// place where all three rejection reasons live:
//
//   1. mode is not "lenient"
//   2. lenient_until is absent (zero time) — treats no-deadline as strict (AC2 fix;
//      pre-fix behaviour was to return true here — that was the bug closed by ML-2A)
//   3. lenient_until is in the past (deadline expired)
//   4. lenient_until is more than LenientHorizonDays days from now — treated the same
//      as absent (AC2 ceiling; prevents 9999-12-31 from granting forever-leniency)
//
// IsLenient() is the thin, config-reading wrapper around this function.
// Tests should call isLenientFor() directly to avoid clock flake.
func isLenientFor(mode string, until time.Time, now time.Time) bool {
	if mode != "lenient" {
		return false
	}
	if until.IsZero() {
		// AC2: absent lenient_until → strict. Pre-fix: this path returned true (bug).
		return false
	}
	horizon := now.AddDate(0, 0, config.LenientHorizonDays)
	if !until.Before(horizon) {
		// AC2 ceiling: date is at or beyond the horizon — treated same as absent.
		return false
	}
	return now.Before(until)
}

// IsLenient retorna true se o projeto está em modo lenient e o prazo está dentro do horizonte
// permitido (config.LenientHorizonDays dias a partir de agora) e ainda não expirou.
// Ausência de lenient_until → strict (não é mais leniente para sempre).
func IsLenient() bool {
	gm := governanceModeFrom(config.Load())
	return isLenientFor(gm.Mode, gm.LenientUntil, time.Now())
}

// LenientUntilDate retorna a data de expiração do modo lenient formatada em "2006-01-02".
// Retorna string vazia se o modo não for lenient, a data não estiver definida ou estiver além
// do horizonte permitido (config.LenientHorizonDays dias).
func LenientUntilDate() string {
	gm := governanceModeFrom(config.Load())
	if gm.Mode != "lenient" || gm.LenientUntil.IsZero() {
		return ""
	}
	horizon := time.Now().AddDate(0, 0, config.LenientHorizonDays)
	if !gm.LenientUntil.Before(horizon) {
		return ""
	}
	return gm.LenientUntil.Format("2006-01-02")
}

// validateCITrigger emits violations/warnings for the ci_trigger key in trackfw.yaml.
// Two rules (ML-1A, REQ-2026-10-24):
//
//   - ci_trigger_invalid (default "error"): ci_trigger is present but not "pull_request" or "manual".
//   - ci_trigger_manual (default "warning"): ci_trigger is "manual" — gate will not run on PRs.
func validateCITrigger() (invalidMsgs []string, manualMsgs []string) {
	cfg := config.Load()
	if cfg.Update.CITriggerInvalid {
		invalidMsgs = append(invalidMsgs,
			fmt.Sprintf("ci_trigger_invalid: trackfw.yaml: ci_trigger value %q is not accepted (accepted: \"pull_request\", \"manual\")", cfg.Update.CITriggerRawValue),
		)
	}
	if cfg.Update.CITrigger == "manual" {
		manualMsgs = append(manualMsgs,
			"ci_trigger_manual: trackfw.yaml: ci_trigger is \"manual\" — the gate workflow will not run automatically on pull requests / merge requests; if required_status_checks in branch protection require the gate job, pull requests will be blocked",
		)
	}
	return invalidMsgs, manualMsgs
}

// validateConfigValueType emits one config_value_type violation (default "error") for each
// trackfw.yaml key that received an unexpected type (scalar key got sequence/mapping; list key
// got scalar/mapping; container key got scalar/sequence; nested scalar got sequence/mapping;
// map value got non-string). The parser records these in cfg.ScalarTypeErrors. ML-1C, REQ-2026-10-24.
//
// Note: ci_trigger is excluded — a non-scalar ci_trigger triggers ci_trigger_invalid instead.
// Renamed from validateConfigScalarType (ML-1B) to reflect the expanded coverage.
func validateConfigValueType() []string {
	cfg := config.Load()
	var msgs []string
	for _, e := range cfg.ScalarTypeErrors {
		expected := e.Expected
		if expected == "" {
			expected = "scalar string" // backward compat for entries without Expected set
		}
		msgs = append(msgs,
			fmt.Sprintf("config_value_type: trackfw.yaml: key %q received a %s value; expected a %s", e.Key, e.Got, expected),
		)
	}
	return msgs
}

// ValidateUnfiltered executa todas as validações sem filtro de baseline nem modo lenient.
// Use para criar snapshots de baseline ou quando você quer o quadro completo.
func ValidateUnfiltered() (violations []string, warnings []string, err error) {
	// ML-1A (ROADMAP-2026-09-17): load origin/main severity anchor once per validate call.
	// ruleSeverity() reads currentOriginMain without taking a lock — acceptable because trackfw
	// is a CLI tool (one validate call per process). Must be set BEFORE config.Load() so that any
	// diskRuleSeverity call during the first applyRule already sees the correct anchor state.
	currentOriginMain = loadOriginMainAnchor()
	// ML-1C (#649): reset the per-run probe cache so that guardBinaryProbeCached deduplicates
	// across all callers within this single Validate* call. The defer ensures the cache is
	// cleared even on early-return error paths, preventing stale state from leaking into a
	// hypothetical future call in the same process.
	currentGuardProbeRun = &guardBinaryProbeRunState{}
	defer func() { currentGuardProbeRun = nil }()
	switch currentOriginMain.state {
	case originAnchorRefUnreadable:
		// ML-1B (Defect 3): changed from unconditional violation to warning.
		// Anchor unavailable is a configuration signal, not a blocking failure for repos that
		// never touch rules:. Bypass is still closed: ruleSeverity() returns stricter(default,disk)
		// for all rules in this state, so disk's `rules: {<name>: off}` cannot lower any rule
		// below its built-in default. A per-rule violation is emitted below for each rule that
		// the disk explicitly weakens below default (guarantees observable even with no findings).
		warnings = append(warnings, originMainRefUnreadableMessage())
	case originAnchorFileAbsent:
		// Informational: trackfw.yaml absent in origin/main — normal for a PR that adds the file.
		// DISTINCT message from originAnchorRefUnreadable (two-states-one-observable prevention).
		warnings = append(warnings, originMainFileAbsentMessage())
	}

	cfg := config.Load()

	// ML-2B: scope-redirect guard — detect req_dir/roadmap_dir/adr_dirs redirected to empty dirs.
	// Direct append (not via applyRule) so rules: {<name>: off} in the same PR cannot silence it.
	for _, msg := range scopeRedirectViolations(&cfg) {
		violations = append(violations, msg)
	}

	// ML-1B (Defect 3): when anchor is unavailable, emit a violation for each rule that the user
	// EXPLICITLY set in trackfw.yaml's rules: block AND whose explicit value is lower than its
	// built-in default. Uses ParseRulesFromContent (not cfg.Rules) to read only explicitly-set
	// rules — cfg.Rules includes config-package defaults (e.g. stale_wip:"warning") which would
	// produce false positives if the user never touched those rules.
	if currentOriginMain.state == originAnchorRefUnreadable {
		if rawContent, readErr := readRegularFile("trackfw.yaml"); readErr == nil {
			for ruleName, diskSev := range config.ParseRulesFromContent(string(rawContent)) {
				defSev := credentialGuardDefaultSeverity(ruleName)
				if credentialGuardSeverityRank(diskSev) < credentialGuardSeverityRank(defSev) {
					violations = append(violations, originMainAnchorWeakeningMessage(ruleName, diskSev, defSev))
				}
			}
		}
	}

	wipViolations, e := validateWIPHasREQ()
	if e != nil {
		return nil, nil, e
	}
	applyRule("wip_has_req", wipViolations, &violations, &warnings)

	reqViolations, e := validateREQsHaveADR()
	if e != nil {
		return nil, nil, e
	}
	applyRule("req_has_adr", reqViolations, &violations, &warnings)

	blockedViolations, e := validateBlockedHasREQ()
	if e != nil {
		return nil, nil, e
	}
	applyRule("blocked_has_req", blockedViolations, &violations, &warnings)

	reqRoadmapViolations, reqRoadmapExempt, reqRoadmapScanned, e := validateREQsHaveRoadmap()
	if e != nil {
		return nil, nil, e
	}
	applyRule("req_has_roadmap", reqRoadmapViolations, &violations, &warnings)
	// ML-4B: braço isento + aviso de contagem — nunca violation, silenciado só com `off`.
	applyRuleWarnOnly("req_has_roadmap", reqRoadmapAlwaysWarn(reqRoadmapViolations, reqRoadmapExempt, reqRoadmapScanned), &warnings)

	reqRoadmapSyncWarns, e := validateREQRoadmapSync()
	if e != nil {
		return nil, nil, e
	}
	applyRule("req_roadmap_sync", reqRoadmapSyncWarns, &violations, &warnings)

	adrOrphanViolations, e := validateADRsAreReferenced()
	if e != nil {
		return nil, nil, e
	}
	applyRule("adr_orphan", adrOrphanViolations, &violations, &warnings)

	adrWithoutPrefixWarnings, e := validateADRFilesWithoutPrefix()
	if e != nil {
		return nil, nil, e
	}
	applyRule("adr_file_without_prefix", adrWithoutPrefixWarnings, &violations, &warnings)

	// ML-1A (REQ-2026-11-02, #659): ADR/REQ with only model content in mandatory sections.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	adrReqContentMsgs, e := validateADRReqHasContent()
	if e != nil {
		return nil, nil, e
	}
	applyRule("adr_req_has_content", adrReqContentMsgs, &violations, &warnings)

	criteriaViolations, e := validateWIPHasAcceptanceCriteria()
	if e != nil {
		return nil, nil, e
	}
	applyRule("wip_acceptance", criteriaViolations, &violations, &warnings)

	_, wipWarningsLimit, e := validateWIPLimit()
	if e != nil {
		return nil, nil, e
	}
	applyRule("wip_limit", wipWarningsLimit, &violations, &warnings)

	staleWarnings, e := validateStaleWIP()
	if e != nil {
		return nil, nil, e
	}
	applyRule("stale_wip", staleWarnings, &violations, &warnings)

	draftBlockedViolations, e := validateREQsNotBlockedByDraftADRs()
	if e != nil {
		return nil, nil, e
	}
	applyRule("blocked_by_draft_adr", draftBlockedViolations, &violations, &warnings)

	adrAcceptedViolations, e := validateADRAcceptedWhenREQDone()
	if e != nil {
		return nil, nil, e
	}
	applyRule("adr_accepted_when_req_done", adrAcceptedViolations, &violations, &warnings)

	// D4 (ADR-2026-10-04, REQ #514 ML-1B): req_done_open_criteria — Done REQ with open AC box.
	// Severity "warning" (ruleDefaults). Pre-cutoff REQs are exempt; visible in notice.
	// parenthetical carries upstream inheritance info when a different upstream remote is
	// configured (issue #542, REQ-2026-10-08); empty string when absent or upstream==origin.
	reqDoneOpenViolations, reqDoneOpenExempt, reqDoneOpenEnforced, reqDoneOpenScanned, reqDoneOpenParenthetical, e := validateREQDoneOpenCriteria()
	if e != nil {
		return nil, nil, e
	}
	applyRule("req_done_open_criteria", reqDoneOpenViolations, &violations, &warnings)
	// Aggregated notice: always emitted when Done REQs were scanned (even with 0 exempt).
	applyRuleWarnOnly("req_done_open_criteria", reqDoneOpenCriteriaAlwaysWarn(reqDoneOpenViolations, reqDoneOpenExempt, reqDoneOpenEnforced, reqDoneOpenScanned, reqDoneOpenParenthetical), &warnings)

	frontmatterViolations := validateFrontmatterPresence()
	violations = append(violations, frontmatterViolations...) // sem regra configurável

	refWarnings, e := validateRefTargetsExist()
	if e != nil {
		return nil, nil, e
	}
	applyRule("ref_targets_exist", refWarnings, &violations, &warnings)

	reqLifecycleWarnings, e := validateREQRoadmapLifecycle()
	if e != nil {
		return nil, nil, e
	}
	// Ação 1: route through applyRule so that rules: {req_roadmap_lifecycle: error}
	// can promote this to a violation. Pre-fix: direct append to warnings bypassed ruleSeverity.
	applyRule("req_roadmap_lifecycle", reqLifecycleWarnings, &violations, &warnings)

	coherenceWarnings, e := validateFolderStatusCoherence()
	if e != nil {
		return nil, nil, e
	}
	applyRule("folder_status", coherenceWarnings, &violations, &warnings)

	uniquenessViolations, e := validateFilenameUniqueness()
	if e != nil {
		return nil, nil, e
	}
	applyRule("filename_uniqueness", uniquenessViolations, &violations, &warnings)

	branchViolations, branchWarnings, e := validateBranchHasWIPRoadmap()
	if e != nil {
		return nil, nil, e
	}
	applyRule("branch_has_wip_roadmap", branchViolations, &violations, &warnings)
	// Stale written link: warning only, never severity-configurable — same treatment as the wip
	// limit warnings above, and for the same reason (it must not be promotable to a violation).
	warnings = append(warnings, branchWarnings...)

	noteOrphanMsgs, e := validateNoteOrphan()
	if e != nil {
		return nil, nil, e
	}
	applyRule("note_orphan", noteOrphanMsgs, &violations, &warnings)

	// R1 (REQ-2026-09-02 ML-3C): warn when .trackfw-log-entries/ or agents-working-context/
	// is gitignored — entries would be lost on clone.
	logEntriesGitignoreMsgs, e := validateLogEntriesDirGitignored()
	if e != nil {
		return nil, nil, e
	}
	applyRule("log_entries_dir_gitignored", logEntriesGitignoreMsgs, &violations, &warnings)

	// v2.5: verificação bidirecional REQ↔Roadmap via trace_id_field (desativada se campo vazio)
	traceViolations, traceWarnings := validateTraceId(cfg)
	violations = append(violations, traceViolations...)
	warnings = append(warnings, traceWarnings...)

	// ML-2A: validação de existência dos diretórios adr_dirs (Warning por padrão, Error se strict_ci_paths)
	adrDirViolations, adrDirWarnings := validateADRDirsExist(cfg)
	violations = append(violations, adrDirViolations...)
	warnings = append(warnings, adrDirWarnings...)

	// ROADMAP-2026-08-12-mitigacao-do-fail-open-do-credential-guard, ML-1A: controle positivo —
	// detecta hook de credential-guard registrado cujo script não existe ou não é executável.
	// ROADMAP-2026-08-15-trackfw-validate-deve-detectar-scripts-de-hook-ausentes-ou-
	// desatualizados, ML-1A: soma as mensagens de escopo GLOBAL sob a MESMA regra — ver o
	// comentário sobre os 4 wrappers em validator_git_branch_guard.go.
	credentialGuardHookMsgs, e := validateCredentialGuardHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalHookMsgs, e := validateCredentialGuardGlobalHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	applyRule("credential_guard_hook_resolvable", append(credentialGuardHookMsgs, credentialGuardGlobalHookMsgs...), &violations, &warnings)
	// ML-2B: aviso (always-warning) para configs que ainda usam a forma legada .sh —
	// não executa no Windows fora do Git Bash. Roteado via applyRuleWarnOnly para nunca
	// elevar a um erro, independentemente da severidade da regra.
	credentialGuardHookLegacyWarn, e := validateCredentialGuardHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalHookLegacyWarn, e := validateCredentialGuardGlobalHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(credentialGuardHookLegacyWarn, credentialGuardGlobalHookLegacyWarn...), &warnings)
	// ML-5A (REQ-2026-09-05): warn when a Claude Code guard hook uses a matcher that does not
	// cover PowerShell — the guard will silently never fire on Windows (Claude 2.1.292+).
	claudeMatcherWarn, e := validateClaudeGuardHookMatcherWarnings()
	if e != nil {
		return nil, nil, e
	}
	claudeMatcherGlobalWarn, e := validateClaudeGuardHookMatcherGlobalWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(claudeMatcherWarn, claudeMatcherGlobalWarn...), &warnings)
	// ML-6B: warn when project-scope OR global-scope hook still uses D2 revised form (fail-open without trackfw in PATH).
	credentialGuardD2Warn, e := validateCredentialGuardHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD2Warn, e := validateCredentialGuardGlobalHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD2Warn, e := validateGitBranchGuardHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD2Warn, e := validateGitBranchGuardGlobalHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(credentialGuardD2Warn, credentialGuardGlobalD2Warn...), &warnings)
	applyRuleWarnOnly("git_branch_guard_hook_resolvable", append(gitBranchGuardD2Warn, gitBranchGuardGlobalD2Warn...), &warnings)

	// ML-6C: D11 pré-ML-6C (sem 4º trecho PS) → warning de migração.
	credentialGuardD11Warn, e := validateCredentialGuardHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD11Warn, e := validateCredentialGuardGlobalHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD11Warn, e := validateGitBranchGuardHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD11Warn, e := validateGitBranchGuardGlobalHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(credentialGuardD11Warn, credentialGuardGlobalD11Warn...), &warnings)
	applyRuleWarnOnly("git_branch_guard_hook_resolvable", append(gitBranchGuardD11Warn, gitBranchGuardGlobalD11Warn...), &warnings)

	// REQ-2026-10-20 (REQ-2026-10-20): avisos de forma D11 revised pré-REQ-2026-10-20 (aborta no zsh — EQUALS/NOMATCH).
	credentialGuardD11RevWarn, e := validateCredentialGuardHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD11RevWarn, e := validateCredentialGuardGlobalHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD11RevWarn, e := validateGitBranchGuardHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD11RevWarn, e := validateGitBranchGuardGlobalHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(credentialGuardD11RevWarn, credentialGuardGlobalD11RevWarn...), &warnings)
	applyRuleWarnOnly("git_branch_guard_hook_resolvable", append(gitBranchGuardD11RevWarn, gitBranchGuardGlobalD11RevWarn...), &warnings)

	// REQ-2026-11-13 D18: forma emulate sem set+eu — sai 127 sob errexit/nounset herdados.
	credentialGuardD18Warn, e := validateCredentialGuardHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD18Warn, e := validateCredentialGuardGlobalHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD18Warn, e := validateGitBranchGuardHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD18Warn, e := validateGitBranchGuardGlobalHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("credential_guard_hook_resolvable", append(credentialGuardD18Warn, credentialGuardGlobalD18Warn...), &warnings)
	applyRuleWarnOnly("git_branch_guard_hook_resolvable", append(gitBranchGuardD18Warn, gitBranchGuardGlobalD18Warn...), &warnings)

	// ROADMAP-2026-08-12-deteccao-de-adulteracao-do-credential-guard-regra-de-validate, ML-1A:
	// detecta adulteração do credential-guard, âncora por alvo (ADR-2026-08-12 Emenda 1).
	credentialGuardScriptMsgs, e := validateCredentialGuardScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalScriptMsgs, e := validateCredentialGuardGlobalScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	applyRule("credential_guard_script_integrity", append(credentialGuardScriptMsgs, credentialGuardGlobalScriptMsgs...), &violations, &warnings)

	credentialGuardModeMsgs, e := validateCredentialGuardModeDowngrade()
	if e != nil {
		return nil, nil, e
	}
	applyRule("credential_guard_mode_downgrade", credentialGuardModeMsgs, &violations, &warnings)

	// ROADMAP-2026-08-15-trackfw-validate-deve-detectar-scripts-de-hook-ausentes-ou-
	// desatualizados, ML-1A: mesma cobertura acima (existência/executabilidade + integridade,
	// projeto e global), generalizada para trackfw-git-branch-guard.sh.
	gitBranchGuardHookMsgs, e := validateGitBranchGuardHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalHookMsgs, e := validateGitBranchGuardGlobalHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	applyRule("git_branch_guard_hook_resolvable", append(gitBranchGuardHookMsgs, gitBranchGuardGlobalHookMsgs...), &violations, &warnings)
	// ML-1C (#649): flush uncertain probe warnings (policy unreadable) accumulated by
	// guardBinaryProbeCached across all probe call sites above. These are warnings, never
	// violations — the AC6 contract routes them through applyRuleWarnOnly.
	applyRuleWarnOnly("credential_guard_hook_resolvable", guardBinaryProbeFlushWarnings(), &warnings)
	// ML-2B: aviso (always-warning) para configs que ainda usam a forma legada .sh.
	gitBranchGuardHookLegacyWarn, e := validateGitBranchGuardHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalHookLegacyWarn, e := validateGitBranchGuardGlobalHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnly("git_branch_guard_hook_resolvable", append(gitBranchGuardHookLegacyWarn, gitBranchGuardGlobalHookLegacyWarn...), &warnings)

	gitBranchGuardScriptMsgs, e := validateGitBranchGuardScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalScriptMsgs, e := validateGitBranchGuardGlobalScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	applyRule("git_branch_guard_script_integrity", append(gitBranchGuardScriptMsgs, gitBranchGuardGlobalScriptMsgs...), &violations, &warnings)

	// ML-1A (REQ-2026-09-02, ADR-2026-10-10): detects removal/neutralisation of guard hook wiring
	// anchored in origin/main. In credentialGuardAnchoredRules (baseline-immune) and
	// lenientCarveoutRules (survives lenient mode). Mirror site in validateUnfilteredTagged below.
	// 🔴 Forgetting the mirror site silences this rule from --json output.
	guardWiringMsgs, e := validateGuardWiringRemoved()
	if e != nil {
		return nil, nil, e
	}
	applyRule("guard_wiring_removed", guardWiringMsgs, &violations, &warnings)

	// ML-3A (ADR-2026-10-23 D3): warns when .claude/settings.json lacks PreToolUse write-scope hook.
	// Mirror site in validateUnfilteredTagged below.
	// 🔴 Forgetting the mirror site silences this rule from --json output.
	applyRule("write_scope_not_wired", validateWriteScopeWiring(), &violations, &warnings)
	// ML-2C (REQ-2026-11-13): D18 legacy write-scope form migration notice (always-warning).
	// Rule key is write_scope_guard_hook_resolvable, NOT write_scope_not_wired — the two must
	// be distinguishable: "hook absent" vs "hook present but needs migration".
	applyRuleWarnOnly("write_scope_guard_hook_resolvable", validateWriteScopeWiringD18LegacyMigration(), &warnings)

	// ML-2B: detecta trackfw.exe/.cmd/.bat na raiz do projeto (cmd.exe busca no cwd antes do PATH).
	binaryInRootMsgs, e := validateTrackfwBinaryInProjectRoot()
	if e != nil {
		return nil, nil, e
	}
	applyRule("trackfw_binary_in_project_root", binaryInRootMsgs, &violations, &warnings)

	// ADR-2026-08-15-gate-de-duas-fases-..., ML-3A (D2): git-anchored detection behind the
	// TRACKFW_ORCHESTRATOR_SESSION guardrail — flags a third-party artifact claim with no
	// matching provenance entry, or a provenance entry whose checksum cannot be reconciled
	// against the installed content via its quarantine record.
	thirdPartyProvenanceMsgs, e := validateThirdPartyArtifactHasProvenance()
	if e != nil {
		return nil, nil, e
	}
	applyRule("thirdparty_artifact_has_provenance", thirdPartyProvenanceMsgs, &violations, &warnings)

	// ML-2A (REQ-2026-08-29): namespace de agente em disco e não declarado em agents: — violação,
	// não aviso (ver comentário em validateAgentNamespaceUndeclared).
	agentNamespaceMsgs := validateAgentNamespaceUndeclared()
	applyRule("agent_namespace_undeclared", agentNamespaceMsgs, &violations, &warnings)

	// ML-4A (achado 1, hades-tf 2026-08-30): contraponto de baixo ruído para nomes ocultos/ambíguos
	// (iniciados por ".") — aviso, nunca silêncio total, nunca erro (rule default abaixo).
	hiddenNamespaceMsgs := hiddenNamespaceWarnings()
	applyRule("agent_namespace_hidden", hiddenNamespaceMsgs, &violations, &warnings)

	// ML-3B/ML-4B (REQ #392): gate coverage (AC7), Wave 0 required (AC7-bis), duplicate labels (AC8).
	// wave0_required + gate_coverage: wip/ only (ML-4B narrowed from wip+blocked — see
	// validator_roadmap_gates.go header for the retroactivity argument).
	// duplicate_label: wip/ + blocked/ (structural error, not convention-age-sensitive).
	// None applies to backlog/analyzing (decision 6-bis) or done/ (decision 7/8).
	wave0Msgs, wave0ExemptNotice, gateMsgs, dupMsgs := validateRoadmapGatesCoverage()
	applyRule("roadmap_wave0_required", wave0Msgs, &violations, &warnings)
	// D5: the exemption notice is always a warning (isenção visível), regardless of
	// the roadmap_wave0_required severity, so it goes through applyRuleWarnOnly.
	applyRuleWarnOnly("roadmap_wave0_required", wave0ExemptNotice, &warnings)
	applyRule("roadmap_gate_coverage", gateMsgs, &violations, &warnings)
	applyRule("roadmap_duplicate_label", dupMsgs, &violations, &warnings)

	// ML-3B (REQ #476): unterminated code fence — applies to ALL states.
	// An open fence silently masks content to EOF. Lenient mode demotes to warning via applyRule.
	fenceMsgs := validateRoadmapUnterminatedFence()
	applyRule("roadmap_unterminated_fence", fenceMsgs, &violations, &warnings)

	// ML-1B (REQ-2026-09-01, ADR-2026-10-14 D4): HOME ≠ USERPROFILE on Windows — always-warning.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	applyRuleWarnOnly("home_divergence_windows", validateHomeDivergenceWindows(), &warnings)

	// ML-W2b' (REQ-2026-09-03, ADR-2026-10-16-no-windows-o-validate-avisa-... D2/D3): project root
	// or .trackfw\ grants write to a foreign SID on Windows — always-warning, never blockable.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	applyRuleWarnOnly("project_foreign_write_windows", validateProjectForeignWriteWindows(), &warnings)

	// REQ-IMP-9 (REQ-2026-11-15 ML-3D): sh absent from PATH on Windows — convenience .sh
	// artifacts will not execute without a POSIX shell. Guards excluded (Go subcommands).
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	applyRuleWarnOnly("windows_sh_missing", validateWindowsShMissing(), &warnings)

	// ML-1A (REQ-2026-10-24): ci_trigger key validation.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences these rules from --json.
	ciTriggerInvalidMsgs, ciTriggerManualMsgs := validateCITrigger()
	applyRule("ci_trigger_invalid", ciTriggerInvalidMsgs, &violations, &warnings)
	applyRule("ci_trigger_manual", ciTriggerManualMsgs, &violations, &warnings)

	// ML-1C (REQ-2026-10-24): config_value_type — any key received a wrong type.
	// Renamed from config_scalar_type (ML-1B) to reflect expanded coverage.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences this rule from --json.
	applyRule("config_value_type", validateConfigValueType(), &violations, &warnings)

	// D17 (ADR-2026-10-04 adendo 2026-10-25, REQ-2026-10-25 #619 ML-1A): presence warning for
	// the 6 CLIs without a violation-grade rule. Always-warning, never blockable.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	presenceWarnMsgs, _ := validateCredentialGuardPresenceWarnings()
	applyRuleWarnOnly("credential_guard_presence_warning", presenceWarnMsgs, &warnings)

	// D7 (ADR-2026-11-18, ML-3C): Gemini CLI legacy warning.
	// Always-warning, never blockable — routed via applyRuleWarnOnly only.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	{
		cwd, _ := os.Getwd()
		geminiLegacyMsgs, _ := validateGeminiCliLegacyWarnings(cwd)
		applyRuleWarnOnly("gemini_cli_legacy", geminiLegacyMsgs, &warnings)
	}

	// D8 (ADR-2026-11-18, ML-4E): Antigravity IDE global guard warning.
	// Always-warning, never blockable — routed via applyRuleWarnOnly only.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	{
		cwd, _ := os.Getwd()
		ideGlobalGuardMsgs, _ := validateAntigravityIDEGlobalGuardWarnings(cwd)
		applyRuleWarnOnly("antigravity_ide_global_guard", ideGlobalGuardMsgs, &warnings)
	}

	// D5 (ML-5E, REQ-2026-11-17): OpenCode plugin presence warning.
	// Always-warning, never blockable — routed via applyRuleWarnOnly only.
	// 🔴 Mirror site in validateUnfilteredTagged below — forgetting it silences the rule from --json.
	{
		cwd, _ := os.Getwd()
		openCodePluginMsgs, _ := validateOpenCodePluginWarnings(cwd)
		applyRuleWarnOnly("credential_guard_presence_warning", openCodePluginMsgs, &warnings)
	}

	return violations, warnings, nil
}

// Validate executes ValidateUnfiltered's tagged twin (validateUnfilteredTagged), applies the
// baseline filter WITH the credential-guard carve-out (see filterBaselineTagged), then strips the
// Rule tags to preserve this function's plain-[]string signature.
//
// ADR-2026-08-12-severidade-das-regras-de-credential-guard-resolvida-pela-mais-estrita-entre-head-
// e-disco: before this ADR, Validate() filtered the plain []string returned by ValidateUnfiltered
// directly — no rule name attached to each message, so a per-rule baseline carve-out was not
// expressible here at all. Routing through validateUnfilteredTagged (already used by
// ValidateTagged) is what lets both entry points share one baseline-filtering implementation
// instead of the two independently-maintained copies that predated this change — see
// filterBaselineTagged's doc comment for the carve-out itself. validateUnfilteredTagged emits the
// exact same rule checks, in the exact same order, as ValidateUnfiltered (see that function's own
// doc comment) — this refactor does not change Validate()'s output for any message the
// credential-guard carve-out does not apply to.
func Validate() (violations []string, warnings []string, err error) {
	taggedViolations, taggedWarnings, err := validateUnfilteredTagged()
	if err != nil {
		return nil, nil, err
	}

	taggedViolations, taggedWarnings, err = filterBaselineTagged(taggedViolations, taggedWarnings)
	if err != nil {
		return nil, nil, err
	}

	// AC2/AC4: apply lenient carve-out in the tagged domain BEFORE untagging, so that
	// lenientCarveoutRules can be matched by rule name. Non-carve-out violations become warnings;
	// carve-out violations (req_roadmap_lifecycle, ref_targets_exist) remain violations.
	if IsLenient() {
		taggedViolations, taggedWarnings = applyLenientWithCarveout(taggedViolations, taggedWarnings)
	}

	violations = untagMsgs(taggedViolations)
	warnings = untagMsgs(taggedWarnings)

	return
}

// filterBaselineTagged applies the baseline (ratchet) filter shared by Validate() and
// ValidateTagged(), with a carve-out: a violation/warning tagged with one of the 3 rule names in
// credentialGuardAnchoredRules is NEVER tolerated by baseline, regardless of what
// .trackfw-baseline.json contains for it.
//
// ADR-2026-08-12-severidade-das-regras-de-credential-guard-resolvida-pela-mais-estrita-entre-head-
// e-disco: this is a DIFFERENT mechanism from the HEAD-vs-disk comparison in
// credentialGuardRuleSeverity, deliberately — .trackfw-baseline.json is .gitignore'd on purpose
// (see .gitignore, "baseline local de violations toleradas (nao versionado)"), so there is no HEAD
// copy of it to compare against; "require a commit" simply does not apply to a file the project
// decided never to version. The only closure for this channel is to exclude these 3 rule names
// from ratchet eligibility outright, independent of message content.
func filterBaselineTagged(violations, warnings []TaggedMsg) ([]TaggedMsg, []TaggedMsg, error) {
	baseline, bErr := LoadBaseline()
	if bErr != nil {
		return nil, nil, fmt.Errorf("error loading baseline: %w", bErr)
	}
	if baseline == nil {
		return violations, warnings, nil
	}

	baselineSet := make(map[string]struct{}, len(baseline.Violations))
	for _, v := range baseline.Violations {
		baselineSet[v] = struct{}{}
	}
	var netNew []TaggedMsg
	for _, v := range violations {
		_, tolerated := baselineSet[v.Msg]
		if tolerated && !credentialGuardAnchoredRules[v.Rule] {
			continue
		}
		netNew = append(netNew, v)
	}

	warnSet := make(map[string]struct{}, len(baseline.Warnings))
	for _, w := range baseline.Warnings {
		warnSet[w] = struct{}{}
	}
	var netNewWarn []TaggedMsg
	for _, w := range warnings {
		_, tolerated := warnSet[w.Msg]
		if tolerated && !credentialGuardAnchoredRules[w.Rule] {
			continue
		}
		netNewWarn = append(netNewWarn, w)
	}

	return netNew, netNewWarn, nil
}

// untagMsgs strips the Rule tag off each TaggedMsg, preserving order. Used by Validate() to
// recover its plain []string signature after routing through the tagged pipeline.
func untagMsgs(tagged []TaggedMsg) []string {
	if len(tagged) == 0 {
		return nil
	}
	out := make([]string, len(tagged))
	for i, t := range tagged {
		out[i] = t.Msg
	}
	return out
}

// validateUnfilteredTagged é a versão interna de ValidateUnfiltered que retorna TaggedMsg.
// Regras sem applyRuleTagged (diretas) ficam com Rule="" — comportamento intencional.
func validateUnfilteredTagged() (violations []TaggedMsg, warnings []TaggedMsg, err error) {
	// ML-1A (ROADMAP-2026-09-17): load origin/main severity anchor once per validate call.
	// Mirrors the same block in ValidateUnfiltered — both are entry points into the validation
	// engine (ValidateUnfiltered is called directly, validateUnfilteredTagged by Validate and
	// ValidateTagged). If they were called in the same process, the second call overwrites
	// currentOriginMain — acceptable because the anchor result is deterministic for a given CWD.
	currentOriginMain = loadOriginMainAnchor()
	// ML-1C (#649): reset the per-run probe cache — mirrors the same block in ValidateUnfiltered.
	currentGuardProbeRun = &guardBinaryProbeRunState{}
	defer func() { currentGuardProbeRun = nil }()
	const anchorRule = "origin_main_anchor"
	switch currentOriginMain.state {
	case originAnchorRefUnreadable:
		// ML-1B (Defect 3): warning, not violation — mirrors ValidateUnfiltered change.
		warnings = append(warnings, TaggedMsg{Rule: anchorRule, Msg: originMainRefUnreadableMessage()})
	case originAnchorFileAbsent:
		warnings = append(warnings, TaggedMsg{Rule: anchorRule, Msg: originMainFileAbsentMessage()})
	}

	cfg := config.Load()

	// ML-2B: scope-redirect guard — mirrors ValidateUnfiltered. Rule: "" (direct, not via applyRuleTagged).
	for _, msg := range scopeRedirectViolations(&cfg) {
		violations = append(violations, TaggedMsg{Rule: "", Msg: msg})
	}

	// ML-1B (Defect 3): per-rule weakening violations when anchor unavailable — mirrors ValidateUnfiltered.
	if currentOriginMain.state == originAnchorRefUnreadable {
		if rawContent, readErr := readRegularFile("trackfw.yaml"); readErr == nil {
			for ruleName, diskSev := range config.ParseRulesFromContent(string(rawContent)) {
				defSev := credentialGuardDefaultSeverity(ruleName)
				if credentialGuardSeverityRank(diskSev) < credentialGuardSeverityRank(defSev) {
					violations = append(violations, TaggedMsg{Rule: anchorRule, Msg: originMainAnchorWeakeningMessage(ruleName, diskSev, defSev)})
				}
			}
		}
	}

	wipViolations, e := validateWIPHasREQ()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("wip_has_req", wipViolations, &violations, &warnings)

	reqViolations, e := validateREQsHaveADR()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("req_has_adr", reqViolations, &violations, &warnings)

	blockedViolations, e := validateBlockedHasREQ()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("blocked_has_req", blockedViolations, &violations, &warnings)

	reqRoadmapViolations, reqRoadmapExempt, reqRoadmapScanned, e := validateREQsHaveRoadmap()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("req_has_roadmap", reqRoadmapViolations, &violations, &warnings)
	// ML-4B: espelha ValidateUnfiltered — braço isento + aviso de contagem, sempre warnings.
	applyRuleWarnOnlyTagged("req_has_roadmap", reqRoadmapAlwaysWarn(reqRoadmapViolations, reqRoadmapExempt, reqRoadmapScanned), &warnings)

	reqRoadmapSyncWarnsT, e := validateREQRoadmapSync()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("req_roadmap_sync", reqRoadmapSyncWarnsT, &violations, &warnings)

	adrOrphanViolations, e := validateADRsAreReferenced()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("adr_orphan", adrOrphanViolations, &violations, &warnings)

	adrWithoutPrefixWarningsT, e := validateADRFilesWithoutPrefix()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("adr_file_without_prefix", adrWithoutPrefixWarningsT, &violations, &warnings)

	// ML-1A (REQ-2026-11-02, #659): tagged mirror of ValidateUnfiltered block.
	// 🔴 Forgetting this Tagged site makes adr_req_has_content vanish from --json.
	adrReqContentMsgsT, e := validateADRReqHasContent()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("adr_req_has_content", adrReqContentMsgsT, &violations, &warnings)

	criteriaViolations, e := validateWIPHasAcceptanceCriteria()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("wip_acceptance", criteriaViolations, &violations, &warnings)

	_, wipWarningsLimitT, e := validateWIPLimit()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("wip_limit", wipWarningsLimitT, &violations, &warnings)

	staleWarnings, e := validateStaleWIP()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("stale_wip", staleWarnings, &violations, &warnings)

	draftBlockedViolations, e := validateREQsNotBlockedByDraftADRs()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("blocked_by_draft_adr", draftBlockedViolations, &violations, &warnings)

	adrAcceptedViolations, e := validateADRAcceptedWhenREQDone()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("adr_accepted_when_req_done", adrAcceptedViolations, &violations, &warnings)

	// D4 (ADR-2026-10-04, REQ #514 ML-1B): tagged mirror of ValidateUnfiltered block.
	// 🔴 Forgetting this Tagged site makes req_done_open_criteria vanish from --json.
	reqDoneOpenViolationsT, reqDoneOpenExemptT, reqDoneOpenEnforcedT, reqDoneOpenScannedT, reqDoneOpenParentheticalT, e := validateREQDoneOpenCriteria()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("req_done_open_criteria", reqDoneOpenViolationsT, &violations, &warnings)
	applyRuleWarnOnlyTagged("req_done_open_criteria", reqDoneOpenCriteriaAlwaysWarn(reqDoneOpenViolationsT, reqDoneOpenExemptT, reqDoneOpenEnforcedT, reqDoneOpenScannedT, reqDoneOpenParentheticalT), &warnings)

	frontmatterViolations := validateFrontmatterPresence()
	for _, m := range frontmatterViolations {
		violations = append(violations, TaggedMsg{Rule: "", Msg: m})
	}

	refWarnings, e := validateRefTargetsExist()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("ref_targets_exist", refWarnings, &violations, &warnings)

	reqLifecycleWarnings, e := validateREQRoadmapLifecycle()
	if e != nil {
		return nil, nil, e
	}
	// Ação 1 (tagged site): route through applyRuleTagged so that rules:
	// {req_roadmap_lifecycle: error} can promote to violation. Pre-fix: manual append to
	// warnings bypassed ruleSeverity — the rule could never become a violation under any config.
	applyRuleTagged("req_roadmap_lifecycle", reqLifecycleWarnings, &violations, &warnings)

	coherenceWarnings, e := validateFolderStatusCoherence()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("folder_status", coherenceWarnings, &violations, &warnings)

	uniquenessViolations, e := validateFilenameUniqueness()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("filename_uniqueness", uniquenessViolations, &violations, &warnings)

	branchViolationsT, branchWarningsT, e := validateBranchHasWIPRoadmap()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("branch_has_wip_roadmap", branchViolationsT, &violations, &warnings)
	for _, m := range branchWarningsT {
		warnings = append(warnings, TaggedMsg{Rule: "branch_has_wip_roadmap", Msg: m})
	}

	noteOrphanMsgsT, e := validateNoteOrphan()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("note_orphan", noteOrphanMsgsT, &violations, &warnings)

	// R1 (REQ-2026-09-02 ML-3C): warn when .trackfw-log-entries/ or agents-working-context/
	// is gitignored — entries would be lost on clone.
	logEntriesGitignoreMsgsT, e := validateLogEntriesDirGitignored()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("log_entries_dir_gitignored", logEntriesGitignoreMsgsT, &violations, &warnings)

	// v2.5: traceid — applyRuleTagged está no validator_traceid via applyRule; aqui fazemos tagged
	traceViolations, traceWarnings := validateTraceId(cfg)
	for _, m := range traceViolations {
		violations = append(violations, TaggedMsg{Rule: extractRulePrefix(m), Msg: m})
	}
	for _, m := range traceWarnings {
		warnings = append(warnings, TaggedMsg{Rule: extractRulePrefix(m), Msg: m})
	}

	// ML-2A: validação de existência dos diretórios adr_dirs (Warning por padrão, Error se strict_ci_paths)
	adrDirViolations, adrDirWarnings := validateADRDirsExist(cfg)
	for _, m := range adrDirViolations {
		violations = append(violations, TaggedMsg{Rule: "adr_dir_exists", Msg: m})
	}
	for _, m := range adrDirWarnings {
		warnings = append(warnings, TaggedMsg{Rule: "adr_dir_exists", Msg: m})
	}

	// ROADMAP-2026-08-12-mitigacao-do-fail-open-do-credential-guard, ML-1A: controle positivo —
	// detecta hook de credential-guard registrado cujo script não existe ou não é executável.
	// ROADMAP-2026-08-15-trackfw-validate-deve-detectar-scripts-de-hook-ausentes-ou-
	// desatualizados, ML-1A: soma as mensagens de escopo GLOBAL sob a MESMA regra — ver o
	// comentário sobre os 4 wrappers em validator_git_branch_guard.go.
	credentialGuardHookMsgsT, e := validateCredentialGuardHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalHookMsgsT, e := validateCredentialGuardGlobalHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("credential_guard_hook_resolvable", append(credentialGuardHookMsgsT, credentialGuardGlobalHookMsgsT...), &violations, &warnings)
	// ML-2B: mirror of ValidateUnfiltered legacy-warn block.
	// 🔴 Missing this site silences credential .sh legacy warnings from --json output.
	credentialGuardHookLegacyWarnT, e := validateCredentialGuardHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalHookLegacyWarnT, e := validateCredentialGuardGlobalHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(credentialGuardHookLegacyWarnT, credentialGuardGlobalHookLegacyWarnT...), &warnings)
	// ML-5A (REQ-2026-09-05): Tagged path mirror of the plain path block above.
	claudeMatcherWarnT, e := validateClaudeGuardHookMatcherWarnings()
	if e != nil {
		return nil, nil, e
	}
	claudeMatcherGlobalWarnT, e := validateClaudeGuardHookMatcherGlobalWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(claudeMatcherWarnT, claudeMatcherGlobalWarnT...), &warnings)
	// ML-6B: warn when project-scope OR global-scope hook still uses D2 revised form (Tagged path).
	credentialGuardD2WarnT, e := validateCredentialGuardHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD2WarnT, e := validateCredentialGuardGlobalHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD2WarnT, e := validateGitBranchGuardHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD2WarnT, e := validateGitBranchGuardGlobalHookD2InlineWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(credentialGuardD2WarnT, credentialGuardGlobalD2WarnT...), &warnings)
	applyRuleWarnOnlyTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardD2WarnT, gitBranchGuardGlobalD2WarnT...), &warnings)

	// ML-6C: D11 pré-ML-6C (sem 4º trecho PS) → warning de migração.
	credentialGuardD11WarnT, e := validateCredentialGuardHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD11WarnT, e := validateCredentialGuardGlobalHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD11WarnT, e := validateGitBranchGuardHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD11WarnT, e := validateGitBranchGuardGlobalHookD11LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(credentialGuardD11WarnT, credentialGuardGlobalD11WarnT...), &warnings)
	applyRuleWarnOnlyTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardD11WarnT, gitBranchGuardGlobalD11WarnT...), &warnings)

	// REQ-2026-10-20 (REQ-2026-10-20): avisos de forma D11 revised pré-REQ-2026-10-20 (aborta no zsh — EQUALS/NOMATCH).
	credentialGuardD11RevWarnT, e := validateCredentialGuardHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD11RevWarnT, e := validateCredentialGuardGlobalHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD11RevWarnT, e := validateGitBranchGuardHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD11RevWarnT, e := validateGitBranchGuardGlobalHookD11RevisedLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(credentialGuardD11RevWarnT, credentialGuardGlobalD11RevWarnT...), &warnings)
	applyRuleWarnOnlyTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardD11RevWarnT, gitBranchGuardGlobalD11RevWarnT...), &warnings)

	// REQ-2026-11-13 D18: forma emulate sem set+eu — sai 127 sob errexit/nounset herdados.
	credentialGuardD18WarnT, e := validateCredentialGuardHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalD18WarnT, e := validateCredentialGuardGlobalHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardD18WarnT, e := validateGitBranchGuardHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalD18WarnT, e := validateGitBranchGuardGlobalHookD18LegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", append(credentialGuardD18WarnT, credentialGuardGlobalD18WarnT...), &warnings)
	applyRuleWarnOnlyTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardD18WarnT, gitBranchGuardGlobalD18WarnT...), &warnings)

	// ROADMAP-2026-08-12-deteccao-de-adulteracao-do-credential-guard-regra-de-validate, ML-1A:
	// detecta adulteração do credential-guard, âncora por alvo (ADR-2026-08-12 Emenda 1).
	credentialGuardScriptMsgsT, e := validateCredentialGuardScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	credentialGuardGlobalScriptMsgsT, e := validateCredentialGuardGlobalScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("credential_guard_script_integrity", append(credentialGuardScriptMsgsT, credentialGuardGlobalScriptMsgsT...), &violations, &warnings)

	credentialGuardModeMsgsT, e := validateCredentialGuardModeDowngrade()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("credential_guard_mode_downgrade", credentialGuardModeMsgsT, &violations, &warnings)

	// ROADMAP-2026-08-15-trackfw-validate-deve-detectar-scripts-de-hook-ausentes-ou-
	// desatualizados, ML-1A: mesma cobertura acima (existência/executabilidade + integridade,
	// projeto e global), generalizada para trackfw-git-branch-guard.sh.
	gitBranchGuardHookMsgsT, e := validateGitBranchGuardHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalHookMsgsT, e := validateGitBranchGuardGlobalHookResolvable()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardHookMsgsT, gitBranchGuardGlobalHookMsgsT...), &violations, &warnings)
	// ML-1C (#649): flush uncertain probe warnings — mirrors the same block in ValidateUnfiltered.
	applyRuleWarnOnlyTagged("credential_guard_hook_resolvable", guardBinaryProbeFlushWarnings(), &warnings)
	// ML-2B: mirror of ValidateUnfiltered legacy-warn block.
	// 🔴 Missing this site silences git-branch .sh legacy warnings from --json output.
	gitBranchGuardHookLegacyWarnT, e := validateGitBranchGuardHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalHookLegacyWarnT, e := validateGitBranchGuardGlobalHookResolvableLegacyWarnings()
	if e != nil {
		return nil, nil, e
	}
	applyRuleWarnOnlyTagged("git_branch_guard_hook_resolvable", append(gitBranchGuardHookLegacyWarnT, gitBranchGuardGlobalHookLegacyWarnT...), &warnings)

	gitBranchGuardScriptMsgsT, e := validateGitBranchGuardScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	gitBranchGuardGlobalScriptMsgsT, e := validateGitBranchGuardGlobalScriptIntegrity()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("git_branch_guard_script_integrity", append(gitBranchGuardScriptMsgsT, gitBranchGuardGlobalScriptMsgsT...), &violations, &warnings)

	// ML-1A (REQ-2026-09-02): mirror of ValidateUnfiltered guard_wiring_removed block.
	// 🔴 Missing this site silences guard_wiring_removed from --json output (Validate() path).
	guardWiringMsgsT, e := validateGuardWiringRemoved()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("guard_wiring_removed", guardWiringMsgsT, &violations, &warnings)

	// ML-3A (ADR-2026-10-23 D3): mirror of ValidateUnfiltered write_scope_not_wired block.
	// 🔴 Missing this site silences write_scope_not_wired from --json output (Validate() path).
	applyRuleTagged("write_scope_not_wired", validateWriteScopeWiring(), &violations, &warnings)
	// ML-2C (REQ-2026-11-13): D18 legacy write-scope migration notice mirror (always-warning).
	// Rule key is write_scope_guard_hook_resolvable — see ValidateUnfiltered site for rationale.
	applyRuleWarnOnlyTagged("write_scope_guard_hook_resolvable", validateWriteScopeWiringD18LegacyMigration(), &warnings)

	// ML-2B: mirror of ValidateUnfiltered binary-in-root block.
	// 🔴 Missing this site silences trackfw_binary_in_project_root from --json output.
	binaryInRootMsgsT, e := validateTrackfwBinaryInProjectRoot()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("trackfw_binary_in_project_root", binaryInRootMsgsT, &violations, &warnings)

	thirdPartyProvenanceMsgsT, e := validateThirdPartyArtifactHasProvenance()
	if e != nil {
		return nil, nil, e
	}
	applyRuleTagged("thirdparty_artifact_has_provenance", thirdPartyProvenanceMsgsT, &violations, &warnings)

	// ML-2A (REQ-2026-08-29): namespace de agente em disco e não declarado em agents:.
	agentNamespaceMsgsT := validateAgentNamespaceUndeclared()
	applyRuleTagged("agent_namespace_undeclared", agentNamespaceMsgsT, &violations, &warnings)

	// ML-4A (achado 1, hades-tf 2026-08-30): contraponto de baixo ruído para nomes ocultos/ambíguos
	// (iniciados por ".") — aviso, nunca silêncio total, nunca erro (rule default abaixo).
	hiddenNamespaceMsgsT := hiddenNamespaceWarnings()
	applyRuleTagged("agent_namespace_hidden", hiddenNamespaceMsgsT, &violations, &warnings)

	// ML-3B/ML-4B (REQ #392): mirror of ValidateUnfiltered block — same rules, same order.
	// 🔴 Forgetting this Tagged site makes the rules vanish from --json without a compile error.
	wave0MsgsT, wave0ExemptNoticeT, gateMsgsT, dupMsgsT := validateRoadmapGatesCoverage()
	applyRuleTagged("roadmap_wave0_required", wave0MsgsT, &violations, &warnings)
	// D5: same as the untagged site — exemption notice is always a warning.
	applyRuleWarnOnlyTagged("roadmap_wave0_required", wave0ExemptNoticeT, &warnings)
	applyRuleTagged("roadmap_gate_coverage", gateMsgsT, &violations, &warnings)
	applyRuleTagged("roadmap_duplicate_label", dupMsgsT, &violations, &warnings)

	// ML-3B (REQ #476): mirror of ValidateUnfiltered — same rule, same order.
	// 🔴 Missing this site silences roadmap_unterminated_fence from --json output.
	fenceMsgsT := validateRoadmapUnterminatedFence()
	applyRuleTagged("roadmap_unterminated_fence", fenceMsgsT, &violations, &warnings)

	// ML-1B (REQ-2026-09-01, ADR-2026-10-14 D4): mirror of ValidateUnfiltered.
	// 🔴 Missing this site silences home_divergence_windows from --json output.
	applyRuleWarnOnlyTagged("home_divergence_windows", validateHomeDivergenceWindows(), &warnings)

	// ML-W2b' (REQ-2026-09-03, ADR-2026-10-16-no-windows-o-validate-avisa-... D2/D3): mirror of ValidateUnfiltered.
	// 🔴 Missing this site silences project_foreign_write_windows from --json output.
	applyRuleWarnOnlyTagged("project_foreign_write_windows", validateProjectForeignWriteWindows(), &warnings)

	// REQ-IMP-9 (REQ-2026-11-15 ML-3D): mirror of ValidateUnfiltered.
	// 🔴 Missing this site silences windows_sh_missing from --json output.
	applyRuleWarnOnlyTagged("windows_sh_missing", validateWindowsShMissing(), &warnings)

	// ML-1A (REQ-2026-10-24): mirror of ValidateUnfiltered ci_trigger block.
	// 🔴 Missing this site silences ci_trigger_invalid / ci_trigger_manual from --json output.
	ciTriggerInvalidMsgsT, ciTriggerManualMsgsT := validateCITrigger()
	applyRuleTagged("ci_trigger_invalid", ciTriggerInvalidMsgsT, &violations, &warnings)
	applyRuleTagged("ci_trigger_manual", ciTriggerManualMsgsT, &violations, &warnings)

	// ML-1C (REQ-2026-10-24): mirror of ValidateUnfiltered config_value_type block.
	// 🔴 Missing this site silences config_value_type from --json output.
	applyRuleTagged("config_value_type", validateConfigValueType(), &violations, &warnings)

	// D17 (ADR-2026-10-04 adendo 2026-10-25, REQ-2026-10-25 #619 ML-1A): mirror of ValidateUnfiltered.
	// 🔴 Missing this site silences credential_guard_presence_warning from --json output.
	presenceWarnMsgsT, _ := validateCredentialGuardPresenceWarnings()
	applyRuleWarnOnlyTagged("credential_guard_presence_warning", presenceWarnMsgsT, &warnings)

	// D7 (ADR-2026-11-18, ML-3C): mirror of ValidateUnfiltered gemini_cli_legacy block.
	// 🔴 Missing this site silences gemini_cli_legacy from --json output.
	{
		cwd, _ := os.Getwd()
		geminiLegacyMsgsT, _ := validateGeminiCliLegacyWarnings(cwd)
		applyRuleWarnOnlyTagged("gemini_cli_legacy", geminiLegacyMsgsT, &warnings)
	}

	// D8 (ADR-2026-11-18, ML-4E): mirror of ValidateUnfiltered antigravity_ide_global_guard block.
	// 🔴 Missing this site silences antigravity_ide_global_guard from --json output.
	{
		cwd, _ := os.Getwd()
		ideGlobalGuardMsgsT, _ := validateAntigravityIDEGlobalGuardWarnings(cwd)
		applyRuleWarnOnlyTagged("antigravity_ide_global_guard", ideGlobalGuardMsgsT, &warnings)
	}

	// D5 (ML-5E, REQ-2026-11-17): mirror of ValidateUnfiltered opencode plugin presence block.
	// 🔴 Missing this site silences credential_guard_presence_warning (opencode) from --json output.
	{
		cwd, _ := os.Getwd()
		openCodePluginMsgsT, _ := validateOpenCodePluginWarnings(cwd)
		applyRuleWarnOnlyTagged("credential_guard_presence_warning", openCodePluginMsgsT, &warnings)
	}

	return violations, warnings, nil
}

// extractRulePrefix extrai o prefixo "traceid_*" das mensagens de rastreabilidade.
// Retorna a substring antes do primeiro ":" se ela tiver prefixo "traceid_", senão "".
func extractRulePrefix(msg string) string {
	colonIdx := -1
	for i, c := range msg {
		if c == ':' {
			colonIdx = i
			break
		}
	}
	if colonIdx <= 0 {
		return ""
	}
	prefix := msg[:colonIdx]
	if len(prefix) > 8 && prefix[:8] == "traceid_" {
		return prefix
	}
	return ""
}

// ValidateTagged executa toda a validação retornando TaggedMsg com Rule+Msg preenchidos.
// Aplica filtro de baseline e modo lenient igual a Validate().
// Use para --json onde rule e file precisam estar preenchidos.
func ValidateTagged() (violations []TaggedMsg, warnings []TaggedMsg, err error) {
	violations, warnings, err = validateUnfilteredTagged()
	if err != nil {
		return
	}

	// Filtro de baseline (com carve-out de credential-guard) — ver filterBaselineTagged.
	violations, warnings, err = filterBaselineTagged(violations, warnings)
	if err != nil {
		return nil, nil, err
	}

	// AC2/AC4: apply lenient carve-out. Carve-out violations remain violations;
	// non-carve-out violations become warnings; exit code 0 only if no carve-out violations.
	if IsLenient() {
		violations, warnings = applyLenientWithCarveout(violations, warnings)
	}

	return
}

// inventoryBlock monta a seção "📊 Inventory" exibida no topo de `trackfw status`,
// somando o total de ADRs, REQs (discriminadas por status real) e roadmaps (pelos
// 6 estados de pasta, incluindo analyzing — antes ausente de qualquer contagem).
// Roadmaps são somados via resolveStateDirs, que já resolve namespacing flat/by_agent,
// para que a contagem funcione igual nos dois modos.
func inventoryBlock(cfg config.ProjectConfig) string {
	var sb strings.Builder

	adrCount := len(ResolveADRFiles(cfg))

	reqFiles, _ := resolveREQFiles(cfg) // inventory: err → 0 counts, safe
	var reqOpen, reqDone, reqClosed, reqOther int
	for _, p := range reqFiles {
		content, err := readRegularFile(p)
		if err != nil {
			continue
		}
		switch strings.ToLower(reqStatusValue(string(content))) {
		case "open":
			reqOpen++
		case "done":
			reqDone++
		case "closed":
			reqClosed++
		default:
			// Toda grafia fora de open/done/closed cai aqui. Sem este bucket o total
			// bate e a quebra some com a diferenca EM SILENCIO: um acervo com
			// approved/backlog/abandoned mostra "53 (8 Open · 36 Done · 0 Closed)" sem
			// indicar que 9 existem e nao estao em lugar nenhum da conta.
			// O Python ja fazia isto (pypi/trackfw/commands/status.py:58,199).
			reqOther++
		}
	}

	states := config.RoadmapStates()
	roadmapCounts := make(map[string]int, len(states))
	roadmapTotal := 0
	for _, state := range states {
		total := 0
		for _, dir := range resolveStateDirs(cfg, state) {
			entries, _ := listDir(dir)
			total += len(entries)
		}
		roadmapCounts[state] = total
		roadmapTotal += total
	}

	sb.WriteString("\n📊 Inventory\n")
	sb.WriteString(fmt.Sprintf("   %-12s%d\n", "ADRs", adrCount))
	reqDetail := fmt.Sprintf("%d Open · %d Done · %d Closed", reqOpen, reqDone, reqClosed)
	if reqOther > 0 {
		reqDetail += fmt.Sprintf(" · %d Other", reqOther)
	}
	sb.WriteString(fmt.Sprintf("   %-12s%d  (%s)\n", "REQs", len(reqFiles), reqDetail))
	sb.WriteString(fmt.Sprintf("   %-12s%d\n", "Roadmaps", roadmapTotal))
	sb.WriteString(fmt.Sprintf("     backlog %d · analyzing %d · wip %d\n", roadmapCounts["backlog"], roadmapCounts["analyzing"], roadmapCounts["wip"]))
	sb.WriteString(fmt.Sprintf("     blocked %d · done %d · abandoned %d\n", roadmapCounts["blocked"], roadmapCounts["done"], roadmapCounts["abandoned"]))

	return sb.String()
}

func GetStatus() (string, error) {
	cfg := config.Load()
	var sb strings.Builder
	sb.WriteString("── trackfw status ──────────────────────\n")

	sb.WriteString(inventoryBlock(cfg))

	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(cfg, cfg.RoadmapDir)
		sb.WriteString("\n⚙ WIP by Agent\n")
		for _, agent := range agents {
			wip, _ := listDir(cfg.RoadmapDir + "/" + agent + "/wip")
			if len(wip) > 0 {
				sb.WriteString(fmt.Sprintf("  [%s] WIP (%d)\n", agent, len(wip)))
				for _, f := range wip {
					sb.WriteString(fmt.Sprintf("    %s\n", f))
				}
			}
		}
	} else {
		wip, _ := listDir(cfg.RoadmapDir + "/wip")
		blocked, _ := listDir(cfg.RoadmapDir + "/blocked")
		done, _ := listDir(cfg.RoadmapDir + "/done")

		sb.WriteString(fmt.Sprintf("\n🔄 WIP (%d)\n", len(wip)))
		for _, f := range wip {
			sb.WriteString(fmt.Sprintf("   %s\n", f))
		}

		wipCfg := wipConfigFrom(cfg)
		if wipCfg.BySquad && len(wip) > 0 {
			bySquad := map[string]int{}
			for _, f := range wip {
				squad := parseSquadFromFrontmatter(filepath.Join(cfg.RoadmapDir, "wip", f))
				if squad == "" {
					squad = "(no squad)"
				}
				bySquad[squad]++
			}
			sb.WriteString(fmt.Sprintf("\n⚙ WIP by Squad (limit: %d per squad)\n", wipCfg.Limit))
			for squad, count := range bySquad {
				status := "✓"
				if count > wipCfg.Limit {
					status = "⚠"
				}
				noun := "roadmap"
				if count > 1 {
					noun = "roadmaps"
				}
				sb.WriteString(fmt.Sprintf("   %-20s %d %s  %s\n", squad+":", count, noun, status))
			}
		}

		sb.WriteString(fmt.Sprintf("\n❌ Blocked (%d)\n", len(blocked)))
		for _, f := range blocked {
			sb.WriteString(fmt.Sprintf("   %s\n", f))
		}

		// Seção: stale WIP
		staleWIPs, _ := validateStaleWIP()
		if len(staleWIPs) > 0 {
			sb.WriteString(fmt.Sprintf("\n⚠  Stale WIP (%d)\n", len(staleWIPs)))
			for _, w := range staleWIPs {
				parts := strings.Fields(w)
				if len(parts) > 0 {
					sb.WriteString(fmt.Sprintf("   %s\n", w))
				}
			}
		}

		// Seção: REQs bloqueadas por ADRs não aceitos (Draft ou Proposed). O status exibido
		// por ADR é resolvido via adrStatusForRule (helper canônico) em vez de hardcodar
		// "Draft" — blockedREQs() cobre ambos os status desde que passou a delegar em
		// adrDraftStatusForRule, e um rótulo fixo "(Draft)" mentiria para um ADR Proposed.
		blockedByDraft, err := blockedREQs()
		if err == nil && len(blockedByDraft) > 0 {
			sb.WriteString(fmt.Sprintf("\n⏳ REQs blocked by not-accepted ADRs (%d)\n", len(blockedByDraft)))
			for reqFile, adrs := range blockedByDraft {
				sb.WriteString(fmt.Sprintf("   %s\n", reqFile))
				for _, adr := range adrs {
					status, _ := adrStatusForRule("blocked_by_draft_adr", adr, nil)
					sb.WriteString(fmt.Sprintf("     → %s (%s)\n", adr, status))
				}
			}
		}

		sb.WriteString(fmt.Sprintf("\n✅ Done (last 5)\n"))
		last5 := done
		if len(last5) > 5 {
			last5 = last5[len(last5)-5:]
		}
		for _, f := range last5 {
			sb.WriteString(fmt.Sprintf("   %s\n", f))
		}
	}

	sb.WriteString("\n────────────────────────────────────────\n")
	return sb.String(), nil
}

// resolveAgentNamespaces é o resolvedor canônico de namespaces em modo by_agent — o ÚNICO lugar do
// pacote onde a lista `agents:` do trackfw.yaml é lida ao lado do disco. Devolve a UNIÃO entre
// cfg.Agents (na ordem declarada, deduplicada) e os subdiretórios de primeiro nível encontrados em
// dir (ordenados). Todo outro ponto do pacote que precisar enumerar agentes DEVE chamar esta função
// — nunca reimplementar "if len(agents) == 0 { ler disco }": esse padrão SUBSTITUÍA o disco em vez de
// complementá-lo, deixando invisível qualquer namespace em disco não declarado em agents:
// (REQ-2026-08-29). O padrão `len(agents) == 0` só pode existir aqui dentro.
//
// Segurança — NÃO segue symlink (AC12/AC13, bloqueante): usa os.ReadDir + entry.IsDir(), que reflete
// o tipo da própria entrada do diretório (via Lstat interno), não o alvo do link — um namespace que é
// symlink para fora do projeto nunca é tratado como diretório aqui. NÃO trocar por os.Stat("simplificação"):
// os.Stat segue symlink e reintroduziria o vetor que hoje escreve fora da árvore em Node/Python
// (ver ADR-2026-08-29, decisão 5, e vault/notes/update-segue-symlink-e-escreve-fora-do-projeto-2026-08-28.md).
func resolveAgentNamespaces(cfg config.ProjectConfig, dir string) []string {
	seen := make(map[string]bool, len(cfg.Agents))
	ordered := make([]string, 0, len(cfg.Agents))
	for _, a := range cfg.Agents {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		ordered = append(ordered, a)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return ordered
	}
	var fromDisk []string
	for _, e := range entries {
		if !e.IsDir() { // symlinks reportam false aqui — nunca seguidos (AC12/AC13)
			continue
		}
		if isInfraDirName(e.Name()) { // ML-2A: nunca vira namespace, ver comentário na função
			continue
		}
		fromDisk = append(fromDisk, e.Name())
	}
	sort.Strings(fromDisk)
	for _, name := range fromDisk {
		if seen[name] {
			continue
		}
		seen[name] = true
		ordered = append(ordered, name)
	}
	return ordered
}

// isInfraDirName decide, no ponto único de leitura de disco do resolvedor, se uma entrada é
// COMPROVADAMENTE infraestrutura e nunca um namespace de agente — filtrada da união (decisão 1 do
// ADR) e portanto invisível a todo consumidor (validate, status, move, wip limit...).
//
// CORREÇÃO (ML-4A, achado 1 do parecer hades-tf 2026-08-30, REPROVA original): esta lista já incluiu
// "qualquer nome iniciando com '.'". Isso reabria, byte-a-byte, o defeito que a REQ existe para
// fechar (cmdb: artefato de governança invisível, `validate` reportando limpo sobre o que nunca
// enumerou) — só que atrás de um ponto no nome em vez de um `agents:` incompleto. Um namespace real
// batizado ".ghost" desaparecia de union, status, wip limit e `move` sem nenhum sinal, e virava canal
// de ocultação deliberada para quem quisesse esconder trabalho da governança.
//
// A lista fechada agora tem UMA entrada, cada uma justificada:
//   - "node_modules": artefato de tooling JS (npm/yarn/pnpm). Nenhum operador digita isto como nome
//     de agente por acidente ou por design — é ruído inequívoco, sem a ambiguidade de um nome
//     iniciado por ponto (que pode ser um namespace legítimo escolhido deliberadamente). Seguro
//     excluir até da enumeração.
//
// Nomes iniciados por "." (ex.: ".git", ".trackfw", ".ghost") NÃO são mais filtrados aqui — dentro de
// roadmap_dir/req_dir praticamente não existe diretório de infraestrutura real (".git" fica na raiz
// do repositório, não em roadmap_dir); o benefício do filtro é pequeno e o custo — um canal de
// ocultação silenciosa — é alto. Esses nomes continuam ENTRANDO na união (nunca invisíveis), mas são
// tratados como um caso ambíguo, não como violação plena: ver isDotPrefixedName e
// hiddenNamespaceWarnings, que rebaixam o sinal para um aviso de baixo ruído nomeando o diretório —
// nunca zero sinal.
//
// Um diretório cujo nome colide com um nome de estado (ex.: "wip" órfão no topo de roadmap_dir)
// continua entrando na união normalmente; só é excluído da VIOLAÇÃO (não do resolvedor) em
// validateAgentNamespaceUndeclared, porque ali a informação de que é um nome de estado reservado é o
// sinal relevante, não um sinal de "não é diretório real".
//
// ML-1A: the per-entry log directory (translog.EntriesDirSuffix[1:]) must never be
// treated as an agent namespace in by_agent mode — it would generate spurious
// agent_namespace_hidden violations on every project that has run the new writer.
// ML-1C: the directory was renamed; see the constant comment in internal/translog
// for the history.
func isInfraDirName(name string) bool {
	return name == "node_modules" || name == translog.EntriesDirSuffix[1:]
}

// isDotPrefixedName reporta se name começa com "." — um sinal ambíguo (pode ser um namespace
// legítimo, ou resto de tooling que nunca deveria ter parado dentro de roadmap_dir/req_dir), não mais
// um filtro de invisibilidade (ver isInfraDirName). Usado só para rebaixar o sinal de
// "não declarado em agents:" de violação para aviso — nunca para remover o nome da união.
func isDotPrefixedName(name string) bool {
	return strings.HasPrefix(name, ".")
}

// agentNamespaceStateNames replica, só para esta regra, os 6 nomes de estado reservados de roadmap/
// REQ — já repetidos como literal em outros pontos deste arquivo (ex.: validateFolderStatusCoherence,
// validateFilenameUniqueness); não existe hoje uma constante compartilhada no pacote validator, e
// introduzir uma só para este ML alargaria o escopo. Um diretório com um desses nomes no topo de
// roadmap_dir/req_dir é, na prática, resto de migração incompleta flat→by_agent (ex.: "wip" órfão) —
// não um agente. A união (decisão 1 do ADR) continua enumerando esses diretórios normalmente — nada
// fica invisível —, mas eles NÃO disparam validateAgentNamespaceUndeclared: pedir para declarar "wip"
// como agente em agents: seria ruído confuso, não uma correção real (ML-0A, seção 3, item 3;
// recomendação adotada sem alteração). Esta exclusão vive só aqui, não no resolvedor — a colisão de
// nome não é "comprovadamente infraestrutura" como isInfraDirName, é uma inferência sobre o
// significado do nome, então só afeta a violação, nunca a união/enumeração.
var agentNamespaceStateNames = func() map[string]bool {
	m := make(map[string]bool, len(config.RoadmapStates()))
	for _, s := range config.RoadmapStates() {
		m[s] = true
	}
	return m
}()

// undeclaredNamespacesOnDisk devolve, a partir do resolvedor canônico (que já filtra infra e não
// segue symlink), os nomes de namespace presentes em dir e ausentes de agents:, excluindo colisões
// com nome de estado reservado (agentNamespaceStateNames) e nomes iniciados por "." (ML-4A: esses
// continuam na união — resolveAgentNamespaces não os filtra mais — mas não disparam a violação plena;
// ver hiddenNamespaceWarnings para o aviso de baixo ruído que os substitui).
func undeclaredNamespacesOnDisk(cfg config.ProjectConfig, dir string, declared map[string]bool) []string {
	var out []string
	for _, name := range resolveAgentNamespaces(cfg, dir) {
		if declared[name] || agentNamespaceStateNames[name] || isDotPrefixedName(name) {
			continue
		}
		out = append(out, name)
	}
	return out
}

// dotPrefixedUndeclaredOnDisk é o espelho de undeclaredNamespacesOnDisk para o caso ambíguo (nome
// iniciado por "."): mesmo resolvedor canônico, mesma exclusão de nomes já declarados, mas mantendo
// (em vez de excluir) exatamente os nomes que undeclaredNamespacesOnDisk descarta por causa do ponto.
func dotPrefixedUndeclaredOnDisk(cfg config.ProjectConfig, dir string, declared map[string]bool) []string {
	var out []string
	for _, name := range resolveAgentNamespaces(cfg, dir) {
		if declared[name] || !isDotPrefixedName(name) {
			continue
		}
		out = append(out, name)
	}
	return out
}

// validateAgentNamespaceUndeclared implementa a regra "agent_namespace_undeclared"
// (ADR-2026-08-29, decisão 2 / REQ AC4, AC5, AC9): em modo by_agent, um namespace presente em disco
// (roadmap_dir e/ou req_dir — AC2 estende a união às duas árvores, e esta violação segue) e ausente
// de agents: é VIOLAÇÃO, não aviso — é defeito de configuração que escondeu artefatos de governança
// (ver ADR, "a correção é de uma linha"), e usa o mesmo default "error" de toda regra sem entrada em
// ruleDefaults (diskRuleSeverity).
//
// A união já garante (Wave 1) que o namespace continua sendo ENUMERADO por todo consumidor mesmo com
// esta violação ativa — esta função só ADICIONA o sinal de configuração incompleta, nunca CONDICIONA
// a enumeração a ele (AC5-b).
//
// Deduplicação por namespace, não por árvore: o caso motivador (cmdb, "zeus" ausente de agents: e em
// disco em roadmap_dir E req_dir ao mesmo tempo) produziria duas violações quase-idênticas se o
// laço fosse por árvore — ruído no caso comum, não no caso raro. Uma violação por nome, nomeando
// todas as árvores onde ele foi encontrado.
func validateAgentNamespaceUndeclared() []string {
	cfg := config.Load()
	if cfg.RoadmapNamespacing != config.NamespacingByAgent {
		return nil
	}
	declared := make(map[string]bool, len(cfg.Agents))
	for _, a := range cfg.Agents {
		declared[a] = true
	}

	roadmapNames := undeclaredNamespacesOnDisk(cfg, cfg.RoadmapDir, declared)
	reqNames := undeclaredNamespacesOnDisk(cfg, cfg.REQDir, declared)

	inRoadmap := make(map[string]bool, len(roadmapNames))
	for _, n := range roadmapNames {
		inRoadmap[n] = true
	}
	inReq := make(map[string]bool, len(reqNames))
	for _, n := range reqNames {
		inReq[n] = true
	}

	seen := make(map[string]bool, len(roadmapNames)+len(reqNames))
	var names []string
	for _, n := range roadmapNames {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for _, n := range reqNames {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)

	var msgs []string
	for _, name := range names {
		var trees []string
		if inRoadmap[name] {
			trees = append(trees, "roadmap_dir")
		}
		if inReq[name] {
			trees = append(trees, "req_dir")
		}
		msgs = append(msgs, fmt.Sprintf(
			"agent namespace \"%s\" exists in %s but is not declared in agents: — add it to trackfw.yaml",
			name, strings.Join(trees, ", "),
		))
	}
	return msgs
}

// hiddenNamespaceWarnings implementa a regra "agent_namespace_hidden" — o contraponto de baixo ruído
// de validateAgentNamespaceUndeclared para nomes iniciados por "." (ML-4A, achado 1 do parecer
// hades-tf 2026-08-30). Um diretório oculto/ambíguo em disco (roadmap_dir e/ou req_dir), ausente de
// agents:, NÃO é filtrado da união (resolveAgentNamespaces mantém — nunca fica invisível a nenhum
// consumidor) e NÃO dispara a violação plena (undeclaredNamespacesOnDisk descarta esses nomes) — mas
// também não é silêncio total: esta função emite um aviso nomeando explicitamente o diretório, para
// que quem estiver olhando `validate` perceba o namespace ambíguo e decida — declará-lo em agents: ou
// removê-lo, se for só resto de tooling.
func hiddenNamespaceWarnings() []string {
	cfg := config.Load()
	if cfg.RoadmapNamespacing != config.NamespacingByAgent {
		return nil
	}
	declared := make(map[string]bool, len(cfg.Agents))
	for _, a := range cfg.Agents {
		declared[a] = true
	}

	roadmapNames := dotPrefixedUndeclaredOnDisk(cfg, cfg.RoadmapDir, declared)
	reqNames := dotPrefixedUndeclaredOnDisk(cfg, cfg.REQDir, declared)

	inRoadmap := make(map[string]bool, len(roadmapNames))
	for _, n := range roadmapNames {
		inRoadmap[n] = true
	}
	inReq := make(map[string]bool, len(reqNames))
	for _, n := range reqNames {
		inReq[n] = true
	}

	seen := make(map[string]bool, len(roadmapNames)+len(reqNames))
	var names []string
	for _, n := range roadmapNames {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for _, n := range reqNames {
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)

	var msgs []string
	for _, name := range names {
		var trees []string
		if inRoadmap[name] {
			trees = append(trees, "roadmap_dir")
		}
		if inReq[name] {
			trees = append(trees, "req_dir")
		}
		msgs = append(msgs, fmt.Sprintf(
			"dot-prefixed directory %q found in %s is treated as an agent namespace (fully enumerated, not declared in agents:) — declare it in trackfw.yaml if intentional, or remove it if it is leftover tooling",
			name, strings.Join(trees, ", "),
		))
	}
	return msgs
}

// resolveStateDirs retorna todos os diretórios de um estado (ex: "wip", "done") conforme o modo de
// namespacing. É a fonte única de resolução de caminho por estado — resolveWIPDirs e resolveDoneDirs
// são wrappers finos sobre esta função. Duplicar a lógica aqui foi a causa raiz de defeitos
// anteriores (roadmap_dir divergente entre runtimes).
func resolveStateDirs(cfg config.ProjectConfig, state string) []string {
	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(cfg, cfg.RoadmapDir)
		var dirs []string
		for _, agent := range agents {
			dirs = append(dirs, cfg.RoadmapDir+"/"+agent+"/"+state)
		}
		return dirs
	}
	return []string{cfg.RoadmapDir + "/" + state}
}

// resolveWIPDirs retorna todos os diretórios wip/ conforme o modo de namespacing.
func resolveWIPDirs(cfg config.ProjectConfig) []string {
	return resolveStateDirs(cfg, "wip")
}

// resolveDoneDirs retorna todos os diretórios done/ conforme o modo de namespacing.
func resolveDoneDirs(cfg config.ProjectConfig) []string {
	return resolveStateDirs(cfg, "done")
}

// ResolveWIPDirs é o wrapper exportado de resolveWIPDirs, usado por consumidores fora do
// pacote validator (ex: comando `trackfw branch new`).
func ResolveWIPDirs(cfg config.ProjectConfig) []string {
	return resolveWIPDirs(cfg)
}

// ResolveDoneDirs é o wrapper exportado de resolveDoneDirs, usado por consumidores fora do
// pacote validator (ex: comando `trackfw branch new`).
func ResolveDoneDirs(cfg config.ProjectConfig) []string {
	return resolveDoneDirs(cfg)
}

// resolveBlockedDirs retorna todos os diretórios blocked/ conforme o modo de namespacing.
func resolveBlockedDirs(cfg config.ProjectConfig) []string {
	return resolveStateDirs(cfg, "blocked")
}

// ResolveBlockedDirs é o wrapper exportado de resolveBlockedDirs, usado por consumidores fora do
// pacote validator (ex: ResolveBranchRoadmapForExisting em branchlink.go e por testes externos).
func ResolveBlockedDirs(cfg config.ProjectConfig) []string {
	return resolveBlockedDirs(cfg)
}

// ListMDFiles lista os arquivos .md diretamente dentro de dir (sem subdiretórios, sem glob) —
// substitui filepath.Glob(filepath.Join(dir, "*.md")) em todo ponto onde um COMPONENTE do caminho
// vem de um nome de diretório lido do disco (ex.: um namespace de agente resolvido por
// resolveAgentNamespaces), em vez de vir de config ou de uma constante do código.
//
// CORREÇÃO (ML-4A, achado 2 do parecer hades-tf 2026-08-30, REPROVA original): antes da união
// (Wave 1 desta REQ), `agent` só vinha de string digitada em `agents:` pelo operador. A união faz
// qualquer nome de diretório em disco chegar ao mesmo `filepath.Glob` sem validação de formato —
// diferente de nome de arquivo de REQ/roadmap, que precisa casar TYPE-YYYY-MM-DD-slug.md antes de
// entrar em qualquer regra. Um namespace literalmente chamado "*" fazia o padrão
// "roadmap_dir/*/wip/*.md" (com "*" no lugar do nome do agente) casar com o wip/ de TODOS os
// namespaces, inflando a contagem de WIP daquele agente silenciosamente com arquivos de outros —
// número plausível e errado, não ruído perceptível. Um namespace com um "[" desbalanceado
// (path/filepath.Glob não escapa metacaracteres) derrubava `validate` inteiro com um ErrBadPattern
// cru, inclusive vazando texto puro no canal --json (a chamada de Marshal nunca era alcançada).
//
// os.ReadDir não tem etapa de casamento de padrão para explorar: cada nome retornado é comparado ao
// conteúdo real de dir pelo sistema de arquivos, nunca interpretado como um padrão — não há
// diferença de comportamento entre um nome de diretório comum e um que contenha "*", "?", "[" ou "\".
func ListMDFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if filepath.Ext(e.Name()) != ".md" {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	sort.Strings(files)
	return files
}

// ResolveAgentNamespaces é o wrapper exportado de resolveAgentNamespaces — o resolvedor canônico
// de namespaces em modo by_agent (união entre agents: e o disco, sem seguir symlink — ver o
// comentário da função não-exportada). Consumido por internal/generators e internal/serve, que não
// podem importar o pacote internal/validator sem cuidado por causa de import cycles pré-existentes
// (generators/context.go já importa validator; validator não pode importar generators de volta).
func ResolveAgentNamespaces(cfg config.ProjectConfig, dir string) []string {
	return resolveAgentNamespaces(cfg, dir)
}

// reqLayoutStates é a lista fechada de nomes de pasta de ESTADO reconhecidos nos layouts LEGADOS de
// REQ. Ela existe apenas para o leitor tolerar árvores antigas: pelo invariante D1 da
// ADR-2026-09-03, REQ NÃO tem dimensão de estado — backlog/analyzing/wip/blocked/done/abandoned são
// conceito de roadmap. Nada aqui deve ser usado para ESCREVER REQ.
var reqLayoutStates = config.RoadmapStates()

// ResolveWriteAgent resolve o namespace de agente para escrita em modo by_agent.
//
//   - Em modo flat: retorna ("", nil) — o chamador escreve na raiz, sem subdirectório de agente.
//   - flagAgent não-vazio: retorna-o sem validação contra agents:. O valor fora de agents: cria o
//     namespace e dispara a violação agent_namespace_undeclared da REQ irmã (AC5b).
//   - by_agent + exatamente um namespace não-vazio em agents:: retorna aquele, sem necessidade de flag.
//   - by_agent + zero namespaces não-vazios: retorna ("default", nil) — comportamento de fallback.
//   - by_agent + dois ou mais namespaces não-vazios e sem flag: retorna erro nomeando as opções.
//
// Nomes vazios em agents: não contam — mesma noção de REQWriteDir e agentStateDir (filtrar, não indexar).
func ResolveWriteAgent(cfg config.ProjectConfig, flagAgent string) (string, error) {
	if cfg.RoadmapNamespacing != config.NamespacingByAgent {
		return "", nil
	}
	if flagAgent != "" {
		return flagAgent, nil
	}
	// Filtrar nomes vazios — mesma convenção do lado leitor (resolveAgentNamespaces).
	var nonEmpty []string
	for _, a := range cfg.Agents {
		if a != "" {
			nonEmpty = append(nonEmpty, a)
		}
	}
	switch len(nonEmpty) {
	case 0:
		return "default", nil
	case 1:
		return nonEmpty[0], nil
	default:
		return "", fmt.Errorf(
			"by_agent project has multiple agent namespaces (%s): use --agent to specify one",
			strings.Join(nonEmpty, ", "),
		)
	}
}

// IsMultiAgentByAgent retorna true quando cfg usa namespacing by_agent com 2 ou mais namespaces
// de agente não-vazios — a condição que exige --agent em `req new` / `roadmap new`.
// Retorna (false, nil) para flat ou by_agent com 0–1 agente.
// Segundo valor: lista dos agentes ativos (para mensagens de orientação).
func IsMultiAgentByAgent(cfg config.ProjectConfig) (bool, []string) {
	if cfg.RoadmapNamespacing != config.NamespacingByAgent {
		return false, nil
	}
	var nonEmpty []string
	for _, a := range cfg.Agents {
		if a != "" {
			nonEmpty = append(nonEmpty, a)
		}
	}
	if len(nonEmpty) < 2 {
		return false, nonEmpty
	}
	return true, nonEmpty
}

// ReqNewLine retorna a linha de comando `trackfw req new` correta para o projeto.
// Para projetos flat ou by_agent com 1 agente: forma canônica sem --agent.
// Para projetos by_agent com 2+ agentes: inclui --agent com a lista de agentes disponíveis.
func ReqNewLine(cfg config.ProjectConfig) string {
	multi, agents := IsMultiAgentByAgent(cfg)
	if multi {
		return fmt.Sprintf("trackfw req new --agent <agent> \"title\"  # agents: %s", strings.Join(agents, ", "))
	}
	return "trackfw req new \"title\""
}

// RoadmapNewLine retorna a linha de comando `trackfw roadmap new` correta para o projeto.
func RoadmapNewLine(cfg config.ProjectConfig) string {
	multi, _ := IsMultiAgentByAgent(cfg)
	if multi {
		return "trackfw roadmap new --agent <agent> \"title\""
	}
	return "trackfw roadmap new \"title\""
}

// REQWriteDir é o PONTO ÚNICO que decide ONDE uma REQ nova é gravada (ADR-2026-09-03, D2/D4):
//   - flat      → req_dir/
//   - by_agent  → req_dir/<agente>/   (agente pré-resolvido pelo chamador via ResolveWriteAgent)
//
// 🔴 O par escritor/leitor não pode ter duas noções de layout (D4). Este ponto e ResolveREQFiles
// abaixo são consumidos pelos DOIS lados; a união de leitura contém, por construção, o diretório
// devolvido aqui. Alterar um sem o outro é exatamente o defeito que a REQ-2026-08-30 fecha.
//
// agent deve ser o valor já resolvido por ResolveWriteAgent — não chamar esta função com ""
// em modo by_agent (o fallback interno existe apenas para compatibilidade de chamadores antigos).
func REQWriteDir(cfg config.ProjectConfig, agent string) string {
	reqDir := cfg.REQDir
	if reqDir == "" {
		return ""
	}
	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		if agent == "" {
			// Fallback interno: filtrar vazios, mesmo que ResolveWriteAgent já deva ter resolvido.
			// S5 (hades-tf 2026-09-03): FILTRAR os vazios, não testar só o índice 0.
			for _, a := range cfg.Agents {
				if a != "" {
					agent = a
					break
				}
			}
			if agent == "" {
				agent = "default"
			}
		}
		return filepath.Join(reqDir, agent)
	}
	return reqDir
}

// ResolveREQFiles é o PONTO ÚNICO de LEITURA de REQ (ADR-2026-09-03, D3/D4): devolve os paths de
// todos os .md de REQ como UNIÃO dos 4 layouts suportados, nunca como escolha exclusiva entre eles:
//
//	req_dir/*.md                     flat legado
//	req_dir/<estado>/*.md            por-estado legado (apesar de D1)
//	req_dir/<agente>/*.md            CANÔNICO em by_agent
//	req_dir/<agente>/<estado>/*.md   legado
//
// Os dois últimos só se aplicam quando roadmap_namespacing == by_agent — fora dele não há noção de
// namespace de agente e um subdiretório qualquer não pode ser tratado como agente.
//
// 🔴 Layout canônico NÃO significa recusar os demais: a união é o que torna a migração de
// req_dir desnecessária (D3). Nenhum arquivo de ninguém é movido.
//
// 🔴 DEDUPLICAÇÃO É OBRIGATÓRIA, não higiene: resolveAgentNamespaces devolve agents: ∪ disco, então
// um req_dir/backlog/ real entra na lista de agentes e o caso <agente>/*.md emite exatamente os
// mesmos paths do caso <estado>/*.md. Sem o conjunto `seen`, toda REQ em layout por-estado seria
// contada duas vezes e cada violação apareceria em duplicata. Não resolver isso filtrando nomes de
// estado da lista de agentes: um agente legitimamente chamado "done" existiria e sumiria.
func ResolveREQFiles(cfg config.ProjectConfig) ([]string, error) {
	reqDir := cfg.REQDir
	if reqDir == "" {
		return nil, nil
	}
	if err := checkREQDirContained(reqDir); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var files []string
	add := func(paths []string) {
		for _, p := range paths {
			clean := filepath.Clean(p)
			if seen[clean] {
				continue
			}
			seen[clean] = true
			files = append(files, clean)
		}
	}

	// 🔴 §4 (hades-tf 2026-09-03): a dedup por STRING não vê req_dir/Backlog ≡ req_dir/backlog em
	// filesystem case-INSENSITIVE (APFS, NTFS). O nome "Backlog" entra na lista de agentes pelo
	// disco e emite req_dir/Backlog/*.md; o laço de estados emite req_dir/backlog/*.md, hardcoded
	// em minúscula. Mesmo diretório, strings diferentes, `seen` cego: toda REQ contada em DOBRO e
	// cada violação emitida duas vezes (medido em APFS: 2 REQs e 4 violações para 1 arquivo real).
	// Verde no CI Linux, vermelho na máquina do dev.
	//
	// MECANISMO: só enumeramos um candidato de subdiretório se o nome existir VERBATIM na listagem
	// do pai. A grafia do disco é a autoridade — medimos o disco em vez de presumir a propriedade do
	// filesystem. Consequências que decidiram a escolha:
	//   - NÃO troca dupla contagem por SUPRESSÃO: em FS case-SENSITIVE, "Backlog" e "backlog" são
	//     dois diretórios reais e DISTINTOS, e o readdir lista os DOIS — ambos continuam
	//     enumerados. Normalizar por lowercase colapsaria os dois e suprimiria um arquivo real.
	//   - NÃO usa identidade de inode: Go não tem chave hasheável portátil de (dev,ino)
	//     (syscall.Stat_t não existe no Windows, e os.SameFile é par-a-par → O(n²)); e ino == 0 em
	//     alguns FS de rede/Windows colapsaria arquivos distintos — supressão, a direção proibida.
	//   - Cobre também o eixo NFC/NFD, que o case-folding não cobre: a grafia do disco é a
	//     autoridade, então um agents: em outra forma Unicode é filtrado, não duplicado.
	//   - FALLBACK É JOIN CEGO, NUNCA LISTA VAZIA: se o pai não pode ser lido, não filtramos nada e
	//     voltamos ao comportamento anterior (dupla contagem, benigna). Devolver vazio aqui seria
	//     supressão.
	//   - Não filtra por TIPO de entrada: um <estado> que seja symlink continua sendo enumerado
	//     exatamente como antes (fechar essa porta é decisão do §3, fora deste microlote).
	childCache := make(map[string][]string)
	hasChildVerbatim := func(parent, name string) bool {
		children, cached := childCache[parent]
		if !cached {
			entries, err := os.ReadDir(parent)
			if err != nil {
				childCache[parent] = nil // marca "ilegível" → join cego
				return true
			}
			children = make([]string, 0, len(entries))
			for _, e := range entries {
				children = append(children, e.Name())
			}
			childCache[parent] = children
		}
		if children == nil {
			return true
		}
		for _, n := range children {
			if n == name {
				return true
			}
		}
		return false
	}
	addChild := func(parent, name string) {
		if !hasChildVerbatim(parent, name) {
			return
		}
		add(ListMDFiles(filepath.Join(parent, name)))
	}

	// (1) flat legado — req_dir/*.md
	add(ListMDFiles(reqDir))

	// (2) por-estado legado — req_dir/<estado>/*.md
	for _, state := range reqLayoutStates {
		addChild(reqDir, state)
	}

	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(cfg, reqDir)
		for _, agent := range agents {
			// ML-4A (achado 2): agent vem do disco (nome de diretório sem validação de formato) —
			// ListMDFiles em vez de filepath.Glob, para que metacaracteres ("*", "[") no nome não
			// sejam interpretados como padrão e corrompam a contagem em silêncio.
			// (3) canônico — req_dir/<agente>/*.md
			//
			// ⚠️ ÂNCORA DE FALSIFICAÇÃO — a chamada logo abaixo é pinada VERBATIM pelo Cenário
			// 183 de scripts/check-gates-falsify.sh, que prova que
			// check-artifact-closed-cycle.sh REPROVA quando este caso canônico sai do resolvedor.
			// O `corrupt_literal` do cenário exige EXATAMENTE 1 ocorrência da chamada e reprova
			// fail-closed ("expected exactly 1 occurrence, got 0") se a grafia mudar. É a 3ª vez
			// que uma âncora literal deste harness quebra por renomeação (Cenários 81 e 179 antes
			// desta): ao renomear o helper, trocar a ordem dos argumentos ou duplicar a chamada,
			// RETARGETAR o cenário junto — senão só o `make quality` de 13 min avisa.
			//
			// 🔴 NÃO reproduzir a grafia exata da chamada em NENHUM comentário deste arquivo: a
			// contagem do `corrupt_literal` é sobre o arquivo inteiro e uma menção morta a levaria
			// a 2, reprovando o cenário do mesmo jeito (medido ao escrever este aviso).
			addChild(reqDir, agent)
			// (4) legado — req_dir/<agente>/<estado>/*.md
			for _, state := range reqLayoutStates {
				addChild(filepath.Join(reqDir, agent), state)
			}
		}
	}

	// Ordem determinística e igual nos 3 CLIs — a ordem de varredura é agent-major e não seria
	// estável entre runtimes (readdir do Node não é ordenado).
	sort.Strings(files)
	return files, nil
}

// resolveREQFiles é o alias interno do ponto único ResolveREQFiles — mantido para os consumidores
// dentro do pacote. NÃO reimplementar a descoberta aqui (D4).
func resolveREQFiles(cfg config.ProjectConfig) ([]string, error) {
	return ResolveREQFiles(cfg)
}

// validateWIPHasREQ — ML-1E (2026-09-26): o vínculo passou a ser lido por
// contentHasStructuredRefValue, o MESMO leitor que o ML-1D instalou em req_has_roadmap. Antes lia por
// contentHasMarkerValue, que (a) casa o marcador por prefixo CASE-SENSITIVE, logo nunca via o campo
// `req:` minúsculo do frontmatter — o campo que `roadmap new` escreve —, e (b) aceitava qualquer valor
// não-vazio, logo `REQ: N/A — ...` contava como vínculo. Medição própria desta regra nos roadmaps de
// wip/ deste repositório em 2026-09-26: 0 violações antes, 0 depois (nenhum roadmap em wip/ divergia
// entre os dois leitores) — a correção é de mecanismo, não de contagem, e foi medida em vez de
// presumida porque o ML-1E exige medição por regra.
func validateWIPHasREQ() ([]string, error) {
	cfg := config.Load()
	wipDirs := resolveWIPDirs(cfg)

	var violations []string
	for _, wipDir := range wipDirs {
		entries := listDirForRule("wip_has_req", wipDir, &violations)
		for _, name := range entries {
			content, ok := readFileForRule("wip_has_req", filepath.Join(wipDir, name), &violations)
			if !ok {
				continue
			}
			if !contentHasStructuredRefValue(string(content), cfg.LinkFieldsReq) {
				violations = append(violations, fmt.Sprintf("roadmap %q is in wip but has no linked REQ (marker must start the line with a real, non-placeholder value)", name))
			}
		}
	}
	return violations, nil
}

// validateREQsHaveADR — ML-1E (2026-09-26): mesma migração de leitor do ML-1D, no campo ao lado.
//
// O defeito medido, nos 231 REQs deste repositório: 7 REQs declaram no frontmatter
// `adr: "docs/adr/ADR-….md"`, o alvo EXISTE no disco (conferido também por ref_targets_exist, que já
// lia esse campo por extractRefPath), e a regra as acusava de "has no linked ADR" — porque
// contentHasMarkerValue casa "ADR:" por prefixo case-sensitive e o campo do frontmatter é `adr:`.
// Uma das 7 é a REQ desta própria campanha.
//
// O mesmo troco corrige a direção oposta, e ela é maior: 24 REQs satisfaziam a regra com um
// placeholder em PROSA no corpo (`ADR: N/A — …`, `ADR: (a decidir …`, `ADR: <!-- … ` cujo comentário
// fecha em outra linha). Nenhuma delas tem ADR; extractRefPath exige caminho terminado em ".md" e
// passa a acusá-las corretamente. Saldo medido no acervo: 128 → 145 ocorrências de "has no linked
// ADR". O bloco CRESCE, e isso é o esperado — o ML-1D produziu o mesmo sinal em req_has_roadmap
// (12 → 13).
func validateREQsHaveADR() ([]string, error) {
	cfg := config.Load()
	files, err := resolveREQFiles(cfg)
	if err != nil {
		return []string{err.Error()}, nil
	}

	var violations []string
	for _, path := range files {
		content, ok := readFileForRule("req_has_adr", path, &violations)
		if !ok {
			continue
		}
		if !contentHasStructuredRefValue(string(content), cfg.LinkFieldsADR) {
			violations = append(violations, fmt.Sprintf("req %q has no linked ADR (marker must start the line with a real, non-placeholder value)", filepath.Base(path)))
		}
	}
	return violations, nil
}

// validateBlockedHasREQ — ML-1E (2026-09-26): mesma migração de leitor de validateWIPHasREQ, pelos
// mesmos dois motivos (frontmatter `req:` invisível ao casamento case-sensitive; placeholder em prosa
// contando como vínculo). Medição própria nos roadmaps de blocked/ deste repositório em 2026-09-26:
// 0 violações antes, 0 depois — os 2 roadmaps em blocked/ não divergem entre os leitores.
func validateBlockedHasREQ() ([]string, error) {
	cfg := config.Load()

	var violations []string
	for _, blockedDir := range resolveStateDirs(cfg, "blocked") {
		entries := listDirForRule("blocked_has_req", blockedDir, &violations)
		for _, name := range entries {
			content, ok := readFileForRule("blocked_has_req", filepath.Join(blockedDir, name), &violations)
			if !ok {
				continue
			}
			if !contentHasStructuredRefValue(string(content), cfg.LinkFieldsReq) {
				violations = append(violations, fmt.Sprintf("roadmap %q is in blocked but has no linked REQ (marker must start the line with a real, non-placeholder value)", name))
			}
		}
	}
	return violations, nil
}

// validateREQsHaveRoadmap verifica se cada REQ tem ao menos um campo de vínculo preenchido.
//
// ML-1A (AC9) — fonte de verdade: FRONTMATTER. O campo `roadmap:` do frontmatter é mantido pelo
// `roadmap move` via syncREQReferences; é o que o `serve` e o `validate` usam como autoridade. O
// marcador de corpo `Roadmap:` é legado e pode estar desatualizado após moves. Isso corrige os 21
// casos onde o frontmatter estava preenchido mas a contagem do validate mostrava "órfã" porque
// contentHasMarkerValue (case-sensitive, marcador capital "Roadmap:") não enxergava o campo
// lowercase "roadmap:" do frontmatter.
//
// ML-1D — o que o código faz, exatamente (o comentário anterior afirmava extractRefPath e o código
// usava extractFrontmatterField, que aceita QUALQUER valor não-vazio; medido: `roadmap: none`
// satisfazia a regra, e uma REQ cujo corpo dizia "Roadmap: (a criar quando esta REQ sair do
// backlog…)" contava como vinculada):
//
//   - a detecção é contentHasStructuredRefValue sobre cfg.LinkFieldsRoadmap, que delega a
//     extractRefPath — logo o vínculo tem de ser um caminho terminado em ".md". `none`, `TBD`,
//     `-`, comentário HTML e prosa deixaram de contar;
//   - o casamento da chave é CASE-INSENSITIVE (EqualFold em extractRefPath), então `roadmap:` do
//     frontmatter e `Roadmap:` do corpo são o mesmo campo — e é por isso que a claim de
//     case-insensitividade, falsa enquanto o código usava extractFrontmatterField
//     (HasPrefix(field+":"), sensível a caixa), agora é verdadeira;
//   - a precedência do frontmatter é POSICIONAL, não explícita: extractRefPath varre linha a linha
//     e o frontmatter vem primeiro no arquivo, então ele vence quando carrega um valor real, e o
//     corpo é o fallback quando não carrega. Consequência deliberada e documentada: um `roadmap:`
//     declarado e VERDADEIRAMENTE vazio (nada depois do ":") faz extractRefPath retornar cedo e
//     BLOQUEIA o fallback para o corpo — medido em 2026-09-26 nos 231 REQs deste repositório: zero
//     casos (as 17 REQs com frontmatter vazio gravam `roadmap: ""`, que não é vazio para o
//     extrator e cai no corpo normalmente).
// ML-4B: o retorno é PARTIDO em dois braços pelo corte de data (ver
// validator_req_roadmap_cutoff.go). `enforced` vai pela severidade normal da regra
// (default "error"); `exempt` é o passivo histórico e vai SEMPRE para warnings.
// `scanned` é o denominador do aviso de grandfathering — sem ele, "0 isentas" não se
// distingue de "não medi".
func validateREQsHaveRoadmap() (enforced []string, exempt []string, scanned int, err error) {
	cfg := config.Load()
	files, rErr := resolveREQFiles(cfg)
	if rErr != nil {
		return []string{rErr.Error()}, nil, 0, nil
	}

	// ML-1E: construir os dois índices reversos UMA VEZ antes do loop (não uma vez por REQ):
	//  - reqRoadmapLinks: roadmaps que apontam para a REQ via campo req: (ADR D3)
	//  - roadmapTraceIdIndex: roadmaps com o mesmo trace_id_field value que a REQ (ADR D4)
	// 🔴 Sink separado: readFileForRule em buildRoadmapReqLinks usa a regra "traceid_req_link_read"
	// — essas mensagens não devem vazar para enforced/exempt de req_has_roadmap.
	// Erros de leitura de roadmap são descartados aqui porque já são capturados por outras regras
	// que varrem os mesmos arquivos (ref_targets_exist, traceid_orphan_roadmap).
	var reverseSink []string
	reqRoadmapLinks := buildRoadmapReqLinks(cfg, &reverseSink)
	roadmapTraceIdIndex := buildRoadmapTraceIdIndex(cfg, &reverseSink)

	for _, path := range files {
		scanned++
		content, ok := readFileForRule("req_has_roadmap", path, &enforced)
		if !ok {
			continue
		}
		// ML-1B: aplica o mesmo critério do traceid_orphan_req (ADR D4) — só REQs
		// com status: Done disparam; Open, Superseded e Closed silenciam.
		// 🔴 Não usa e.state: vazio em layout plano; usa o frontmatter via reqStatusIsDone.
		// 🔴 Não reimplementar o predicado: reusar reqStatusIsDone é o que elimina as
		// duas noções divergentes que a ADR D4 manda corrigir.
		if !reqStatusIsDone(string(content)) {
			continue
		}
		// ML-1E: a obrigação está satisfeita se a REQ declara o vínculo (direto) OU se algum
		// roadmap aponta para ela (vínculo reverso — ADR D3/D4). O reverse check é anterior ao
		// grandfathering: um reverse link silencia completamente, não isenta.
		if contentHasStructuredRefValue(string(content), cfg.LinkFieldsRoadmap) {
			continue
		}
		if reqHasReverseLink(reqBasenameFromPath(path), string(content), cfg, reqRoadmapLinks, roadmapTraceIdIndex) {
			continue
		}
		msg := fmt.Sprintf("req %q has no linked Roadmap (marker must start the line with a real, non-placeholder value)", filepath.Base(path))
		if reqIsGrandfathered(string(content), path) {
			exempt = append(exempt, msg+" — exempt as pre-cutoff ("+reqRoadmapCutoff+")")
			continue
		}
		enforced = append(enforced, msg)
	}
	return enforced, exempt, scanned, nil
}

// reqRoadmapAlwaysWarn devolve o que sai SEMPRE por warnings: o braço isento mais o
// aviso de contagem. O aviso só é emitido quando a regra achou algo (isenta ou
// cobrada) — emitir sempre acrescentaria um warning a todo projeto limpo e quebraria
// o contrato de "estrutura vazia = zero ruído" (TestValidate_Clean).
func reqRoadmapAlwaysWarn(enforced, exempt []string, scanned int) []string {
	if len(enforced) == 0 && len(exempt) == 0 {
		return nil
	}
	out := make([]string, 0, len(exempt)+1)
	out = append(out, exempt...)
	out = append(out, reqRoadmapGrandfatherNotice(len(exempt), len(enforced), scanned))
	return out
}

// validateREQRoadmapSync detecta REQs onde o campo `roadmap:` do frontmatter e o marcador
// `Roadmap:` do corpo estão AMBOS preenchidos mas apontam para basenames diferentes — sinal
// de edição manual inconsistente. Diferenças apenas de pasta de estado (wip→done) são
// esperadas após `roadmap move` e NÃO disparam esta regra (ML-1A decisão 2: aviso só para
// divergência real de basename).
func validateREQRoadmapSync() ([]string, error) {
	cfg := config.Load()
	files, err := resolveREQFiles(cfg)
	if err != nil {
		return []string{err.Error()}, nil
	}

	var warnings []string
	for _, path := range files {
		content, ok := readFileForRule("req_roadmap_sync", path, &warnings)
		if !ok {
			continue
		}
		// ML-1D: o lado frontmatter passou a usar o MESMO critério de "referência real" do lado corpo
		// (que já ia por extractBodyRefPath → extractRefPath) e do req_has_roadmap. Antes, o
		// frontmatter ia por extractFrontmatterField e aceitava qualquer valor não-vazio: uma REQ com
		// `roadmap: "none"` e um caminho real no corpo era reportada como "divergent roadmap links:
		// frontmatter=\"none\" body=\"x.md\"" — e não há divergência ali, há UM vínculo e UM
		// placeholder. Pior, as duas regras discordariam sobre o que é valor: req_has_roadmap diria
		// "sem vínculo" e esta diria "vínculos conflitantes". Medido nos 231 REQs em 2026-09-26: zero
		// ocorrências (as 17 REQs de frontmatter vazio gravam `roadmap: ""`, que já era ignorado), logo
		// a correção é de mecanismo, não de contagem.
		//
		// A delegação remonta a LINHA do campo em vez de chamar um predicado de valor: o predicado vive
		// dentro de extractRefPath e extraí-lo para um helper próprio exigiria mexer no corpo daquela
		// função, cujo literal o Cenário 28 do check-gates-falsify fixa para sabotar o strip de backtick.
		fmRef := extractRefPath("roadmap: "+extractFrontmatterField(string(content), "roadmap"), "roadmap")
		bodyRef := extractBodyRefPath(string(content), "Roadmap")
		if fmRef == "" || bodyRef == "" {
			continue // divergência requer os dois preenchidos com referência REAL
		}
		fmBase := filepath.Base(strings.Trim(fmRef, `"'` + "`"))
		bodyBase := filepath.Base(strings.Trim(bodyRef, `"'` + "`"))
		if fmBase != bodyBase {
			warnings = append(warnings, fmt.Sprintf("req %q has divergent roadmap links: frontmatter=%q body=%q", filepath.Base(path), fmRef, bodyRef))
		}
	}
	return warnings, nil
}

// extractBodyRefPath extrai o valor de um campo ref (ex: "Roadmap") do CORPO da REQ,
// ignorando o bloco frontmatter. Usa extractRefPath no conteúdo pós-frontmatter.
// Se não houver bloco frontmatter delimitado por "---", retorna "" (sem tentar o arquivo inteiro,
// pois a ausência de frontmatter já é tratada pela função chamadora).
func extractBodyRefPath(content, field string) string {
	lines := strings.Split(content, "\n")
	fmCount := 0
	bodyStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "---" {
			fmCount++
			if fmCount == 2 {
				bodyStart = i + 1
				break
			}
		}
	}
	if bodyStart < 0 {
		return ""
	}
	bodyContent := strings.Join(lines[bodyStart:], "\n")
	return extractRefPath(bodyContent, field)
}

func validateADRsAreReferenced() ([]string, error) {
	cfg := config.Load()
	var violations []string
	var adrs []string
	// ResolveADRFiles deduplica por caminho absoluto — impede duplicatas de adr_dirs aninhadas
	// (ex: [docs/adr/zeus, docs/adr/zeus/done]). Dois ADRs com mesmo basename em dirs distintos
	// e NÃO aninhados continuam como entidades separadas (dedup é por caminho, não por basename).
	for _, p := range ResolveADRFiles(cfg) {
		if isOutsideCWD(p) {
			continue
		}
		adrs = append(adrs, filepath.Base(p))
	}

	reqPaths, err := resolveREQFiles(cfg)
	if err != nil {
		violations = append(violations, err.Error())
		return violations, nil
	}
	var allREQContent strings.Builder
	for _, p := range reqPaths {
		b, ok := readFileForRule("adr_orphan", p, &violations)
		if ok {
			allREQContent.Write(b)
		}
	}
	combined := allREQContent.String()

	for _, adr := range adrs {
		if !strings.Contains(combined, adr) {
			violations = append(violations, fmt.Sprintf("adr %q is not referenced by any REQ", adr))
		}
	}
	return violations, nil
}

func validateWIPHasAcceptanceCriteria() ([]string, error) {
	cfg := config.Load()
	wipDirs := resolveWIPDirs(cfg)

	var violations []string
	for _, wipDir := range wipDirs {
		entries := listDirForRule("wip_acceptance", wipDir, &violations)
		for _, name := range entries {
			content, ok := readFileForRule("wip_acceptance", filepath.Join(wipDir, name), &violations)
			if !ok {
				continue
			}
			s := string(content)
			hasBlock := contentHasMarker(s, cfg.AcceptanceMarkers)
			if !hasBlock {
				violations = append(violations, fmt.Sprintf("roadmap %q is in wip but has no acceptance criteria block", name))
			}
		}
	}
	return violations, nil
}

func validateStaleWIP() ([]string, error) {
	cfg := config.Load()
	wipDirs := resolveWIPDirs(cfg)
	thresholdDays := cfg.StaleWIPDays
	if thresholdDays <= 0 {
		thresholdDays = staleWIPDays
	}
	now := staleWIPNow()

	var warnings []string
	for _, wipDir := range wipDirs {
		entries, err := listDir(wipDir)
		if err != nil {
			if !os.IsNotExist(err) {
				warnings = append(warnings, inspectionDiagnostic("stale_wip", wipDir, err))
			}
			continue
		}
		for _, name := range entries {
			if !strings.HasSuffix(name, ".md") {
				continue
			}
			path := filepath.Join(wipDir, name)
			info, err := os.Stat(path)
			if err != nil {
				warnings = append(warnings, inspectionDiagnostic("stale_wip", path, err))
				continue
			}
			refTime := info.ModTime()
			logTime, ok, diagnostics := latestWIPTransitionTime(cfg, path)
			warnings = append(warnings, diagnostics...)
			if ok {
				refTime = logTime
			}
			age := now.Sub(refTime)
			days := int(age.Hours() / 24)
			if days >= thresholdDays {
				warnings = append(warnings, fmt.Sprintf(
					"roadmap/wip/%s has been in WIP for %d days (last modified %s)",
					filepath.Base(path), days, refTime.Format("2006-01-02"),
				))
			}
		}
	}
	return warnings, nil
}

func latestWIPTransitionTime(cfg config.ProjectConfig, roadmapPath string) (time.Time, bool, []string) {
	// ML-1A: use the unified reader so both .trackfw-log (legacy) and .trackfw-log-entries/
	// entries are considered. ReadAll returns nil, nil when neither source exists.
	tls, err := translog.ReadAll(cfg.RoadmapDir)
	if err != nil {
		return time.Time{}, false, []string{inspectionDiagnostic("stale_wip", cfg.RoadmapDir, err)}
	}
	identity := roadmapLogIdentity(cfg, roadmapPath)
	var latest time.Time
	found := false
	for _, t := range tls {
		if t.Basename != identity || t.To != "wip" {
			continue
		}
		if !found || t.Timestamp.After(latest) {
			latest = t.Timestamp
			found = true
		}
	}
	return latest, found, nil
}

func roadmapLogIdentity(cfg config.ProjectConfig, roadmapPath string) string {
	basename := filepath.Base(roadmapPath)
	if cfg.RoadmapNamespacing != config.NamespacingByAgent {
		return basename
	}
	stateDir := filepath.Dir(roadmapPath)
	agentDir := filepath.Dir(stateDir)
	agent := filepath.Base(agentDir)
	if agent == "." || agent == string(filepath.Separator) || agent == "" {
		return basename
	}
	return filepath.ToSlash(filepath.Join(agent, basename))
}

func parseTransitionLogLine(line string) (time.Time, string, string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return time.Time{}, "", "", false
	}
	timestamp, err := time.ParseInLocation("2006-01-02 15:04", fields[0]+" "+fields[1], time.Local)
	if err != nil {
		return time.Time{}, "", "", false
	}
	arrow := -1
	for i := 3; i < len(fields); i++ {
		if fields[i] == "→" || fields[i] == "->" {
			arrow = i
			break
		}
	}
	if arrow < 0 || arrow+1 >= len(fields) {
		return time.Time{}, "", "", false
	}
	name := fields[2]
	toState := fields[arrow+1]
	return timestamp, name, toState, true
}

// blockedREQs retorna um mapa de REQ-basename → lista de ADR-basenames não aceitos
// (Draft ou Proposed) que a bloqueiam. Somente REQs com Status: Open são incluídas.
func blockedREQs() (map[string][]string, error) {
	cfg := config.Load()
	files, err := resolveREQFiles(cfg)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]string)
	for _, reqPath := range files {
		content, err := readRegularFile(reqPath)
		if err != nil {
			continue
		}
		if !strings.Contains(string(content), "Status: Open") {
			continue
		}

		adrNames, err := parseBlockedADRs(reqPath)
		if err != nil {
			continue
		}
		var notAcceptedADRs []string
		for _, adrBasename := range adrNames {
			if notAccepted, _ := adrDraftStatusForRule("blocked_by_draft_adr", adrBasename, nil); notAccepted {
				notAcceptedADRs = append(notAcceptedADRs, adrBasename)
			}
		}
		if len(notAcceptedADRs) > 0 {
			result[filepath.Base(reqPath)] = notAcceptedADRs
		}
	}
	return result, nil
}

// validateREQsNotBlockedByDraftADRs verifica se REQs com Status Open têm ADRs não aceitos
// (Draft ou Proposed) vinculados. Uma REQ Open bloqueada por um ADR não aceito é uma
// violação: o roadmap não pode ser criado até o ADR ser aceito. Corrige a cegueira
// anterior a Proposed — ADRs criados por `adr new` (o caminho normal) não eram detectados.
func validateREQsNotBlockedByDraftADRs() ([]string, error) {
	cfg := config.Load()
	entries, err := resolveREQFiles(cfg)
	if err != nil {
		return []string{err.Error()}, nil
	}

	var violations []string
	for _, path := range entries {
		content, ok := readFileForRule("blocked_by_draft_adr", path, &violations)
		if !ok {
			continue
		}
		s := string(content)
		// Verificar se a REQ está com Status: Open (linha de cabeçalho)
		if !strings.Contains(s, "Status: Open") {
			continue
		}
		// Extrair ADRs da seção "## Blocked by ADRs"
		blockedADRs, err := parseBlockedADRs(path)
		if err != nil {
			violations = append(violations, inspectionDiagnostic("blocked_by_draft_adr", path, err))
			continue
		}
		reqBasename := filepath.Base(path)
		for _, adrBasename := range blockedADRs {
			if notAccepted, _ := adrDraftStatusForRule("blocked_by_draft_adr", adrBasename, &violations); notAccepted {
				violations = append(violations, fmt.Sprintf("REQ %s is blocked by not-accepted ADR: %s", reqBasename, adrBasename))
			}
		}
	}
	return violations, nil
}

// parseBlockedADRs extrai os basenames de ADRs listados na seção "## Blocked by ADRs" de um arquivo REQ.
//
// ROADMAP-2026-09-06-fecha-o-fail-open-do-guard-config-ilegivel-deixa-de-ser-silencio, ML-1H:
// content is folded through integrations.NormalizeCRLF before the exact `line == "## Blocked by
// ADRs"` comparison below. A REQ authored on Windows (or checked out with core.autocrlf=true --
// exactly the scenario ADR-2026-09-04 D1 already decided this project tolerates) leaves a
// trailing "\r" on that line after strings.Split(content, "\n"); nothing downstream trims it, so
// the exact-equality match silently never fires and the whole section is skipped. This was
// measured live in the Python port of this same function (validator.py's _parse_blocked_adrs) on
// Windows ARM64 -- Python's pre-ML-1G read path masked it via an implicit universal-newlines
// translation only Python's own open() does; Go's readRegularFile never had that translation to
// lose, so this exact bug was ALSO present here already, just never exercised by any fixture (Go's
// os.WriteFile never introduces stray CRLF the way Python's text-mode open() can on Windows).
// Closing it here, not just in Python, keeps the 3 CLIs at parity for a real (not test-artifact)
// scenario -- see TestParseBlockedADRsCRLF for the falsification.
func parseBlockedADRs(path string) ([]string, error) {
	content, err := readRegularFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(integrations.NormalizeCRLF(content)), "\n")

	var adrs []string
	inSection := false
	for _, line := range lines {
		if line == "## Blocked by ADRs" {
			inSection = true
			continue
		}
		if inSection {
			// Próxima seção termina a leitura
			if strings.HasPrefix(line, "## ") {
				break
			}
			// Linhas de item: "- ADR-xxx.md (Draft)" ou "- ADR-xxx.md (Accepted)"
			if strings.HasPrefix(line, "- ") {
				item := strings.TrimPrefix(line, "- ")
				// Extrair o basename (primeira palavra antes de espaço ou parêntese)
				parts := strings.Fields(item)
				if len(parts) > 0 && strings.HasSuffix(parts[0], ".md") {
					adrs = append(adrs, parts[0])
				}
			}
		}
	}
	return adrs, nil
}

// adrIsDraft verifica se o ADR identificado pelo basename está não-aceito (Draft ou
// Proposed) via adrStatusIsNotAccepted. Busca recursivamente em todas as ADRDirs
// configuradas. Nome preservado por compatibilidade com os testes existentes.
func adrIsDraft(adrBasename string) bool {
	notAccepted, _ := adrDraftStatusForRule("", adrBasename, nil)
	return notAccepted
}

// adrStatusIsNotAccepted é o helper canônico para decidir se um ADR NÃO está aceito
// (ADR-2026-08-01-nocao-canonica-de-adr-nao-aceito...). "Não aceito" cobre os status
// Draft e Proposed — os dois caminhos de criação de ADR no trackfw (`adr new` gera
// Proposed; `req new` gera Draft via NewADRDraft). Qualquer outro status (Accepted,
// Superseded, Deprecated, Rejected, ou até um status desconhecido/ausente) conta como
// aceito por exclusão — este helper nunca usa allowlist fechada.
//
// Prioridade de leitura: frontmatter `status:` primeiro — é o campo machine-readable
// canônico, o mesmo que os geradores (`adr new`, `NewADRDraft`) escrevem e que a regra
// `folder_status` já usa como fonte de verdade. Cai para a linha de cabeçalho
// "> Date: ... | Status: X" somente se o frontmatter estiver ausente ou sem o campo —
// cobre ADRs legados sem frontmatter. Em um ADR bem formado os dois concordam.
//
// Este fallback é uma extração posicional da linha de cabeçalho (não um
// strings.Contains no corpo inteiro do arquivo): o valor hardcoded anterior
// (`strings.Contains(content, "Status: Draft")`) casava a substring em qualquer lugar
// do documento, inclusive em prosa (ex.: uma seção de Contexto mencionando "estava em
// Status: Draft") — um falso positivo que piora ao somar "Proposed", string bem mais
// comum em texto corrido. A extração por linha de cabeçalho evita essa classe de erro.
// resolveAdrStatus extrai o valor bruto do status de um ADR: frontmatter `status:`
// primeiro, com fallback para a linha de cabeçalho "> Date: ... | Status: X". Retorna
// string vazia se nenhuma das duas fontes tiver o campo.
func resolveAdrStatus(content string) string {
	if status := extractFrontmatterField(content, "status"); status != "" {
		return status
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		idx := strings.Index(trimmed, "| Status: ")
		if idx < 0 {
			continue
		}
		rest := trimmed[idx+len("| Status: "):]
		if pipeIdx := strings.Index(rest, " |"); pipeIdx >= 0 {
			rest = rest[:pipeIdx]
		}
		return strings.TrimSpace(rest)
	}
	return ""
}

// statusIsNotAccepted é a única expressão do pacote que conhece o vocabulário
// "Draft"/"Proposed" de status de ADR não aceito. Todo ponto do código que precisa
// dessa checagem deve chamar este helper (ou adrStatusIsNotAccepted, que o aplica
// diretamente sobre o conteúdo de um ADR) em vez de comparar os literais.
func statusIsNotAccepted(status string) bool {
	return strings.EqualFold(status, "Draft") || strings.EqualFold(status, "Proposed")
}

func adrStatusIsNotAccepted(content string) bool {
	return statusIsNotAccepted(resolveAdrStatus(content))
}

// adrStatusForRule resolve o basename do ADR nos adrDirs configurados e retorna o valor
// bruto do status (via resolveAdrStatus). O segundo retorno indica se a resolução foi
// bem-sucedida (ADR não encontrado conta como sucesso, com status vazio).
func adrStatusForRule(rule, adrBasename string, msgs *[]string) (string, bool) {
	cfg := config.Load()
	p := findADRFile(adrBasename, cfg.ADRDirs)
	if p == "" {
		return "", true
	}
	content, err := readRegularFile(p)
	if err != nil {
		if msgs != nil {
			*msgs = append(*msgs, inspectionDiagnostic(rule, p, err))
		}
		return "", false
	}
	return resolveAdrStatus(string(content)), true
}

// adrDraftStatusForRule resolve o basename do ADR nos adrDirs configurados e aplica
// adrStatusIsNotAccepted() ao conteúdo. Apesar do nome (preservado por compatibilidade
// histórica — usado por 3 chamadores, incluindo adrIsDraft), hoje cobre Draft e
// Proposed via o helper canônico, não apenas Draft.
func adrDraftStatusForRule(rule, adrBasename string, msgs *[]string) (bool, bool) {
	status, ok := adrStatusForRule(rule, adrBasename, msgs)
	if !ok {
		return false, false
	}
	return statusIsNotAccepted(status), true
}

// extractFrontmatterField extrai o valor de um campo do bloco frontmatter YAML.
func extractFrontmatterField(content, field string) string {
	if !strings.HasPrefix(content, "---") {
		return ""
	}
	rest := content[3:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	block := rest[:end]
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, field+":") {
			val := strings.TrimSpace(strings.TrimPrefix(line, field+":"))
			val = strings.Trim(val, `"'`)
			return val
		}
	}
	return ""
}

// validateFrontmatterPresence verifica se os artefatos têm frontmatter com status e date.
// Retorna violations para arquivos sem frontmatter válido.
// Esta validação é lenient: só reporta se o frontmatter estiver completamente ausente.
func validateFrontmatterPresence() []string {
	cfg := config.Load()
	var violations []string

	// ADRs — busca recursiva em subpastas (deduplicado por caminho absoluto via ResolveADRFiles
	// para evitar duplicatas de adr_dirs aninhadas, ex: [docs/adr/zeus, docs/adr/zeus/done])
	for _, fullPath := range ResolveADRFiles(cfg) {
		basename := filepath.Base(fullPath)
		content, ok := readFileForRule("frontmatter_presence", fullPath, &violations)
		if !ok {
			continue
		}
		if !strings.HasPrefix(string(content), "---") {
			violations = append(violations, fmt.Sprintf("adr %q has no frontmatter block", basename))
		}
	}

	// REQs — usa resolveREQFiles para suportar namespacing by_agent
	reqFiles, err := resolveREQFiles(cfg)
	if err != nil {
		violations = append(violations, err.Error())
		return violations
	}
	for _, f := range reqFiles {
		content, ok := readFileForRule("frontmatter_presence", f, &violations)
		if !ok {
			continue
		}
		if !strings.HasPrefix(string(content), "---") {
			violations = append(violations, fmt.Sprintf("req %q has no frontmatter block", filepath.Base(f)))
		}
	}

	return violations
}

func listDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// validateADRDirsExist verifica se os diretórios em adr_dirs existem no disco.
// Se um diretório não existir:
// - se StrictCIPaths for true: gera violation (Error)
// - se StrictCIPaths for false: gera warning (Warning)
func validateADRDirsExist(cfg config.ProjectConfig) (violations []string, warnings []string) {
	for _, adrDir := range cfg.ADRDirs {
		expandedDir := config.ExpandPath(adrDir)
		if _, err := os.Stat(expandedDir); os.IsNotExist(err) {
			msg := fmt.Sprintf("adr_dir %q does not exist", adrDir)
			if cfg.StrictCIPaths {
				violations = append(violations, msg)
			} else {
				warnings = append(warnings, msg)
			}
		}
	}
	return violations, warnings
}

// isOutsideCWD verifica se o caminho do arquivo/diretório está localizado fora do diretório raiz do projeto local (CWD).
func isOutsideCWD(path string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		return false
	}
	absPath, err := filepath.Abs(config.ExpandPath(path))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absCwd, absPath)
	if err != nil {
		return true
	}
	return strings.HasPrefix(rel, "..") || filepath.IsAbs(rel)
}

// getwdFn is the function used to obtain the current working directory inside
// checkREQDirContained. It defaults to os.Getwd and may be overridden in
// internal tests (package validator) to inject a controlled failure without
// relying on OS-specific filesystem tricks (e.g. removing the CWD, which
// Windows prevents while the directory is in use).
var getwdFn func() (string, error) = os.Getwd

// checkREQDirContained verifica se req_dir está contido dentro do diretório raiz do projeto (CWD).
// Usa EvalSymlinks em ambos os lados para não ser enganado por symlinks — um symlink em
// docs/req apontando para fora da árvore passa numa verificação lexical mas é recusado aqui.
//
// 🔴 NÃO reutiliza isOutsideCWD: aquela função é lexical (sem EvalSymlinks). isOutsideCWD
// continua lexical para o seu uso na regra adr_orphan, que está fora do escopo desta correção
// (AC7 — REQ-2026-09-17-sync-enumera-req-por-caminho-literal-ignora-req-dir-e-escreve-no-provedor-de-pm.md).
//
// Retorna erro com req_dir VERBATIM (sem expansão) para que o chamador possa imprimir a
// mensagem de diagnóstico sem vazar caminhos absolutos em logs de CI.
//
// Falha fechada: se não for possível estabelecer a raiz do projeto (Getwd falhou ou
// EvalSymlinks do CWD falhou), o erro é retornado com diagnóstico nomeado. Um controle de
// contenção que não pode medir contenção não deve reportar "contido".
func checkREQDirContained(reqDir string) error {
	cwd, err := getwdFn()
	if err != nil {
		return fmt.Errorf("could not resolve the working directory — req_dir containment cannot be verified: %w", err)
	}
	physCWD, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return fmt.Errorf("could not resolve the working directory physically (EvalSymlinks failed) — req_dir containment cannot be verified: %w", err)
	}

	expanded := config.ExpandPath(reqDir)
	var absReqDir string
	if filepath.IsAbs(expanded) {
		absReqDir = filepath.Clean(expanded)
	} else {
		absReqDir = filepath.Join(physCWD, expanded)
	}

	physReqDir := resolvePhysical(absReqDir)

	rel, err := filepath.Rel(physCWD, physReqDir)
	if err != nil {
		return fmt.Errorf("req_dir %q resolves outside project root — path traversal refused", reqDir)
	}
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("req_dir %q resolves outside project root — path traversal refused", reqDir)
	}
	return nil
}

// resolvePhysical resolve um caminho para seu caminho físico real usando filepath.EvalSymlinks.
// Para caminhos que não existem, sobe ao ancestral mais profundo que existe, resolve esse
// ancestral fisicamente e reanexa o sufixo lexicamente.
// Isso permite que req_dir aponte para um diretório ainda não criado sem ser erroneamente
// recusado pela contenção.
func resolvePhysical(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved
	}
	// O caminho não existe: sobe ao ancestral mais profundo que existe.
	dir := p
	var suffix []string
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			return p // chegou na raiz sem sucesso; retorna verbatim
		}
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			parts := append([]string{resolved}, suffix...)
			return filepath.Join(parts...)
		}
		suffix = append([]string{filepath.Base(dir)}, suffix...)
		dir = parent
	}
}

// walkADRFilePaths retorna os caminhos completos de todos os arquivos ADR encontrados recursivamente
// em adrDir. Critério: D1 (ADR-2026-10-02) — basename com prefixo "ADR-" (case-insensitive) e
// sufixo ".md", arquivo regular ou symlink para arquivo regular (IsADRFileName +
// d.Type().IsRegular() ou os.Stat seguindo o link). Symlink para diretório e link quebrado não contam.
func walkADRFilePaths(adrDir string) []string {
	return walkADRFilePathsForRule("", adrDir, nil)
}

// WalkADRFilePaths é o wrapper exportado de walkADRFilePaths — primitivo por diretório.
// Retorna os caminhos completos de todos os arquivos ADR encontrados recursivamente em adrDir.
// Consumido por ListADRs e NewADRDraft (internal/generators/adr.go) para substituir filepath.Glob
// raiz-only. Critério de identificação: D1 (ADR-2026-10-02) — basename com prefixo "ADR-"
// (sem distinção de maiúsculas) e sufixo ".md", arquivo regular ou symlink para arquivo regular
// (symlink de diretório e link quebrado não contam).
func WalkADRFilePaths(adrDir string) []string {
	return walkADRFilePaths(adrDir)
}

// ResolveADRFiles é o PONTO ÚNICO de LEITURA de ADR (ADR-2026-09-29, D3): devolve os paths de
// todos os .md de ADR como UNIÃO dos layouts suportados para todos os diretórios em cfg.ADRDirs,
// deduplicados por caminho absoluto.
//
// 🔴 DEDUPLICAÇÃO É OBRIGATÓRIA para o caso de adr_dirs aninhados:
// [docs/adr/zeus, docs/adr/zeus/done] → walkDir de zeus já desce em done;
// walkDir de zeus/done emitiria os mesmos arquivos uma segunda vez.
// Dedup usa filepath.Abs como chave; em caso de erro usa filepath.Clean (nunca descarta).
// Dois arquivos com mesmo basename em diretórios distintos e não-aninhados são mantidos como
// entidades distintas — a dedup é por caminho absoluto, nunca por basename.
//
// Consumido por GetContext (internal/generators/context.go) e inventoryBlock (status).
func ResolveADRFiles(cfg config.ProjectConfig) []string {
	seen := make(map[string]bool)
	var files []string
	for _, adrDir := range cfg.ADRDirs {
		for _, p := range walkADRFilePaths(adrDir) {
			key, err := filepath.Abs(p)
			if err != nil {
				key = filepath.Clean(p)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			files = append(files, p)
		}
	}
	return files
}

// IsADRFileName reports whether name (a file basename) identifies an ADR file under the
// criterion of D1 (ADR-2026-10-02-o-criterio-de-identificacao-de-adr-e-o-prefixo-adr...):
// the basename must begin with "ADR-" (without case distinction) and end with ".md".
// This is the single source of truth for the ADR filename criterion used by the validator
// (walkADRFilePathsForRule, validateADRFilesWithoutPrefix) and by trackfw serve (api_file.go).
func IsADRFileName(name string) bool {
	return strings.HasPrefix(strings.ToUpper(name), "ADR-") && strings.HasSuffix(name, ".md")
}

// isRegularOrLinkToRegular reports whether the entry at path should be treated as a
// readable regular file. Three situations, used consistently in walkADRFilePathsForRule
// and validateADRFilesWithoutPrefix:
//
//  1. Regular file (not a symlink): d.Type().IsRegular() is true → counts.
//  2. Symlink to a regular file: d.Type() has ModeSymlink set; os.Stat follows the link —
//     if it resolves to a regular file, it counts. readRegularFile (os.Open → f.Stat) also
//     follows the link, so the content is readable.
//  3. Symlink to a directory, or broken symlink: os.Stat returns a directory Mode or an
//     error, respectively → does NOT count (A3 of Wave 0).
func isRegularOrLinkToRegular(path string, d fs.DirEntry) bool {
	if d.Type()&fs.ModeSymlink != 0 {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	return d.Type().IsRegular()
}

func walkADRFilePathsForRule(rule, adrDir string, msgs *[]string) []string {
	adrDir = config.ExpandPath(adrDir)
	var paths []string
	_ = filepath.WalkDir(adrDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if msgs != nil && !os.IsNotExist(err) {
				*msgs = append(*msgs, inspectionDiagnostic(rule, path, err))
			}
			return nil
		}
		// D1 (ADR-2026-10-02): basename must match IsADRFileName and the entry must
		// resolve to a regular file. Three situations:
		//   1. Regular file (not a symlink): d.Type().IsRegular() is true → counts.
		//   2. Symlink to a regular file: d.Type() has ModeSymlink set; os.Stat follows
		//      the link — if it resolves to a regular file, it counts. readRegularFile
		//      (os.Open → f.Stat) also follows the link, so the content is readable.
		//   3. Symlink to a directory, or broken symlink: os.Stat returns a directory
		//      Mode or an error, respectively → does NOT count (A3 of Wave 0).
		if !IsADRFileName(filepath.Base(path)) {
			return nil
		}
		if !isRegularOrLinkToRegular(path, d) {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	return paths
}

// validateADRFilesWithoutPrefix implements rule "adr_file_without_prefix" (D4,
// ADR-2026-10-02): for each regular .md in adr_dirs whose basename does NOT satisfy
// IsADRFileName (i.e. no ADR- prefix) and whose content has a resolvable status via
// resolveAdrStatus (frontmatter status: or | Status: header line), emit a warning.
// The warning names the file and suggests renaming to ADR-<...>.md.
// Files without any recognisable status (README.md, NOTAS.md without frontmatter)
// do NOT trigger the warning — the rule targets mis-named ADRs, not auxiliary documents.
// Deduplication by absolute path mirrors ResolveADRFiles to handle nested adr_dirs.
func validateADRFilesWithoutPrefix() ([]string, error) {
	cfg := config.Load()
	seen := make(map[string]bool)
	var warnings []string
	for _, adrDir := range cfg.ADRDirs {
		expanded := config.ExpandPath(adrDir)
		_ = filepath.WalkDir(expanded, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !isRegularOrLinkToRegular(path, d) {
				return nil
			}
			name := filepath.Base(path)
			if !strings.HasSuffix(name, ".md") {
				return nil
			}
			if IsADRFileName(name) {
				return nil // ADR-prefixed: not the concern of this rule
			}
			key, kerr := filepath.Abs(path)
			if kerr != nil {
				key = filepath.Clean(path)
			}
			if seen[key] {
				return nil
			}
			seen[key] = true
			content, readErr := readRegularFile(path)
			if readErr != nil {
				return nil // unreadable file: ignore silently
			}
			if resolveAdrStatus(string(content)) != "" {
				warnings = append(warnings, fmt.Sprintf(
					`adr_file_without_prefix: %q declares a status but is not counted as an ADR — rename it to ADR-<...>.md if it is one`,
					name,
				))
			}
			return nil
		})
	}
	return warnings, nil
}

// walkADRFiles retorna basenames de todos os arquivos ADR (critério IsADRFileName, arquivo regular ou symlink para arquivo regular) encontrados recursivamente em adrDir.
func walkADRFiles(adrDir string) []string {
	paths := walkADRFilePaths(adrDir)
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	return names
}

// findADRFile busca um arquivo pelo basename recursivamente em todos os adrDirs.
// Retorna o caminho completo ou string vazia se não encontrado.
func findADRFile(adrBasename string, adrDirs []string) string {
	for _, adrDir := range adrDirs {
		expandedDir := config.ExpandPath(adrDir)
		var found string
		_ = filepath.WalkDir(expandedDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() && filepath.Base(path) == adrBasename {
				found = path
				return fs.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// gitLastModifiedTime retorna o timestamp do último commit que tocou o path via git log.
// Retorna (zero, false) se git não estiver disponível ou o arquivo não tiver histórico.
func gitLastModifiedTime(path string) (time.Time, bool) {
	cmd := gitCommand(".", "log", "-1", "--format=%ct", "--", path)
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return time.Time{}, false
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(ts, 0), true
}

// extractRefPath extrai o valor do campo field: na linha de frontmatter/cabeçalho.
// Retorna string vazia se o campo estiver ausente, vazio ou com valor traço — e TAMBÉM quando o
// primeiro token do valor não termina em ".md" (ML-1D: essa condição é parte do contrato, não um
// detalhe; é ela que faz `none`, `TBD` e prosa NÃO serem referência, e o comentário anterior a
// omitia, o que alimentou a divergência entre a regra req_has_roadmap e este extrator).
// ExtractRefPath é o wrapper exportado de extractRefPath, usado por consumidores fora do pacote
// validator (internal/serve/api_chain.go, ML-3D). Achado durante o ML-3D: o gerador de REQ
// (internal/generators/req.go) grava `adr: ""` e `roadmap: ""` SEMPRE vazios no frontmatter —
// o valor canônico vive no corpo, em "## Linked ADR / ADR: <path>" e "## Linked Roadmap /
// Roadmap: <path>". Um extrator que só lê o bloco YAML de frontmatter (como o antigo
// parseFrontmatter do `serve`) nunca encontra o vínculo real de nenhuma REQ gerada pelo `trackfw
// req new` — não é caso de borda, é o formato canônico. Ponto único: os dois consumidores usam
// esta função em vez de reimplementar a varredura linha a linha.
func ExtractRefPath(content, field string) string {
	return extractRefPath(content, field)
}

func extractRefPath(content, field string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		key, val, ok := strings.Cut(trimmed, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), field) {
			val := strings.TrimSpace(val)
			if val == "" || val == "—" || val == "-" || val == "–" {
				return ""
			}
			fields := strings.Fields(val)
			if len(fields) == 0 {
				return ""
			}
			v := strings.Trim(fields[0], "\"'`")
			if strings.HasSuffix(v, ".md") {
				return v
			}
		}
	}
	return ""
}

// contentHasStructuredRefValue reporta se algum dos markers de vínculo tem, no conteúdo, um valor
// que extractRefPath aceita como REFERÊNCIA REAL — isto é, um caminho terminado em ".md".
//
// ML-1D: é o ponto único de "está vinculada?" para as regras cujo vínculo é lido por extractRefPath,
// e existe para que a regra e o extrator não possam divergir (era o defeito medido: a regra aceitava
// qualquer valor não-vazio do frontmatter, então `roadmap: none` passava).
//
// Alcance, escrito para não virar a próxima claim falsa — ATUALIZADO pelo ML-1E (2026-09-26), que é
// justamente o ML que tornou falsa a redação anterior desta frase ("quem passa por aqui hoje é
// req_has_roadmap; req_has_adr, wip_has_req e blocked_has_req continuam em contentHasMarkerValue"):
//
//   - passam por aqui as QUATRO regras de "está vinculada?": `req_has_roadmap` (ML-1D),
//     `req_has_adr`, `wip_has_req` e `blocked_has_req` (ML-1E);
//   - `req_roadmap_sync` e `ref_targets_exist` chamam extractRefPath direto (o MESMO predicado, sem
//     este invólucro) porque precisam do VALOR da referência, não do booleano;
//   - 🔴 consequência a registrar, não a esconder: com a migração das três, `contentHasMarkerValue`
//     ficou SEM NENHUM chamador de produção (só testes). A propriedade que ele guardava —
//     comentário HTML como placeholder não é vínculo (achado A2 da auditoria externa de 2026-09-05)
//     — sobrevive por construção dentro de extractRefPath, que exige caminho terminado em ".md" e
//     portanto recusa `<!-- … -->` sem precisar de guard próprio. A função foi MANTIDA (remover
//     ampliaria o diff e derrubaria seus testes de unidade); a decisão de retirá-la é do arquiteto.
//
// O que ele herda de extractRefPath, e que contentHasMarkerValue NÃO faz:
//   - exige que o valor termine em ".md" — recusa `none`, `TBD`, `nenhum`, prosa e qualquer outro
//     texto que não seja um caminho de artefato;
//   - casa a chave por EqualFold, então o `roadmap:` (minúsculo) do frontmatter e o `Roadmap:`
//     (capital) do corpo são o MESMO campo;
//   - remove backtick/aspas do primeiro token, então `` Roadmap: `docs/.../X.md` `` conta.
//
// O que ele preserva de contentHasMarkerValue: a configurabilidade de link_fields (cada marker vira
// o field do extrator, sem o ":" final) e a ancoragem por chave de linha — em extractRefPath a chave
// é TUDO o que vem antes do primeiro ":", então prosa como "veja a secao Roadmap: mais abaixo" não
// casa (a chave seria "veja a secao Roadmap").
func contentHasStructuredRefValue(content string, markers []string) bool {
	for _, marker := range markers {
		field := strings.TrimSuffix(strings.TrimSpace(marker), ":")
		if field == "" {
			continue
		}
		if extractRefPath(content, field) != "" {
			return true
		}
	}
	return false
}

// validateRefTargetsExist verifica se arquivos referenciados via REQ:, ADR: e Roadmap: existem.
func validateRefTargetsExist() ([]string, error) {
	cfg := config.Load()
	var warnings []string

	// Pré-computar a lista de REQs uma única vez:
	//   (1) para busca por basename no fallback da direção Roadmap→REQ (ML-1A, REQ-2026-09-28),
	//   (2) para iterar na direção REQ→Roadmap e REQ→ADR (abaixo).
	// Hoistado fora dos laços para não chamar resolveREQFiles ~230 vezes por validate.
	allREQFiles, reqFilesErr := resolveREQFiles(cfg)

	// ML-1B (REQ-2026-09-28): varrer backlog e analyzing além de wip e blocked.
	// done/abandoned declarados fora do escopo: 14 referências legadas pré-padronização
	// (sem prefixo de diretório ou req: "~") emitiriam ruído permanente no CI.
	// Medido na Wave 0 nos 206 roadmaps de done/abandoned deste repositório em 2026-09-28.
	// Declarado em docs/cli-parity.md, seção "ref_targets_exist — escopo de estados (ML-1B)".
	dirs := append(resolveWIPDirs(cfg), resolveStateDirs(cfg, "blocked")...)
	dirs = append(dirs, resolveStateDirs(cfg, "backlog")...)
	dirs = append(dirs, resolveStateDirs(cfg, "analyzing")...)
	for _, dir := range dirs {
		entries := listDirForRule("ref_targets_exist", dir, &warnings)
		for _, name := range entries {
			content, ok := readFileForRule("ref_targets_exist", filepath.Join(dir, name), &warnings)
			if !ok {
				continue
			}
			// ML-1A (REQ-2026-09-28): classificar a direção Roadmap→REQ em inexistente,
			// stale (encontrado por basename noutra localização) ou ambíguo.
			// 🔴 NÃO usa referenceExists cru — ele produziria só "does not exist" para uma
			// REQ movida de docs/req/ para docs/req/hefesto/, que é exactamente o caso #452.
			if ref := extractRefPath(string(content), "REQ"); ref != "" {
				resolved, stale := resolveREQRefStatus(allREQFiles, ref)
				switch len(resolved) {
				case 0:
					warnings = append(warnings, fmt.Sprintf("roadmap %q links to REQ %q which does not exist", name, ref))
				case 1:
					if stale {
						// Caminho literal falhou; encontrado por basename noutra localização.
						// Reportar como stale para que o operador actualize o campo req:.
						warnings = append(warnings, fmt.Sprintf("roadmap %q links to REQ %q but the file was found at %s (stale path)", name, ref, resolved[0]))
					}
					// senão: caminho literal resolveu — silêncio.
				default:
					warnings = append(warnings, fmt.Sprintf("roadmap %q links to REQ %q is ambiguous: found at multiple paths: %s", name, ref, strings.Join(resolved, ", ")))
				}
			}
		}
	}

	if reqFilesErr != nil {
		warnings = append(warnings, reqFilesErr.Error())
		return warnings, nil
	}
	for _, reqPath := range allREQFiles {
		content, ok := readFileForRule("ref_targets_exist", reqPath, &warnings)
		if !ok {
			continue
		}
		s := string(content)
		name := filepath.Base(reqPath)
		if ref := extractRefPath(s, "ADR"); ref != "" {
			if !referenceExists(ref) {
				warnings = append(warnings, fmt.Sprintf("req %q links to ADR %q which does not exist", name, ref))
			}
		}
		if ref := extractRefPath(s, "Roadmap"); ref != "" {
			resolved, stale := resolveRoadmapRefStatus(cfg, ref)
			switch len(resolved) {
			case 0:
				warnings = append(warnings, fmt.Sprintf("req %q links to Roadmap %q which does not exist", name, ref))
			case 1:
				if stale {
					// literal falhou, resolvido só pelo fallback de basename num outro
					// estado: o vínculo aponta para um caminho de estado velho — o
					// serve (internal/serve/api_chain.go) casa edge.To pelo literal e
					// desenharia aresta órfã para o mesmo vínculo se calássemos aqui.
					actualState := filepath.Base(filepath.Dir(resolved[0]))
					warnings = append(warnings, fmt.Sprintf("req %q links to Roadmap %q but the file is now in %s/ (stale state path)", name, ref, actualState))
				}
				// senão: resolvido pelo caminho literal — nenhum aviso.
			default:
				warnings = append(warnings, fmt.Sprintf("req %q links to Roadmap %q is ambiguous: found in multiple states: %s", name, ref, strings.Join(resolved, ", ")))
			}
		}
	}
	return warnings, nil
}

// normalizeRefSeparator normaliza um valor de referência já extraído de um campo (roadmap:,
// req:, adr:) para o separador portável (/) antes de resolvê-lo no filesystem local. Caminho
// dentro de artefato versionado é dado portável — um valor gravado no Windows antes do fix de
// escrita (ou por qualquer runtime que ainda não normalize) chega aqui com "\" literal, que em
// Linux/macOS não é separador, é caractere de nome de arquivo, e faz os.Stat falhar numa
// referência que na verdade existe (docs/seguranca/2026-09-01-modelo-de-ameaca-do-separador-em-artefato.md).
// NÃO aplicar ao buffer inteiro do arquivo — só ao valor já extraído do campo.
func normalizeRefSeparator(ref string) string {
	return strings.ReplaceAll(ref, "\\", "/")
}

func referenceExists(ref string) bool {
	expandedRef := config.ExpandPath(normalizeRefSeparator(ref))
	if _, err := os.Stat(expandedRef); err == nil {
		return true
	}
	return false
}

// resolveRoadmapRefByBasename procura, nos diretórios de ESTADO do roadmap_dir (backlog/analyzing/
// wip/blocked/done/abandoned, honrando roadmap_namespacing), um arquivo cujo nome (basename) case com
// filepath.Base(ref) — ROADMAP-2026-09-05, ML-3B: um vínculo `Roadmap:` grava o caminho completo
// INCLUINDO a pasta de estado (ex.: "docs/roadmaps/wip/x.md"), e pelo CLAUDE.md a pasta É o estado —
// então todo `trackfw roadmap move` quebra, por construção, o caminho literal gravado antes do move.
//
// Escopo restrito ao campo Roadmap: (não ADR:):
//   - ADR: a árvore é FLAT (sem pastas de estado — confirmado em `ls docs/adr/`), então não há
//     hierarquia de estado equivalente a resolver; inventar uma aqui não tem medição que a sustente.
//
// Para o campo REQ: existe um fallback por basename análogo (REQ-2026-09-28, ML-1A), mas com
// predicado diferente — ver resolveREQRefByBasename + resolveREQRefStatus. O predicado é
// filepath.Dir(ref) != "." (não isStaleRoadmapStateRef), porque REQs podem ter como pai um nome de
// agente (ex.: "hefesto"), que não é nome de estado. O Cenário 25 é preservado por construção
// naquele predicado.
//
// Chamado só quando o caminho LITERAL já falhou E o segmento imediatamente anterior ao arquivo no
// valor gravado é um nome de estado reconhecido (agentNamespaceStateNames) — isso é o que torna o
// fallback seguro por construção contra o Cenário 25: "REQ-flag-source.md" tem
// filepath.Dir(ref) == "." (não um nome de estado), então nunca entra neste caminho, mesmo que esta
// função fosse chamada para ele.
//
// Retorna a lista de caminhos absolutos encontrados: 0 (sem match em estado algum), 1 (resolvido) ou
// mais de 1 (mesmo basename presente em mais de um estado — ambíguo, decisão do chamador).
func resolveRoadmapRefByBasename(cfg config.ProjectConfig, ref string) []string {
	base := filepath.Base(ref)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return nil
	}
	var found []string
	seen := make(map[string]bool)
	for state := range agentNamespaceStateNames {
		for _, dir := range resolveStateDirs(cfg, state) {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || e.Name() != base {
					continue
				}
				full := filepath.Clean(filepath.Join(dir, e.Name()))
				if !seen[full] {
					seen[full] = true
					found = append(found, full)
				}
			}
		}
	}
	sort.Strings(found)
	return found
}

// isStaleRoadmapStateRef reporta se ref parece ser um caminho de roadmap gravado com uma pasta de
// estado que pode ter ficado velha — condição de entrada do fallback por basename
// (resolveRoadmapRefByBasename): o segmento imediatamente antes do nome do arquivo é um dos 6 nomes
// de estado reservados. "REQ-flag-source.md" (Cenário 25) tem dir "." e falha aqui por construção.
func isStaleRoadmapStateRef(ref string) bool {
	dir := filepath.Base(filepath.Dir(filepath.ToSlash(ref)))
	return agentNamespaceStateNames[dir]
}

// resolveRoadmapRef resolve um valor de campo `Roadmap:` já extraído (extractRefPath): caminho
// literal primeiro (idêntico ao referenceExists — preserva o branch de diretório existente hoje,
// ADR-2026-08-02), e só cai para o fallback por basename (resolveRoadmapRefByBasename) quando o
// literal falha e isStaleRoadmapStateRef(ref) indica que vale a pena tentar. Retorna o(s) caminho(s)
// resolvido(s): 0 = vínculo quebrado, 1 = resolvido, >1 = ambíguo.
func resolveRoadmapRef(cfg config.ProjectConfig, ref string) []string {
	resolved, _ := resolveRoadmapRefStatus(cfg, ref)
	return resolved
}

// ResolveRoadmapRef é o wrapper exportado de resolveRoadmapRef, usado por consumidores fora do
// pacote validator (internal/serve/api_chain.go, ML-3D) para casar edge.To de um campo
// `roadmap:` contra o node.ID real quando o caminho literal gravado no frontmatter aponta para
// uma pasta de estado que já ficou velha (mesma causa raiz do ML-3B: `trackfw roadmap move`
// grava a pasta de estado no caminho, e a pasta É o estado). Ponto único de resolução — o
// `serve` NÃO reimplementa a busca por basename, para não recriar em dois lugares o defeito de
// "ponto único por runtime" que este roadmap existe para fechar.
func ResolveRoadmapRef(cfg config.ProjectConfig, ref string) []string {
	return resolveRoadmapRef(cfg, ref)
}

// resolveRoadmapRefStatus é resolveRoadmapRef com um segundo retorno: stale=true quando a
// resolução só teve sucesso via resolveRoadmapRefByBasename (o caminho literal gravado no
// vínculo falhou e o arquivo foi encontrado em outra pasta de estado). O chamador em
// validateRefTargetsExist usa esse flag para decidir entre silêncio (literal bateu) e aviso
// de "stale state path" (fallback bateu) — ver ML-3B: um vínculo resolvido só por fallback
// ainda é uma inconsistência real (o serve, que casa edge.To pelo literal, desenha aresta
// órfã para o mesmo vínculo), então calar aqui faria validate e serve discordarem do mesmo fato.
func resolveRoadmapRefStatus(cfg config.ProjectConfig, ref string) (resolved []string, stale bool) {
	expandedRef := config.ExpandPath(normalizeRefSeparator(ref))
	if _, err := os.Stat(expandedRef); err == nil {
		return []string{expandedRef}, false
	}
	if !isStaleRoadmapStateRef(ref) {
		return nil, false
	}
	found := resolveRoadmapRefByBasename(cfg, ref)
	return found, len(found) > 0
}

// resolveREQRefByBasename procura, entre os arquivos de REQ pré-computados (allREQFiles —
// resultado de resolveREQFiles), um cujo basename case com filepath.Base(ref).
// O chamador passa a lista como parâmetro para evitar chamadas repetidas ao disco dentro do
// laço por roadmap em validateRefTargetsExist.
//
// Retorna a lista de caminhos encontrados: 0 (sem match), 1 (resolvido), >1 (ambíguo).
func resolveREQRefByBasename(allREQFiles []string, ref string) []string {
	base := filepath.Base(ref)
	if base == "." || base == "" {
		return nil
	}
	var found []string
	for _, reqPath := range allREQFiles {
		if filepath.Base(reqPath) == base {
			found = append(found, reqPath)
		}
	}
	sort.Strings(found)
	return found
}

// resolveREQRefStatus resolve um valor de campo `REQ:` já extraído por extractRefPath.
// Caminho literal primeiro; se falhar E filepath.Dir(ref) != "." (o ref tem componente de
// diretório), cai para busca por basename em allREQFiles via resolveREQRefByBasename.
//
// Predicado de guarda: filepath.Dir(normalizeRefSeparator(ref)) != "."
// 🔴 NÃO usar isStaleRoadmapStateRef aqui — esse predicado testa se o pai é um NOME DE ESTADO
// ({backlog, wip, done, …}), excluindo nomes de agente (ex.: "hefesto", "apolo"), e tornaria o
// fallback inerte para o caso motivador (REQ-2026-09-28 / #452: ref com parent "hefesto").
// O Cenário 25 de scripts/check-gates-falsify.sh é preservado por construção: "REQ-flag-source.md"
// tem filepath.Dir == "." → fallback bloqueado → violação mantida tal como antes.
//
// stale=true quando a resolução só teve sucesso via basename (caminho literal falhou).
func resolveREQRefStatus(allREQFiles []string, ref string) (resolved []string, stale bool) {
	expandedRef := config.ExpandPath(normalizeRefSeparator(ref))
	if _, err := os.Stat(expandedRef); err == nil {
		return []string{expandedRef}, false
	}
	if filepath.Dir(normalizeRefSeparator(ref)) == "." {
		return nil, false
	}
	found := resolveREQRefByBasename(allREQFiles, ref)
	return found, len(found) > 0
}

func validateREQRoadmapLifecycle() ([]string, error) {
	cfg := config.Load()
	var warnings []string
	reqPaths, err := resolveREQFiles(cfg)
	if err != nil {
		return []string{err.Error()}, nil
	}
	for _, reqPath := range reqPaths {
		content, ok := readFileForRule("req_roadmap_lifecycle", reqPath, &warnings)
		if !ok {
			continue
		}
		s := string(content)
		if !reqStatusIsOpen(s) {
			continue
		}
		ref := extractRefPath(s, "Roadmap")
		if ref == "" {
			continue
		}
		resolved := resolveRoadmapRef(cfg, ref)
		if len(resolved) != 1 {
			// 0 = vínculo quebrado, já reportado por ref_targets_exist; >1 = ambíguo, já
			// reportado por ref_targets_exist. Esta regra só decide estado quando há UM
			// arquivo real de onde derivá-lo — sem isso o "continue" original (fail-open na
			// entrada errada) reaparece disfarçado de ambiguidade.
			continue
		}
		info, err := os.Stat(resolved[0])
		if err != nil || info.IsDir() {
			continue
		}
		if filepath.Base(filepath.Dir(resolved[0])) == "done" {
			warnings = append(warnings, fmt.Sprintf("req %q is Open but linked Roadmap %q is in done/", filepath.Base(reqPath), ref))
		}
	}
	return warnings, nil
}

// reqStatusIsDone verifica se a REQ está com Status: Done, priorizando o frontmatter
// (status: Done) e caindo para a linha de cabeçalho "| Status: Done" como fallback.
// Mesmo padrão de reqStatusIsOpen.
func reqStatusIsDone(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		key, val, ok := strings.Cut(trimmed, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "status") {
			val = strings.Trim(strings.TrimSpace(val), `"'`)
			// Campo de frontmatter presente mas vazio (ex.: `status: ""`) não é
			// resposta — cai para o cabeçalho em vez de decidir "não é Done" aqui.
			if val == "" {
				continue
			}
			return strings.EqualFold(val, "done")
		}
		if idx := strings.Index(trimmed, "| Status: "); idx >= 0 {
			rest := trimmed[idx+len("| Status: "):]
			if pipeIdx := strings.Index(rest, " |"); pipeIdx >= 0 {
				rest = rest[:pipeIdx]
			}
			return strings.EqualFold(strings.TrimSpace(rest), "done")
		}
	}
	return false
}

// validateADRAcceptedWhenREQDone verifica REQs com Status Done cujo ADR vinculado
// ainda não está aceito (Draft ou Proposed). Fecha a lacuna que blocked_by_draft_adr
// não cobre: essa regra só olha REQs Open no momento em que são bloqueadas; uma REQ
// que já foi concluída sem o ADR nunca ter sido aceito passava despercebida
// (ADR-2026-08-01-nocao-canonica-de-adr-nao-aceito...).
func validateADRAcceptedWhenREQDone() ([]string, error) {
	cfg := config.Load()
	files, err := resolveREQFiles(cfg)
	if err != nil {
		return []string{err.Error()}, nil
	}

	var violations []string
	for _, path := range files {
		content, ok := readFileForRule("adr_accepted_when_req_done", path, &violations)
		if !ok {
			continue
		}
		s := string(content)
		if !reqStatusIsDone(s) {
			continue
		}
		adrRef := extractRefPath(s, "ADR")
		if adrRef == "" {
			continue
		}
		adrBasename := filepath.Base(adrRef)
		reqBasename := filepath.Base(path)
		status, ok := adrStatusForRule("adr_accepted_when_req_done", adrBasename, &violations)
		if !ok {
			continue
		}
		if statusIsNotAccepted(status) {
			violations = append(violations, fmt.Sprintf("REQ %q is Done but linked ADR %q is not accepted (status: %s)", reqBasename, adrBasename, status))
		}
	}
	return violations, nil
}

func reqStatusIsOpen(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		key, val, ok := strings.Cut(trimmed, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "status") {
			return strings.EqualFold(strings.Trim(strings.TrimSpace(val), `"'`), "open")
		}
		if idx := strings.Index(trimmed, "| Status: "); idx >= 0 {
			rest := trimmed[idx+len("| Status: "):]
			if pipeIdx := strings.Index(rest, " |"); pipeIdx >= 0 {
				rest = rest[:pipeIdx]
			}
			return strings.EqualFold(strings.TrimSpace(rest), "open")
		}
	}
	return false
}

// reqStatusValue extrai o valor bruto do campo Status de uma REQ, priorizando o
// frontmatter (status: ...) e caindo para o cabeçalho "| Status: ... |" como fallback.
// Usada pelo bloco de Inventory de GetStatus para discriminar Open/Done/Closed —
// mesmo padrão de leitura que reqStatusIsOpen/reqStatusIsDone, mas devolvendo o
// literal em vez de um bool para uma única string específica.
func reqStatusValue(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		key, val, ok := strings.Cut(trimmed, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "status") {
			v := strings.Trim(strings.TrimSpace(val), `"'`)
			if v != "" {
				return v
			}
			continue
		}
		if idx := strings.Index(trimmed, "| Status: "); idx >= 0 {
			rest := trimmed[idx+len("| Status: "):]
			if pipeIdx := strings.Index(rest, " |"); pipeIdx >= 0 {
				rest = rest[:pipeIdx]
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// roadmapFolderStates is the scan order for validateFolderStatusCoherence and
// validateFilenameUniqueness. "wip" appears first so active roadmaps are found
// quickly. Order IS semantic; the set must equal config.RoadmapStates() —
// see TestRoadmapFolderStates_SetEqualsCanonical in roadmap_order_states_test.go.
var roadmapFolderStates = []string{"wip", "backlog", "analyzing", "blocked", "done", "abandoned"}

// folderToExpectedStatus mapeia o nome da pasta para os valores de status aceitos.
var folderToExpectedStatus = map[string][]string{
	"wip":       {"WIP", "wip", "In Progress"},
	"backlog":   {"Backlog", "backlog"},
	"analyzing": {"Analyzing", "analyzing"},
	"blocked":   {"Blocked", "blocked"},
	"done":      {"Done", "done"},
	"abandoned": {"Abandoned", "abandoned"},
}

// validateFolderStatusCoherence verifica se o status declarado no frontmatter é coerente com a pasta.
func validateFolderStatusCoherence() ([]string, error) {
	cfg := config.Load()
	var warnings []string
	states := roadmapFolderStates

	type dirState struct{ path, state string }
	var dirs []dirState

	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(cfg, cfg.RoadmapDir)
		for _, agent := range agents {
			for _, state := range states {
				dirs = append(dirs, dirState{
					path:  filepath.Join(cfg.RoadmapDir, agent, state),
					state: state,
				})
			}
		}
	} else {
		for _, state := range states {
			dirs = append(dirs, dirState{
				path:  filepath.Join(cfg.RoadmapDir, state),
				state: state,
			})
		}
	}

	for _, dir := range dirs {
		entries, err := listDir(dir.path)
		if err != nil {
			// P2: diretório ausente é esperado (projeto não usa esse estado);
			// qualquer outro erro (ENOTDIR, EPERM…) deve ser reportado.
			if !os.IsNotExist(err) {
				warnings = append(warnings, fmt.Sprintf(
					"folder_status: could not read directory %q: %v", dir.path, err,
				))
			}
			continue
		}
		for _, name := range entries {
			if !strings.HasSuffix(name, ".md") {
				continue
			}
			content, ok := readFileForRule("folder_status", filepath.Join(dir.path, name), &warnings)
			if !ok {
				continue
			}
			declared := extractFrontmatterField(string(content), "status")
			if declared == "" {
				continue
			}
			expected := folderToExpectedStatus[dir.state]
			found := false
			for _, e := range expected {
				if strings.EqualFold(declared, e) {
					found = true
					break
				}
			}
			if !found {
				warnings = append(warnings, fmt.Sprintf(
					"roadmap %q: folder is %q but status declares %q", name, dir.state, declared,
				))
			}
		}
	}
	return warnings, nil
}

// validateFilenameUniqueness detecta o mesmo filename em múltiplos estados.
func validateFilenameUniqueness() ([]string, error) {
	cfg := config.Load()
	states := roadmapFolderStates

	seen := map[string][]string{}

	var listErrors []string
	if cfg.RoadmapNamespacing == config.NamespacingByAgent {
		agents := resolveAgentNamespaces(cfg, cfg.RoadmapDir)
		for _, agent := range agents {
			for _, state := range states {
				dir := filepath.Join(cfg.RoadmapDir, agent, state)
				names, err := listDir(dir)
				if err != nil {
					// P2: apenas reportar erros que não sejam "diretório ausente".
					if !os.IsNotExist(err) {
						listErrors = append(listErrors, fmt.Sprintf(
							"filename_uniqueness: could not read directory %q: %v", dir, err,
						))
					}
					continue
				}
				for _, name := range names {
					key := agent + "/" + name
					seen[key] = append(seen[key], state)
				}
			}
		}
	} else {
		for _, state := range states {
			dir := filepath.Join(cfg.RoadmapDir, state)
			names, err := listDir(dir)
			if err != nil {
				if !os.IsNotExist(err) {
					listErrors = append(listErrors, fmt.Sprintf(
						"filename_uniqueness: could not read directory %q: %v", dir, err,
					))
				}
				continue
			}
			for _, name := range names {
				seen[name] = append(seen[name], state)
			}
		}
	}

	var violations []string
	violations = append(violations, listErrors...)
	// P3: ordenar a lista de estados em cada mensagem e depois as próprias mensagens
	// para garantir saída determinística independente de ordem de iteração do mapa.
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		stateList := seen[name]
		if len(stateList) > 1 {
			sorted := make([]string, len(stateList))
			copy(sorted, stateList)
			sort.Strings(sorted)
			violations = append(violations, fmt.Sprintf(
				"roadmap %q appears in multiple states: %v", name, sorted,
			))
		}
	}
	return violations, nil
}

// branchRoadmapMinSharedTokens is the minimum number of DISTINCT content tokens a branch slug and a
// roadmap filename must share for the token-overlap arm to accept the pair.
//
// 🔴 CALIBRATED against this repository's corpus (ML-3A, 2026-09-26), not chosen. The #273 reporter
// proposed 2 and explicitly declared it was not a calibrated value. Both bounds are forced:
//
//   - CEILING: the #273 case (feat/adrs-retroativas-da-divida-do-acervo ×
//     ROADMAP-2026-09-05-divida-de-governanca-do-acervo-…) shares EXACTLY 2 content tokens
//     ("divida", "acervo"), so any threshold ≥ 3 fails AC15 — the false-negative the issue reports
//     stays open.
//   - FLOOR: at 1, every single-token generic slug (req, gate, python, windows) matches every
//     roadmap whose title contains that word, which is the loose direction the ADR wants CLOSED,
//     not widened.
//
// The measured curve (matches per generic slug, 201 roadmaps in wip/+done/) is in the ML-3A report
// and becomes a gate in ML-3C.
const branchRoadmapMinSharedTokens = 2

// branchRoadmapMinTokenLen is the minimum length of a token that counts toward the overlap. Below 3
// characters a token carries no identifying signal ("de", "e", "a", "6", "9") and would make
// overlap accidental — the #273 measurement used the same cut.
const branchRoadmapMinTokenLen = 3

// BranchSlugMatchesRoadmap verifica se branchSlug (já normalizado via normalizeBranchSlug) casa com o
// nome de algum roadmap .md encontrado em wipDirs ou doneDirs. Reutilizada por
// validateBranchHasWIPRoadmap e pelo comando `trackfw branch new` — nunca duplicar esta lógica.
//
// matched indica se algum candidato casou com o slug. candidates lista todos os roadmaps .md
// encontrados em wipDirs+doneDirs (para diagnóstico/mensagem de orientação quando matched é false).
func BranchSlugMatchesRoadmap(branchSlug string, wipDirs, doneDirs []string) (matched bool, candidates []string) {
	matches, candidates := MatchRoadmapsForBranchSlug(branchSlug, wipDirs, doneDirs)
	return len(matches) > 0, candidates
}

// MatchRoadmapsForBranchSlug is THE single implementation of the branch↔roadmap relation (D3 of
// ADR-2026-09-26). It returns every roadmap filename in wipDirs+doneDirs that the slug matches, and
// the full candidate list for diagnostics. BranchSlugMatchesRoadmap, `trackfw branch new`,
// `trackfw commit` and `trackfw ship` all go through here — never reimplement the relation.
//
// 🔴 The relation is ADDITIVE (D4, etapa 1): a pair is accepted when EITHER arm accepts it.
//
//  1. SUBSTRING (the historical arm, kept verbatim): normalizeBranchSlug(filename) contains the
//     slug. Keeping it is what makes this change reversible without manual git surgery — no branch
//     that passed before can start failing, so the fix to the matcher can be committed by
//     `trackfw commit` itself instead of deadlocking on its own gate.
//  2. TOKEN OVERLAP (new, D2): the slug and the roadmap's CONTENT slug share at least
//     branchRoadmapMinSharedTokens distinct tokens of branchRoadmapMinTokenLen+ characters. This is
//     the arm that closes the restrito-demais direction of #273, where the branch names THE WORK
//     and the roadmap names THE REQ TITLE, so neither is a substring of the other.
//
// The single deliberate RESTRICTION is the empty slug: strings.Contains(x, "") is always true, so an
// empty slug used to report matched=true vacuously against any corpus. ML-1C measured this on the
// sibling site (findRoadmap) and the ADR declares the refusal as the written exception to the
// additive order — there is no legitimate consumer of an empty branch slug.
func MatchRoadmapsForBranchSlug(branchSlug string, wipDirs, doneDirs []string) (matches, candidates []string) {
	dirs := append(append([]string{}, wipDirs...), doneDirs...)
	slugTokens := branchRoadmapTokens(branchSlug)
	empty := strings.TrimSpace(branchSlug) == ""
	for _, dir := range dirs {
		entries, _ := listDir(dir)
		for _, name := range entries {
			if !strings.HasSuffix(name, ".md") {
				continue
			}
			candidates = append(candidates, name)
			if empty {
				continue
			}
			if strings.Contains(normalizeBranchSlug(name), branchSlug) ||
				sharedTokenCount(slugTokens, branchRoadmapTokens(roadmapContentSlug(name))) >= branchRoadmapMinSharedTokens {
				matches = append(matches, name)
			}
		}
	}
	return matches, candidates
}

// roadmapContentSlug strips the STRUCTURAL part of an artifact filename — the kind prefix
// (ROADMAP-/REQ-/ADR-), the ISO date and the .md suffix — and returns the normalized remainder.
//
// 🔴 Measured reason this exists (ML-3A, 2026-09-26): without stripping, "roadmap" is a token of
// every single roadmap file in the corpus, so any branch slug containing the word "roadmap" would
// get one free shared token against all 201 files — halving the threshold for that slug alone. The
// fix is prefix-stripping, NOT a word blacklist: a roadmap legitimately TITLED "roadmap move …"
// must keep its own content token "roadmap".
func roadmapContentSlug(filename string) string {
	base := filename
	if i := strings.LastIndex(base, "."); i >= 0 && strings.EqualFold(base[i:], ".md") {
		base = base[:i]
	}
	parts := strings.Split(normalizeBranchSlug(base), "-")
	i := 0
	if i < len(parts) {
		switch parts[i] {
		case "roadmap", "req", "adr":
			i++
		}
	}
	// ISO date: up to three all-digit segments (yyyy, mm, dd).
	for n := 0; n < 3 && i < len(parts) && isAllDigits(parts[i]); n++ {
		i++
	}
	return strings.Join(parts[i:], "-")
}

// branchRoadmapTokens splits an already normalized slug into the content tokens that count toward
// the overlap: at least branchRoadmapMinTokenLen characters and not purely numeric.
func branchRoadmapTokens(normalized string) []string {
	var out []string
	for _, part := range strings.Split(normalized, "-") {
		if len(part) < branchRoadmapMinTokenLen || isAllDigits(part) {
			continue
		}
		out = append(out, part)
	}
	return out
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// sharedTokenCount counts DISTINCT tokens present in both lists. Distinct matters: a slug that
// repeats one word ("guard-guard-guard") must not reach the threshold on a single shared word.
func sharedTokenCount(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := make(map[string]struct{}, len(b))
	for _, t := range b {
		set[t] = struct{}{}
	}
	seen := make(map[string]struct{}, len(a))
	count := 0
	for _, t := range a {
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		if _, ok := set[t]; ok {
			count++
		}
	}
	return count
}

// validateBranchHasWIPRoadmap verifica se a branch atual (feat/fix/refactor) tem ao menos um
// roadmap em wip/ (criação) ou wip/∪blocked/∪done/ com restrição de ls-tree (branch existente).
// Retorna violation se a branch for de implementação sem roadmap governante.
// It returns (violations, warnings, error): warnings carry non-fatal advisories (stale link, D3
// unverifiable base). Neither must be silent (ADR-2026-10-01 D3, D4).
func validateBranchHasWIPRoadmap() ([]string, []string, error) {
	branch := firstNonEmpty(os.Getenv("TRACKFW_BRANCH"))
	if branch == "" && isGitWorktree(".") {
		cmd := gitCommand(".", "symbolic-ref", "--short", "HEAD")
		out, err := cmd.Output()
		if err == nil {
			branch = strings.TrimSpace(string(out))
		}
		if branch == "" {
			branch = firstNonEmpty(
				os.Getenv("GITHUB_HEAD_REF"),
				os.Getenv("CI_COMMIT_REF_NAME"),
				os.Getenv("GITHUB_REF_NAME"),
			)
		}
	}
	if !strings.HasPrefix(branch, "feat/") && !strings.HasPrefix(branch, "fix/") && !strings.HasPrefix(branch, "refactor/") {
		return nil, nil, nil // só enforça em branches de implementação
	}

	cfg := config.Load()
	wipDirs := resolveWIPDirs(cfg)
	blockedDirs := resolveBlockedDirs(cfg)
	doneDirs := resolveDoneDirs(cfg)

	// D2 resolution for existing branch: wip∪blocked by inference; done only if moved by this branch.
	res := ResolveBranchRoadmapForExisting(cfg, branch, wipDirs, blockedDirs, doneDirs)
	if res.Matched {
		return nil, res.Warnings, nil
	}

	if len(res.Candidates) == 0 {
		return []string{BranchGovernanceOrientationForExisting(branch, cfg)}, res.Warnings, nil
	}
	return []string{BranchNoMatchingRoadmapMessageForExisting(branch, res.Candidates)}, res.Warnings, nil
}

// BranchGovernanceOrientationForCreation is the guidance message for the CREATION context
// (trackfw branch new): a feat/fix/refactor branch whose slug matches no roadmap in wip/.
// doneMatches optionally names roadmaps found in done/ that would need a `roadmap move` first.
// Used by ML-1B when updating branch.go.
func BranchGovernanceOrientationForCreation(branch string, cfg config.ProjectConfig, doneMatches []string) string {
	msg := fmt.Sprintf(
		"branch %q is a feat/fix/refactor branch but no roadmap is in wip/ — create governance artifacts first:\n  %s\n  %s\n  trackfw roadmap move <name> wip",
		branch, ReqNewLine(cfg), RoadmapNewLine(cfg),
	)
	if hint := doneMatchesHint(doneMatches); hint != "" {
		msg += "\n" + hint
	}
	return msg
}

// BranchGovernanceOrientationForExisting is the guidance message for the EXISTING BRANCH context
// (validate, commit, push, ship): a feat/fix/refactor branch with no roadmap in wip/, blocked/
// nor done/ that was moved by this branch. Used by validateBranchHasWIPRoadmap.
func BranchGovernanceOrientationForExisting(branch string, cfg config.ProjectConfig) string {
	return fmt.Sprintf(
		"branch %q is a feat/fix/refactor branch but no roadmap is in wip/, blocked/ nor done/ — create governance artifacts first:\n  %s\n  %s\n  trackfw roadmap move <name> wip",
		branch, ReqNewLine(cfg), RoadmapNewLine(cfg),
	)
}

// BranchNoMatchingRoadmapMessageForCreation is the guidance message for the CREATION context
// (trackfw branch new): roadmaps exist in wip/ but none match the branch slug.
// doneMatches optionally names roadmaps found in done/ that would need a `roadmap move` first.
// Used by ML-1B when updating branch.go. Does not mutate candidates or doneMatches.
func BranchNoMatchingRoadmapMessageForCreation(branch string, candidates, doneMatches []string) string {
	sorted := make([]string, len(candidates))
	copy(sorted, candidates)
	sort.Strings(sorted)
	display := sorted
	suffix := ""
	if len(sorted) > 3 {
		display = sorted[:3]
		suffix = fmt.Sprintf(", e mais %d", len(sorted)-3)
	}
	msg := fmt.Sprintf(
		"branch %q has no matching roadmap in wip/ (found: %s%s) — include the branch slug in the roadmap filename or set TRACKFW_BRANCH explicitly in CI",
		branch, strings.Join(display, ", "), suffix,
	)
	if hint := doneMatchesHint(doneMatches); hint != "" {
		msg += "\n" + hint
	}
	return msg
}

// doneMatchesHint returns a single-line hint string listing done/ roadmaps that share the branch
// slug but do not govern a new branch. Returns "" when doneMatches is empty.
// Lists at most 3 names (sorted); names beyond 3 are summarised as "e mais N".
// The hint uses the literal placeholder "<name>" — it never emits a ready-to-run command with a
// concrete roadmap name, to avoid directing an agent to reopen the wrong roadmap.
func doneMatchesHint(doneMatches []string) string {
	if len(doneMatches) == 0 {
		return ""
	}
	sorted := make([]string, len(doneMatches))
	copy(sorted, doneMatches)
	sort.Strings(sorted)
	display := sorted
	suffix := ""
	if len(sorted) > 3 {
		display = sorted[:3]
		suffix = fmt.Sprintf(", e mais %d", len(sorted)-3)
	}
	return fmt.Sprintf("(similar names in done/ — concluded roadmaps do not govern a new branch: %s%s. Only if this branch reopens one of them: trackfw roadmap move <name> wip)", strings.Join(display, ", "), suffix)
}

// BranchNoMatchingRoadmapMessageForExisting is the guidance message for the EXISTING BRANCH
// context: roadmaps exist in wip/, blocked/ or done/ but none match the branch slug. Used by
// validateBranchHasWIPRoadmap. Does not mutate candidates.
func BranchNoMatchingRoadmapMessageForExisting(branch string, candidates []string) string {
	sorted := make([]string, len(candidates))
	copy(sorted, candidates)
	sort.Strings(sorted)
	display := sorted
	suffix := ""
	if len(sorted) > 3 {
		display = sorted[:3]
		suffix = fmt.Sprintf(", e mais %d", len(sorted)-3)
	}
	return fmt.Sprintf(
		"branch %q has no matching roadmap in wip/, blocked/ nor done/ (found: %s%s) — include the branch slug in the roadmap filename or set TRACKFW_BRANCH explicitly in CI",
		branch, strings.Join(display, ", "), suffix,
	)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func isGitWorktree(dir string) bool {
	out, err := gitCommand(dir, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// validateNoteOrphan detecta notas em vault/notes/ não referenciadas pelo index.md.
// Severidade default: warning (ver ruleDefaults). Pode ser elevada a "error" via rules: no trackfw.yaml.
// index.md não conta como nota órfã. Projeto sem vault/ não gera nenhum warning.
func validateNoteOrphan() ([]string, error) {
	vaultNotesDir := "vault/notes"
	indexPath := "vault/notes/index.md"

	// Vault ausente = sem warnings
	if _, err := os.Stat(vaultNotesDir); os.IsNotExist(err) {
		return nil, nil
	}

	matches, err := filepath.Glob(filepath.Join(vaultNotesDir, "*.md"))
	if err != nil {
		return nil, fmt.Errorf("listing vault/notes: %w", err)
	}

	// Lê conteúdo do index.md (pode não existir ainda — estado legítimo, sem diagnóstico). Erro
	// que não seja "ausente" (permissão negada, FIFO, etc.) é diagnosticado e a regra para aqui —
	// tratar como índice vazio produziria um "not referenced" falso para toda nota existente,
	// escondendo a causa real (ROADMAP-2026-09-06-fecha-o-fail-open-do-guard-config-ilegivel-
	// deixa-de-ser-silencio, ML-1G).
	var msgs []string
	var indexContent string
	data, err := readRegularFile(indexPath)
	switch {
	case err == nil:
		indexContent = string(data)
	case os.IsNotExist(err):
		// ausência legítima — sem diagnóstico, index.md ainda não foi criado.
	default:
		return []string{inspectionDiagnostic("note_orphan", indexPath, err)}, nil
	}
	for _, match := range matches {
		basename := filepath.Base(match)
		if basename == "index.md" {
			continue
		}
		nameWithoutExt := strings.TrimSuffix(basename, ".md")
		// aceita link markdown `[texto](arquivo.md)` ou wikilink `[[nome]]`
		referenced := strings.Contains(indexContent, "("+basename+")") ||
			strings.Contains(indexContent, "[["+nameWithoutExt+"]]") ||
			strings.Contains(indexContent, "[["+basename+"]]")
		if !referenced {
			msgs = append(msgs, fmt.Sprintf("note %q is not referenced in vault/notes/index.md", basename))
		}
	}
	return msgs, nil
}

// NormalizeBranchSlug é o wrapper exportado de normalizeBranchSlug, usado por consumidores fora do
// pacote validator (ex: comando `trackfw branch new`).
func NormalizeBranchSlug(value string) string {
	return normalizeBranchSlug(value)
}

func normalizeBranchSlug(value string) string {
	value = strings.ToLower(value)
	var out strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			out.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(out.String(), "-")
}

// GovernanceViolation holds the messages from a CheckShipGovernance call.
//
// A2 (ADR-2026-10-01): Warnings carries non-fatal advisory messages (e.g.
// branch_done_scope_unverifiable from D3) that must reach push/ship even when Missing is empty.
// Contract: non-nil with empty Missing = "pass with warnings" (governance OK, degraded). The
// Error() method deliberately omits Warnings — callers print them separately as "Governance:
// degraded: …" to distinguish from hard violations.
type GovernanceViolation struct {
	// Missing contains human-readable violation messages, one per line.
	Missing []string
	// Warnings contains non-fatal advisory messages (e.g. branch_done_scope_unverifiable).
	// A non-nil GovernanceViolation with empty Missing but non-empty Warnings means governance
	// passed in degraded mode — the gate should allow the operation but print the warnings.
	Warnings []string
}

func (e *GovernanceViolation) Error() string {
	return strings.Join(e.Missing, "\n")
}

// CheckShipGovernance is the hard gate called by `trackfw ship` at step 2.
// Unlike Validate(), it bypasses the baseline ratchet, lenient mode and
// per-rule severity configuration — the ship command must always enforce
// governance regardless of project settings.
//
// It checks:
//  1. The current branch has a matching roadmap in wip/, blocked/ or done/ (branch_has_wip_roadmap)
//  2. All WIP roadmaps have a linked REQ (wip_has_req)
//
// Returns nil when all checks pass AND there are no warnings.
// Returns *GovernanceViolation with empty Missing (and non-empty Warnings) when governance
// passes in degraded mode — e.g. origin unreachable, D3 of ADR-2026-10-01. ML-1B prints those
// as "Governance: degraded: …" instead of "Governance: OK". Never returns a non-nil value with
// both Missing and Warnings empty.
func CheckShipGovernance() *GovernanceViolation {
	var missing []string
	var warnings []string

	branchViolations, branchWarnings, _ := validateBranchHasWIPRoadmap()
	missing = append(missing, branchViolations...)
	warnings = append(warnings, branchWarnings...)

	wipReqViolations, _ := validateWIPHasREQ()
	missing = append(missing, wipReqViolations...)

	if len(missing) == 0 && len(warnings) == 0 {
		return nil
	}
	return &GovernanceViolation{Missing: missing, Warnings: warnings}
}

// validateLogEntriesDirGitignored checks whether any of the three paths that store
// transition history or working-context entries are covered by a .gitignore pattern.
// When they are gitignored, entries written at runtime are silently excluded from git
// commits and are lost on clone.
//
// Checked paths (hypothetical — directories need not exist):
//
//	<roadmap_dir>/.trackfw-log-entries/x.entry
//	<req_dir>/.trackfw-log-entries/x.entry
//	docs/agents-working-context/x.md
//
// The function is a no-op (returns nil, nil) when git is not available or the CWD is
// not inside a git work-tree — callers on machines without git must not see false warnings.
//
// R1 (REQ-2026-09-02 ML-3C): trackfw-contract gate=log_entries_dir_gitignored
func validateLogEntriesDirGitignored() ([]string, error) {
	if !isGitWorktree(".") {
		return nil, nil
	}
	cfg := config.Load()
	// Hypothetical representative file inside each tracked directory.
	candidates := []struct {
		label string
		path  string
	}{
		{
			label: cfg.RoadmapDir + "/.trackfw-log-entries/",
			path:  cfg.RoadmapDir + "/.trackfw-log-entries/x.entry",
		},
		{
			label: cfg.REQDir + "/.trackfw-log-entries/",
			path:  cfg.REQDir + "/.trackfw-log-entries/x.entry",
		},
		{
			label: "docs/agents-working-context/",
			path:  "docs/agents-working-context/x.md",
		},
	}

	const timeout = 3 * time.Second
	var msgs []string
	for _, c := range candidates {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		out, err := gitCommandCtx(ctx, ".", "check-ignore", "-q", "--no-index", c.path).Output()
		cancel()
		_ = out
		if err == nil {
			// exit 0 means the path IS gitignored — warn.
			// Fetch the culprit pattern for a useful message.
			ctx2, cancel2 := context.WithTimeout(context.Background(), timeout)
			patternOut, patternErr := gitCommandCtx(ctx2, ".", "check-ignore", "-v", "--no-index", c.path).Output()
			cancel2()
			culprit := ""
			if patternErr == nil {
				culprit = " (pattern: " + strings.TrimSpace(string(patternOut)) + ")"
			}
			msgs = append(msgs, "log_entries_dir_gitignored: "+c.label+" is covered by a .gitignore pattern — entries will not be committed and will be lost on clone"+culprit)
		}
		// exit 1 = not ignored; other errors (git absent, not-a-repo) = already excluded above.
	}
	return msgs, nil
}

// --------------------------------------------------------------------------
// validateADRReqHasContent — rule "adr_req_has_content" (ML-1A, REQ-2026-11-02 #659)
// --------------------------------------------------------------------------

// adrMandatorySections lists the section headings that must have content in ADR files.
// Both ADR templates in generators/adr.go use these four headings.
var adrMandatorySections = []string{
	"## Context",
	"## Decision",
	"## Consequences",
	"## Alternatives Considered",
}

// reqMandatorySections lists the section headings that must have content in REQ files.
var reqMandatorySections = []string{
	"## Motivation",
	"## Acceptance Criteria",
}

// reqOptionalSections is the set of REQ/ADR headings that are never checked (optional).
var reqOptionalSections = map[string]bool{
	"## Linked ADR":       true,
	"## Blocked by ADRs":  true,
	"## Linked Roadmap":   true,
	"## Negative scope":   true,
}

// adrReqHasContentMultilineCommentRe matches a multi-line HTML comment <!-- ... --> or an
// unclosed <!-- that extends to the end of the string (vector d: unclosed comment).
var adrReqHasContentMultilineCommentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)

// adrReqBareCheckboxRe matches a line that is only a bare checkbox (vector a).
// LOW-1 (REQ-2026-11-02): extended to match both "- [ ]" (Markdown list) and
// "* [ ]" (GitHub-style bullet) bare checkbox forms.
var adrReqBareCheckboxRe = regexp.MustCompile(`(?m)^\s*[-*]\s*\[\s*\]\s*$`)

// adrReqHasMeaningfulContent returns true when the section body contains substantive text
// beyond HTML comments, bare checkboxes, and pure whitespace (including CRLF, BOM,
// U+200B zero-width space, U+2060 word joiner).
func adrReqHasMeaningfulContent(body string) bool {
	// Strip all HTML comments (single-line, multi-line, and unclosed — vectors b, c, d, e).
	stripped := adrReqHasContentMultilineCommentRe.ReplaceAllString(body, "")
	// Remove bare checkboxes (vector a).
	stripped = adrReqBareCheckboxRe.ReplaceAllString(stripped, "")
	// Strip whitespace: tabs, newlines, CRLF (vector e), BOM (U+FEFF), U+200B, U+2060, NBSP.
	stripped = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n',
			'\u00A0', // NBSP
			'\uFEFF', // BOM / ZERO WIDTH NO-BREAK SPACE
			'\u200B', // ZERO WIDTH SPACE
			'\u2060': // WORD JOINER
			return -1 // drop
		}
		return r
	}, stripped)
	return len(stripped) > 0
}

// adrReqExtractSectionBody returns the body text for the given heading inside content,
// stopping at the next level-2 heading ("## " prefix). Deeper headings (###, ####, …)
// are treated as part of the section body so that sections structured with subsections
// are not incorrectly classified as empty.
// Returns ("", false) when the heading is not found.
func adrReqExtractSectionBody(content, heading string) (string, bool) {
	// Normalise CRLF so line-based matching works.
	normalised := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalised, "\n")
	headingLower := strings.ToLower(strings.TrimSpace(heading))
	inSection := false
	var bodyLines []string
	for _, line := range lines {
		if inSection {
			// Stop only at the next level-2 heading ("## "), not deeper (###, ####, …).
			if strings.HasPrefix(line, "## ") {
				break
			}
			bodyLines = append(bodyLines, line)
			continue
		}
		// Match heading (case-insensitive, trim trailing whitespace).
		if strings.ToLower(strings.TrimRight(line, " \t\r")) == headingLower {
			inSection = true
		}
	}
	if !inSection {
		return "", false
	}
	return strings.Join(bodyLines, "\n"), true
}

// validateADRReqHasContent implements rule "adr_req_has_content":
// emits a warning for each ADR or REQ whose mandatory sections contain only model
// content (HTML comments, bare checkboxes, or whitespace).
//
// ADR mandatory sections: ## Context, ## Decision, ## Consequences, ## Alternatives Considered.
// REQ mandatory sections: ## Motivation, ## Acceptance Criteria.
// Optional sections (## Linked ADR, ## Blocked by ADRs, ## Linked Roadmap, ## Negative scope)
// are never checked.
func validateADRReqHasContent() ([]string, error) {
	cfg := config.Load()
	var warnings []string

	// --- ADRs ---
	seenADR := make(map[string]bool)
	for _, adrDir := range cfg.ADRDirs {
		expanded := config.ExpandPath(adrDir)
		_ = filepath.WalkDir(expanded, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !isRegularOrLinkToRegular(path, d) {
				return nil
			}
			name := filepath.Base(path)
			if !IsADRFileName(name) {
				return nil // not an ADR
			}
			abs, kerr := filepath.Abs(path)
			if kerr != nil {
				abs = filepath.Clean(path)
			}
			if seenADR[abs] {
				return nil
			}
			seenADR[abs] = true
			content, readErr := readRegularFile(path)
			if readErr != nil {
				return nil
			}
			contentStr := string(content)
			var emptySections []string
			for _, section := range adrMandatorySections {
				body, found := adrReqExtractSectionBody(contentStr, section)
				if !found {
					continue // missing section: not this rule's concern (R-8, R-9)
				}
				if !adrReqHasMeaningfulContent(body) {
					emptySections = append(emptySections, section)
				}
			}
			if len(emptySections) > 0 {
				warnings = append(warnings, fmt.Sprintf(
					"adr_req_has_content: %q has mandatory section(s) with only model content: %s — fill in or set rules.adr_req_has_content: off",
					path, strings.Join(emptySections, ", "),
				))
			}
			return nil
		})
	}

	// --- REQs ---
	reqFiles, reqErr := ResolveREQFiles(cfg)
	if reqErr != nil {
		return nil, reqErr
	}
	for _, path := range reqFiles {
		content, readErr := readRegularFile(path)
		if readErr != nil {
			continue
		}
		contentStr := string(content)
		var emptySections []string
		for _, section := range reqMandatorySections {
			body, found := adrReqExtractSectionBody(contentStr, section)
			if !found {
				continue
			}
			if !adrReqHasMeaningfulContent(body) {
				emptySections = append(emptySections, section)
			}
		}
		if len(emptySections) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"adr_req_has_content: %q has mandatory section(s) with only model content: %s — fill in or set rules.adr_req_has_content: off",
				path, strings.Join(emptySections, ", "),
			))
		}
	}

	return warnings, nil
}
