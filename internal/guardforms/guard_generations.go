// Package guardforms is a leaf package (no internal imports) that holds the
// single authoritative registry of every guard command generation ever emitted
// by trackfw (D12, ADR-2026-10-04 adendo 2026-10-23).
//
// Both internal/generators and internal/validator consume this registry.
// Generators iterate the legacy lists to migrate; validators iterate them to
// recognise equivalence-class members. A single list here means one place to
// update when a new generation is added, and one concordance test to catch the
// omission.
//
// Comparison semantics: every migration and every validator check uses exact
// equality on the full command string (never strings.Contains).
package guardforms

// ─── Current (canonical) forms ─────────────────────────────────────────────
//
// These are the exact strings emitted by current trackfw versions.
// (REQ-2026-10-20 / ADR-2026-10-04 D11 revised)

const (
	// CredentialCurrentPSPOSIX is the canonical credential guard command for the
	// POSIX/PS shell family (used by Claude, Codex, Gemini, Cursor, Windsurf, Copilot, Kiro).
	// D18 ML-2I (REQ-2026-11-13): six-segment preamble that survives inherited
	// $ErrorActionPreference='Stop', ReadOnly EAP, $WhatIfPreference=$true,
	// $ConfirmPreference='Low'/'Medium', and Set-StrictMode -Version Latest in PowerShell
	// — even without -NonInteractive — and produces zero extra stderr lines in POSIX shells.
	//
	// Segment order and rationale (each segment is safe in both runtimes):
	//   1. set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0
	//                      — PS: resets EAP to Continue with -Force (overrides ReadOnly),
	//                        disables WhatIf mode (-WhatIf:0, integer 0 = $false for switch
	//                        params, avoids $false variable reference which could be unset
	//                        under POSIX nounset before segment 3 runs), disables Confirm mode
	//                        (-Confirm:0). Must come FIRST so that segment 3 (set +eu) is not
	//                        suppressed by an active WhatIf preference.  POSIX: sets positional
	//                        params ($1=ErrorActionPreference, $2=Continue, …), exit 0 — no
	//                        option processing because the first arg does not start with - or +.
	//   2. set ConfirmPreference None -Force -WhatIf:0 -Confirm:0
	//                      — PS: resets ConfirmPreference to None so that subsequent Set-Variable
	//                        calls (segment 3: Set-Variable "+eu") do not open an interactive
	//                        confirmation prompt when $ConfirmPreference='Low' or 'Medium' is
	//                        inherited — without -NonInteractive, such a prompt drains stdin
	//                        and the guard receives 0 bytes of the JSON payload (fail-open).
	//                        -Force: overrides ReadOnly protection on $ConfirmPreference.
	//                        -WhatIf:0 / -Confirm:0: inherited from segment 1 order-of-effect.
	//                        POSIX: sets positional params ($1=ConfirmPreference, $2=None, …),
	//                        exit 0 — same POSIX mechanics as segment 1.
	//   3. set +eu         — POSIX: special builtin that disables errexit (+e) and nounset (+u).
	//                        Runs AFTER segments 1 and 2 so that WhatIf and ConfirmPreference
	//                        are already neutralised before Set-Variable "+eu" is evaluated.
	//                        PS: Set-Variable "+eu" (silent, no error under any state since
	//                        ConfirmPreference=None was set by segment 2).
	//   4. null=/dev/null  — POSIX: variable assignment, defines $null=/dev/null so subsequent
	//                        2>$null redirects are silenced.  PS: CommandNotFound (non-terminating,
	//                        since EAP=Continue was forced above) — stderr noise accepted on PS.
	//   5. Set-StrictMode -Off 2>$null
	//                      — PS: disables StrictMode; $null is an automatic PS variable (always
	//                        defined, safe even under inherited StrictMode) so the redirect never
	//                        throws.  POSIX: command-not-found, stderr redirected to $null
	//                        (=/dev/null from step 4) — zero extra POSIX stderr lines.
	//
	// After the preamble, all subsequent 2>$null redirects are safe because $null=/dev/null in
	// POSIX and $null is the auto null-stream in PS.
	// (REQ-2026-11-13 ML-2I, supersedes ML-2C form K which lacked the ConfirmPreference None
	// segment and allowed stdin drain under Confirm Low/Medium without -NonInteractive.
	// Form K was the first published preamble; form L is its successor.)
	CredentialCurrentPSPOSIX = `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE`

	// CredentialCurrentCmdExe is the canonical credential guard command for the
	// cmd.exe shell family (used by Amazon Q, Kiro on Windows).
	CredentialCurrentCmdExe = "trackfw guard credential || exit 2"

	// GitBranchCurrentPSPOSIX is the canonical git-branch guard command for the
	// POSIX/PS shell family.
	// D18 ML-2I (REQ-2026-11-13): six-segment preamble (see CredentialCurrentPSPOSIX).
	GitBranchCurrentPSPOSIX = `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE`

	// GitBranchCurrentCmdExe is the canonical git-branch guard command for the
	// cmd.exe shell family.
	GitBranchCurrentCmdExe = "trackfw guard git-branch || exit 2"

	// WriteScopeCurrentPSPOSIX is the canonical write-scope guard command for the
	// POSIX/PS shell family (used by Claude Code via settings.json PreToolUse).
	// Matcher: Write|Edit|MultiEdit|NotebookEdit (list exact, §Z of Wave 0 / ADR-2026-10-23 / E1 REQ-2026-11-24).
	// No cmd.exe form: Claude Code runs PreToolUse hooks under Git Bash or PowerShell
	// on Windows, never cmd.exe (see README "Windows"); claudeShellMatcher
	// (`Bash|PowerShell`) names the tool matchers, not the executing shell.
	// write-scope is wired only in the Write|Edit|MultiEdit|NotebookEdit envelope, which is
	// never executed by cmd.exe.
	// D18 ML-2I (REQ-2026-11-13): six-segment preamble (see CredentialCurrentPSPOSIX).
	WriteScopeCurrentPSPOSIX = `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard write-scope; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE`

	// WriteScopeMatcher is the exact list matcher for Claude Code write-scope and
	// credential guard hooks covering write tools.
	// E1/E2 (ADR-2026-11-24 Emenda 1): Write|Edit|MultiEdit|NotebookEdit replaces
	// Write|Edit (credential) and Write|Edit|NotebookEdit (write-scope).
	// List-exact, not regex (§Z Wave 0 / ADR-2026-10-23).
	// Single source of truth consumed by generators, validators and tests.
	WriteScopeMatcher = "Write|Edit|MultiEdit|NotebookEdit"
)

