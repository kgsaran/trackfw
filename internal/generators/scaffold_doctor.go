package generators

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/kgsaran/trackfw/internal/integrations"
	"github.com/kgsaran/trackfw/internal/version"
)

// currentGOOS is set to runtime.GOOS at package init time.
// Tests that need to exercise the Windows platform guard override this variable:
//
//	generators.CurrentGOOS = "windows"
//	defer func() { generators.CurrentGOOS = runtime.GOOS }()
//
// It is exported (capital C) so test files in other packages can reach it;
// production code only reads it through checkMode below.
var CurrentGOOS = runtime.GOOS

// DiscoverGitHubActionsWorkflowPath is the canonical relative path of the CI workflow
// written by `trackfw discover --init` (InstallGates), distinct from
// GitHubActionsWorkflowPath (trackfw-gate.yml, written by init/update).
// ADR-2026-09-29 decides that the product delivers ONE governance workflow per project:
// when this file already exists, generateGitHubActionsWorkflow (scaffold.go) does NOT
// create trackfw-gate.yml (D2). A project that already has both keeps both until the
// consumer acts (D3), and both are kept up to date (addendum of 2026-12-30) — the
// doctor names that case via ML-1B.
const DiscoverGitHubActionsWorkflowPath = ".github/workflows/trackfw-validate.yml"

// BuildDiscoverGitHubActionsWorkflowContent returns the template content trackfw writes
// to DiscoverGitHubActionsWorkflowPath. It lives in the generators package (not in
// internal/discover) so that internal/discover can import it for writing — package
// internal/discover already imports internal/generators, and internal/generators must
// never import internal/discover (that would be circular).
//
// isProducer selects between two template variants (REQ-2026-09-17, AC1):
//
//   - isProducer=true (go.mod declares module github.com/kgsaran/trackfw): the workflow
//     compiles trackfw from the PR's own source. Using go install ...@vX here would
//     validate with the already-published binary — a PR that broke trackfw validate would
//     pass because the verifier never sees the change. Job-id governance-go-install is a
//     required_status_checks contract — renaming it leaves every PR pending forever.
//
//   - isProducer=false (consumer project): installs the pinned release via install.sh
//     from the exact release tag (ADR-2026-10-30: go install is not an installation
//     channel). TRACKFW_VERSION is set to internal/version.Version; the URL uses
//     ${TRACKFW_VERSION} so the shell expands it at CI runtime (P2 of Wave 0).
//     timeout-minutes: 10 matches the other consumer workflows (P3 of Wave 0).
//
// NOT version-independent (ADR-2026-08-28, REQ-2026-08-28 AC6/AC7): the consumer
// TRACKFW_VERSION block pins to internal/version.Version. Scaffold doctor calls this
// to compare disk content against the current template (AC10/AC11).
//
// Job id `governance-go-install` (ML-1A, ROADMAP-2026-09-01): the name no longer
// describes the install mechanism after ADR-2026-10-30 — it is kept because the id
// is a required_status_checks contract (D3 of ADR-2026-10-30). Do not rename.
// BuildDiscoverGitHubActionsWorkflowContent is the backward-compatible wrapper.
// It always returns the pull_request variant (ciTrigger = "pull_request").
// Production callers that have a Config with CITrigger must call
// BuildDiscoverGitHubActionsWorkflowContentWithTrigger instead.
func BuildDiscoverGitHubActionsWorkflowContent(isProducer bool) string {
	return BuildDiscoverGitHubActionsWorkflowContentWithTrigger(isProducer, "pull_request")
}

// BuildDiscoverGitHubActionsWorkflowContentWithTrigger is the parameterised builder.
// ciTrigger accepted values: "pull_request" | "" → PR template; "manual" → workflow_dispatch.
// The value of ciTrigger is NEVER interpolated into YAML (T2 mitigation): the switch
// selects between two pre-written fixed blocks. Callers must validate ciTrigger before
// calling — never call with an invalid value.
func BuildDiscoverGitHubActionsWorkflowContentWithTrigger(isProducer bool, ciTrigger string) string {
	base := buildDiscoverGitHubActionsWorkflowContentPR(isProducer)
	if ciTrigger == "manual" {
		// Replace the entire on: body (comment + push + pull_request) with workflow_dispatch.
		// Neither block contains the value of ciTrigger (T2 mitigation).
		return strings.Replace(base,
			"  # push on main only. With a combined trigger (push + pull_request), a branch\n"+
				"  # from the same repository fires BOTH events on the same commit and the gate\n"+
				"  # runs twice — measured in a real PR: 2 runs of the same job, same SHA.\n"+
				"  push:\n    branches: [main]\n  pull_request:\n",
			"  workflow_dispatch:\n",
			1)
	}
	return base
}

