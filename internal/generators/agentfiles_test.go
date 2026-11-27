package generators

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func helperWriteJSON(t *testing.T, path string, data map[string]interface{}) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdirAll: %v", err)
	}
	b, _ := json.MarshalIndent(data, "", "  ")
	if err := os.WriteFile(path, append(b, '\n'), 0644); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
}

func helperReadJSON(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("readFile %s: %v", path, err)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	return out
}

func helperHasClaudeHook(data map[string]interface{}, event, matcher, command string) bool {
	hooks, _ := data["hooks"].(map[string]interface{})
	if hooks == nil {
		return false
	}
	arr, _ := hooks[event].([]interface{})
	for _, item := range arr {
		obj, ok := item.(map[string]interface{})
		if !ok || obj["matcher"] != matcher {
			continue
		}
		innerHooks, _ := obj["hooks"].([]interface{})
		for _, h := range innerHooks {
			hObj, ok := h.(map[string]interface{})
			if ok && hObj["command"] == command {
				return true
			}
		}
	}
	return false
}

// helperCountClaudeHook counts how many times command appears across all inner hook
// entries of every envelope with the given matcher in the given event array.
// Use this instead of helperHasClaudeHook when the invariant is "exactly N", not
// just "present".
func helperCountClaudeHook(data map[string]interface{}, event, matcher, command string) int {
	hooks, _ := data["hooks"].(map[string]interface{})
	if hooks == nil {
		return 0
	}
	arr, _ := hooks[event].([]interface{})
	count := 0
	for _, item := range arr {
		obj, ok := item.(map[string]interface{})
		if !ok || obj["matcher"] != matcher {
			continue
		}
		innerHooks, _ := obj["hooks"].([]interface{})
		for _, h := range innerHooks {
			hObj, ok := h.(map[string]interface{})
			if ok && hObj["command"] == command {
				count++
			}
		}
	}
	return count
}

// --- Claude ---

func TestInjectClaudeHooks_Create(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override
	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	if !helperHasClaudeHook(data, "PreToolUse", "AskUserQuestion", attentionSignalCmd) {
		t.Error("PreToolUse[AskUserQuestion] → signal.sh missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", "AskUserQuestion", attentionCleanupCmd) {
		t.Error("PostToolUse[AskUserQuestion] → cleanup.sh missing")
	}
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Bash] → credential-guard missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse[Bash] → credential-guard missing")
	}
}

func TestInjectClaudeHooks_MergeAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override

	existing := map[string]interface{}{
		"permissions": map[string]interface{}{"defaultMode": "default"},
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/other.sh"}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), existing)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("first InjectClaudeHooks failed: %v", err)
	}
	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("second InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	if !helperHasClaudeHook(data, "PreToolUse", "Bash", "scripts/other.sh") {
		t.Error("existing Bash hook lost during merge")
	}
	if !helperHasClaudeHook(data, "PreToolUse", "AskUserQuestion", attentionSignalCmd) {
		t.Error("PreToolUse signal hook missing")
	}
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse credential-guard hook missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", "AskUserQuestion", attentionCleanupCmd) {
		t.Error("PostToolUse cleanup hook missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse credential-guard hook missing")
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	pr, _ := hooks["PreToolUse"].([]interface{})
	// ML-5A / E1/E2 (REQ-2026-11-24): a pre-existing "Bash" matcher entry (third-party hook)
	// stays under its original "Bash" key; guard hooks go under "Bash|PowerShell" in a
	// separate entry: 5 PreToolUse entries total:
	// -- {Bash: [other.sh]}, {Bash|PowerShell: [credential-guard, git-branch-guard]},
	// {AskUserQuestion: [signal.sh]}, {Read: [credential-guard.sh]},
	// {Write|Edit|MultiEdit|NotebookEdit: [credential-guard, write-scope-guard]} (E1/E2).
	if len(pr) != 5 {
		t.Errorf("expected 5 PreToolUse entries (Bash=other, Bash|PowerShell=guards, AskUserQuestion, Read, Write|Edit|MultiEdit|NotebookEdit=cred+write-scope), got %d", len(pr))
	}
	if !helperHasClaudeHook(data, "PreToolUse", writeScopeMatcher, guardWriteScopeCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit|MultiEdit|NotebookEdit] → write-scope guard missing (ML-3A/E1)")
	}
	post, _ := hooks["PostToolUse"].([]interface{})
	// PostToolUse: 4 entries — {Bash|PowerShell: [credential-guard]},
	// {AskUserQuestion: [cleanup.sh]}, {Read: [credential-guard]},
	// {Write|Edit|MultiEdit|NotebookEdit: [credential-guard]} (E2 / REQ-2026-11-24)
	if len(post) != 4 {
		t.Errorf("expected 4 PostToolUse entries, got %d", len(post))
	}
}

// TestInjectClaudeHooks_MigratesLegacyRelativeCredentialGuardCommand cobre o bug reportado em
// produção (2026-08-09, projeto CMDB): o comando do credential-guard era um caminho relativo puro
// ("scripts/trackfw-credential-guard.sh"), que o Claude Code resolve contra o cwd *dinâmico* do
// hook (rastreia `cd`s feitos pelo agente durante a sessão), não a raiz do projeto -- qualquer
// chamada Bash/Read/Write/Edit depois de um `cd` para um subdiretório falhava com "No such file or
// directory". Este teste confirma que re-rodar InjectClaudeHooks sobre um settings.json já escrito
// por uma versão antiga REESCREVE o comando legado para a forma fixa
// ($CLAUDE_PROJECT_DIR/scripts/trackfw-credential-guard.sh) em vez de só acrescentar um segundo
// hook ao lado do quebrado.
func TestInjectClaudeHooks_MigratesLegacyRelativeCredentialGuardCommand(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override

	legacy := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/trackfw-credential-guard.sh"}},
				},
				map[string]interface{}{
					"matcher": "Read",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/trackfw-credential-guard.sh"}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/trackfw-credential-guard.sh"}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), legacy)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	hooks, _ := data["hooks"].(map[string]interface{})

	if helperHasClaudeHook(data, "PreToolUse", "Bash", "scripts/trackfw-credential-guard.sh") {
		t.Error("stale relative-path PreToolUse[Bash] entry survived the upgrade -- should have been rewritten, not left in place")
	}
	if helperHasClaudeHook(data, "PreToolUse", "Read", "scripts/trackfw-credential-guard.sh") {
		t.Error("stale relative-path PreToolUse[Read] entry survived the upgrade")
	}
	if helperHasClaudeHook(data, "PostToolUse", "Write|Edit", "scripts/trackfw-credential-guard.sh") {
		t.Error("stale relative-path PostToolUse[Write|Edit] entry survived the upgrade")
	}
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Bash] was not upgraded to the inline trackfw guard credential command")
	}
	if !helperHasClaudeHook(data, "PreToolUse", "Read", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Read] was not upgraded to the inline trackfw guard credential command")
	}
	if !helperHasClaudeHook(data, "PostToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse[Write|Edit|MultiEdit|NotebookEdit] was not upgraded to the inline trackfw guard credential command")
	}

	// No duplicate hooks left behind inside the migrated matcher entries: exactly
	// one credential-guard command per matcher after the rewrite, not two (old +
	// new side by side). PreToolUse[Bash|PowerShell] (ML-5A) carries both the
	// credential-guard and the git-branch-guard commands, so its expected count is 2.
	pre, _ := hooks["PreToolUse"].([]interface{})
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		innerHooks, _ := obj["hooks"].([]interface{})
		switch obj["matcher"] {
		case claudeShellMatcher:
			if len(innerHooks) != 2 {
				t.Errorf("PreToolUse[%s] expected exactly 2 hooks (credential-guard + git-branch-guard) after migration, got %d", claudeShellMatcher, len(innerHooks))
			}
		case "Read":
			if len(innerHooks) != 1 {
				t.Errorf("PreToolUse[Read] expected exactly 1 hook after migration, got %d", len(innerHooks))
			}
		}
	}
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardGitBranchCmdPSPOSIX) {
		t.Errorf("PreToolUse[%s] missing the git-branch-guard command", claudeShellMatcher)
	}
}

// TestInjectClaudeHooks_MigratesLegacyRelativeAttentionSignalCleanupCommand cobre o ROADMAP-2026-08-11
// ML-2A: assim como o credential-guard (ML anterior, teste acima), a checagem invoca o injector real
// contra um fixture com a string relativa antiga e assevera que a entrada é reescrita in-place --
// não duplicada -- para $CLAUDE_PROJECT_DIR/scripts/trackfw-attention-{signal,cleanup}.sh.
func TestInjectClaudeHooks_MigratesLegacyRelativeAttentionSignalCleanupCommand(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override

	legacy := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "AskUserQuestion",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/trackfw-attention-signal.sh"}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "AskUserQuestion",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/trackfw-attention-cleanup.sh"}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), legacy)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	hooks, _ := data["hooks"].(map[string]interface{})

	if helperHasClaudeHook(data, "PreToolUse", "AskUserQuestion", "scripts/trackfw-attention-signal.sh") {
		t.Error("stale relative-path PreToolUse[AskUserQuestion] signal entry survived the upgrade -- should have been rewritten, not left in place")
	}
	if helperHasClaudeHook(data, "PostToolUse", "AskUserQuestion", "scripts/trackfw-attention-cleanup.sh") {
		t.Error("stale relative-path PostToolUse[AskUserQuestion] cleanup entry survived the upgrade")
	}
	if !helperHasClaudeHook(data, "PreToolUse", "AskUserQuestion", attentionSignalCmd) {
		t.Error("PreToolUse[AskUserQuestion] was not upgraded to the $CLAUDE_PROJECT_DIR-prefixed signal command")
	}
	if !helperHasClaudeHook(data, "PostToolUse", "AskUserQuestion", attentionCleanupCmd) {
		t.Error("PostToolUse[AskUserQuestion] was not upgraded to the $CLAUDE_PROJECT_DIR-prefixed cleanup command")
	}

	// No duplicate hooks left behind inside the migrated matcher entries: exactly one command per
	// matcher after the rewrite, not two (old + new side by side).
	pre, _ := hooks["PreToolUse"].([]interface{})
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		if obj["matcher"] != "AskUserQuestion" {
			continue
		}
		innerHooks, _ := obj["hooks"].([]interface{})
		if len(innerHooks) != 1 {
			t.Errorf("PreToolUse[AskUserQuestion] expected exactly 1 hook after migration, got %d", len(innerHooks))
		}
	}
	post, _ := hooks["PostToolUse"].([]interface{})
	for _, item := range post {
		obj, _ := item.(map[string]interface{})
		if obj["matcher"] != "AskUserQuestion" {
			continue
		}
		innerHooks, _ := obj["hooks"].([]interface{})
		if len(innerHooks) != 1 {
			t.Errorf("PostToolUse[AskUserQuestion] expected exactly 1 hook after migration, got %d", len(innerHooks))
		}
	}
}