// ─── Global (--global) current forms ───────────────────────────────────────

const (
	// CredentialGlobalCurrentPSPOSIX is the canonical global credential guard command.
	// D18 ML-2I (REQ-2026-11-13): six-segment preamble (see CredentialCurrentPSPOSIX).
	CredentialGlobalCurrentPSPOSIX = `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard credential --global; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE`

	// CredentialGlobalCurrentCmdExe is the canonical global credential guard command for cmd.exe.
	CredentialGlobalCurrentCmdExe = "trackfw guard credential --global || exit 2"
)

// ─── Script-path legacy forms (family-independent) ─────────────────────────
//
// These are the paths that older trackfw versions wrote as the hook command
// before switching to inline subcommand invocations.

const (
	// LegacyBareCredGuard is the bare relative path used by all CLIs before any
	// env-var prefix was added.
	LegacyBareCredGuard = "scripts/trackfw-credential-guard.sh"

	// LegacyClaudeCredGuard is the CLAUDE_PROJECT_DIR-prefixed path.
	LegacyClaudeCredGuard = "$CLAUDE_PROJECT_DIR/scripts/trackfw-credential-guard.sh"

	// LegacyGeminiCredGuard is the GEMINI_PROJECT_DIR-prefixed path.
	LegacyGeminiCredGuard = `$GEMINI_PROJECT_DIR/scripts/trackfw-credential-guard.sh`

	// LegacyCodexCredGuard is the git-rev-parse path used by Codex.
	// Note: codexRoot = `"$(git rev-parse --show-toplevel)`.
	LegacyCodexCredGuard = `"$(git rev-parse --show-toplevel)/scripts/trackfw-credential-guard.sh"`

	// LegacyBareGitGuard is the bare relative path for the git-branch guard.
	LegacyBareGitGuard = "scripts/trackfw-git-branch-guard.sh"

	// LegacyBashGitGuard is the "bash <path>" form used by Windsurf.
	LegacyBashGitGuard = "bash scripts/trackfw-git-branch-guard.sh"

	// LegacyClaudeGitGuard is the CLAUDE_PROJECT_DIR-prefixed git-branch guard path.
	LegacyClaudeGitGuard = "$CLAUDE_PROJECT_DIR/scripts/trackfw-git-branch-guard.sh"

	// LegacyGeminiGitGuard is the GEMINI_PROJECT_DIR-prefixed git-branch guard path.
	LegacyGeminiGitGuard = `$GEMINI_PROJECT_DIR/scripts/trackfw-git-branch-guard.sh`

	// LegacyCodexGitGuard is the git-rev-parse path used by Codex for git-branch guard.
	LegacyCodexGitGuard = `"$(git rev-parse --show-toplevel)/scripts/trackfw-git-branch-guard.sh"`
)