// buildDiscoverGitHubActionsWorkflowContentPR is the internal implementation for the
// pull_request variant of BuildDiscoverGitHubActionsWorkflowContent. Extracted so that
// BuildDiscoverGitHubActionsWorkflowContentWithTrigger can derive the manual variant
// from it without duplicating the template.
func buildDiscoverGitHubActionsWorkflowContentPR(isProducer bool) string {
	if isProducer {
		return `name: trackfw validate
on:
  # push on main only. With a combined trigger (push + pull_request), a branch
  # from the same repository fires BOTH events on the same commit and the gate
  # runs twice — measured in a real PR: 2 runs of the same job, same SHA.
  push:
    branches: [main]
  pull_request:
jobs:
  governance-go-install:
    runs-on: ubuntu-latest
    steps:
      # Producer template: compile from the PR's own source. Installing from the
      # published release would validate the already-published binary, so a PR that
      # broke trackfw validate would pass. Job-id governance-go-install is a
      # required_status_checks contract — do not rename.
      - uses: ` + actionRef("actions/checkout") + `

      - name: ML-1A (severity anchor) — fetch origin/main for trackfw validate
        # ROADMAP-2026-09-17-leniencia-sem-prazo, ML-1A.
        # See trackfw-gate.yml for full rationale. Same fetch step, same three-branch
        # discrimination (quality.yml:545-570 precedent). Always exits 0; trackfw validate
        # emits the fail-closed violation if origin/main is not available after fetch.
        run: |
          FETCH_EXIT=0
          git fetch --depth=1 --no-tags origin "+refs/heads/main:refs/remotes/origin/main" 2>&1 || FETCH_EXIT=$?
          if ! git rev-parse --verify origin/main > /dev/null 2>&1; then
            echo "::error::ML-1A (anchor): origin/main unavailable after fetch (fetch_exit=${FETCH_EXIT}) — trackfw validate will emit severity-anchor violation (fail closed)"
          elif [ -z "$(git ls-tree origin/main -- ./trackfw.yaml 2>/dev/null)" ]; then
            echo "::warning::ML-1A (anchor): trackfw.yaml absent in origin/main — rule severity resolved from disk only (expected for a PR that adds the file for the first time)"
          else
            echo "ML-1A (anchor): origin/main:./trackfw.yaml present — severity anchor active"
          fi

      - uses: ` + actionRef("actions/setup-go") + `
        with:
          go-version-file: go.mod
      - run: go build -o /usr/local/bin/trackfw ./cmd/trackfw
      - run: trackfw validate
`
	}
	return `name: trackfw validate
on:
  # push on main only. With a combined trigger (push + pull_request), a branch
  # from the same repository fires BOTH events on the same commit and the gate
  # runs twice — measured in a real PR: 2 runs of the same job, same SHA.
  push:
    branches: [main]
  pull_request:
jobs:
  governance-go-install:
    # Job id governance-go-install is a required_status_checks contract (ADR-2026-10-30 D3);
    # the id no longer describes the install mechanism. Do not rename.
    runs-on: ubuntu-latest
    timeout-minutes: 10
    env:
      TRACKFW_VERSION: "` + version.Version + `"
    steps:
      - uses: ` + actionRef("actions/checkout") + `

      - name: Install trackfw
        run: curl -sSfL "https://github.com/kgsaran/trackfw/releases/download/v${TRACKFW_VERSION}/install.sh" | sh

      - run: trackfw validate
`
}