// TestInjectClaudeHooks_ReadWriteEditMatchersRegisteredForCredentialGuard cobre o cenário (b) da
// REQ-2026-08-08 (ML-3A): um payload de tool call Read/Write/Edit (não Bash) contendo JWT/AWS key
// no tool_input só é interceptado pelo credential-guard se o hook estiver REGISTRADO para esses
// matchers -- este teste confirma o wiring (structural), não a execução do script (já coberta
// pelos cenários (a)/(c) em credential_guard_test.go, já que o script escaneia o payload cru
// independente do tool_name).
func TestInjectClaudeHooks_ReadWriteEditMatchersRegisteredForCredentialGuard(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override
	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	if !helperHasClaudeHook(data, "PreToolUse", "Read", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Read] → credential-guard missing (Read tool calls never reach the guard without this entry)")
	}
	if !helperHasClaudeHook(data, "PostToolUse", "Read", guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse[Read] → credential-guard missing")
	}
	if !helperHasClaudeHook(data, "PreToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit|MultiEdit|NotebookEdit] → credential-guard missing (Write/Edit/MultiEdit/NotebookEdit calls never reach the guard without this entry)")
	}
	if !helperHasClaudeHook(data, "PostToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse[Write|Edit|MultiEdit|NotebookEdit] → credential-guard missing")
	}
}

// TestInjectGeminiHooks_ReadWriteMatchersRegisteredForCredentialGuard é a contraparte Gemini do
// cenário (b) -- matchers read_file|read_many_files / write_file|replace, tabela da ADR-2026-08-06
// emenda 7.
func TestInjectGeminiHooks_ReadWriteMatchersRegisteredForCredentialGuard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("InjectGeminiHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".gemini", "settings.json"))

	if !helperHasClaudeHook(data, "BeforeTool", "read_file|read_many_files", guardCredentialCmdPSPOSIX) {
		t.Error("BeforeTool[read_file|read_many_files] → credential-guard.sh missing")
	}
	if !helperHasClaudeHook(data, "AfterTool", "read_file|read_many_files", guardCredentialCmdPSPOSIX) {
		t.Error("AfterTool[read_file|read_many_files] → credential-guard.sh missing")
	}
	if !helperHasClaudeHook(data, "BeforeTool", "write_file|replace", guardCredentialCmdPSPOSIX) {
		t.Error("BeforeTool[write_file|replace] → credential-guard.sh missing")
	}
	if !helperHasClaudeHook(data, "AfterTool", "write_file|replace", guardCredentialCmdPSPOSIX) {
		t.Error("AfterTool[write_file|replace] → credential-guard.sh missing")
	}
}

// --- Codex ---