// ─── Inline legacy forms — POSIX/PS family ─────────────────────────────────

const (
	// LegacyD2CredentialPSPOSIX is the D2 inline credential guard form (pre-ML-6B).
	LegacyD2CredentialPSPOSIX = "trackfw guard credential; exit $LASTEXITCODE"

	// LegacyD2CredentialGlobalPSPOSIX is the global variant of the D2 form.
	LegacyD2CredentialGlobalPSPOSIX = "trackfw guard credential --global; exit $LASTEXITCODE"

	// LegacyD11CredentialPSPOSIX is the D11 inline form (pre-ML-6C, without 4th PS trecho).
	LegacyD11CredentialPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); exit $LASTEXITCODE`

	// LegacyD11CredentialGlobalPSPOSIX is the global variant of D11.
	LegacyD11CredentialGlobalPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential --global; LASTEXITCODE=$((2*!!$?)); exit $LASTEXITCODE`

	// LegacyD11RevCredentialPSPOSIX is the D11 revised form (with 4th PS trecho but without
	// emulate prefix). Aborts under zsh due to EQUALS/NOMATCH expansion.
	LegacyD11RevCredentialPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyD11RevCredentialGlobalPSPOSIX is the global variant of D11 revised.
	LegacyD11RevCredentialGlobalPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential --global; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyWABashCredentialPSPOSIX is the workaround /bin/bash -c wrapper form.
	LegacyWABashCredentialPSPOSIX = `/bin/bash -c '$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE'`

	// LegacyWABashCredentialGlobalPSPOSIX is the global variant of the WABash form.
	LegacyWABashCredentialGlobalPSPOSIX = `/bin/bash -c '$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential --global; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE'`

	// LegacyD2GitBranchPSPOSIX is the D2 git-branch guard form.
	LegacyD2GitBranchPSPOSIX = "trackfw guard git-branch; exit $LASTEXITCODE"

	// LegacyD11GitBranchPSPOSIX is the D11 git-branch guard form (without 4th trecho).
	LegacyD11GitBranchPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); exit $LASTEXITCODE`

	// LegacyD11RevGitBranchPSPOSIX is the D11 revised git-branch guard form (without emulate).
	LegacyD11RevGitBranchPSPOSIX = `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyWABashGitBranchPSPOSIX is the workaround /bin/bash -c wrapper form for git-branch.
	LegacyWABashGitBranchPSPOSIX = `/bin/bash -c '$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE'`
)

// ─── Inline legacy forms — D18 (emulate prefix without set+eu) ─────────────
//
// These are the forms emitted before REQ-2026-11-13 / ADR D18 added the
// "set +eu 2>${null-/dev/null}; " prefix. They exit 127 under inherited
// errexit or nounset in POSIX shells. Exact-equality matching only (D12).

const (
	// LegacyD18CredentialPSPOSIX is the D18 legacy credential guard form
	// (the previous current form, without the set+eu prefix).
	LegacyD18CredentialPSPOSIX = `emulate -R sh 2>${null-/dev/null}; $LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyD18CredentialGlobalPSPOSIX is the D18 legacy global credential guard form.
	LegacyD18CredentialGlobalPSPOSIX = `emulate -R sh 2>${null-/dev/null}; $LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard credential --global; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyD18GitBranchPSPOSIX is the D18 legacy git-branch guard form.
	LegacyD18GitBranchPSPOSIX = `emulate -R sh 2>${null-/dev/null}; $LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`

	// LegacyD18WriteScopePSPOSIX is the D18 legacy write-scope guard form.
	LegacyD18WriteScopePSPOSIX = `emulate -R sh 2>${null-/dev/null}; $LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard write-scope; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE`
)