// IsProducerGoMod reports whether the go.mod at projectRoot declares this module
// (module github.com/kgsaran/trackfw). The check is line-wise and trims whitespace
// to handle CRLF checkouts on Windows — bytes.Contains with a trailing "\n" gives a
// false negative on CRLF line endings, which would misclassify the producer repo as
// a consumer on Windows-only and produce flaky CI. The "module " prefix is preserved
// to exclude require/replace lines that could also name this module.
func IsProducerGoMod(projectRoot string) bool {
	data, err := os.ReadFile(filepath.Join(projectRoot, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "module github.com/kgsaran/trackfw" {
			return true
		}
	}
	return false
}

// pythonValidateScriptForm is the byte-exact content Python's `trackfw init` and
// `trackfw update` (validate-script target) write to scripts/trackfw-validate.sh.
// It is accepted by the set-membership check in checkValidateScriptArtifact so that
// a project initialized by the Python runtime does not produce a false-positive
// scaffold-divergent finding in the Go doctor.
//
// Why a named constant here (not in scaffold.go): this string is only consumed by
// the doctor's membership check, not by any generator; co-locating it with the
// check avoids confusion about which form Go's generator emits.
//
// Scope of the exception: ONLY scripts/trackfw-validate.sh uses set-membership.
// All other scaffold artifacts are compared against the single template the local
// runtime would generate (exact bytes). See docs/cli-parity.md,
// "validate.sh — pertencimento a conjunto (set-membership, escopado)".
const pythonValidateScriptForm = "#!/usr/bin/env bash\nset -euo pipefail\ntrackfw validate\n"

// execBitPresent reports whether the file at path has the owner-execute bit set
// (stat.Mode & 0o100 != 0). Returns false on any stat error.
//
// The check uses the bit mask rather than equality to 0755 so that umask-narrowed
// modes like 0750 or 0700 are also accepted — AC10 of REQ-2026-08-28.
func execBitPresent(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode()&0o100 != 0
}

// RunScaffoldDoctor compares scaffold artifacts on disk against the templates the
// currently installed binary would generate (given the project's own trackfw.yaml),
// and returns findings for any artifact that is divergent or missing.
//
// Design decisions (ADR-2026-08-27, REQ-2026-08-27):
//
//   - Property by path, not by manifest (AC3): scaffold artifacts are identified by
//     well-known namespace paths (.claude/commands/trackfw/, scripts/trackfw-*.sh,
//     .github/workflows/trackfw-gate.yml). No manifest entry is written or read.
//
//   - Sibling classifier (AC15): scaffold artifacts are never in the manifest, so
//     routing them through ClassifyDoctor would produce a meaningless Claim and a wrong
//     remedy. The finding kinds DoctorScaffoldDivergent / DoctorScaffoldMissing carry a
//     zero Claim and a trackfw-update remedy, distinct from the catalog-based kinds.
//
//   - Config-rendered templates (AC12): scripts/trackfw-validate.sh content varies with
//     cfg.Backend/cfg.Frontend — the template is rendered from the project's own
//     trackfw.yaml, not from a hardcoded default. Any project with backend: go would be a
//     false positive otherwise.
//
//   - validate.sh set-membership (architect decision 2026-08-27): scripts/trackfw-validate.sh
//     is accepted when it matches ANY known runtime's template (Go/Node form rendered from
//     the project's cfg, OR Python's fixed form). This is the only artifact with this
//     exception — the byte-divergence between runtimes is pre-existing, intentional, and
//     documented. A file that matches NO known form is still accused. See
//     checkValidateScriptArtifact and docs/cli-parity.md.
//
//   - Eligibility for missing (AC14): slash commands are only checked when
//     .claude/commands/trackfw/ already exists. Its absence signals a project initialized
//     via `trackfw discover --init` (which legitimately omits slash commands) — reporting
//     9 missing files would be false positives for that initializer.
//
//   - Conditional artifacts (AC13): CI workflow is only checked when cfg.CI declares it.
//     Absence of an unconfigured artifact is never a finding.
//
//   - Neutral blame message (AC16): no scaffold artifact carries a version stamp, so the
//     binary cannot determine whether it or the project is stale. The remedy and message
//     name the installed binary version but instruct the user to verify the direction.
//
//   - Guards are included (additive coverage): credential-guard and git-branch-guard are
//     covered here in addition to the two `validate` rules that already check them.
//     Neither service is exclusively owned by the other surface — this is complementary.
//
//   - Hook files (husky/lefthook) are excluded per the declared residual in
//     docs/seguranca/2026-08-27-modelo-de-ameaca-da-cobertura-de-scaffold.md §Residual-3.
//
//   - Execute-bit checking (REQ-2026-08-28, AC2–AC5, AC10, AC11):
//     The five scripts that the generator writes with mode 0755 are additionally checked
//     for the owner-execute bit. The check uses mode & 0o100 != 0 (not == 0755) so that
//     umask-narrowed modes (0750, 0700) are accepted. Non-executable artifacts (slash
//     commands, CI workflows) carry execBit=false and are never mode-checked (AC11/AC4).
//     Content divergence takes precedence: if content is wrong, scaffold-divergent is
//     emitted regardless of mode (at most one finding per artifact). Content correct +
//     bit missing → scaffold-wrong-mode (AC3 distinct state). On Windows (CurrentGOOS ==
//     "windows") the execute bit is not representable on NTFS, so the mode check is
//     suppressed entirely — AC5. Python's os.chmod is unconditional and already produces
//     0755 even on existing files; Go and Node added os.Chmod/fs.chmodSync after the
//     WriteFile/writeFileSync call to match Python's behavior on existing files (AC9).
//
// AC15 note: the blocker cited in the roadmap ("ClassifyDoctor has no case for
// !Registered && StateModified") is false for all three CLIs. Go received the fix in
// ML-2C (see doctor.go line 118-124); Node.js and Python have equivalent branches. This
// function provides scaffold coverage via a separate path — not by adding a case to
// ClassifyDoctor, which would produce wrong remedies and a meaningless Claim.
func RunScaffoldDoctor(projectRoot string) ([]integrations.DoctorFinding, error) {
	// Eligibility: trackfw.yaml must exist. Without it there is no evidence this is a
	// trackfw project, so return empty findings rather than flooding a non-trackfw repo.
	if _, err := os.Stat(filepath.Join(projectRoot, "trackfw.yaml")); err != nil {
		return []integrations.DoctorFinding{}, nil
	}

	// Load config from the project's trackfw.yaml to render cfg-dependent templates
	// (AC12). config.Load() reads relative to cwd — chdir like Update() does.
	orig, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("scaffold doctor: getwd: %w", err)
	}
	if err := os.Chdir(projectRoot); err != nil {
		return nil, fmt.Errorf("scaffold doctor: chdir %s: %w", projectRoot, err)
	}
	defer os.Chdir(orig) //nolint:errcheck

	cfg := loadUpdateConfig()

	findings := []integrations.DoctorFinding{}

	// --- Scripts (always in scope when trackfw.yaml is present) ---
	//
	// All five scripts are written by trackfw init and trackfw update unconditionally.
	// trackfw discover --init also writes them (InstallGates), so their presence is
	// expected in any trackfw-managed project.
	//
	// scripts/trackfw-validate.sh is handled separately via checkValidateScriptArtifact
	// (set-membership against all known runtime forms). The four remaining scripts use
	// single-template equality via checkScaffoldArtifact.
	//
	// All five scripts have execBit=true: the generator writes them with mode 0755 and
	// they must remain executable. Non-executable artifacts (slash commands, CI workflows)
	// pass execBit=false and are never accused of a missing execute bit (AC4/AC11).
	if f := checkValidateScriptArtifact(filepath.Join(projectRoot, "scripts/trackfw-validate.sh"), "scripts/trackfw-validate.sh", cfg); f != nil {
		findings = append(findings, *f)
	}
	staticScripts := []struct {
		relPath string
		content []byte
		execBit bool
	}{
		{"scripts/trackfw-attention-signal.sh", []byte(attentionSignalScript), true},
		{"scripts/trackfw-attention-cleanup.sh", []byte(attentionCleanupScript), true},
		{"scripts/trackfw-credential-guard.sh", []byte(credentialGuardScript), true},
		{"scripts/trackfw-git-branch-guard.sh", []byte(gitBranchGuardScript), true},
	}
	for _, s := range staticScripts {
		path := filepath.Join(projectRoot, s.relPath)
		f := checkScaffoldArtifact(path, s.relPath, s.content, true, s.execBit)
		if f != nil {
			findings = append(findings, *f)
		}
	}

	// --- Slash commands (AC14: only when the directory already exists) ---
	//
	// The directory's presence is the eligibility signal: a project initialized via
	// `trackfw discover --init` (which does NOT write slash commands) will not have this
	// directory, so we report no missing commands. A project initialized via `trackfw
	// init` or `trackfw update` will have it, and any absent file inside is a finding.
	//
	// Slash commands are markdown files written with mode 0644 — execBit=false (AC11).
	claudeDir := filepath.Join(projectRoot, ClaudeCommandsDirPath)
	if _, err := os.Stat(claudeDir); err == nil {
		for filename, content := range claudeCommandsContent() {
			relPath := ClaudeCommandsDirPath + "/" + filename
			path := filepath.Join(projectRoot, relPath)
			f := checkScaffoldArtifact(path, relPath, []byte(content), true, false)
			if f != nil {
				findings = append(findings, *f)
			}
		}
	}

	// --- CI workflow (AC13: conditional on ci: in trackfw.yaml) ---
	//
	// CI workflow YAML files are written with mode 0644 — execBit=false (AC11).
	// AC4: when ci_trigger has an invalid value, skip the byte-exact comparison —
	// there is no valid template to compare against. The validate rule ci_trigger_invalid
	// reports the violation; the doctor's job is to detect drift, not to duplicate config
	// errors.
	if !cfg.CITriggerInvalid {
		switch cfg.CI {
		case "github-actions":
			relPath := GitHubActionsWorkflowPath
			path := filepath.Join(projectRoot, relPath)
			f := checkScaffoldArtifact(path, relPath, []byte(buildGitHubActionsWorkflowContentWithTrigger(IsProducerGoMod(projectRoot), cfg.CITrigger)), true, false)
			if f != nil {
				// D4 (ADR-2026-09-29): suppress scaffold-missing for trackfw-gate.yml when
				// trackfw-validate.yml is already present as a regular file. The generator
				// (generateGitHubActionsWorkflow, scaffold.go) does not create gate.yml in
				// that case (D2), so absence of gate.yml is expected — not a finding.
				// A stale gate.yml (scaffold-divergent) is never suppressed: the file exists
				// and must be kept current for the project's branch-protection contract.
				// discoverWorkflowPresent uses os.Lstat, so a symlink is NOT treated as
				// present and the finding is kept — consistent with the write-side predicate.
				if f.FindingKind == integrations.DoctorScaffoldMissing && discoverWorkflowPresent(projectRoot) {
					break
				}
				findings = append(findings, *f)
			}
		case "gitlab-ci":
			relPath := GitLabCIWorkflowPath
			path := filepath.Join(projectRoot, relPath)
			f := checkScaffoldArtifact(path, relPath, []byte(buildGitLabCIWorkflowContent(cfg)), true, false)
			if f != nil {
				findings = append(findings, *f)
			}
		}
	}

	// D3 (ADR-2026-09-29): when BOTH gate.yml and validate.yml are present as regular
	// files, emit a migration advisory. gate.yml is canonical (D1); validate.yml is
	// redundant and may be removed — but only after the consumer verifies that
	// governance-go-install (the job id of validate.yml) is NOT in their repository's
	// required_status_checks. The product cannot verify this from the repository alone,
	// which is why D3 never removes automatically (alternative A, ADR-2026-09-29).
	// os.Lstat is used for gate.yml, consistent with discoverWorkflowPresent which also
	// uses Lstat for validate.yml: a symlink is treated as absent on both sides.
	//
	// 🔴 OUTSIDE the `switch cfg.CI` block (#484). This advisory used to live inside
	// `case "github-actions":`, so a project with BOTH workflows on disk and no `ci:` key
	// in trackfw.yaml never received it — and that is precisely the consumer fork, where
	// the files arrive by MERGE rather than by `init`. Measured with three arms, same two
	// files on disk, only the `ci:` line changing:
	//
	//	no `ci:`, both files        -> no advisory   (the blind spot)
	//	`ci: github-actions`, both  -> advisory
	//	`ci: github-actions`, gate only -> no advisory   (control: it does not fire blindly)
	//
	// The reasoning was already written one block below, for validate.yml: InstallGates
	// decides on its own DiscoveryResult.CISystem signal, "a project can have discover's
	// workflow without cfg.CI ever being set". Of the three sites involved, the reporting
	// one was the only one still tied to `ci:`; the two writing sites never agreed on it.
	// Presence-on-disk is therefore the right condition here too, and both predicates
	// (gate and validate) already existed — only the placement changes.
	gateInfo, gateErr := os.Lstat(filepath.Join(projectRoot, GitHubActionsWorkflowPath))
	gatePresent := gateErr == nil && gateInfo.Mode()&os.ModeSymlink == 0
	if gatePresent && discoverWorkflowPresent(projectRoot) {
		validateRelPath := DiscoverGitHubActionsWorkflowPath
		remedy := fmt.Sprintf(
			"%s (job: governance-install-script) and %s (job: governance-go-install) both run `trackfw validate` — %s is canonical (ADR-2026-09-29 D1). "+
				"Before removing %s, verify that governance-go-install is NOT in your repository's required_status_checks: "+
				"the product cannot check this for you. If it is not a required check, remove %s manually.",
			GitHubActionsWorkflowPath, validateRelPath,
			GitHubActionsWorkflowPath,
			validateRelPath,
			validateRelPath,
		)
		// Without `ci: github-actions`, update refreshes only validate.yml, so the
		// advice above would remove the one workflow that is still maintained
		// (ADR-2026-09-29, addendum of 2026-12-30).
		if cfg.CI != "github-actions" {
			remedy = fmt.Sprintf(
				"%s (job: governance-install-script) and %s (job: governance-go-install) both run `trackfw validate`. "+
					"Without `ci: github-actions` in trackfw.yaml, `trackfw update` updates only %s. "+
					"Either declare `ci: github-actions` so that %s is managed too, or remove %s. "+
					"Before removing any of them, verify that its job is NOT in your repository's required_status_checks: "+
					"the product cannot check this for you.",
				GitHubActionsWorkflowPath, validateRelPath,
				validateRelPath,
				GitHubActionsWorkflowPath, GitHubActionsWorkflowPath,
			)
		}
		findings = append(findings, integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldWorkflowDuplicated,
			Destination: validateRelPath,
			Remedy:      remedy,
		})
	}

	// --- Discover CI workflow (second, independent install mechanism) ---
	//
	// trackfw-validate.yml (written by `trackfw discover --init`, InstallGates) is a
	// separate artifact from trackfw-gate.yml above. Only checked when the file is
	// already present (presence-on-disk condition), because InstallGates decides on its
	// own DiscoveryResult.CISystem signal, not on trackfw.yaml's `ci:` key — a project
	// can have discover's workflow without cfg.CI ever being set.
	// ADR-2026-09-29 D3: a project with both workflows keeps both; ML-1B handles that case.
	// ML-1D: os.Lstat + ModeSymlink check, consistent with discoverWorkflowPresent and the
	// D3 gatePresent check above. A symlink at validate.yml is NOT checked — os.Stat would
	// follow it, compare the target's content against the template, and emit scaffold-divergent
	// whose remedy (trackfw update) is inoperant because update refuses to write through a
	// symlink. Achado verdadeiro na forma, inútil no conteúdo — skipped.
	// AC4: same guard as above — skip comparison when ci_trigger is invalid.
	discoverWorkflowPath := filepath.Join(projectRoot, DiscoverGitHubActionsWorkflowPath)
	if !cfg.CITriggerInvalid {
		if dInfo, err := os.Lstat(discoverWorkflowPath); err == nil && dInfo.Mode()&os.ModeSymlink == 0 {
			f := checkScaffoldArtifact(discoverWorkflowPath, DiscoverGitHubActionsWorkflowPath, []byte(BuildDiscoverGitHubActionsWorkflowContentWithTrigger(IsProducerGoMod(projectRoot), cfg.CITrigger)), true, false)
			if f != nil {
				findings = append(findings, *f)
			}
		}
	}

	// Deterministic output (AC7): sort by destination so the three CLIs are byte-identical
	// when diffed (scripts/check-doctor-parity.sh extension required — ML-2A).
	sort.Slice(findings, func(i, j int) bool {
		return findings[i].Destination < findings[j].Destination
	})

	return findings, nil
}