func TestInjectCodexHooks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectCodexHooks(dir); err != nil {
		t.Fatalf("InjectCodexHooks failed: %v", err)
	}
	if err := InjectCodexHooks(dir); err != nil {
		t.Fatalf("second InjectCodexHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".codex", "hooks.json"))
	if !helperHasClaudeHook(data, "PermissionRequest", ".*", codexSignalCmd) {
		t.Error("Codex PermissionRequest hook missing")
	}
	if !helperHasClaudeHook(data, "PreToolUse", "Bash", guardCredentialCmdPSPOSIX) {
		t.Error("Codex PreToolUse[Bash] credential-guard hook missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", ".*", codexCleanupCmd) {
		t.Error("Codex PostToolUse hook missing")
	}
	if !helperHasClaudeHook(data, "PostToolUse", "Bash", guardCredentialCmdPSPOSIX) {
		t.Error("Codex PostToolUse[Bash] credential-guard hook missing")
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	pre, _ := hooks["PreToolUse"].([]interface{})
	// 2 entries: {matcher:"Bash", hooks:[credential-guard.sh]}, {matcher:"apply_patch",
	// hooks:[credential-guard.sh]} (ADR-2026-08-06 emenda 7/ROADMAP-2026-08-08 Wave 2;
	// Codex has no read-tool matcher — see InjectCodexHooks doc comment).
	if len(pre) != 2 {
		t.Errorf("expected 2 PreToolUse entries (Bash + apply_patch, no idempotency dup), got %d", len(pre))
	}
	post, _ := hooks["PostToolUse"].([]interface{})
	// 3 entries: {matcher:".*", hooks:[cleanup.sh]}, {matcher:"Bash", hooks:[credential-guard.sh]},
	// {matcher:"apply_patch", hooks:[credential-guard.sh]}
	if len(post) != 3 {
		t.Errorf("expected 3 PostToolUse entries, got %d", len(post))
	}
}

func TestInjectCodexHooks_PreservesExistingBashEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME

	existing := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/other.sh"}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".codex", "hooks.json"), existing)

	if err := InjectCodexHooks(dir); err != nil {
		t.Fatalf("InjectCodexHooks failed: %v", err)
	}
	if err := InjectCodexHooks(dir); err != nil {
		t.Fatalf("second InjectCodexHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".codex", "hooks.json"))
	if !helperHasClaudeHook(data, "PreToolUse", "Bash", "scripts/other.sh") {
		t.Error("existing Bash hook lost during merge")
	}
	if !helperHasClaudeHook(data, "PreToolUse", "Bash", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Bash] credential-guard hook missing after merge")
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	pre, _ := hooks["PreToolUse"].([]interface{})
	// 2 entries: {matcher:"Bash", hooks:[other.sh, credential-guard.sh]} (merged),
	// {matcher:"apply_patch", hooks:[credential-guard.sh]}.
	if len(pre) != 2 {
		t.Errorf("expected 2 PreToolUse entries (Bash merged + apply_patch), got %d", len(pre))
	}
}

// TestInjectCodexHooks_MigrationWiringRewritesInPlaceNotDuplicate covers the ML-1A migration
// wiring added to InjectCodexHooks (migrateHookCommand, called before mergeClaudeHookArray for
// every trackfw-owned matcher), now exercised as a genuine migration (ROADMAP-2026-08-11 ML-3A):
// this fixture pre-populates every trackfw-owned matcher with the pre-ML-3A relative-path command,
// exactly as an older trackfw run would have left it, and asserts the injector rewrites each entry
// to the new $(git rev-parse --show-toplevel)-pinned command in place instead of appending a
// second, still-cwd-fragile entry alongside it.
func TestInjectCodexHooks_MigrationWiringRewritesInPlaceNotDuplicate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME

	mk := func(matcher, command string) map[string]interface{} {
		return map[string]interface{}{
			"matcher": matcher,
			"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": command}},
		}
	}
	existing := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PermissionRequest": []interface{}{mk(".*", "scripts/trackfw-attention-signal.sh")},
			"PreToolUse": []interface{}{
				mk("Bash", "scripts/trackfw-credential-guard.sh"),
				mk("apply_patch", "scripts/trackfw-credential-guard.sh"),
			},
			"PostToolUse": []interface{}{
				mk(".*", "scripts/trackfw-attention-cleanup.sh"),
				mk("Bash", "scripts/trackfw-credential-guard.sh"),
				mk("apply_patch", "scripts/trackfw-credential-guard.sh"),
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".codex", "hooks.json"), existing)

	if err := InjectCodexHooks(dir); err != nil {
		t.Fatalf("InjectCodexHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".codex", "hooks.json"))
	hooks, _ := data["hooks"].(map[string]interface{})

	// wantHooks: PreToolUse[Bash] also carries the git-branch-guard command
	// (ROADMAP-2026-08-14 ML-3A), merged into the same matcher entry, so its
	// expected hook count is 2 instead of 1 for every other matcher here.
	checkOne := func(event, matcher, command string, wantHooks int) {
		arr, _ := hooks[event].([]interface{})
		count := 0
		for _, item := range arr {
			obj, _ := item.(map[string]interface{})
			if obj["matcher"] != matcher {
				continue
			}
			count++
			innerHooks, _ := obj["hooks"].([]interface{})
			if len(innerHooks) != wantHooks {
				t.Errorf("%s[%s]: expected exactly %d hook(s), got %d", event, matcher, wantHooks, len(innerHooks))
			}
		}
		if count != 1 {
			t.Errorf("%s[%s]: expected exactly 1 matcher entry (no duplicate), got %d", event, matcher, count)
		}
		if !helperHasClaudeHook(data, event, matcher, command) {
			t.Errorf("%s[%s]: expected command %q missing", event, matcher, command)
		}
	}
	checkOne("PermissionRequest", ".*", codexSignalCmd, 1)
	checkOne("PreToolUse", "Bash", guardCredentialCmdPSPOSIX, 2)
	checkOne("PreToolUse", "apply_patch", guardCredentialCmdPSPOSIX, 1)
	checkOne("PostToolUse", ".*", codexCleanupCmd, 1)
	checkOne("PostToolUse", "Bash", guardCredentialCmdPSPOSIX, 1)
	checkOne("PostToolUse", "apply_patch", guardCredentialCmdPSPOSIX, 1)
	if !helperHasClaudeHook(data, "PreToolUse", "Bash", guardGitBranchCmdPSPOSIX) {
		t.Error("PreToolUse[Bash]: expected git-branch-guard command missing")
	}
}

// --- Gemini ---

func TestInjectGeminiHooks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("InjectGeminiHooks failed: %v", err)
	}
	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("second InjectGeminiHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".gemini", "settings.json"))
	if !helperHasClaudeHook(data, "Notification", "ToolPermission", geminiSignalCmd) {
		t.Error("Gemini Notification hook missing")
	}
	if !helperHasClaudeHook(data, "AfterTool", "*", geminiCleanupCmd) {
		t.Error("Gemini AfterTool[*] cleanup hook missing")
	}
	if !helperHasClaudeHook(data, "BeforeTool", "run_shell_command", guardCredentialCmdPSPOSIX) {
		t.Error("Gemini BeforeTool[run_shell_command] credential-guard hook missing")
	}
	if !helperHasClaudeHook(data, "AfterTool", "run_shell_command", guardCredentialCmdPSPOSIX) {
		t.Error("Gemini AfterTool[run_shell_command] credential-guard hook missing")
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	before, _ := hooks["BeforeTool"].([]interface{})
	// 3 entries: {matcher:"run_shell_command", ...}, {matcher:"read_file|read_many_files", ...},
	// {matcher:"write_file|replace", ...} (ADR-2026-08-06 emenda 7/ROADMAP-2026-08-08 Wave 2).
	if len(before) != 3 {
		t.Errorf("expected 3 BeforeTool entries (run_shell_command + read + write, no idempotency dup), got %d", len(before))
	}
	after, _ := hooks["AfterTool"].([]interface{})
	// 4 entries: {matcher:"*", hooks:[cleanup.sh]}, {matcher:"run_shell_command", ...},
	// {matcher:"read_file|read_many_files", ...}, {matcher:"write_file|replace", ...}
	if len(after) != 4 {
		t.Errorf("expected 4 AfterTool entries, got %d", len(after))
	}
}

func TestInjectGeminiHooks_PreservesExistingBeforeToolEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME

	existing := map[string]interface{}{
		"hooks": map[string]interface{}{
			"BeforeTool": []interface{}{
				map[string]interface{}{
					"matcher": "run_shell_command",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": "scripts/other.sh"}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".gemini", "settings.json"), existing)

	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("InjectGeminiHooks failed: %v", err)
	}
	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("second InjectGeminiHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".gemini", "settings.json"))
	if !helperHasClaudeHook(data, "BeforeTool", "run_shell_command", "scripts/other.sh") {
		t.Error("existing BeforeTool[run_shell_command] hook lost during merge")
	}
	if !helperHasClaudeHook(data, "BeforeTool", "run_shell_command", guardCredentialCmdPSPOSIX) {
		t.Error("BeforeTool[run_shell_command] credential-guard hook missing after merge")
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	before, _ := hooks["BeforeTool"].([]interface{})
	// 3 entries: {matcher:"run_shell_command", hooks:[other.sh, credential-guard.sh]} (merged),
	// {matcher:"read_file|read_many_files", ...}, {matcher:"write_file|replace", ...}.
	if len(before) != 3 {
		t.Errorf("expected 3 BeforeTool entries (run_shell_command merged + read + write), got %d", len(before))
	}
}

// TestInjectGeminiHooks_MigrationWiringRewritesInPlaceNotDuplicate is the Gemini counterpart of
// TestInjectCodexHooks_MigrationWiringRewritesInPlaceNotDuplicate. ML-4A flipped
// migrateHookCommand's oldCommand argument to the pre-ML-4A relative literal, so this fixture (an
// old settings.json written by a pre-ML-4A trackfw) now exercises a genuine migration: the old
// relative-path entries must be rewritten in place to $GEMINI_PROJECT_DIR/... form, not duplicated.
func TestInjectGeminiHooks_MigrationWiringRewritesInPlaceNotDuplicate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME

	mk := func(matcher, command string) map[string]interface{} {
		return map[string]interface{}{
			"matcher": matcher,
			"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": command}},
		}
	}
	existing := map[string]interface{}{
		"hooks": map[string]interface{}{
			"Notification": []interface{}{mk("ToolPermission", "scripts/trackfw-attention-signal.sh")},
			"BeforeTool": []interface{}{
				mk("run_shell_command", "scripts/trackfw-credential-guard.sh"),
				mk("read_file|read_many_files", "scripts/trackfw-credential-guard.sh"),
				mk("write_file|replace", "scripts/trackfw-credential-guard.sh"),
			},
			"AfterTool": []interface{}{
				mk("*", "scripts/trackfw-attention-cleanup.sh"),
				mk("run_shell_command", "scripts/trackfw-credential-guard.sh"),
				mk("read_file|read_many_files", "scripts/trackfw-credential-guard.sh"),
				mk("write_file|replace", "scripts/trackfw-credential-guard.sh"),
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".gemini", "settings.json"), existing)

	if err := InjectGeminiHooks(dir); err != nil {
		t.Fatalf("InjectGeminiHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".gemini", "settings.json"))
	hooks, _ := data["hooks"].(map[string]interface{})

	// wantHooks: BeforeTool[run_shell_command] also carries the
	// git-branch-guard command (ROADMAP-2026-08-14 ML-3A), merged into the
	// same matcher entry, so its expected hook count is 2 instead of 1.
	checkOne := func(event, matcher, command string, wantHooks int) {
		arr, _ := hooks[event].([]interface{})
		count := 0
		for _, item := range arr {
			obj, _ := item.(map[string]interface{})
			if obj["matcher"] != matcher {
				continue
			}
			count++
			innerHooks, _ := obj["hooks"].([]interface{})
			if len(innerHooks) != wantHooks {
				t.Errorf("%s[%s]: expected exactly %d hook(s), got %d", event, matcher, wantHooks, len(innerHooks))
			}
		}
		if count != 1 {
			t.Errorf("%s[%s]: expected exactly 1 matcher entry (no duplicate), got %d", event, matcher, count)
		}
		if !helperHasClaudeHook(data, event, matcher, command) {
			t.Errorf("%s[%s]: expected command %q missing", event, matcher, command)
		}
	}
	checkOne("Notification", "ToolPermission", geminiSignalCmd, 1)
	checkOne("BeforeTool", "run_shell_command", guardCredentialCmdPSPOSIX, 2)
	checkOne("BeforeTool", "read_file|read_many_files", guardCredentialCmdPSPOSIX, 1)
	checkOne("BeforeTool", "write_file|replace", guardCredentialCmdPSPOSIX, 1)
	checkOne("AfterTool", "*", geminiCleanupCmd, 1)
	checkOne("AfterTool", "run_shell_command", guardCredentialCmdPSPOSIX, 1)
	checkOne("AfterTool", "read_file|read_many_files", guardCredentialCmdPSPOSIX, 1)
	checkOne("AfterTool", "write_file|replace", guardCredentialCmdPSPOSIX, 1)
	if !helperHasClaudeHook(data, "BeforeTool", "run_shell_command", guardGitBranchCmdPSPOSIX) {
		t.Error("BeforeTool[run_shell_command]: expected git-branch-guard command missing")
	}
}

// TestInjectCodexHooks_LegacyMigrationNoDuplicate verifies that B-1 (REQ-2026-10-20)
// is fixed for all four legacy forms (D2, D11, D11Rev, WABash) on the Codex path.
//
// Each sub-test uses the real origin/main .codex/hooks.json shape: a "Bash"
// PreToolUse group containing BOTH the git-branch guard and the credential guard
// (in legacy form), plus an "apply_patch" group with credential only. It then
// counts COMMANDS within each group (not groups), so that the duplicate produced
// by ML-1A code — two identical credential-guard commands inside the same Bash
// group — is visible as a FAIL. It also asserts exactly 1 group per matcher
// (the original invariant, which remains valid).
//
// Reconciliation note: affirms that migration-before-merge (ML-1B, B-1 fix)
// prevents duplicate commands within groups for every supported legacy form.
func TestInjectCodexHooks_LegacyMigrationNoDuplicate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	legacyForms := []struct {
		name    string
		gitCmd  string
		credCmd string
	}{
		{"D2", legacyD2GitBranchCmdPSPOSIX, legacyD2CredentialCmdPSPOSIX},
		{"D11", legacyD11GitBranchCmdPSPOSIX, legacyD11CredentialCmdPSPOSIX},
		{"D11Rev", legacyD11RevGitBranchCmdPSPOSIX, legacyD11RevCredentialCmdPSPOSIX},
		{"WABash", legacyWABashGitBranchCmdPSPOSIX, legacyWABashCredentialCmdPSPOSIX},
	}

	for _, tc := range legacyForms {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("USERPROFILE", t.TempDir())
			helperB1CombinedNoDuplicate(t, codexB1Spec, tc.gitCmd, tc.credCmd)
		})
	}
}

// TestInjectGeminiHooks_LegacyMigrationNoDuplicate is the Gemini counterpart of
// TestInjectCodexHooks_LegacyMigrationNoDuplicate.
//
// Each sub-test uses the real origin/main .gemini/settings.json shape:
// "run_shell_command" BeforeTool group has BOTH git-branch and credential guards
// (in legacy form); "read_file|read_many_files" and "write_file|replace" groups
// have credential only. Commands within each group are counted — not groups — so
// that the ML-1A duplicate (two identical credential-guard commands inside the
// same run_shell_command group) is visible as a FAIL.
//
// Reconciliation note: affirms that migration-before-merge (ML-1B, B-1 fix)
// prevents duplicate commands within groups for every supported legacy form.
func TestInjectGeminiHooks_LegacyMigrationNoDuplicate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	legacyForms := []struct {
		name    string
		gitCmd  string
		credCmd string
	}{
		{"D2", legacyD2GitBranchCmdPSPOSIX, legacyD2CredentialCmdPSPOSIX},
		{"D11", legacyD11GitBranchCmdPSPOSIX, legacyD11CredentialCmdPSPOSIX},
		{"D11Rev", legacyD11RevGitBranchCmdPSPOSIX, legacyD11RevCredentialCmdPSPOSIX},
		{"WABash", legacyWABashGitBranchCmdPSPOSIX, legacyWABashCredentialCmdPSPOSIX},
	}

	for _, tc := range legacyForms {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("USERPROFILE", t.TempDir())
			helperB1CombinedNoDuplicate(t, geminiB1Spec, tc.gitCmd, tc.credCmd)
		})
	}
}

// --- Kiro ---

func TestInjectKiroHooks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectKiroHooks(dir); err != nil {
		t.Fatalf("InjectKiroHooks failed: %v", err)
	}
	file := filepath.Join(dir, ".kiro", "hooks", "trackfw-attention.json")
	content1, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	if err := InjectKiroHooks(dir); err != nil {
		t.Fatalf("second InjectKiroHooks failed: %v", err)
	}
	content2, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("second ReadFile failed: %v", err)
	}

	if !bytes.Equal(content1, content2) {
		t.Fatalf("expected Kiro config content to be identical after 2nd injection")
	}

	data := helperReadJSON(t, file)
	if v, _ := data["version"].(string); v != "v1" {
		t.Fatalf("expected version \"v1\", got %v", data["version"])
	}
	hooks, _ := data["hooks"].([]interface{})
	// 9 entries: signal, cleanup, credential-guard shell pre/post, read pre/post,
	// write pre/post (ADR-2026-08-06 emenda 7/ROADMAP-2026-08-08 Wave 2) +
	// git-branch-guard (ADR-2026-10-04, cmd.exe family — no suffix).
	if len(hooks) != 9 {
		t.Fatalf("expected 9 hooks in Kiro config (signal, cleanup, credential-guard shell/read/write pre/post + git-branch-guard), got %d", len(hooks))
	}

	sawGuardPre, sawGuardPost := false, false
	for _, h := range hooks {
		entry, _ := h.(map[string]interface{})
		if entry == nil {
			continue
		}
		if _, hasEvent := entry["event"]; hasEvent {
			t.Fatalf("hook entry uses legacy \"event\" field, expected \"trigger\": %v", entry)
		}
		trigger, _ := entry["trigger"].(string)
		if trigger == "" {
			t.Fatalf("hook entry missing \"trigger\": %v", entry)
		}
		if _, isObject := entry["matcher"].(map[string]interface{}); isObject {
			t.Fatalf("hook entry uses object matcher, expected plain regex string: %v", entry)
		}
		name, _ := entry["name"].(string)
		switch name {
		case "trackfw-credential-guard-pre":
			sawGuardPre = true
			if trigger != "PreToolUse" {
				t.Fatalf("expected credential-guard-pre trigger PreToolUse, got %q", trigger)
			}
			if m, _ := entry["matcher"].(string); m != "shell" {
				t.Fatalf("expected credential-guard-pre matcher \"shell\", got %q", m)
			}
		case "trackfw-credential-guard-post":
			sawGuardPost = true
			if trigger != "PostToolUse" {
				t.Fatalf("expected credential-guard-post trigger PostToolUse, got %q", trigger)
			}
		}
	}
	if !sawGuardPre || !sawGuardPost {
		t.Fatalf("expected both credential-guard pre and post hooks, got pre=%v post=%v", sawGuardPre, sawGuardPost)
	}
}