// ─── Inline legacy forms — cmd.exe family ──────────────────────────────────

const (
	// LegacyD2CredentialCmdExe is the D2 credential guard form for cmd.exe.
	// IMPORTANT: this is identical to a user typing `trackfw guard credential` manually,
	// so removal is a documented residual (R3 in Wave 0 §4). See AC5.
	LegacyD2CredentialCmdExe = "trackfw guard credential"

	// LegacyD2CredentialGlobalCmdExe is the global D2 form for cmd.exe.
	LegacyD2CredentialGlobalCmdExe = "trackfw guard credential --global"

	// LegacyD2GitBranchCmdExe is the D2 git-branch guard form for cmd.exe.
	LegacyD2GitBranchCmdExe = "trackfw guard git-branch"
)

// ─── Lists — the actual D12 registry ───────────────────────────────────────
//
// These slices contain ALL known legacy forms (never the current form).
// Consumers iterate these to migrate or recognise. Comparison is always exact.
//
// NOTE: the order within each slice is immaterial for correctness, but the
// path-based forms come first (longer strings, less likely to be substrings of
// something else) followed by the inline forms in chronological order.

// CredentialLegacyPSPOSIX is the complete list of all non-global POSIX/PS
// legacy forms for credential guard, in all known path and inline variants.
var CredentialLegacyPSPOSIX = []string{
	LegacyBareCredGuard,
	LegacyClaudeCredGuard,
	LegacyGeminiCredGuard,
	LegacyCodexCredGuard,
	LegacyD2CredentialPSPOSIX,
	LegacyD11CredentialPSPOSIX,
	LegacyD11RevCredentialPSPOSIX,
	LegacyWABashCredentialPSPOSIX,
	LegacyD18CredentialPSPOSIX,
}

// CredentialGlobalLegacyPSPOSIX is the complete list of all global POSIX/PS
// legacy forms for credential guard (--global variants).
var CredentialGlobalLegacyPSPOSIX = []string{
	LegacyD2CredentialGlobalPSPOSIX,
	LegacyD11CredentialGlobalPSPOSIX,
	LegacyD11RevCredentialGlobalPSPOSIX,
	LegacyWABashCredentialGlobalPSPOSIX,
	LegacyD18CredentialGlobalPSPOSIX,
}

// CredentialLegacyCmdExe is the complete list of all non-global cmd.exe
// legacy forms for credential guard.
var CredentialLegacyCmdExe = []string{
	LegacyD2CredentialCmdExe,
}

// GitBranchLegacyPSPOSIX is the complete list of all POSIX/PS legacy forms
// for git-branch guard.
var GitBranchLegacyPSPOSIX = []string{
	LegacyBareGitGuard,
	LegacyBashGitGuard,
	LegacyClaudeGitGuard,
	LegacyGeminiGitGuard,
	LegacyCodexGitGuard,
	LegacyD2GitBranchPSPOSIX,
	LegacyD11GitBranchPSPOSIX,
	LegacyD11RevGitBranchPSPOSIX,
	LegacyWABashGitBranchPSPOSIX,
	LegacyD18GitBranchPSPOSIX,
}

// GitBranchLegacyCmdExe is the complete list of all cmd.exe legacy forms
// for git-branch guard.
var GitBranchLegacyCmdExe = []string{
	LegacyD2GitBranchCmdExe,
}

// WriteScopeLegacyPSPOSIX is the complete list of all POSIX/PS legacy forms
// for the write-scope guard.
var WriteScopeLegacyPSPOSIX = []string{
	LegacyD18WriteScopePSPOSIX,
}

// CredentialScriptPathForms returns the subset of CredentialLegacyPSPOSIX that are
// path-based (family-independent). These are the forms the validator recognises via
// guardWiringScriptPathForms and are distinct from the inline family-dependent forms.
func CredentialScriptPathForms() []string {
	return []string{
		LegacyBareCredGuard,
		LegacyClaudeCredGuard,
		LegacyGeminiCredGuard,
		LegacyCodexCredGuard,
	}
}

// GitBranchScriptPathForms returns the path-based legacy git-branch guard forms.
func GitBranchScriptPathForms() []string {
	return []string{
		LegacyBareGitGuard,
		LegacyBashGitGuard,
		LegacyClaudeGitGuard,
		LegacyGeminiGitGuard,
		LegacyCodexGitGuard,
	}
}