// checkValidateScriptArtifact checks scripts/trackfw-validate.sh using set-membership:
// the file is accepted if its content matches ANY known runtime's template —
// either the Go/Node form (cfg-rendered from the project's trackfw.yaml) or
// Python's fixed form (pythonValidateScriptForm). All other scaffold artifacts use
// single-template equality via checkScaffoldArtifact.
//
// Why set-membership here: the three runtimes intentionally emit different bytes for
// this file (Go/Node: shebang #!/usr/bin/env sh + cfg-dependent build steps; Python:
// simple #!/usr/bin/env bash form). The divergence is pre-existing and documented.
// A file that matches NONE of the known forms is still accused (AC3 preserved).
//
// Execute-bit check (REQ-2026-08-28 AC2/AC3/AC10): after content membership passes,
// the execute bit is checked (unless CurrentGOOS == "windows" — AC5). Content
// divergence takes precedence over mode: a content-divergent file always produces
// scaffold-divergent, never scaffold-wrong-mode (at most one finding per artifact).
func checkValidateScriptArtifact(path, relPath string, cfg Config) *integrations.DoctorFinding {
	actual, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldMissing,
			Destination: relPath,
			Remedy:      scaffoldRemedy("restore", relPath),
		}
		return &f
	}
	if err != nil {
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldDivergent,
			Destination: relPath,
			Remedy:      scaffoldRemedy("resync", relPath),
		}
		return &f
	}
	goNodeForm := []byte(buildValidateScript(cfg))
	pythonForm := []byte(pythonValidateScriptForm)
	if !bytes.Equal(actual, goNodeForm) && !bytes.Equal(actual, pythonForm) {
		// Content diverges — scaffold-divergent takes precedence over any mode issue.
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldDivergent,
			Destination: relPath,
			Remedy:      scaffoldRemedy("resync", relPath),
		}
		return &f
	}
	// Content is accepted. Now check the execute bit (AC2/AC3).
	// Suppressed on Windows where the bit is not representable (AC5).
	if CurrentGOOS != "windows" && !execBitPresent(path) {
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldWrongMode,
			Destination: relPath,
			Remedy:      scaffoldWrongModeRemedy(relPath),
		}
		return &f
	}
	return nil
}