// --- Copilot ---

func TestInjectCopilotHooks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectCopilotHooks(dir); err != nil {
		t.Fatalf("InjectCopilotHooks failed: %v", err)
	}
	file := filepath.Join(dir, ".github", "hooks", "trackfw-attention.json")
	content1, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	if err := InjectCopilotHooks(dir); err != nil {
		t.Fatalf("second InjectCopilotHooks failed: %v", err)
	}
	content2, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("second ReadFile failed: %v", err)
	}

	if !bytes.Equal(content1, content2) {
		t.Fatalf("expected Copilot config content to be identical after 2nd injection")
	}

	data := helperReadJSON(t, file)
	if data["version"] != float64(1) {
		t.Fatalf("expected version 1, got %v", data["version"])
	}
	hooks, ok := data["hooks"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected hooks to be an object keyed by event, got %v", data["hooks"])
	}

	// preToolUse: 5 entries -- signal + credential-guard "bash"/"view"/"create|edit"
	// (ADR-2026-08-06 emenda 7/ROADMAP-2026-08-08 Wave 2) + git-branch-guard "bash"
	// (ROADMAP-2026-08-14 ML-3A). postToolUse stays at 4 (git-branch-guard is
	// PreToolUse-only, see InjectCopilotHooks doc comment).
	pre, ok := hooks["preToolUse"].([]interface{})
	if !ok || len(pre) != 5 {
		t.Fatalf("expected preToolUse array of size 5, got %v", hooks["preToolUse"])
	}
	post, ok := hooks["postToolUse"].([]interface{})
	if !ok || len(post) != 4 {
		t.Fatalf("expected postToolUse array of size 4, got %v", hooks["postToolUse"])
	}

	// helperFindCopilotByBash finds by "bash" field (attention signal/cleanup use old field name).
	helperFindCopilotByAttentionCommand := func(arr []interface{}, bash string) map[string]interface{} {
		for _, item := range arr {
			obj, ok := item.(map[string]interface{})
			if ok && obj["command"] == bash {
				return obj
			}
		}
		return nil
	}
	// helperFindCopilotByCommand finds by "command" field (guard entries use new field per ADR-2026-10-04 D4).
	helperFindCopilotByCommand := func(arr []interface{}, cmd string) map[string]interface{} {
		for _, item := range arr {
			obj, ok := item.(map[string]interface{})
			if ok && obj["command"] == cmd {
				return obj
			}
		}
		return nil
	}

	signal := helperFindCopilotByAttentionCommand(pre, attentionSignalCmd)
	if signal == nil {
		t.Fatal("preToolUse missing attention-signal entry")
	}
	if signal["matcher"] != nil {
		t.Errorf("attention-signal entry should not have a matcher, got %v", signal["matcher"])
	}

	guardPre := helperFindCopilotByCommand(pre, guardCredentialCmdPSPOSIX)
	if guardPre == nil {
		t.Fatal("preToolUse missing credential-guard entry")
	}
	if guardPre["matcher"] != "bash" {
		t.Errorf("credential-guard preToolUse entry should have matcher=bash, got %v", guardPre["matcher"])
	}

	cleanup := helperFindCopilotByAttentionCommand(post, attentionCleanupCmd)
	if cleanup == nil {
		t.Fatal("postToolUse missing attention-cleanup entry")
	}

	guardPost := helperFindCopilotByCommand(post, guardCredentialCmdPSPOSIX)
	if guardPost == nil {
		t.Fatal("postToolUse missing credential-guard entry")
	}
	if guardPost["matcher"] != "bash" {
		t.Errorf("credential-guard postToolUse entry should have matcher=bash, got %v", guardPost["matcher"])
	}
}

// --- Cursor ---