// checkScaffoldArtifact compares the on-disk content at path against expected.
// Returns a finding if the file is divergent or (when reportMissing=true) absent.
// relPath is used as Destination in the finding (relative to project root, human-readable).
//
// execBit controls whether the owner-execute bit is checked after content passes.
//   - true: the generator writes this artifact with mode 0755; bit absence produces
//     DoctorScaffoldWrongMode (AC2/AC3). Content divergence always takes precedence.
//     Suppressed when CurrentGOOS == "windows" (AC5).
//   - false: artifact is expected 0644 (slash commands, CI workflows); never accused
//     of a missing execute bit (AC4/AC11).
func checkScaffoldArtifact(path, relPath string, expected []byte, reportMissing bool, execBit bool) *integrations.DoctorFinding {
	actual, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if !reportMissing {
			return nil
		}
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldMissing,
			Destination: relPath,
			Remedy:      scaffoldRemedy("restore", relPath),
		}
		return &f
	}
	if err != nil {
		// Unreadable artifact: treat as divergent so the user is informed.
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldDivergent,
			Destination: relPath,
			Remedy:      scaffoldRemedy("resync", relPath),
		}
		return &f
	}
	if !bytes.Equal(actual, expected) {
		// Content diverges — takes precedence over any mode issue (at most one finding
		// per artifact; update fixes both content and mode anyway).
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldDivergent,
			Destination: relPath,
			Remedy:      scaffoldRemedy("resync", relPath),
		}
		return &f
	}
	// Content matches. Check the execute bit when required (AC2/AC3).
	// Suppressed on Windows where the bit is not representable (AC5).
	if execBit && CurrentGOOS != "windows" && !execBitPresent(path) {
		f := integrations.DoctorFinding{
			FindingKind: integrations.DoctorScaffoldWrongMode,
			Destination: relPath,
			Remedy:      scaffoldWrongModeRemedy(relPath),
		}
		return &f
	}
	return nil
}

// scaffoldRemedy returns a ready-to-copy remedy command for a scaffold finding.
// The message is neutral about blame direction (AC16): the binary version is stated,
// but the user is told to check whether the binary or the project needs updating.
func scaffoldRemedy(action, relPath string) string {
	return fmt.Sprintf(
		"trackfw update   # %s %s: content differs from the template trackfw v%s generates; if this project was initialized with a newer binary, update the binary instead",
		action, relPath, version.Version,
	)
}

// scaffoldWrongModeRemedy returns a remedy command for the scaffold-wrong-mode finding.
// The message explicitly names the missing execute bit to distinguish it from content
// divergence (AC3 of REQ-2026-08-28). The message is runtime-neutral (no Go/Node/Python
// function names) so the parity check can diff Go, Node, and Python outputs byte-for-byte
// on this kind — same constraint as scaffoldRemedy.
func scaffoldWrongModeRemedy(relPath string) string {
	return fmt.Sprintf(
		"trackfw update   # restore execute bit on %s: content is correct but the owner-execute bit is missing (mode 0755 required); trackfw update now restores the mode unconditionally on existing files",
		relPath,
	)
}