func TestInjectCursorHooks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	if err := InjectCursorHooks(dir); err != nil {
		t.Fatalf("InjectCursorHooks failed: %v", err)
	}
	if err := InjectCursorHooks(dir); err != nil {
		t.Fatalf("second InjectCursorHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".cursor", "hooks.json"))
	if _, ok := data["preToolUse"]; ok {
		t.Errorf("expected no top-level preToolUse key (legacy schema), got %v", data["preToolUse"])
	}
	if _, ok := data["postToolUse"]; ok {
		t.Errorf("expected no top-level postToolUse key (legacy schema), got %v", data["postToolUse"])
	}

	if data["version"] != float64(1) {
		t.Errorf("expected version=1, got %v", data["version"])
	}
	hooks, _ := data["hooks"].(map[string]interface{})
	if hooks == nil {
		t.Fatalf("expected top-level hooks object, got none")
	}

	pre, _ := hooks["preToolUse"].([]interface{})
	post, _ := hooks["postToolUse"].([]interface{})
	// 3 entries each: attention-signal/cleanup (unfiltered) + credential-guard
	// scoped to matcher "Read" + credential-guard scoped to matcher "Write"
	// (ADR-2026-08-06 emenda 7/ROADMAP-2026-08-08 Wave 2).
	if len(pre) != 3 || len(post) != 3 {
		t.Fatalf("expected 3 hooks.preToolUse and 3 hooks.postToolUse entries, got %d pre, %d post", len(pre), len(post))
	}
	if pre[0].(map[string]interface{})["command"] != attentionSignalCmd {
		t.Errorf("hooks.preToolUse[0] should be the attention-signal script, got %v", pre[0])
	}
	if post[0].(map[string]interface{})["command"] != attentionCleanupCmd {
		t.Errorf("hooks.postToolUse[0] should be the attention-cleanup script, got %v", post[0])
	}

	before, _ := hooks["beforeShellExecution"].([]interface{})
	after, _ := hooks["afterShellExecution"].([]interface{})
	// beforeShellExecution: 2 entries -- credential-guard + git-branch-guard
	// (ROADMAP-2026-08-14 ML-3A, PreToolUse-only, see InjectCursorHooks doc
	// comment). afterShellExecution stays at 1 (credential-guard only).
	if len(before) != 2 || len(after) != 1 {
		t.Fatalf("expected 2 beforeShellExecution and 1 afterShellExecution entry, got %d before, %d after", len(before), len(after))
	}
	if before[0].(map[string]interface{})["command"] != guardCredentialCmdPSPOSIX {
		t.Errorf("beforeShellExecution[0] should be the credential-guard command, got %v", before[0])
	}
	foundGitGuard := false
	for _, item := range before {
		if item.(map[string]interface{})["command"] == guardGitBranchCmdPSPOSIX {
			foundGitGuard = true
		}
	}
	if !foundGitGuard {
		t.Error("beforeShellExecution missing the git-branch-guard entry")
	}
	if after[0].(map[string]interface{})["command"] != guardCredentialCmdPSPOSIX {
		t.Errorf("afterShellExecution[0] should be the credential-guard command, got %v", after[0])
	}
}

func TestInjectCursorHooks_MigratesLegacyTopLevelArrays(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	cursorDir := filepath.Join(dir, ".cursor")
	if err := os.MkdirAll(cursorDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacy := `{
  "preToolUse": [{"command": "scripts/trackfw-attention-signal.sh"}, {"command": "./my-custom-hook.sh"}],
  "postToolUse": [{"command": "scripts/trackfw-attention-cleanup.sh"}]
}`
	if err := os.WriteFile(filepath.Join(cursorDir, "hooks.json"), []byte(legacy), 0644); err != nil {
		t.Fatalf("seed hooks.json: %v", err)
	}

	if err := InjectCursorHooks(dir); err != nil {
		t.Fatalf("InjectCursorHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".cursor", "hooks.json"))

	// The known trackfw entry must be migrated out of preToolUse, but the
	// unrelated user entry must survive untouched at the top level.
	pre, _ := data["preToolUse"].([]interface{})
	if len(pre) != 1 {
		t.Fatalf("expected 1 surviving unrelated entry in top-level preToolUse, got %d: %v", len(pre), pre)
	}
	if pre[0].(map[string]interface{})["command"] != "./my-custom-hook.sh" {
		t.Errorf("expected unrelated user entry to survive, got %v", pre[0])
	}

	// postToolUse had only the known trackfw entry, so the key must be gone entirely.
	if _, ok := data["postToolUse"]; ok {
		t.Errorf("expected top-level postToolUse to be removed once empty, got %v", data["postToolUse"])
	}

	hooks, _ := data["hooks"].(map[string]interface{})
	hPre, _ := hooks["preToolUse"].([]interface{})
	hPost, _ := hooks["postToolUse"].([]interface{})
	// 3 entries each after migration: the migrated attention-signal/cleanup entry
	// plus the two matcher-scoped credential-guard entries (Read/Write) added by
	// this ML — see TestInjectCursorHooks.
	if len(hPre) != 3 || hPre[0].(map[string]interface{})["command"] != attentionSignalCmd {
		t.Errorf("expected hooks.preToolUse to contain the migrated attention-signal entry, got %v", hPre)
	}
	if len(hPost) != 3 || hPost[0].(map[string]interface{})["command"] != attentionCleanupCmd {
		t.Errorf("expected hooks.postToolUse to contain the migrated attention-cleanup entry, got %v", hPost)
	}
}

func TestInjectCursorHooks_PreservesUserVersion(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global credential-guard dedup check (ML-3A) from real $HOME
	cursorDir := filepath.Join(dir, ".cursor")
	if err := os.MkdirAll(cursorDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cursorDir, "hooks.json"), []byte(`{"version": 2, "hooks": {}}`), 0644); err != nil {
		t.Fatalf("seed hooks.json: %v", err)
	}

	if err := InjectCursorHooks(dir); err != nil {
		t.Fatalf("InjectCursorHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".cursor", "hooks.json"))
	if data["version"] != float64(2) {
		t.Errorf("expected pre-existing version=2 to be preserved, got %v", data["version"])
	}
}

// --- Windsurf ---

func TestInjectWindsurfHooks(t *testing.T) {
	dir := t.TempDir()
	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("InjectWindsurfHooks failed: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(dir, ".windsurfrules"))
	if err != nil {
		t.Fatalf("readFile .windsurfrules: %v", err)
	}

	str := string(content)
	if !strings.Contains(str, "Windsurf users:") || !strings.Contains(str, "trackfw-attention.json") {
		t.Errorf(".windsurfrules missing attention instructions: %s", str)
	}
}

// --- Git branch guard wiring (ROADMAP-2026-08-14 ML-3A) ---
//
// The tests below cover the 7-runtime deny/hook wiring for
// scripts/trackfw-git-branch-guard.sh, following the same "call the injector
// twice, assert no duplicate" pattern already used above for
// credential-guard.

func TestInjectWindsurfHooks_WritesGitBranchGuardHook(t *testing.T) {
	dir := t.TempDir()
	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("first InjectWindsurfHooks failed: %v", err)
	}
	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("second InjectWindsurfHooks failed: %v", err)
	}

	path := filepath.Join(dir, ".windsurf", "hooks.json")
	data := helperReadJSON(t, path)
	hooksMap, ok := data["hooks"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected top-level \"hooks\" object, got %v", data["hooks"])
	}
	// ML-1B (REQ-2026-10-06): pre_run_command now has 2 entries — git-branch first, then
	// credential — same byte order whether init or update (mergeSimpleCommandArray is idempotent).
	pre, ok := hooksMap["pre_run_command"].([]interface{})
	if !ok || len(pre) != 2 {
		t.Fatalf("expected exactly 2 pre_run_command entries (git-branch + credential, idempotent across 2 runs), got %v", hooksMap["pre_run_command"])
	}
	gitEntry, _ := pre[0].(map[string]interface{})
	if gitEntry["command"] != guardGitBranchCmdPSPOSIX {
		t.Errorf("expected pre_run_command[0] to be the git-branch-guard command, got %v", gitEntry["command"])
	}
	if gitEntry["show_output"] != true {
		t.Errorf("expected pre_run_command[0].show_output=true, got %v", gitEntry["show_output"])
	}
	credEntry, _ := pre[1].(map[string]interface{})
	if credEntry["command"] != guardCredentialCmdPSPOSIX {
		t.Errorf("expected pre_run_command[1] to be the credential-guard command, got %v", credEntry["command"])
	}
	if credEntry["show_output"] != true {
		t.Errorf("expected pre_run_command[1].show_output=true, got %v", credEntry["show_output"])
	}
}

func TestInjectWindsurfHooks_MigratesLegacyHookFile(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, ".windsurf", "hooks", "trackfw-git-branch-guard.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0755); err != nil {
		t.Fatalf("mkdir legacy dir: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"version":1,"hooks":[]}`), 0644); err != nil {
		t.Fatalf("write legacy file: %v", err)
	}

	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("InjectWindsurfHooks failed: %v", err)
	}

	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Errorf("expected legacy hook file to be removed, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".windsurf", "hooks.json")); err != nil {
		t.Errorf("expected .windsurf/hooks.json to be written, got: %v", err)
	}
}

func TestInjectWindsurfHooks_PreservesOtherEvents(t *testing.T) {
	dir := t.TempDir()
	helperWriteJSON(t, filepath.Join(dir, ".windsurf", "hooks.json"), map[string]interface{}{
		"hooks": map[string]interface{}{
			"post_run_command": []interface{}{
				map[string]interface{}{"command": "echo done", "show_output": false},
			},
			"pre_run_command": []interface{}{
				map[string]interface{}{"command": "some-other-tool-hook", "show_output": true},
			},
		},
	})

	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("InjectWindsurfHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".windsurf", "hooks.json"))
	hooksMap, _ := data["hooks"].(map[string]interface{})
	post, _ := hooksMap["post_run_command"].([]interface{})
	if len(post) != 1 {
		t.Errorf("expected pre-existing post_run_command entry to survive, got %v", post)
	}
	// ML-1B (REQ-2026-10-06): now 3 entries — pre-existing + git-branch + credential.
	pre, _ := hooksMap["pre_run_command"].([]interface{})
	if len(pre) != 3 {
		t.Fatalf("expected 3 pre_run_command entries (pre-existing + git-guard + credential), got %v", pre)
	}
	foundExisting, foundGitBranch, foundCredential := false, false, false
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		switch obj["command"] {
		case "some-other-tool-hook":
			foundExisting = true
		case guardGitBranchCmdPSPOSIX:
			foundGitBranch = true
		case guardCredentialCmdPSPOSIX:
			foundCredential = true
		}
	}
	if !foundExisting {
		t.Error("pre-existing pre_run_command entry was lost")
	}
	if !foundGitBranch {
		t.Error("git-branch-guard pre_run_command entry was not added")
	}
	if !foundCredential {
		t.Error("credential-guard pre_run_command entry was not added (ML-1B)")
	}
}

func TestInjectAmazonQHooks_CreateAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := InjectAmazonQHooks(dir); err != nil {
		t.Fatalf("first InjectAmazonQHooks failed: %v", err)
	}
	if err := InjectAmazonQHooks(dir); err != nil {
		t.Fatalf("second InjectAmazonQHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json"))

	if data["name"] != "q_cli_default" {
		t.Errorf("expected name=q_cli_default, got %v", data["name"])
	}
	tools, _ := data["tools"].([]interface{})
	if len(tools) != 1 || tools[0] != "*" {
		t.Errorf("expected tools=[\"*\"], got %v", data["tools"])
	}

	if !helperHasClaudeHook(data, "preToolUse", "execute_bash", guardGitBranchCmdCmdExe) {
		t.Error("hooks.preToolUse[execute_bash] missing the git-branch-guard command")
	}
	// ML-1B (REQ-2026-10-06): credential guard added to execute_bash and fs_write.
	if !helperHasClaudeHook(data, "preToolUse", "execute_bash", guardCredentialCmdCmdExe) {
		t.Error("hooks.preToolUse[execute_bash] missing the credential-guard command (ML-1B)")
	}
	if !helperHasClaudeHook(data, "preToolUse", "fs_write", guardCredentialCmdCmdExe) {
		t.Error("hooks.preToolUse[fs_write] missing the credential-guard command (ML-1B)")
	}
	hooks, _ := data["hooks"].(map[string]interface{})
	pre, _ := hooks["preToolUse"].([]interface{})
	// 2 matchers: execute_bash (git-branch + credential) and fs_write (credential only).
	if len(pre) != 2 {
		t.Errorf("expected exactly 2 preToolUse matcher entries (execute_bash + fs_write, idempotent across 2 runs), got %d", len(pre))
	}
	// find execute_bash matcher and assert it has exactly 2 inner hooks
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		if obj["matcher"] != "execute_bash" {
			continue
		}
		inner, _ := obj["hooks"].([]interface{})
		if len(inner) != 2 {
			t.Errorf("expected exactly 2 commands inside preToolUse[execute_bash] (git-branch + credential, idempotent across 2 runs), got %d", len(inner))
		}
	}

	toolsSettings, _ := data["toolsSettings"].(map[string]interface{})
	execBash, _ := toolsSettings["execute_bash"].(map[string]interface{})
	denied, _ := execBash["deniedCommands"].([]interface{})
	// Two entries expected (idempotent across 2 runs):
	// 1. ^git (commit|push|checkout -b) — original git-branch guard
	// 2. ^git (add|stage)... — implicit-scope staging guard (ADR-2026-09-05)
	if len(denied) != 2 {
		t.Errorf("expected exactly 2 deniedCommands entries (idempotent across 2 runs), got %v", denied)
	}
	foundBase, foundAdd := false, false
	for _, d := range denied {
		switch d {
		case `^git (commit|push|checkout -b)`:
			foundBase = true
		}
		s, _ := d.(string)
		if len(s) > 20 && s[:len(`^git (add|stage)`)] == `^git (add|stage)` {
			foundAdd = true
		}
	}
	if !foundBase {
		t.Error("base git-branch-guard deniedCommands entry was not added")
	}
	if !foundAdd {
		t.Error("add/stage implicit-scope deniedCommands entry was not added")
	}
}

func TestInjectAmazonQHooks_PreservesExistingSettings(t *testing.T) {
	dir := t.TempDir()
	helperWriteJSON(t, filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json"), map[string]interface{}{
		"someOtherSetting": "keep-me",
		"name":             "q_cli_default",
		"toolsSettings": map[string]interface{}{
			"execute_bash": map[string]interface{}{
				"deniedCommands": []interface{}{"^rm -rf /"},
			},
		},
	})

	if err := InjectAmazonQHooks(dir); err != nil {
		t.Fatalf("InjectAmazonQHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json"))
	if data["someOtherSetting"] != "keep-me" {
		t.Errorf("expected unrelated setting to survive, got %v", data["someOtherSetting"])
	}
	toolsSettings, _ := data["toolsSettings"].(map[string]interface{})
	execBash, _ := toolsSettings["execute_bash"].(map[string]interface{})
	denied, _ := execBash["deniedCommands"].([]interface{})
	// Three entries: pre-existing + git-branch-guard + add/stage implicit-scope guard.
	if len(denied) != 3 {
		t.Fatalf("expected 3 deniedCommands entries (pre-existing + git-guard + add-implicit), got %v", denied)
	}
	foundExisting, foundBase, foundAdd := false, false, false
	for _, d := range denied {
		s, _ := d.(string)
		switch s {
		case "^rm -rf /":
			foundExisting = true
		case `^git (commit|push|checkout -b)`:
			foundBase = true
		}
		if len(s) > 16 && s[:len(`^git (add|stage)`)] == `^git (add|stage)` {
			foundAdd = true
		}
	}
	if !foundExisting {
		t.Error("pre-existing deniedCommands entry was lost")
	}
	if !foundBase {
		t.Error("git-branch-guard deniedCommands entry was not added")
	}
	if !foundAdd {
		t.Error("add/stage implicit-scope deniedCommands entry was not added")
	}
}

// TestInjectCursorHooks_MigratesWindsurfLegacyGitBranchGuardCmd verifies that a
// pre-existing "bash scripts/trackfw-git-branch-guard.sh" entry (Windsurf legacy form)
// in hooks.beforeShellExecution is rewritten to the inline command form by InjectCursorHooks.
//
// AFIRMA: que InjectCursorHooks migra o comando legado Windsurf
// ("bash scripts/trackfw-git-branch-guard.sh") para a forma inline atual,
// evitando que instalações anteriores fiquem presas com o path de script obsoleto.
func TestInjectCursorHooks_MigratesWindsurfLegacyGitBranchGuardCmd(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // isolate global guard dedup from real $HOME

	cursorDir := filepath.Join(dir, ".cursor")
	if err := os.MkdirAll(cursorDir, 0755); err != nil {
		t.Fatalf("mkdir .cursor: %v", err)
	}
	// Seed with the Windsurf legacy command form under hooks.beforeShellExecution.
	legacy := `{
  "version": 1,
  "hooks": {
    "beforeShellExecution": [
      {"command": "bash scripts/trackfw-git-branch-guard.sh"}
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(cursorDir, "hooks.json"), []byte(legacy), 0644); err != nil {
		t.Fatalf("seed hooks.json: %v", err)
	}

	if err := InjectCursorHooks(dir); err != nil {
		t.Fatalf("InjectCursorHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(cursorDir, "hooks.json"))
	hooks, _ := data["hooks"].(map[string]interface{})
	before, _ := hooks["beforeShellExecution"].([]interface{})
	foundNew := false
	for _, item := range before {
		obj, _ := item.(map[string]interface{})
		if obj["command"] == guardGitBranchCmdPSPOSIX {
			foundNew = true
		}
		if obj["command"] == "bash scripts/trackfw-git-branch-guard.sh" {
			t.Error("legacy Windsurf command was not migrated and is still present")
		}
	}
	if !foundNew {
		t.Errorf("expected inline git-branch-guard command %q to be present after migration, got: %v", guardGitBranchCmdPSPOSIX, before)
	}
}

// TestInjectWindsurfHooks_MigratesLegacyGitBranchGuardCmd verifies that a pre-existing
// "bash scripts/trackfw-git-branch-guard.sh" entry in hooks.pre_run_command is rewritten
// to the inline command form by InjectWindsurfHooks.
//
// AFIRMA: que InjectWindsurfHooks migra o comando legado
// ("bash scripts/trackfw-git-branch-guard.sh") para a forma inline atual em pre_run_command,
// evitando entrada duplicada com o path de script obsoleto.
func TestInjectWindsurfHooks_MigratesLegacyGitBranchGuardCmd(t *testing.T) {
	dir := t.TempDir()
	helperWriteJSON(t, filepath.Join(dir, ".windsurf", "hooks.json"), map[string]interface{}{
		"hooks": map[string]interface{}{
			"pre_run_command": []interface{}{
				map[string]interface{}{"command": "bash scripts/trackfw-git-branch-guard.sh", "show_output": false},
			},
		},
	})

	if err := InjectWindsurfHooks(dir); err != nil {
		t.Fatalf("InjectWindsurfHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".windsurf", "hooks.json"))
	hooksMap, _ := data["hooks"].(map[string]interface{})
	pre, _ := hooksMap["pre_run_command"].([]interface{})
	foundNew := false
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		if obj["command"] == guardGitBranchCmdPSPOSIX {
			foundNew = true
		}
		if obj["command"] == "bash scripts/trackfw-git-branch-guard.sh" {
			t.Error("legacy Windsurf git-branch-guard command was not migrated and is still present")
		}
	}
	if !foundNew {
		t.Errorf("expected inline git-branch-guard command %q to be present after migration, got: %v", guardGitBranchCmdPSPOSIX, pre)
	}
	// Must not have duplicate entries (migration rewrites, merge adds if absent).
	count := 0
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		if obj["command"] == guardGitBranchCmdPSPOSIX {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected exactly 1 inline git-branch-guard entry after migration, got %d", count)
	}
}

// TestInjectAmazonQHooks_MigratesLegacyGitBranchGuardCmd verifies that a pre-existing
// "scripts/trackfw-git-branch-guard.sh" command in hooks.preToolUse[execute_bash] is
// rewritten to the inline CmdExe-family form by InjectAmazonQHooks.
//
// AFIRMA: que InjectAmazonQHooks migra o comando legado Amazon Q
// ("scripts/trackfw-git-branch-guard.sh") para a forma inline CmdExe atual,
// sem sufixo "; exit $LASTEXITCODE", evitando duplicata com o path de script obsoleto.
func TestInjectAmazonQHooks_MigratesLegacyGitBranchGuardCmd(t *testing.T) {
	dir := t.TempDir()
	// Seed with the legacy script path form in preToolUse[execute_bash].
	helperWriteJSON(t, filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json"), map[string]interface{}{
		"name":  "q_cli_default",
		"tools": []interface{}{"*"},
		"hooks": map[string]interface{}{
			"preToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "execute_bash",
					"hooks": []interface{}{
						map[string]interface{}{"command": "scripts/trackfw-git-branch-guard.sh"},
					},
				},
			},
		},
	})

	if err := InjectAmazonQHooks(dir); err != nil {
		t.Fatalf("InjectAmazonQHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json"))
	if !helperHasClaudeHook(data, "preToolUse", "execute_bash", guardGitBranchCmdCmdExe) {
		t.Errorf("expected inline git-branch-guard command %q to be present after migration", guardGitBranchCmdCmdExe)
	}
	// The legacy script path must have been replaced, not duplicated.
	hooks, _ := data["hooks"].(map[string]interface{})
	pre, _ := hooks["preToolUse"].([]interface{})
	for _, item := range pre {
		obj, _ := item.(map[string]interface{})
		if obj["matcher"] != "execute_bash" {
			continue
		}
		innerHooks, _ := obj["hooks"].([]interface{})
		// ML-1B (REQ-2026-10-06): execute_bash now has 2 inner hooks: migrated git-branch + new credential.
		if len(innerHooks) != 2 {
			t.Errorf("expected exactly 2 inner hooks after migration (git-branch migrated + credential added, not duplicate), got %d: %v", len(innerHooks), innerHooks)
		}
		for _, h := range innerHooks {
			hObj, _ := h.(map[string]interface{})
			if hObj["command"] == "scripts/trackfw-git-branch-guard.sh" {
				t.Error("legacy Amazon Q script path was not migrated and is still present")
			}
		}
	}
}

func TestInjectHooksDetected_DispatchesAmazonQWhenDirExists(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".amazonq"), 0755); err != nil {
		t.Fatalf("mkdir .amazonq: %v", err)
	}
	if err := InjectHooksDetected(dir); err != nil {
		t.Fatalf("InjectHooksDetected failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".amazonq", "cli-agents", "q_cli_default.json")); err != nil {
		t.Errorf("expected .amazonq/cli-agents/q_cli_default.json to be written by InjectHooksDetected, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// ML-5A / REQ-2026-09-05 — migrateGuardHookMatcher
// ---------------------------------------------------------------------------

// TestMigrateGuardHookMatcher_AllGuard_RenamesMatcher asserts that an entry
// whose "hooks" array contains ONLY guard commands has its "matcher" field
// renamed from "Bash" to claudeShellMatcher ("Bash|PowerShell").
// What this test asserts: migrateGuardHookMatcher renames an all-guard "Bash"
// block to claudeShellMatcher so Claude Code fires the hook on Windows.
func TestMigrateGuardHookMatcher_AllGuard_RenamesMatcher(t *testing.T) {
	input := []interface{}{
		map[string]interface{}{
			"matcher": "Bash",
			"hooks": []interface{}{
				map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX},
				map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX},
			},
		},
	}
	migrateGuardHookMatcher(input, "Bash", claudeShellMatcher,
		guardGitBranchCmdPSPOSIX, guardCredentialCmdPSPOSIX)
	obj, _ := input[0].(map[string]interface{})
	if obj["matcher"] != claudeShellMatcher {
		t.Errorf("matcher = %q, want %q", obj["matcher"], claudeShellMatcher)
	}
}

// TestMigrateGuardHookMatcher_MixedBlock_RemovesGuardEntries asserts that a
// mixed block (guard + non-guard commands) has guard entries removed from the
// old "Bash" block (leaving third-party entries intact) so a subsequent
// mergeClaudeHookArray call can add them under claudeShellMatcher.
// What this test asserts: migrateGuardHookMatcher strips guard entries from a
// mixed "Bash" block, preserving third-party hooks, to enable clean re-injection
// under claudeShellMatcher.
func TestMigrateGuardHookMatcher_MixedBlock_RemovesGuardEntries(t *testing.T) {
	input := []interface{}{
		map[string]interface{}{
			"matcher": "Bash",
			"hooks": []interface{}{
				map[string]interface{}{"type": "command", "command": "scripts/other.sh"},
				map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX},
			},
		},
	}
	migrateGuardHookMatcher(input, "Bash", claudeShellMatcher, guardCredentialCmdPSPOSIX)
	obj, _ := input[0].(map[string]interface{})
	// Matcher must remain "Bash" (third-party entry stays under old matcher).
	if obj["matcher"] != "Bash" {
		t.Errorf("matcher = %q, want Bash (mixed block must keep old matcher)", obj["matcher"])
	}
	innerHooks, _ := obj["hooks"].([]interface{})
	if len(innerHooks) != 1 {
		t.Errorf("inner hooks len = %d, want 1 (only other.sh should remain)", len(innerHooks))
		return
	}
	remaining, _ := innerHooks[0].(map[string]interface{})
	if remaining["command"] != "scripts/other.sh" {
		t.Errorf("remaining command = %q, want scripts/other.sh", remaining["command"])
	}
}

// TestMigrateGuardHookMatcher_Idempotent asserts that calling
// migrateGuardHookMatcher twice does not produce a double rename or data
// corruption (already at claudeShellMatcher → no-op on second call).
// What this test asserts: migrateGuardHookMatcher is safe to call twice;
// a block already at claudeShellMatcher is left untouched on the second pass.
func TestMigrateGuardHookMatcher_Idempotent(t *testing.T) {
	input := []interface{}{
		map[string]interface{}{
			"matcher": "Bash",
			"hooks": []interface{}{
				map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX},
			},
		},
	}
	migrateGuardHookMatcher(input, "Bash", claudeShellMatcher, guardGitBranchCmdPSPOSIX)
	migrateGuardHookMatcher(input, "Bash", claudeShellMatcher, guardGitBranchCmdPSPOSIX)
	if len(input) != 1 {
		t.Fatalf("expected 1 entry after two calls, got %d", len(input))
	}
	obj, _ := input[0].(map[string]interface{})
	if obj["matcher"] != claudeShellMatcher {
		t.Errorf("matcher = %q after idempotency check, want %q", obj["matcher"], claudeShellMatcher)
	}
}

// TestInjectClaudeHooks_MigratesLegacyBashMatcherToClaudeShellMatcher asserts
// that calling InjectClaudeHooks on a settings.json that already has guard hooks
// under the old "Bash" matcher migrates those hooks to claudeShellMatcher
// ("Bash|PowerShell") without duplicating them.
// What this test asserts: InjectClaudeHooks rewrites the "Bash" matcher to
// "Bash|PowerShell" for Claude guard hooks, enabling the guard to fire on Windows.
func TestInjectClaudeHooks_MigratesLegacyBashMatcherToClaudeShellMatcher(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)        // isolate global credential-guard dedup check (ML-3A) from real $HOME
	t.Setenv("USERPROFILE", agentHome) // ML-2E: Windows ClaudeConfigDir reads USERPROFILE, not HOME
	t.Setenv("CLAUDE_CONFIG_DIR", "")  // ML-2E: clear any outer CLAUDE_CONFIG_DIR override

	legacy := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX},
						map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX},
					},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX},
					},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), legacy)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	// Guard hooks must now be under claudeShellMatcher.
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardGitBranchCmdPSPOSIX) {
		t.Errorf("PreToolUse[%s] git-branch-guard missing after matcher migration", claudeShellMatcher)
	}
	if !helperHasClaudeHook(data, "PreToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Errorf("PreToolUse[%s] credential-guard missing after matcher migration", claudeShellMatcher)
	}
	if !helperHasClaudeHook(data, "PostToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX) {
		t.Errorf("PostToolUse[%s] credential-guard missing after matcher migration", claudeShellMatcher)
	}

	// No duplicate under old "Bash" matcher.
	if helperHasClaudeHook(data, "PreToolUse", "Bash", guardGitBranchCmdPSPOSIX) {
		t.Error("PreToolUse[Bash] still has git-branch-guard after migration — expected it to be removed")
	}
	if helperHasClaudeHook(data, "PostToolUse", "Bash", guardCredentialCmdPSPOSIX) {
		t.Error("PostToolUse[Bash] still has credential-guard after migration — expected it to be removed")
	}
}

// TestInjectClaudeHooks_MigratesE1E2OldMatchers asserts that InjectClaudeHooks migrates
// the pre-E1/E2 credential matcher ("Write|Edit") and the pre-E1 write-scope matcher
// ("Write|Edit|NotebookEdit") to the new unified matcher ("Write|Edit|MultiEdit|NotebookEdit").
//
// What this test asserts (E1/E2 / REQ-2026-11-24): after the matcher upgrade, the generated
// settings.json contains credential AND write-scope guards — each exactly once — in the new
// matcher group, and no entries remain under the old matchers.
//
// Rule reconciliation: each count assert affirms a specific conclusion of this ML.
// credential count=1 affirms: E2 migration did not duplicate credential (ML-1A2).
// write-scope count=1 affirms: E1 migration did not duplicate write-scope (ML-1A2).
func TestInjectClaudeHooks_MigratesE1E2OldMatchers(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	// Simulate a pre-E1/E2 settings.json: credential on "Write|Edit", write-scope on "Write|Edit|NotebookEdit".
	legacy := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Write|Edit|NotebookEdit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardWriteScopeCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), legacy)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	// After migration: both commands present under the new unified matcher, each exactly once.
	if n := helperCountClaudeHook(data, "PreToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] credential-guard: want 1 occurrence after E2 migration, got %d", writeScopeMatcher, n)
	}
	if n := helperCountClaudeHook(data, "PreToolUse", writeScopeMatcher, guardWriteScopeCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] write-scope-guard: want 1 occurrence after E1 migration, got %d", writeScopeMatcher, n)
	}
	if n := helperCountClaudeHook(data, "PostToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PostToolUse[%s] credential-guard: want 1 occurrence after E2 migration, got %d", writeScopeMatcher, n)
	}

	// Old matchers must be absent after migration.
	if helperHasClaudeHook(data, "PreToolUse", "Write|Edit", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit] credential-guard still present after E2 migration — old matcher should be gone")
	}
	if helperHasClaudeHook(data, "PreToolUse", "Write|Edit|NotebookEdit", guardWriteScopeCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit|NotebookEdit] write-scope-guard still present after E1 migration — old matcher should be gone")
	}
}

// helperE1E2LegacyPreFixJSON returns a fixture that matches the exact structure in
// docs/../scratchpad/ml1c/settings.pre-fix.json: separate Write|Edit (credential) and
// Write|Edit|NotebookEdit (write-scope) groups in PreToolUse, and Write|Edit (credential)
// in PostToolUse. This is the form produced by trackfw update before REQ-2026-11-24.
func helperE1E2LegacyPreFixJSON() map[string]interface{} {
	return map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Write|Edit|NotebookEdit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardWriteScopeCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
}

// assertE1E2ExactlyOneEach checks that PreToolUse/writeScopeMatcher has exactly one
// occurrence of each guard command and that neither appears under the old matchers.
func assertE1E2ExactlyOneEach(t *testing.T, data map[string]interface{}) {
	t.Helper()
	if n := helperCountClaudeHook(data, "PreToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] credential-guard: want 1, got %d", writeScopeMatcher, n)
	}
	if n := helperCountClaudeHook(data, "PreToolUse", writeScopeMatcher, guardWriteScopeCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] write-scope-guard: want 1, got %d", writeScopeMatcher, n)
	}
	if helperHasClaudeHook(data, "PreToolUse", "Write|Edit", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit] credential still present — old matcher must be gone")
	}
	if helperHasClaudeHook(data, "PreToolUse", "Write|Edit|NotebookEdit", guardWriteScopeCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit|NotebookEdit] write-scope still present — old matcher must be gone")
	}
}

// TestInjectClaudeHooks_E1E2SeparateGroups_NoDuplicate is the braço test for ML-1A2.
//
// Fixture: the exact pre-fix form with Write|Edit[credential] and
// Write|Edit|NotebookEdit[write-scope] as separate PreToolUse groups (credential first).
// After ONE InjectClaudeHooks, each guard command must appear exactly once under
// writeScopeMatcher; zero groups with old matchers remain.
//
// Rule reconciliation: write-scope count=1 affirms that after E1 rename produces two
// writeScopeMatcher envelopes, the post-merge D13 collapses the duplicate introduced
// by mergeClaudeHookArray co-locating write-scope in the first envelope.
// This test must fail on the code before the ML-1A2 fix (write-scope count is 2).
func TestInjectClaudeHooks_E1E2SeparateGroups_NoDuplicate(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), helperE1E2LegacyPreFixJSON())

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	assertE1E2ExactlyOneEach(t, data)
}

// TestInjectClaudeHooks_E1E2SeparateGroups_Idempotent verifies that running
// InjectClaudeHooks twice on the pre-fix fixture produces byte-identical output
// on both runs.
//
// Rule reconciliation: idempotence affirms that the post-merge D13 passes
// (ML-1A2 fix) eliminate the second writeScopeMatcher envelope on the first run,
// so the second run has nothing left to collapse. Without the fix the second run
// differs from the first because it collapses what the first left behind.
// This test must fail on the code before the ML-1A2 fix.
func TestInjectClaudeHooks_E1E2SeparateGroups_Idempotent(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	helperWriteJSON(t, settingsPath, helperE1E2LegacyPreFixJSON())

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("first InjectClaudeHooks failed: %v", err)
	}
	after1, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("reading after first run: %v", err)
	}

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("second InjectClaudeHooks failed: %v", err)
	}
	after2, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("reading after second run: %v", err)
	}

	if !bytes.Equal(after1, after2) {
		t.Errorf("InjectClaudeHooks is not idempotent:\nrun 1:\n%s\nrun 2:\n%s", after1, after2)
	}
}

// TestInjectClaudeHooks_E1E2SeparateGroupsInvertedOrder_NoDuplicate is the inverted-order
// braço test for ML-1A2.
//
// Fixture: Write|Edit|NotebookEdit[write-scope] FIRST, then Write|Edit[credential].
// After ONE InjectClaudeHooks, the same invariant must hold: each guard command appears
// exactly once under writeScopeMatcher, zero groups with old matchers.
//
// Rule reconciliation: credential count=1 affirms that the post-merge D13 collapses the
// credential duplicate that arises when write-scope is in the first renamed envelope and
// mergeClaudeHookArray appends credential there while credential was already in the second
// envelope.
// This test must fail on the code before the ML-1A2 fix (credential count is 2).
func TestInjectClaudeHooks_E1E2SeparateGroupsInvertedOrder_NoDuplicate(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	// Inverted: write-scope group before credential group.
	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit|NotebookEdit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardWriteScopeCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	assertE1E2ExactlyOneEach(t, data)
}

// TestInjectClaudeHooks_E1E2UserCommandPreservedAfterMigration is the contra-braço.
//
// Fixture: a Write|Edit group with credential AND a user-owned "echo user-hook" command
// co-located in the same envelope.
// After migration the user command must survive under Write|Edit, credential must appear
// under writeScopeMatcher, and credential must NOT appear under Write|Edit.
//
// Rule reconciliation: affirms that migrateGuardHookMatcher's mixed-envelope path (guard
// extracted, non-guard retained) is not broken by the ML-1A2 post-merge D13 passes.
// This test should pass on the code before AND after the fix.
func TestInjectClaudeHooks_E1E2UserCommandPreservedAfterMigration(t *testing.T) {
	const userCmd = "echo user-hook"
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Write|Edit",
					"hooks": []interface{}{
						map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX},
						map[string]interface{}{"type": "command", "command": userCmd},
					},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	// User command must survive under the old matcher (mixed envelope stays).
	if !helperHasClaudeHook(data, "PreToolUse", "Write|Edit", userCmd) {
		t.Error("PreToolUse[Write|Edit] user hook disappeared after migration")
	}
	// Credential must be re-added under the new matcher.
	if n := helperCountClaudeHook(data, "PreToolUse", writeScopeMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] credential-guard: want 1, got %d", writeScopeMatcher, n)
	}
	// Credential must NOT remain under the old matcher.
	if helperHasClaudeHook(data, "PreToolUse", "Write|Edit", guardCredentialCmdPSPOSIX) {
		t.Error("PreToolUse[Write|Edit] credential-guard still present — should have been extracted to writeScopeMatcher")
	}
}

// ─── ML-2C tests (REQ-2026-11-24): post-merge dedup via deduplicateGuardEnvelopes ───────────

// TestInjectClaudeHooks_SeparateBashGroups_NoDuplicate is the braço test for ML-2C F2.
//
// Fixture: two separate "Bash" groups — credential in the first, git-branch in the second
// (normal order). After E1/E2 rename both become claudeShellMatcher envelopes; mergeClaudeHookArray
// appends git-branch to the first envelope while the second envelope still carries git-branch.
// deduplicateGuardEnvelopes must collapse the duplicate so that exactly 1 credential and
// 1 git-branch appear in PreToolUse[claudeShellMatcher], and 1 credential in PostToolUse.
//
// Rule reconciliation: credential count=1 and git-branch count=1 affirm that
// deduplicateGuardEnvelopes collapsed the git-branch duplicate that mergeClaudeHookArray
// introduced by appending into the first renamed envelope while the second still held the same
// command. Without deduplicateGuardEnvelopes this test fails (git-branch count=2).
func TestInjectClaudeHooks_SeparateBashGroups_NoDuplicate(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	assertSeparateBashGroupsExactlyOneEach(t, data)
}

// TestInjectClaudeHooks_SeparateBashGroupsInverted_NoDuplicate is the inverted-order braço
// for ML-2C F2.
//
// Fixture: git-branch FIRST, credential SECOND in separate "Bash" groups.
// After rename, mergeClaudeHookArray appends credential to the first envelope while the second
// still holds credential → credential duplicated.
//
// Rule reconciliation: credential count=1 affirms that deduplicateGuardEnvelopes collapsed the
// credential duplicate that arises when credential is in the second renamed envelope and
// mergeClaudeHookArray appended it to the first. Without the fix credential count=2.
func TestInjectClaudeHooks_SeparateBashGroupsInverted_NoDuplicate(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	assertSeparateBashGroupsExactlyOneEach(t, data)
}

// TestInjectClaudeHooks_SeparateBashGroups_Idempotent verifies that two InjectClaudeHooks
// calls on the two-separate-"Bash"-groups fixture produce byte-identical output.
//
// Rule reconciliation: idempotence affirms that deduplicateGuardEnvelopes eliminates both
// duplicate envelopes on the first run, leaving nothing for the second run to collapse.
// Without the fix the second run differs because it collapses what the first left behind.
func TestInjectClaudeHooks_SeparateBashGroups_Idempotent(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Bash",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, settingsPath, fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("first InjectClaudeHooks failed: %v", err)
	}
	after1, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("reading after first run: %v", err)
	}

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("second InjectClaudeHooks failed: %v", err)
	}
	after2, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("reading after second run: %v", err)
	}

	if !bytes.Equal(after1, after2) {
		t.Errorf("InjectClaudeHooks is not idempotent for separate-Bash-groups fixture:\nrun 1:\n%s\nrun 2:\n%s", after1, after2)
	}
}

// TestInjectClaudeHooks_SeparateClaudeShellGroups_NoDuplicate exercises the same F2 bug
// when the fixture already carries claudeShellMatcher ("Bash|PowerShell") groups, bypassing
// the "Bash" rename step entirely.
//
// Rule reconciliation: git-branch count=1 affirms that deduplicateGuardEnvelopes collapsed
// the duplicate introduced by mergeClaudeHookArray when both envelopes already share the
// canonical matcher. Without the fix git-branch count=2.
func TestInjectClaudeHooks_SeparateClaudeShellGroups_NoDuplicate(t *testing.T) {
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": claudeShellMatcher,
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
				map[string]interface{}{
					"matcher": claudeShellMatcher,
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardGitBranchCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": claudeShellMatcher,
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))
	assertSeparateBashGroupsExactlyOneEach(t, data)
}

// TestInjectClaudeHooks_SeparateReadGroups_NoDuplicate exercises the F2 scenario for the
// "Read" matcher: G1 carries a user-only command, G2 carries credential.
// mergeClaudeHookArray appends credential to G1 while G2 still holds credential → duplicated.
// deduplicateGuardEnvelopes must collapse the duplicate and leave the user command intact.
//
// Rule reconciliation: credential count=1 and user-command survival affirm that
// deduplicateGuardEnvelopes removed the duplicate from the second Read envelope without
// disturbing the user-owned command in the first envelope.
// Without the fix credential count=2.
func TestInjectClaudeHooks_SeparateReadGroups_NoDuplicate(t *testing.T) {
	const userReadHook = "echo user-read-hook"
	dir := t.TempDir()
	agentHome := t.TempDir()
	t.Setenv("HOME", agentHome)
	t.Setenv("USERPROFILE", agentHome)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	fixture := map[string]interface{}{
		"hooks": map[string]interface{}{
			"PreToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Read",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": userReadHook}},
				},
				map[string]interface{}{
					"matcher": "Read",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
			"PostToolUse": []interface{}{
				map[string]interface{}{
					"matcher": "Read",
					"hooks":   []interface{}{map[string]interface{}{"type": "command", "command": guardCredentialCmdPSPOSIX}},
				},
			},
		},
	}
	helperWriteJSON(t, filepath.Join(dir, ".claude", "settings.json"), fixture)

	if err := InjectClaudeHooks(dir); err != nil {
		t.Fatalf("InjectClaudeHooks failed: %v", err)
	}

	data := helperReadJSON(t, filepath.Join(dir, ".claude", "settings.json"))

	if n := helperCountClaudeHook(data, "PreToolUse", "Read", guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[Read] credential-guard: want 1, got %d", n)
	}
	if !helperHasClaudeHook(data, "PreToolUse", "Read", userReadHook) {
		t.Error("PreToolUse[Read] user hook disappeared after migration")
	}
	if n := helperCountClaudeHook(data, "PostToolUse", "Read", guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PostToolUse[Read] credential-guard: want 1, got %d", n)
	}
}

// assertSeparateBashGroupsExactlyOneEach checks that PreToolUse/claudeShellMatcher has exactly
// one credential and one git-branch guard, and PostToolUse/claudeShellMatcher has exactly one
// credential guard. Used by all ML-2C Bash/claudeShellMatcher scenarios.
func assertSeparateBashGroupsExactlyOneEach(t *testing.T, data map[string]interface{}) {
	t.Helper()
	if n := helperCountClaudeHook(data, "PreToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] credential-guard: want 1, got %d", claudeShellMatcher, n)
	}
	if n := helperCountClaudeHook(data, "PreToolUse", claudeShellMatcher, guardGitBranchCmdPSPOSIX); n != 1 {
		t.Errorf("PreToolUse[%s] git-branch-guard: want 1, got %d", claudeShellMatcher, n)
	}
	if n := helperCountClaudeHook(data, "PostToolUse", claudeShellMatcher, guardCredentialCmdPSPOSIX); n != 1 {
		t.Errorf("PostToolUse[%s] credential-guard: want 1, got %d", claudeShellMatcher, n)
	}
}

// TestAgentFilePath_MatchesInjectRulesForTool verifies that AgentFilePath returns the
// same project-relative destination path that InjectRulesForTool uses when writing the
// governance rules file.
//
// For each tool, InjectRulesForTool is called in an isolated temp dir and then
// os.Stat is used to confirm the file exists exactly at filepath.Join(dir, AgentFilePath(tool)).
// This is a behavioral (not a mirror-comparison) test: if InjectRulesForTool ever uses a
// different path than what AgentFilePath returns, the Stat will fail.
//
// Rule reconciliation: affirms that AgentFilePath and InjectRulesForTool share a
// single source of truth (agentFiles, via the AgentFilePath accessor) — the single-source
// invariant introduced by ML-1B audit correction 1 to remove the preCheckAgentFiles copy
// in internal/commands/init.go.
func TestAgentFilePath_MatchesInjectRulesForTool(t *testing.T) {
	for tool := range agentFiles {
		tool := tool
		t.Run(tool, func(t *testing.T) {
			toolDir := t.TempDir()
			if err := InjectRulesForTool(tool, toolDir); err != nil {
				t.Fatalf("InjectRulesForTool(%q): %v", tool, err)
			}
			relPath, ok := AgentFilePath(tool)
			if !ok {
				t.Fatalf("AgentFilePath(%q) returned ok=false after InjectRulesForTool succeeded", tool)
			}
			dest := filepath.Join(toolDir, relPath)
			if _, err := os.Stat(dest); err != nil {
				t.Errorf("expected file at %q (AgentFilePath result), not found: %v", dest, err)
			}
		})
	}

	// Tools without a rules file must return ok=false.
	for _, bogus := range []string{"antigravity", "kiro", "opencode", "not-a-tool"} {
		if _, ok := AgentFilePath(bogus); ok {
			t.Errorf("AgentFilePath(%q): ok=true, want false (tool has no governance rules file)", bogus)
		}
	}
}

// TestAgentProtocol_NoGitAddDotOrAddAll affirms that the generated "Agent Protocol"
// block does not contain whole-tree staging instructions ('git add .' or 'git add -A')
// and does contain 'trackfw push'.
//
// Rule reconciliation: affirms D5 (ADR-2026-11-26) — the guard denies 'git add .'
// and 'git add -A'; any agent that follows an instruction containing either form
// would be blocked. This test fails on the pre-ML-1E text, which contained
// 'git add . && trackfw commit ... && trackfw push' in the bootstrap block.
//
// Arm: the generated rules block must NOT contain 'git add .' (whole-tree) and must
// contain 'trackfw push'.
// Counter-arm: the test is applied to the flat-namespacing path (no --agent flag),
// which is the common case; by_agent namespacing generates the same bootstrap block.
func TestAgentProtocol_NoGitAddDotOrAddAll(t *testing.T) {
	block := trackfwRulesBlock("", "flat", nil)

	// whole-tree staging: 'git add .' where dot is followed by whitespace or end-of-string
	// This matches 'git add . &&', 'git add .\n', 'git add . ' but not 'git add .gitignore'.
	wholeTreeRe := regexp.MustCompile(`\bgit add \.(\s|\z)`)
	if wholeTreeRe.MatchString(block) {
		t.Errorf("generated Agent Protocol contains whole-tree 'git add .': found in %q",
			wholeTreeRe.FindString(block))
	}

	if strings.Contains(block, "git add -A") {
		t.Errorf("generated Agent Protocol contains 'git add -A'")
	}

	if !strings.Contains(block, "trackfw push") {
		t.Errorf("generated Agent Protocol must contain 'trackfw push'")
	}
}

// TestAgentProtocol_NoFixedPathList affirms that the generated "Agent Protocol"
// block does not contain the old fixed path list ".gitattributes docs scripts vault".
// Using a fixed list leaves out AI-tool directories (.claude/, AGENTS.md, etc.) that
// init writes when --ai-tools are selected (ML-1F, ADR-2026-11-26).
//
// Rule reconciliation: affirms D5+ML-1F — bootstrap instructions must say
// "git add <each path>" rather than enumerating a fixed set.
// Arm: the test fails on the pre-ML-1F text which contained the fixed list.
// Counter-arm: TestAgentProtocol_NoGitAddDotOrAddAll confirms 'trackfw push' is still present.
func TestAgentProtocol_NoFixedPathList(t *testing.T) {
	block := trackfwRulesBlock("", "flat", nil)

	if strings.Contains(block, ".gitattributes docs scripts vault") {
		t.Errorf("generated Agent Protocol must not contain the fixed path list '.gitattributes docs scripts vault'; use the generic 'each path listed by git status --short' form instead")
	}
}
