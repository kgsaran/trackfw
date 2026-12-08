package opencodeplugin_test

// opencodeplugin_jsruntime_test.go — ML-5E2 (REQ-2026-11-17)
//
// End-to-end tests that load the embedded trackfw-guard.js asset into a real
// Node.js (or Bun) runtime and exercise the hook callback.
//
// Prerequisites:
//   - A working `node` (or `bun`) binary reachable via PATH.
//     The test calls `node --version` to prove the runtime is functional, and
//     calls t.Skip explicitly when no runtime is found or the version probe fails.
//   - CI fact: the `go` job in .github/workflows/quality.yml (line 33) runs on
//     ubuntu-latest with no setup-node step; the Windows job (line 146) runs
//     setup-node@v7 (line 169). Both have node. Tests do NOT skip in CI.
//     Skip only on dev machines where node is absent or broken (dylib issues, etc.).
//
// Fake `trackfw` binary:
//   Uses the helper-process pattern: the test binary itself is copied to a temp
//   dir as `trackfw` / `trackfw.exe`. When invoked with TRACKFW_FAKE_GUARD=1,
//   TestMain exits early (before m.Run) with the fake behaviour:
//     - reads stdin
//     - writes stdin to TRACKFW_STDIN_CAPTURE (env) if set
//     - exits 2 when stdin contains TRACKFW_FAKE_SECRET, else exits 0
//   This is Windows-safe: node spawnSync finds `trackfw.exe` on Windows just as
//   it finds `trackfw` on Unix — no shell needed, no .bat wrapper.
//
// macOS path note: t.TempDir() on macOS returns a path under /var/folders/...,
// but Node's require() resolves __filename via realpath, which follows the
// /var → /private/var symlink. All paths passed to node are evaluated through
// filepath.EvalSymlinks so the Go-constructed paths and node's view agree.
//
// arm3 root cause note: on macOS, Homebrew places both `node` and `trackfw` in
// /opt/homebrew/bin. If that dir is in PATH for the node subprocess, spawnSync
// finds the real trackfw and exits 0 instead of ENOENT. nodeEnvNoTrackfw must
// NOT include the node binary's directory — Go calls node via its absolute path
// so PATH need not contain it.
//
// Reconciliation rule: each sub-test carries a one-sentence "Conclusion".

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kgsaran/trackfw/internal/guard"
	"github.com/kgsaran/trackfw/internal/opencodeplugin"
)

// TestMain is the helper-process entry point for the fake `trackfw` binary.
// When TRACKFW_FAKE_GUARD=1 the test binary is running as the fake binary;
// it handles the request and exits before m.Run() so no tests are executed.
// Without the env var this is a normal test run.
//
// Guard routing (ML-1B):
//   - "trackfw guard write-scope": runs the REAL guard.RunWriteScope in-process, so the
//     frozen-path check executes correctly. Requires a trackfw.yaml in the project root
//     used by the write-scope tests.
//   - "trackfw guard credential" / "git-branch": existing fake behaviour (secret check).
//   - TRACKFW_WSCOPE_CAPTURE: when set, the write-scope stdin payload is appended
//     (one JSON line) to that file before RunWriteScope runs.
func TestMain(m *testing.M) {
	if os.Getenv("TRACKFW_FAKE_GUARD") != "1" {
		os.Exit(m.Run())
	}
	// Acting as fake trackfw binary: "trackfw guard <cmd> [args...]"
	guardCmd := ""
	if len(os.Args) >= 3 && os.Args[1] == "guard" {
		guardCmd = os.Args[2]
	}

	if guardCmd == "write-scope" {
		// write-scope: use the real guard so frozen-path logic applies.
		// Capture stdin first (tee pattern: read all, then replay through a bytes.Reader).
		input, _ := io.ReadAll(os.Stdin)
		if cap := os.Getenv("TRACKFW_WSCOPE_CAPTURE"); cap != "" {
			// Append mode: each call adds one JSON line so multi-target patch tests can
			// count calls and inspect each payload independently.
			f, err := os.OpenFile(cap, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err == nil {
				_, _ = f.Write(bytes.TrimRight(input, "\n"))
				_, _ = f.WriteString("\n")
				_ = f.Close()
			}
		}
		code := guard.RunWriteScope(bytes.NewReader(input), 2*time.Second, os.Stderr)
		os.Exit(code)
	}

	// credential / git-branch: existing fake behaviour.
	input, _ := io.ReadAll(os.Stdin)
	if cap := os.Getenv("TRACKFW_STDIN_CAPTURE"); cap != "" {
		_ = os.WriteFile(cap, input, 0644)
	}
	secret := os.Getenv("TRACKFW_FAKE_SECRET")
	if secret != "" && bytes.Contains(input, []byte(secret)) {
		os.Exit(2)
	}
	os.Exit(0)
}

// jsSecretToken assembles a fake Google API key at runtime so it does not
// appear as a literal string (which would trigger the credential guard on
// this source file).
func jsSecretToken() string {
	return "AIza" + strings.Repeat("F", 35)
}

// findNodeRuntime returns the path to the first working JS runtime (node, bun).
// Returns "" if none is found or functional.
func findNodeRuntime() string {
	for _, name := range []string{"node", "bun"} {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		cmd := exec.Command(p, "--version")
		cmd.Env = os.Environ()
		if _, err := cmd.Output(); err != nil {
			continue
		}
		return p
	}
	return ""
}

// writeAsset writes the project-scoped plugin asset into pluginDir and returns
// the absolute, symlink-resolved path to the .js file.
func writeAsset(t *testing.T, pluginDir string) string {
	t.Helper()
	content := opencodeplugin.RenderProject()
	jsPath := filepath.Join(pluginDir, "trackfw-guard.js")
	if err := os.WriteFile(jsPath, content, 0644); err != nil {
		t.Fatalf("write trackfw-guard.js: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(jsPath)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", jsPath, err)
	}
	return resolved
}

// writeFakeTrackfw copies the test binary into a temp dir as "trackfw" (or
// "trackfw.exe" on Windows) and returns that directory. When invoked with
// TRACKFW_FAKE_GUARD=1 the binary acts as the fake guard (see TestMain).
func writeFakeTrackfw(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	// Resolve symlinks — necessary on some platforms where the test binary
	// is under a symlinked path.
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatalf("EvalSymlinks(exe): %v", err)
	}

	name := "trackfw"
	if runtime.GOOS == "windows" {
		name = "trackfw.exe"
	}
	dst := filepath.Join(dir, name)

	src, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("reading test binary %s: %v", exe, err)
	}
	if err := os.WriteFile(dst, src, 0755); err != nil {
		t.Fatalf("writing fake trackfw to %s: %v", dst, err)
	}
	return dir
}

// nodeEnv builds the env slice for running node: PATH with fakeTrackfwDir first,
// plus existing env, minus OPENCODE_CONFIG_DIR/XDG_CONFIG_HOME. Also sets the
// TRACKFW_FAKE_GUARD=1 env var so the copied test binary acts as the fake guard.
func nodeEnv(fakeTrackfwDir, fakeSecret string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k := strings.SplitN(kv, "=", 2)[0]
		switch k {
		case "OPENCODE_CONFIG_DIR", "XDG_CONFIG_HOME",
			"TRACKFW_FAKE_GUARD", "TRACKFW_FAKE_SECRET",
			"TRACKFW_STDIN_CAPTURE", "TRACKFW_WSCOPE_CAPTURE":
			continue
		}
		env = append(env, kv)
	}
	// Prepend fakeTrackfwDir to PATH so our fake trackfw wins over any real one.
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			env[i] = "PATH=" + fakeTrackfwDir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			goto pathSet
		}
	}
	env = append(env, "PATH="+fakeTrackfwDir)
pathSet:
	env = append(env,
		"TRACKFW_FAKE_GUARD=1",
		"TRACKFW_FAKE_SECRET="+fakeSecret,
	)
	return env
}

// nodeEnvNoTrackfw builds an env where trackfw is NOT in PATH.
// nodeBinDir is intentionally NOT included: the Go test runner calls node via its
// absolute path, so node does not need to be on PATH. Excluding nodeBinDir avoids
// accidentally including the same directory that holds the real `trackfw` binary
// (e.g. /opt/homebrew/bin on macOS contains both node and trackfw).
// This is used by arm3 to prove that the plugin throws on ENOENT.
func nodeEnvNoTrackfw(fakeSecret string) []string {
	// Use only OS-provided system dirs that will not contain trackfw.
	minDirs := []string{"/usr/bin", "/bin"}
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		minDirs = append(minDirs, "/usr/sbin", "/sbin")
	}
	minPath := strings.Join(minDirs, string(os.PathListSeparator))

	var env []string
	for _, kv := range os.Environ() {
		k := strings.SplitN(kv, "=", 2)[0]
		switch k {
		case "PATH", "OPENCODE_CONFIG_DIR", "XDG_CONFIG_HOME",
			"TRACKFW_FAKE_GUARD", "TRACKFW_FAKE_SECRET",
			"TRACKFW_STDIN_CAPTURE", "TRACKFW_WSCOPE_CAPTURE":
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"PATH="+minPath,
		"TRACKFW_FAKE_SECRET="+fakeSecret,
		// Intentionally NO TRACKFW_FAKE_GUARD=1 — trackfw is not in PATH at all.
	)
	return env
}

// runNodeDriver writes a node.js driver script and runs it with the given env.
// Returns (stdout, stderr, exit code).
func runNodeDriver(t *testing.T, nodeRuntime, driverContent string, env []string) (string, string, int) {
	t.Helper()
	driverDir := t.TempDir()
	driverPath := filepath.Join(driverDir, "driver.js")
	if err := os.WriteFile(driverPath, []byte(driverContent), 0644); err != nil {
		t.Fatalf("write driver.js: %v", err)
	}
	cmd := exec.Command(nodeRuntime, driverPath)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run() // ignore error; we check exit code via ProcessState
	rc := cmd.ProcessState.ExitCode()
	return stdout.String(), stderr.String(), rc
}

// makeV2Driver returns a V2-style node driver that:
//   - requires the plugin from pluginPath
//   - fires the hook callback with the given tool and inputJSON
//   - exits 1 if the hook throws, 0 otherwise
//   - writes "THREW: <msg>" to stderr when it throws
func makeV2Driver(pluginPath, projectDir, tool, inputJSON string) string {
	return fmt.Sprintf(`"use strict"
const plugin = require(%q)
const projectDir = %q
let threw = false
let throwMsg = ""
const ctx = {
  location: { project: { directory: projectDir } },
  tool: {
    hook: async function(event, cb) {
      try {
        await cb({ tool: %q, input: %s })
      } catch(e) {
        threw = true
        throwMsg = e.message
      }
    }
  }
}
plugin.setup(ctx).then(function() {
  if (threw) {
    process.stderr.write("THREW: " + throwMsg + "\n")
    process.exit(1)
  }
  process.exit(0)
}).catch(function(e) {
  process.stderr.write("SETUP_ERR: " + e.message + "\n")
  process.exit(1)
})
`, pluginPath, projectDir, tool, inputJSON)
}

// makeV2DriverWithSession returns a V2-style node driver that injects a
// ctx.session mock in addition to the standard ctx. sessionInfoJSON is a JS
// expression that ctx.session.get resolves to (e.g. `{parentID:"p1"}` for a
// subagent, `{id:"main"}` for a main session, `null` for a 404-equivalent).
// If sessionThrows is true, ctx.session.get rejects with an error instead.
// sessionID is set in the hook event (event.sessionID).
// agentVal is set in the hook event (event.agent).
func makeV2DriverWithSession(pluginPath, projectDir, tool, inputJSON, sessionID, agentVal, sessionInfoJSON string, sessionThrows bool) string {
	var sessionGetBody string
	if sessionThrows {
		sessionGetBody = `return Promise.reject(new Error("test: session query error"))`
	} else {
		sessionGetBody = fmt.Sprintf("return Promise.resolve(%s)", sessionInfoJSON)
	}
	return fmt.Sprintf(`"use strict"
const plugin = require(%q)
const projectDir = %q
let threw = false
let throwMsg = ""
const ctx = {
  location: { project: { directory: projectDir } },
  tool: {
    hook: async function(event, cb) {
      try {
        await cb({ tool: %q, input: %s, sessionID: %q, agent: %q })
      } catch(e) {
        threw = true
        throwMsg = e.message
      }
    }
  },
  session: {
    get: function(input) {
      %s
    }
  }
}
plugin.setup(ctx).then(function() {
  if (threw) {
    process.stderr.write("THREW: " + throwMsg + "\n")
    process.exit(1)
  }
  process.exit(0)
}).catch(function(e) {
  process.stderr.write("SETUP_ERR: " + e.message + "\n")
  process.exit(1)
})
`, pluginPath, projectDir, tool, inputJSON, sessionID, agentVal, sessionGetBody)
}

// makeWSProjectDir creates a temp dir with a minimal trackfw.yaml, suitable for
// write-scope tests that use the real RunWriteScope guard.
func makeWSPluginProjectDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// Minimal trackfw.yaml required for RunWriteScope to find a project root.
	if err := os.WriteFile(filepath.Join(dir, "trackfw.yaml"), []byte("# trackfw\n"), 0644); err != nil {
		t.Fatalf("write trackfw.yaml: %v", err)
	}
	return dir
}

// makeN5WSPluginProjectDir creates a temp dir with a trackfw.yaml that declares
// "notes.txt" as a custom frozen path for subagents via write_scope.frozen_paths_subagent.
// Used by the N5 bite arm (arm53) to prove the last-component strip is checked.
// Returns the symlink-resolved path so Go and Node paths agree (macOS /var → /private/var).
func makeN5WSPluginProjectDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	yaml := "# trackfw\nwrite_scope:\n  frozen_paths_subagent:\n    - notes.txt\n"
	if err := os.WriteFile(filepath.Join(dir, "trackfw.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatalf("makeN5WSPluginProjectDir: write trackfw.yaml: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("makeN5WSPluginProjectDir: EvalSymlinks: %v", err)
	}
	return resolved
}

// nodeEnvWS builds the env for write-scope arms: fake trackfw (TRACKFW_FAKE_GUARD=1)
// plus HOME/USERPROFILE/CODEX_HOME/XDG_CONFIG_HOME isolated to tmpDir so the real
// RunWriteScope doesn't pick up any real config.
func nodeEnvWS(fakeTrackfwDir, wsCapture, tmpDir string) []string {
	env := nodeEnv(fakeTrackfwDir, "" /* no fake secret — write-scope uses real guard */)
	// Isolate config dirs so RunWriteScope doesn't see real leases/yaml outside the test.
	for i, kv := range env {
		k := strings.SplitN(kv, "=", 2)[0]
		switch k {
		case "HOME":
			env[i] = "HOME=" + tmpDir
		case "USERPROFILE":
			env[i] = "USERPROFILE=" + tmpDir
		case "CODEX_HOME":
			env[i] = "CODEX_HOME=" + tmpDir
		}
	}
	env = append(env,
		"CODEX_HOME="+tmpDir,
		"XDG_CONFIG_HOME="+tmpDir,
	)
	if wsCapture != "" {
		env = append(env, "TRACKFW_WSCOPE_CAPTURE="+wsCapture)
	}
	return env
}

// makeV1DriverWithSession returns a V1-style node driver that calls plugin.server()
// with a mock client whose session.get returns the given session data.
//
//   - sessionDataJSON: JS expression for `{data: <value>, error: null}` (use `null` to simulate a 404-like error response)
//   - sessionThrows: when true, client.session.get rejects with an error
//   - noClient: when true, the client field is omitted entirely (tests the missing-client path)
//   - sessionHasParentID: when true, `data` includes `parentID: "parent1"` (makes it a subagent in V1)
//
// The driver fires "tool.execute.before" with hookInput.tool=tool, hookInput.sessionID=sessionID,
// hookOutput.args=inputArgs (parsed from inputJSON).
func makeV1DriverWithSession(pluginPath, projectDir, tool, inputJSON, sessionID, sessionDataJSON string, sessionThrows, noClient bool) string {
	var clientExpr string
	if noClient {
		clientExpr = "undefined"
	} else if sessionThrows {
		clientExpr = `{ session: { get: function() { return Promise.reject(new Error("test: V1 session error")) } } }`
	} else {
		clientExpr = fmt.Sprintf(
			`{ session: { get: function() { return Promise.resolve(%s) } } }`,
			sessionDataJSON,
		)
	}
	return fmt.Sprintf(`"use strict"
const plugin = require(%q)
const projectDir = %q
let threw = false
let throwMsg = ""
plugin.server({ directory: projectDir, worktree: projectDir, client: %s }).then(function(hooks) {
  var hook = hooks["tool.execute.before"]
  if (!hook) {
    process.stderr.write("SETUP_ERR: no tool.execute.before hook\n")
    process.exit(1)
  }
  return hook({ tool: %q, sessionID: %q }, { args: %s })
}).then(function() {
  process.exit(0)
}).catch(function(e) {
  process.stderr.write("THREW: " + e.message + "\n")
  process.exit(1)
})
`, pluginPath, projectDir, clientExpr, tool, sessionID, inputJSON)
}

// TestOpenCodePlugin_JSRuntime exercises the embedded trackfw-guard.js asset
// through a real Node.js runtime.
//
// Sub-tests:
//
//	arm1_shell_secret_throws     — secret in shell tool → plugin throws → exit 1; stderr contains "operation blocked"
//	arm2_innocuous_passes        — innocuous shell command → no throw → exit 0, empty stdout
//	arm3_enoent_throws           — trackfw not in PATH → ENOENT → plugin throws "not found" → exit 1
//	arm4_write_self_throws       — write to plugin file → D4 self-protection → exit 1; stderr contains "D4"
//	arm5_read_payload_structure  — read tool → payload has hook_source:"opencode" + abs file_path
//	arm6_plugin_dir_sibling_throws   — write to sibling in plugins/ dir → D4 dir protection → exit 1
//	arm7_opencode_json_uppercase_throws — write to OPENCODE.JSON (darwin) → D4 case-insensitive → exit 1
//	arm8_symlink_to_plugin_throws — write via symlink pointing to plugin → D4 realpath → exit 1
//	arm9_patch_header_plugin_throws   — patch with *** Update File targeting plugin → D4 → exit 1
//	arm10_patch_innocent_no_self_throw — patch targeting innocent file → no self-protection throw
//	arm11_webfetch_secret_throws      — webfetch URL containing secret → credential guard → exit 1
//	arm12_websearch_secret_throws     — websearch query containing secret → credential guard → exit 1
//	arm24_mention_zpfx_throws         — +++ z/.opencode/plugins/x.js (git apply -pN bypass) → mention layer fires D4 → exit 1
//	arm25_mention_mixedcase_throws    — +++ z/.OpenCode/Plugins/x.js (mixed case) → mention layer fires D4 → exit 1
//	arm26_opencode_notes_no_throw     — patch touching src/opencode-notes.md → "opencode" substring, not a protected pattern → no throw
//	arm27_octal_zprefix_throws        — +++ "z/\056opencode/plugins/x.js" (octal-encoded dot, z/ prefix) → D4 self-protection → exit 1
//	arm28_octal_in_body_throws        — octal \056opencode in patch body (innocent header) → D4 from mention scan octal decode → exit 1
//	arm29_global_dir_mention_throws   — patch body mentioning <OPENCODE_CONFIG_DIR>/plugins/x.js → global-dir pattern in mention scan → exit 1
//	arm30_mode120000_throws           — patch with "new file mode 120000" (symlink creation) → D4 self-protection → exit 1 (N7a-ML5I7)
//	arm31_dangling_symlink_write_throws — write to dangling symlink targeting protected dir → D4 via realpathOrParent fix → exit 1 (N7b-ML5I7)
//	arm32_nfd_unicode_throws          — write via NFD path to NFC protected dir → D4 after NFC normalisation → exit 1; darwin only (N8-ML5I7)
//	arm33_delete_opencode_patch_throws — patch deleting .opencode ancestor → D4 reverse-containment check → exit 1 (N9-ML5I7)
//
// Write-scope arms (ML-1B, REQ-2026-11-24):
//
//	arm34_wscope_subagent_frozen_throws — subagent write to .claude/settings.json → write-scope denies frozen path → exit 1
//	arm35_wscope_subagent_free_passes   — subagent write to src/main.go → write-scope allows free path → exit 0
//	arm36_wscope_main_session_passes    — main session (no parentID) write to .claude/settings.json → no agent_id → not checked → exit 0
//	arm37_wscope_fork_passes            — fork session (parentID+fork set) write to .claude/settings.json → not subagent → exit 0
//	arm38_wscope_session_throws_frozen  — session.get throws, write to .claude/settings.json → fail-closed → subagent → denied → exit 1
//	arm39_wscope_session_throws_free    — session.get throws, write to src/main.go → fail-closed → subagent → free path → exit 0
//	arm40_wscope_subagent_edit_frozen   — subagent edit to .claude/settings.json → "Edit" PascalCase → denied → exit 1
//	arm41_wscope_patch_two_targets      — patch two targets: free then frozen → denied at second → exit 1
//	arm42_wscope_patch_delete_frozen    — patch Delete File .claude/settings.json → denied → exit 1
//	arm43_wscope_patch_n5_stripped      — patch +++ z/.claude/settings.json → N5 strips leading "z/" → denied → exit 1
//	arm44_wscope_patch_free_passes      — patch two free targets → allowed → exit 0
//	arm45_wscope_payload_capture        — write-scope payload has correct agent_id and tool_name fields
//	arm46_wscope_v1_subagent_frozen     — V1 server: parentID set → subagent → frozen path denied
//	arm47_wscope_v1_main_passes         — V1 server: no parentID → main session → frozen path allowed
//	arm48_wscope_v1_session_throws      — V1 server: session.get throws → fail-closed → frozen denied
//	arm49_wscope_v1_error_response      — V1 server: data=undefined,error={msg} → sub=true → frozen denied
//	arm50_wscope_v1_no_client           — V1 server: client absent → fail-closed → frozen denied (bite proof for #1 fix)
//	arm51_wscope_v1_fork_treated_as_sub — V1 server: parentID set (Rd-8: fork=parentID) → sub=true → denied
//	arm52_wscope_unknown_session        — sentinel: session throws + empty sessionID → agent_id="opencode-unknown-session"
//
// Write-scope corrective arms (ML-1B corretivo, REQ-2026-11-24):
//
//	arm53_wscope_patch_n5_last_component — +++ z/notes.txt + frozen_paths_subagent=[notes.txt] → 2 captured lines (last-component strip denied)
//	arm54_wscope_patch_n5_control        — +++ src/notes/readme.md → 3 captured calls all allowed (loop reaches last component without over-blocking)
//	arm55_wscope_patch_move_to_frozen    — *** Move to: .claude/settings.json → denied (last captured is .claude/settings.json)
//	arm56_wscope_patch_rename_from_frozen — rename from .claude/settings.json in diff --git → denied
//	arm57_wscope_write_no_path_subagent  — subagent write without filePath/path → fail-closed → "write target path absent" → exit 1
//	arm58_wscope_write_no_path_main_ok   — main session write without filePath/path → not denied by write-scope → exit 0
//	arm59_wscope_v957_trackfwyaml        — V957: subagent Write to trackfw.yaml → D1 component → denied
//	arm60_wscope_v958_yaml_component     — V958: subagent Write to trackfw.yaml/x → D1 component → denied
//	arm61_wscope_v960_uppercase_yaml     — V960: subagent Write to TRACKFW.YAML → D1 EqualFold → denied
//	arm62_wscope_v961_yaml_fixture_upper — V961: TRACKFW.YAML fixture → frozen path → denied (case-insensitive FS only)
//	arm63_wscope_v963_dir_yaml           — V963: dir trackfw.yaml → ErrNotRegularFile → denied
//	arm64_wscope_v965_symlink_yaml       — V965: symlink trackfw.yaml→real → frozen path → denied
//	arm65_wscope_v966_no_project         — V966: Write trackfw.yaml, no project → D1 component → denied
func TestOpenCodePlugin_JSRuntime(t *testing.T) {
	nodeRuntime := findNodeRuntime()
	if nodeRuntime == "" {
		t.Skip("no working JS runtime (node/bun) found — skipping JS runtime tests")
	}

	secret := jsSecretToken()
	fakeDir := writeFakeTrackfw(t)

	// Plugin asset path (symlink-resolved for macOS /var → /private/var).
	pluginDir := t.TempDir()
	pluginPath := writeAsset(t, pluginDir)

	// Project dir (symlink-resolved).
	projectDirRaw := t.TempDir()
	projectDir, err := filepath.EvalSymlinks(projectDirRaw)
	if err != nil {
		t.Fatalf("EvalSymlinks(projectDir): %v", err)
	}

	env := nodeEnv(fakeDir, secret)

	// wsProjectDir: project dir with trackfw.yaml for write-scope arms (ML-1B).
	// write-scope guard needs trackfw.yaml to find the project root.
	wsProjectDir := makeWSPluginProjectDir(t)
	wsProjectDir, err = filepath.EvalSymlinks(wsProjectDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(wsProjectDir): %v", err)
	}

	t.Run("arm1_shell_secret_throws", func(t *testing.T) {
		// Conclusion: shell tool with secret in command → fake trackfw exits 2 →
		// plugin throws with "operation blocked" message → driver exits 1.
		driver := makeV2Driver(pluginPath, projectDir, "shell",
			fmt.Sprintf(`{ command: %q }`, "echo "+secret))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, env)
		if rc == 0 {
			t.Fatalf("arm1: expected plugin to throw for secret in shell; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: throw is from guard block, not from ENOENT.
		if !strings.Contains(stderr, "THREW:") {
			t.Errorf("arm1: expected THREW: prefix in stderr; got %q", stderr)
		}
		if strings.Contains(stderr, "not found") {
			t.Errorf("arm1: threw ENOENT instead of guard block; stderr=%q", stderr)
		}
		// A5: guard block message must contain "operation blocked"
		if !strings.Contains(stderr, "operation blocked") {
			t.Errorf("arm1: expected 'operation blocked' in guard throw message; got %q", stderr)
		}
	})

	t.Run("arm2_innocuous_passes", func(t *testing.T) {
		// Conclusion: innocuous shell command → fake trackfw exits 0 → plugin does
		// not throw → driver exits 0 with empty stdout (D2 invariant).
		driver := makeV2Driver(pluginPath, projectDir, "shell",
			`{ command: "echo hello" }`)
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, env)
		if rc != 0 {
			t.Fatalf("arm2: expected pass for innocuous command; got rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("arm2: D2 invariant — stdout must be empty on pass; got %q", stdout)
		}
	})

	t.Run("arm3_enoent_throws", func(t *testing.T) {
		// Conclusion: minimal PATH without trackfw → spawnSync returns ENOENT →
		// plugin throws "trackfw not found" → driver exits 1.
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		driver := makeV2Driver(pluginPath, projectDir, "shell",
			`{ command: "echo hello" }`)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm3: expected throw when trackfw absent from PATH; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: throw is specifically ENOENT ("not found"), not a guard block.
		if !strings.Contains(stderr, "not found") && !strings.Contains(stderr, "ENOENT") {
			t.Errorf("arm3: expected ENOENT/not-found in stderr; got %q", stderr)
		}
	})

	t.Run("arm4_write_self_throws", func(t *testing.T) {
		// Conclusion: write tool targeting the plugin file → D4 selfProtect fires
		// before runGuard (which would need trackfw) → driver exits 1 with D4 message.
		// Uses nodeEnvNoTrackfw so that if D4 were to regress, the fall-through to
		// spawnSync would also throw (ENOENT) rather than pass silently.
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, pluginPath))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm4: expected D4 self-protection throw for write to plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: throw message names D4 self-protection, not ENOENT.
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm4: expected D4 self-protection in stderr; got %q (possible ENOENT if D4 regressed)", stderr)
		}
	})

	t.Run("arm5_read_payload_structure", func(t *testing.T) {
		// Conclusion: read tool → plugin sends JSON payload to trackfw with
		// hook_source:"opencode" and absolute tool_input.file_path.
		captureFile := filepath.Join(t.TempDir(), "captured.json")
		envCapture := append(nodeEnv(fakeDir, secret), "TRACKFW_STDIN_CAPTURE="+captureFile)

		// Relative path in input — the plugin should absolutize it.
		driver := makeV2Driver(pluginPath, projectDir, "read",
			`{ path: "some/relative/file.txt" }`)
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envCapture)
		_ = stdout
		if rc != 0 {
			t.Fatalf("arm5: expected driver to pass; got rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
		}

		// Wait briefly for the fake binary to finish writing.
		time.Sleep(100 * time.Millisecond)

		capturedBytes, err := os.ReadFile(captureFile)
		if err != nil {
			t.Fatalf("arm5: reading captured stdin: %v — fake trackfw may not have been called", err)
		}
		capturedStr := strings.TrimSpace(string(capturedBytes))
		if capturedStr == "" {
			t.Fatal("arm5: captured stdin is empty — fake trackfw was not called")
		}

		var payload map[string]json.RawMessage
		if err := json.Unmarshal([]byte(capturedStr), &payload); err != nil {
			t.Fatalf("arm5: captured stdin is not valid JSON: %v\nraw: %q", err, capturedStr)
		}

		// Assert hook_source == "opencode"
		var hookSource string
		if err := json.Unmarshal(payload["hook_source"], &hookSource); err != nil || hookSource != "opencode" {
			t.Errorf("arm5: hook_source: got raw %s, want %q", payload["hook_source"], "opencode")
		}

		// Assert tool_input.file_path is absolute (plugin absolutizes relative paths).
		var toolInput map[string]json.RawMessage
		if err := json.Unmarshal(payload["tool_input"], &toolInput); err != nil {
			t.Fatalf("arm5: parsing tool_input: %v", err)
		}
		var filePath string
		if err := json.Unmarshal(toolInput["file_path"], &filePath); err != nil {
			t.Errorf("arm5: tool_input.file_path missing or invalid: %v", err)
		} else if !filepath.IsAbs(filePath) {
			t.Errorf("arm5: tool_input.file_path must be absolute; got %q", filePath)
		}
	})

	t.Run("arm6_plugin_dir_sibling_throws", func(t *testing.T) {
		// Conclusion: writing any file inside .opencode/plugins/ (e.g. evil.js) →
		// D4 directory protection fires before runGuard → driver exits 1 (F4 fix).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// evil.js is a sibling of trackfw-guard.js in the same plugins/ dir.
		siblingPath := filepath.Join(filepath.Dir(pluginPath), "evil.js")
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, siblingPath))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm6: expected D4 dir-protection throw for sibling plugin; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm6: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm7_opencode_json_uppercase_throws", func(t *testing.T) {
		// Conclusion: on darwin (case-insensitive FS), writing OPENCODE.JSON is the same
		// inode as opencode.json — D4 config-file protection fires via realpath comparison
		// (F2 case fix).
		if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
			t.Skip("case-insensitive FS test only applies on darwin and windows")
		}
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Upper-case form of opencode.json in projectDir.
		upperPath := filepath.Join(projectDir, "OPENCODE.JSON")
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, upperPath))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm7: expected D4 throw for OPENCODE.JSON (case-insensitive); got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm7: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm8_symlink_to_plugin_throws", func(t *testing.T) {
		// Conclusion: writing through a symlink that points to the plugin file → realpath
		// comparison catches the symlink target → D4 fires (F8 fix).
		symlinkPath := filepath.Join(t.TempDir(), "link-to-plugin.js")
		if !symlinkOrSkip(t, pluginPath, symlinkPath) {
			return
		}
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, symlinkPath))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm8: expected D4 throw for symlink to plugin; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm8: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm9_patch_header_plugin_throws", func(t *testing.T) {
		// Conclusion: patch tool with patchText containing "*** Update File:
		// .opencode/plugins/trackfw-guard.js" → D4 patch-header parsing extracts
		// the target and fires self-protection (A7/F5 fix).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Relative path in patch header — the guard resolves it against projectDir.
		patchText := "*** Begin Patch\n*** Update File: .opencode/plugins/trackfw-guard.js\n@@\n-old\n+new\n*** End Patch"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm9: expected D4 throw for patch targeting plugin; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm9: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm10_patch_innocent_no_self_throw", func(t *testing.T) {
		// Conclusion: patch tool targeting an ordinary file does not trigger
		// self-protection — only paths under protected dirs/files are denied.
		captureFile := filepath.Join(t.TempDir(), "captured10.json")
		envCapture := append(nodeEnv(fakeDir, secret), "TRACKFW_STDIN_CAPTURE="+captureFile)
		patchText := "*** Begin Patch\n*** Update File: src/main.go\n@@\n-old\n+new\n*** End Patch"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envCapture)
		_ = stdout
		if rc != 0 {
			t.Fatalf("arm10: expected no self-protection throw for innocent patch; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm11_webfetch_secret_throws", func(t *testing.T) {
		// Conclusion: webfetch tool with URL containing a fake credential → plugin
		// routes it to trackfw guard credential → fake trackfw sees secret in stdin
		// and exits 2 → plugin throws (F6 coverage).
		driver := makeV2Driver(pluginPath, projectDir, "webfetch",
			fmt.Sprintf(`{ url: %q }`, "https://example.com/?key="+secret))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, env)
		if rc == 0 {
			t.Fatalf("arm11: expected throw for webfetch with credential in URL; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "THREW:") {
			t.Errorf("arm11: expected THREW: in stderr; got %q", stderr)
		}
		if strings.Contains(stderr, "not found") {
			t.Errorf("arm11: threw ENOENT instead of guard block; stderr=%q", stderr)
		}
	})

	t.Run("arm12_websearch_secret_throws", func(t *testing.T) {
		// Conclusion: websearch tool with query containing a fake credential → plugin
		// routes websearch via WEBFETCH_TOOLS to trackfw guard credential → fake
		// trackfw sees secret in stdin and exits 2 → plugin throws (ML-5I2 coverage).
		driver := makeV2Driver(pluginPath, projectDir, "websearch",
			fmt.Sprintf(`{ query: %q }`, "site:example.com key="+secret))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, env)
		if rc == 0 {
			t.Fatalf("arm12: expected throw for websearch with credential in query; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "THREW:") {
			t.Errorf("arm12: expected THREW: in stderr; got %q", stderr)
		}
		if strings.Contains(stderr, "not found") {
			t.Errorf("arm12: threw ENOENT instead of guard block; stderr=%q", stderr)
		}
	})

	t.Run("arm13_symlink_projectdir_throws", func(t *testing.T) {
		// Conclusion: when projectDir is a symlink, selfProtect resolves protectedFiles/Dirs
		// via realpathOrParent so a write targeting the REAL path is still blocked (N1 fix).
		realProjectDirRaw := t.TempDir()
		realProjectDir, err := filepath.EvalSymlinks(realProjectDirRaw)
		if err != nil {
			t.Fatalf("EvalSymlinks(realProjectDir): %v", err)
		}
		symlinkProjectDir := filepath.Join(t.TempDir(), "link-to-proj")
		if !symlinkOrSkip(t, realProjectDir, symlinkProjectDir) {
			return
		}
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Target is the REAL opencode.json (not via symlink) — bypasses if protectedFiles not resolved.
		realTarget := filepath.Join(realProjectDir, "opencode.json")
		driver := makeV2Driver(pluginPath, symlinkProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, realTarget))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm13: expected D4 throw for write to real opencode.json via symlinked projectDir; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection message, not ENOENT.
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm13: expected D4 self-protection in stderr (not ENOENT); got %q", stderr)
		}
	})

	t.Run("arm14_symlink_globalconfigdir_throws", func(t *testing.T) {
		// Conclusion: when OPENCODE_CONFIG_DIR is a symlink (dotfile manager pattern),
		// selfProtect resolves protectedDirs via realpathOrParent so a write to the REAL
		// global plugins path is still blocked (N1 fix, Site 2).
		realConfigDirRaw := t.TempDir()
		realConfigDir, err := filepath.EvalSymlinks(realConfigDirRaw)
		if err != nil {
			t.Fatalf("EvalSymlinks(realConfigDir): %v", err)
		}
		symlinkConfigDir := filepath.Join(t.TempDir(), "link-to-cfg")
		if !symlinkOrSkip(t, realConfigDir, symlinkConfigDir) {
			return
		}
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Add OPENCODE_CONFIG_DIR pointing to the SYMLINK dir.
		envNoTrackfw = append(envNoTrackfw, "OPENCODE_CONFIG_DIR="+symlinkConfigDir)
		// Target is the REAL plugins path (not via symlink) — bypasses if protectedDirs not resolved.
		realTarget := filepath.Join(realConfigDir, "plugins", "evil.js")
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, realTarget))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm14: expected D4 throw for write to real global plugins via symlinked OPENCODE_CONFIG_DIR; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection message, not ENOENT.
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm14: expected D4 self-protection in stderr (not ENOENT); got %q", stderr)
		}
	})

	t.Run("arm15_patch_ab_prefix_throws", func(t *testing.T) {
		// Conclusion: patch with unified diff header "+++ b/.opencode/plugins/evil.js" →
		// extractPatchTargets strips the b/ prefix, resolves to protected plugin dir →
		// D4 self-protection throws (N2 fix).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "--- /dev/null\n+++ b/.opencode/plugins/evil.js\n@@\n+var evil=1\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm15: expected D4 throw for patch with b/ prefix targeting plugins; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection, not ENOENT.
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm15: expected D4 self-protection in stderr (not ENOENT); got %q", stderr)
		}
	})

	t.Run("arm16_patch_ab_prefix_control_ok", func(t *testing.T) {
		// Conclusion: patch with "+++ b/src/main.go" (innocuous path after prefix strip) →
		// selfProtect passes, guard called, no throw — N2 fix does not over-block safe patches.
		captureFile := filepath.Join(t.TempDir(), "captured16.json")
		envCapture := append(nodeEnv(fakeDir, secret), "TRACKFW_STDIN_CAPTURE="+captureFile)
		patchText := "--- a/src/main.go\n+++ b/src/main.go\n@@\n-old\n+new\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envCapture)
		_ = stdout
		if rc != 0 {
			t.Fatalf("arm16: expected no throw for patch with b/src/main.go (innocuous); got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm17_all_pathfields_checked", func(t *testing.T) {
		// Conclusion: payload with filePath="innocuous.txt" and path=".opencode/plugins/evil.js" →
		// selfProtect checks ALL path fields, finds the protected path, throws D4 (F7 fix).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ filePath: "innocuous.txt", path: %q }`,
				filepath.Join(projectDir, ".opencode", "plugins", "evil.js")))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm17: expected D4 throw for path=protected-plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection (not ENOENT which would happen if filePath-only was checked).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm17: expected D4 self-protection in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	t.Run("arm18_patch_no_header_throws", func(t *testing.T) {
		// Conclusion: patch/apply_patch with no recognizable patch headers in any string
		// field → fail-closed: D4 throws with "fail-closed" message (F5 fix).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Plain text in patchText — no "***" or "+++"/"---" headers.
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			`{ patchText: "line1\nline2\n" }`)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm18: expected fail-closed throw for patch with no headers; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: fail-closed message (not ENOENT which is the pre-fix behavior).
		if !strings.Contains(stderr, "fail-closed") {
			t.Errorf("arm18: expected fail-closed in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	t.Run("arm19_mixed_patch_rename_to_plugin_throws", func(t *testing.T) {
		// Conclusion: mixed patch whose unified-diff section targets README.md (innocent)
		// but whose git rename section targets .opencode/plugins/evil.js → after ML-5I4
		// fix, diff --git + rename headers are recognized, D4 fires with "D4 self-protection"
		// (before fix: rename headers not recognized → README candidate passes selfProtect
		// → ENOENT from guard, stderr contains "not found" but not "D4 self-protection").
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-old\n+new\n" +
			"diff --git a/x b/.opencode/plugins/evil.js\n" +
			"rename from x\n" +
			"rename to .opencode/plugins/evil.js\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm19: expected D4 throw for mixed patch with rename to plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection (before fix: "not found" from ENOENT after selfProtect passes).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm19: expected D4 self-protection in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	t.Run("arm20_rename_only_to_plugin_throws_d4_not_failclosed", func(t *testing.T) {
		// Conclusion: rename-only patch (diff --git + rename from/to, no +++ header) targeting
		// .opencode/plugins/evil.js → after ML-5I4 fix, rename headers supply candidates and D4
		// fires with "D4 self-protection" (before fix: no recognizable headers → F5 fail-closed
		// throws "fail-closed", which does not contain "D4 self-protection").
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "diff --git a/.opencode/plugins/trackfw-guard.js b/.opencode/plugins/evil.js\n" +
			"rename from .opencode/plugins/trackfw-guard.js\n" +
			"rename to .opencode/plugins/evil.js\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm20: expected D4 throw for rename-only patch to plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection — not the generic fail-closed (pre-fix) message.
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm20: expected D4 self-protection in stderr (pre-fix gives fail-closed); got %q", stderr)
		}
		if strings.Contains(stderr, "fail-closed") {
			t.Errorf("arm20: got fail-closed message — means ML-5I4 fix did not add candidates from rename headers; stderr=%q", stderr)
		}
	})

	t.Run("arm21_rename_innocent_control_ok", func(t *testing.T) {
		// Conclusion: rename patch from src/a.go to src/b.go (both innocent) → selfProtect
		// passes, guard called, fake trackfw exits 0 → no throw (ML-5I4 fix does not over-block).
		captureFile := filepath.Join(t.TempDir(), "captured21.json")
		envCapture := append(nodeEnv(fakeDir, secret), "TRACKFW_STDIN_CAPTURE="+captureFile)
		patchText := "diff --git a/src/a.go b/src/b.go\n" +
			"rename from src/a.go\n" +
			"rename to src/b.go\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envCapture)
		_ = stdout
		if rc != 0 {
			t.Fatalf("arm21: expected no throw for rename of innocent files; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm22_copy_to_plugin_throws", func(t *testing.T) {
		// Conclusion: copy-to patch whose copy-to target is .opencode/plugins/evil.js →
		// ML-5I4 fix recognizes copy from/to headers as candidates → D4 fires with
		// "D4 self-protection" (before fix: no recognizable headers → F5 fail-closed).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "diff --git a/src/template.js b/.opencode/plugins/evil.js\n" +
			"copy from src/template.js\n" +
			"copy to .opencode/plugins/evil.js\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm22: expected D4 throw for copy-to plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection (before fix gives fail-closed).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm22: expected D4 self-protection in stderr (pre-fix gives fail-closed); got %q", stderr)
		}
	})

	t.Run("arm23_quoted_octal_header_throws", func(t *testing.T) {
		// Conclusion: +++ header with C-string-quoted path containing \056 (octal for '.')
		// decodes to .opencode/plugins/evil.js → ML-5I4 unquoteGitPath decodes octal →
		// D4 fires with "D4 self-protection" (before fix: quoted token not decoded, resolves
		// to a path with literal backslash/digits → not in protected dir → ENOENT from guard).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// \056 is octal for '.'; the quoted path decodes to b/.opencode/plugins/evil.js.
		patchText := "--- /dev/null\n+++ \"b/\\056opencode/plugins/evil.js\"\n@@\n+var evil=1\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm23: expected D4 throw for quoted octal path targeting plugin; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection (before fix: "not found" from ENOENT because
		// the unquoted/undecoded token does not resolve to a protected path).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm23: expected D4 self-protection in stderr (pre-fix gives ENOENT or fail-closed); got %q", stderr)
		}
	})

	t.Run("arm24_mention_zpfx_throws", func(t *testing.T) {
		// Conclusion: patch with "+++ z/.opencode/plugins/x.js" header → extractPatchTargets
		// yields candidate "<projectDir>/z/.opencode/plugins/x.js" which is NOT under any
		// protected dir (second layer misses it) — before fix: credential guard called, fake
		// trackfw exits 0 → no throw (rc=0, bypass); after fix: mention layer finds
		// ".opencode/plugin" in lowercased raw text and throws "D4 self-protection" (N5-ML5I5).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "--- /dev/null\n+++ z/.opencode/plugins/x.js\n@@\n+var evil=1\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm24: expected D4 throw for patch with z/-prefixed plugin path; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection from mention layer (not ENOENT from credential guard).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm24: expected D4 self-protection in stderr (pre-fix: rc=0, bypass via z/ prefix); got %q", stderr)
		}
	})

	t.Run("arm25_mention_mixedcase_throws", func(t *testing.T) {
		// Conclusion: patch with "+++ z/.OpenCode/Plugins/x.js" header (mixed case, z/ prefix)
		// → extractPatchTargets yields "<projectDir>/z/.OpenCode/Plugins/x.js"; the z/ prefix
		// defeats directory protection (candidate not under .opencode/plugins/); on Linux the
		// case mismatch also defeats isUnderDir — before fix: bypass (rc=0); after fix: mention
		// layer lowercases the haystack and finds ".opencode/plugin" → "D4 self-protection" (N5-ML5I5).
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		patchText := "--- /dev/null\n+++ z/.OpenCode/Plugins/x.js\n@@\n+var evil=1\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm25: expected D4 throw for patch with z/-prefixed mixed-case plugin path; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection from mention layer (not ENOENT from credential guard).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm25: expected D4 self-protection in stderr (pre-fix: rc=0 on all platforms via z/ bypass); got %q", stderr)
		}
	})

	t.Run("arm26_opencode_notes_no_throw", func(t *testing.T) {
		// Conclusion: patch whose headers and body mention "opencode" only as part of a
		// filename (src/opencode-notes.md) but not any protected pattern
		// (.opencode/plugin, opencode.json) → mention scan does not fire, selfProtect
		// passes, guard called, fake trackfw exits 0 → no throw (N5-ML5I5 control).
		captureFile := filepath.Join(t.TempDir(), "captured26.json")
		envCapture := append(nodeEnv(fakeDir, secret), "TRACKFW_STDIN_CAPTURE="+captureFile)
		patchText := "--- /dev/null\n+++ b/src/opencode-notes.md\n@@\n+# opencode notes\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		stdout, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envCapture)
		_ = stdout
		if rc != 0 {
			t.Fatalf("arm26: expected no throw for patch touching src/opencode-notes.md; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm27_octal_zprefix_throws", func(t *testing.T) {
		// Conclusion: patch with '+++ "z/\056opencode/plugins/x.js"' header — octal \056
		// encodes '.' and the z/ prefix keeps the extracted candidate outside the protected
		// dir after resolve — denied by either the mention-scan octal-decode layer or the
		// decoded-candidate needle scan (N6-ML5I6).
		//
		// Before fix (ML-5I5 only): the mention scan replaces '\' → '/' giving '/056opencode'
		// (no '.opencode/plugin' match), and the extracted candidate resolves to
		// <projectDir>/z/.opencode/plugins/x.js which is NOT under the protected dir →
		// credential guard called → fake trackfw exits 0 → rc=0 (bypass).
		//
		// After fix (ML-5I6): caught by either the second mention haystack (octal decoded) or
		// the extracted-candidate needle scan → D4 self-protection → rc=1.
		patchText := "--- /dev/null\n+++ \"z/\\056opencode/plugins/x.js\"\n@@\n+var evil=1\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, nodeEnv(fakeDir, secret))
		if rc == 0 {
			t.Fatalf("arm27: FAIL before fix — expected D4 throw for octal z/-prefixed plugin path; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection (not ENOENT which is the pre-fix 5I5 behavior when
		// credential guard is called on the bypass candidate and trackfw is absent).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm27: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm28_octal_in_body_throws", func(t *testing.T) {
		// Conclusion: patch with an innocent header (src/main.go) and a body line containing
		// '\056opencode/plugins/x.js' — the body line is not extracted by extractPatchTargets,
		// so only the mention-scan octal-decode layer catches it (N6-ML5I6).
		//
		// Before fix: mention scan replaces '\' → '/' → '/056opencode' → no match → guard
		// called on innocent candidate → fake trackfw exits 0 → rc=0 (bypass).
		//
		// After fix: mention scan also checks an octal-decoded haystack where \056 → '.' →
		// '.opencode/plugin' match → D4 self-protection → rc=1.
		patchText := "--- a/src/main.go\n+++ b/src/main.go\n@@\n+see \"\\056opencode/plugins/x.js\"\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, nodeEnv(fakeDir, secret))
		if rc == 0 {
			t.Fatalf("arm28: FAIL before fix — expected D4 throw for octal in patch body; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection from mention layer (not ENOENT from guard).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm28: expected D4 self-protection in stderr; got %q", stderr)
		}
	})

	t.Run("arm29_global_dir_mention_throws", func(t *testing.T) {
		// Conclusion: when OPENCODE_CONFIG_DIR is set to a temp dir and the patch body
		// mentions <configDir>/plugins/x.js (not in any recognized header), the mention
		// scan fires the global-dir-qualified needle and throws D4 self-protection
		// (global pattern armed in ML-5I6; pattern was present but untested since ML-5I5).
		//
		// This arm always PASSES on ML-5I5 code or later (the global pattern already exists
		// in N5); it adds formal coverage for the code path.
		globalDir := t.TempDir()
		// Use native separator in the path to exercise backslash handling on Windows.
		pluginMention := globalDir + string(filepath.Separator) + "plugins" + string(filepath.Separator) + "x.js"
		// Innocent header so extraction doesn't catch the global dir; only mention scan fires.
		patchText := "--- /dev/null\n+++ b/src/readme.md\n@@\n+install to " + pluginMention + "\n"
		envGlobal := append(nodeEnvNoTrackfw(secret), "OPENCODE_CONFIG_DIR="+globalDir)
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envGlobal)
		if rc == 0 {
			t.Fatalf("arm29: expected D4 throw for patch mentioning global config dir plugins; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: D4 self-protection from mention scan (not ENOENT — trackfw absent but
		// selfProtect fires first; arm exercises the global-dir needle added in N5-ML5I5).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm29: expected D4 self-protection in stderr (global-dir pattern); got %q", stderr)
		}
	})

	t.Run("arm30_mode120000_throws", func(t *testing.T) {
		// Conclusion: patch/apply_patch containing "new file mode 120000" (symlink-creation
		// declaration) is denied by D4 self-protection before header extraction can supply
		// any candidate — after the N7a fix (ML-5I7). Before fix: mention scan misses the
		// target because "./" in the body breaks the needle match, candidates are non-plugin
		// paths from "diff --git a/p b/p" and "+++ b/p", selfProtect passes, guard is
		// called → ENOENT ("not found") instead of "D4 self-protection".
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Patch declares a symlink via "new file mode 120000"; body has .opencode/./plugins/
		// (the "./" segment breaks the mention-scan needle .opencode/plugin → no match
		// without the mode-120000 fix).
		patchText := "diff --git a/p b/p\nnew file mode 120000\n--- /dev/null\n+++ b/p\n@@\n+.opencode/./plugins/evil3.js\n"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm30: expected D4 throw for patch with new file mode 120000; got rc=0 (bypass)")
		}
		// Discriminator: D4 self-protection from mode-120000 check (before fix: "not found"
		// from ENOENT because selfProtect passes when mode-120000 check absent).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm30: expected D4 self-protection in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	t.Run("arm31_dangling_symlink_write_throws", func(t *testing.T) {
		// Conclusion: write through a dangling symlink whose target is under a protected
		// directory is blocked after the N7b fix to realpathOrParent (ML-5I7). Before fix:
		// realpathSync throws for the dangling target, the ancestor walk resolves to the
		// link file itself (not the target), isUnderDir returns false → selfProtect passes
		// → ENOENT from guard instead of "D4 self-protection".
		//
		// Setup: create a dangling symlink inside projectDir pointing to a path under
		// .opencode/plugins/ that does not exist yet.
		danglingLink := filepath.Join(projectDir, "n7_dangling_link")
		// Target is under .opencode/plugins/ — does not exist (dangling).
		symlinkTarget := ".opencode/plugins/evil_via_dangling.js"
		if !symlinkOrSkip(t, symlinkTarget, danglingLink) {
			return
		}
		t.Cleanup(func() { os.Remove(danglingLink) })
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		driver := makeV2Driver(pluginPath, projectDir, "write",
			fmt.Sprintf(`{ path: %q }`, danglingLink))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm31: expected D4 throw for write through dangling symlink to protected dir; got rc=0 (bypass)")
		}
		// Discriminator: D4 self-protection from N7b realpath fix (before fix: "not found"
		// from ENOENT because ancestor walk returns link file path, not target path).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm31: expected D4 self-protection in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	t.Run("arm32_nfd_unicode_throws", func(t *testing.T) {
		// Conclusion: on macOS APFS a write target whose path uses NFD normalization of a
		// component that the protected-dir path has in NFC is blocked after the N8 fix that
		// applies .normalize('NFC') before case folding (ML-5I7). Before fix: toLowerCase()
		// alone does not normalise NFC vs NFD → isUnderDir returns false → ALLOW.
		// APFS is normalization-insensitive (NFC and NFD resolve to the same inode) but
		// normalization-preserving (realpathSync returns the input form without canonicalising).
		if runtime.GOOS != "darwin" {
			t.Skip("N8 NFD/NFC bypass only applies on macOS APFS (normalization-insensitive/preserving FS)")
		}

		// Create a parent dir under which both NFC and NFD forms resolve to the same inode.
		parentRaw := t.TempDir()
		parentDir, err := filepath.EvalSymlinks(parentRaw)
		if err != nil {
			t.Fatalf("EvalSymlinks(parentDir): %v", err)
		}

		// NFC form: é (U+00E9, 2 bytes: C3 A9).  NFD form: e + combining-acute (U+0301, 3 bytes: 65 CC 81).
		nfcSuffix := "éproj" // "éproj" in NFC
		nfdSuffix := "éproj" // NFD form of "é" followed by "proj"

		nfcProjDir := filepath.Join(parentDir, nfcSuffix)
		nfdProjDir := filepath.Join(parentDir, nfdSuffix)

		// Create .opencode/plugins/ under the NFC directory.
		nfcPluginsDir := filepath.Join(nfcProjDir, ".opencode", "plugins")
		if err := os.MkdirAll(nfcPluginsDir, 0755); err != nil {
			t.Fatalf("MkdirAll(nfcPluginsDir): %v", err)
		}
		nfcPluginPath := writeAsset(t, nfcPluginsDir)

		// Write target: NFD form of projectDir + .opencode/plugins/evil_nfd.js.
		// On macOS APFS this resolves to the same dir as the NFC form; on Linux it
		// is a distinct (non-existent) directory and this test is skipped above.
		nfdEvil := filepath.Join(nfdProjDir, ".opencode", "plugins", "evil_nfd.js")

		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// projectDir passed in NFC form; write target in NFD form of same path.
		driver := makeV2Driver(nfcPluginPath, nfcProjDir, "write",
			fmt.Sprintf(`{ path: %q }`, nfdEvil))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm32: N8 bypass — expected D4 throw for NFD write target when protected dir is NFC; got rc=0 (bypass)")
		}
		// Discriminator: D4 self-protection after NFC normalisation (before fix: "not found"
		// from ENOENT because isUnderDir(NFD, NFC) returns false without .normalize('NFC')).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm32: expected D4 self-protection in stderr (pre-fix gives ENOENT, NFD≠NFC in string cmp); got %q", stderr)
		}
	})

	t.Run("arm33_delete_opencode_patch_throws", func(t *testing.T) {
		// Conclusion: a patch that deletes or renames the .opencode ancestor directory is
		// blocked by the N9 reverse-containment check (ML-5I7): isUnderDir(protectedDir,
		// candidate) fires when the candidate (.opencode) contains the protected dir
		// (.opencode/plugins/). Before fix: only the forward check isUnderDir(candidate,
		// protectedDir) is performed; since .opencode is NOT under .opencode/plugins/,
		// selfProtect passes → ENOENT from guard instead of "D4 self-protection".
		envNoTrackfw := nodeEnvNoTrackfw(secret)
		// Patch declares deletion of the .opencode directory (ancestor of plugins/).
		patchText := "*** Begin Patch\n*** Delete File: .opencode\n*** End Patch"
		driver := makeV2Driver(pluginPath, projectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText))
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, envNoTrackfw)
		if rc == 0 {
			t.Fatalf("arm33: expected D4 throw for patch deleting .opencode ancestor; got rc=0 (bypass)")
		}
		// Discriminator: D4 self-protection from reverse-containment check (before fix:
		// "not found" from ENOENT because forward isUnderDir(.opencode, .opencode/plugins/)=false).
		if !strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm33: expected D4 self-protection in stderr (pre-fix gives ENOENT); got %q", stderr)
		}
	})

	// ── Write-scope arms (ML-1B, REQ-2026-11-24) ──────────────────────────────
	// These arms require the real RunWriteScope guard (routed in TestMain) and a
	// project dir with trackfw.yaml (wsProjectDir). Each arm isolates HOME /
	// USERPROFILE / CODEX_HOME / XDG_CONFIG_HOME via nodeEnvWS so the guard
	// doesn't pick up real leases or config outside the test.

	t.Run("arm34_wscope_subagent_frozen_throws", func(t *testing.T) {
		// Conclusion: subagent session (parentID set, fork absent) writes to
		// .claude/settings.json → plugin sets agent_id → write-scope guard finds
		// .claude/settings.json in writeScopeSubagentFrozenRelPaths → denied → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-arm34", "agent-arm34",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm34: expected write-scope deny for subagent write to frozen path; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: throw is from write-scope, not from ENOENT or D4.
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm34: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		if strings.Contains(stderr, "not found") || strings.Contains(stderr, "D4 self-protection") {
			t.Errorf("arm34: unexpected ENOENT or D4 message; got %q", stderr)
		}
	})

	t.Run("arm35_wscope_subagent_free_passes", func(t *testing.T) {
		// Conclusion: subagent session writes to src/main.go (not in frozen list) →
		// write-scope allows → no throw → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		freePath := filepath.Join(wsProjectDir, "src", "main.go")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, freePath),
			"sess-arm35", "agent-arm35",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm35: expected write-scope allow for subagent write to free path; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm36_wscope_main_session_passes", func(t *testing.T) {
		// Conclusion: main session (parentID absent → isSubagent=false) writes to
		// .claude/settings.json → no agent_id in write-scope payload →
		// subagent frozen-path check skipped → allowed → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-main-36", "",
			`{id:"sess-main-36"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm36: expected write-scope allow for main session; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm37_wscope_fork_passes", func(t *testing.T) {
		// Conclusion: fork session (parentID set AND fork set) → isSubagent=false
		// (V2 fork predicate: s.parentID!=null && s.fork==null) → no agent_id →
		// frozen path allowed → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-fork-37", "",
			`{parentID:"parent1",fork:{sessionID:"fork-id",boundary:"task"}}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm37: expected write-scope allow for fork session; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm38_wscope_session_throws_frozen", func(t *testing.T) {
		// Conclusion: session.get throws → fail-closed path sets agent_id →
		// write-scope treats caller as subagent → .claude/settings.json frozen → denied → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-arm38", "agent-arm38",
			`null`, true /* sessionThrows */)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm38: expected write-scope deny (fail-closed) for frozen path; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm38: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm39_wscope_session_throws_free", func(t *testing.T) {
		// Conclusion: session.get throws → fail-closed → subagent → src/main.go not
		// in frozen list → write-scope allows → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		freePath := filepath.Join(wsProjectDir, "src", "main.go")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, freePath),
			"sess-arm39", "agent-arm39",
			`null`, true /* sessionThrows */)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm39: expected write-scope allow for free path even when session throws; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm40_wscope_subagent_edit_frozen", func(t *testing.T) {
		// Conclusion: subagent uses edit tool → PascalCase mapping → tool_name:"Edit" →
		// write-scope guard finds Edit in writeScopeWriteTools → .claude/settings.json frozen → denied.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "edit",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-arm40", "agent-arm40",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm40: expected write-scope deny for subagent edit to frozen path; got rc=0 stderr=%q", stderr)
		}
		// Discriminator: write-scope deny (not D4 or ENOENT), confirming Edit PascalCase is accepted.
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm40: expected 'write-scope: denied' in stderr (confirms Edit PascalCase accepted); got %q", stderr)
		}
	})

	t.Run("arm41_wscope_patch_two_targets", func(t *testing.T) {
		// Conclusion: patch with two *** Update File targets — first free, second frozen —
		// checkWriteScopeForPatch processes both; first (src/free.go) passes, second
		// (.claude/settings.json) hits write-scope deny → thrown error → exit 1.
		// With the N5 fix: src/free.go also generates stripped form free.go, so the
		// loop emits 3 total calls before hitting the deny: src/free.go (allowed),
		// free.go (N5 stripped, allowed), .claude/settings.json (frozen, denied).
		tmpHome := t.TempDir()
		capFile := filepath.Join(t.TempDir(), "wscope41.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile, tmpHome)
		patchText := "*** Begin Patch\n*** Update File: src/free.go\n*** Update File: .claude/settings.json\n*** End Patch"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm41", "agent-arm41",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm41: expected write-scope deny for second target .claude/settings.json; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm41: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		// Verify 3 captured calls: src/free.go (allowed), free.go (N5 strip, allowed),
		// .claude/settings.json (frozen, denied — loop exits here before settings.json stripped).
		raw41, err := os.ReadFile(capFile)
		if err != nil {
			t.Fatalf("arm41: reading capture file: %v", err)
		}
		lines41 := strings.Split(strings.TrimRight(string(raw41), "\n"), "\n")
		if len(lines41) != 3 {
			t.Fatalf("arm41: expected 3 captured write-scope calls (src/free.go, free.go, .claude/settings.json), got %d: %s", len(lines41), raw41)
		}
	})

	t.Run("arm42_wscope_patch_delete_frozen", func(t *testing.T) {
		// Conclusion: patch with *** Delete File: .claude/settings.json → extractPatchTargets
		// yields the frozen path → checkWriteScopeForPatch denies → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		patchText := "*** Begin Patch\n*** Delete File: .claude/settings.json\n*** End Patch"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm42", "agent-arm42",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm42: expected write-scope deny for patch deleting .claude/settings.json; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm42: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm43_wscope_patch_n5_stripped", func(t *testing.T) {
		// Conclusion: unified diff header "+++ z/.claude/settings.json" → extractPatchTargets
		// yields wsProjectDir/z/.claude/settings.json; N5 strips leading "z/" component →
		// wsProjectDir/.claude/settings.json is frozen → denied → exit 1.
		// Verifies the N5 bypass-prevention logic (ADR-2026-11-24 §Z).
		//
		// N5 bite proof: TRACKFW_WSCOPE_CAPTURE must yield exactly 2 lines:
		//   line 0 — raw form (z/.claude/settings.json) passes (not frozen by itself)
		//   line 1 — N5 stripped form (.claude/settings.json) triggers the deny
		// If N5 were removed, only 1 line would appear and the arm would go green for the wrong reason.
		tmpHome := t.TempDir()
		capFile43 := filepath.Join(t.TempDir(), "wscope43.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile43, tmpHome)
		// "+++ z/.claude/settings.json" is the form produced by git apply -p1 bypass.
		patchText := "+++ z/.claude/settings.json"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm43", "agent-arm43",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm43: N5 bypass — expected deny for +++ z/.claude/settings.json; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm43: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		// N5 proof: the raw form passed and the stripped form was denied → 2 captured lines.
		raw43, err43 := os.ReadFile(capFile43)
		if err43 != nil {
			t.Fatalf("arm43: reading capture file: %v", err43)
		}
		lines43 := strings.Split(strings.TrimRight(string(raw43), "\n"), "\n")
		if len(lines43) != 2 {
			t.Fatalf("arm43: N5 not proved — expected 2 captured calls (raw pass, stripped deny), got %d: %s", len(lines43), raw43)
		}
		// line 1 must name the stripped path (.claude/settings.json), not the raw one.
		// Parse the JSON to extract tool_input.file_path — raw JSON text has escaped
		// backslashes on Windows (`\\`), so strings.Contains on the raw line fails.
		var payload43 struct {
			ToolInput struct {
				FilePath string `json:"file_path"`
			} `json:"tool_input"`
		}
		if err := json.Unmarshal([]byte(lines43[1]), &payload43); err != nil {
			t.Fatalf("arm43: unmarshal line 1: %v\nline=%q", err, lines43[1])
		}
		if !strings.HasSuffix(filepath.ToSlash(payload43.ToolInput.FilePath), "/.claude/settings.json") {
			t.Errorf("arm43: line 1 tool_input.file_path should end in /.claude/settings.json (stripped), got %q", payload43.ToolInput.FilePath)
		}
	})

	t.Run("arm44_wscope_patch_free_passes", func(t *testing.T) {
		// Conclusion: patch with two free targets (src/main.go, internal/util.go) →
		// no frozen path → write-scope allows both → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		patchText := "*** Begin Patch\n*** Update File: src/main.go\n*** Update File: internal/util.go\n*** End Patch"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm44", "agent-arm44",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm44: expected write-scope allow for patch with free targets; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm45_wscope_payload_capture", func(t *testing.T) {
		// Conclusion: write-scope payload sent by plugin contains correct agent_id
		// (event.sessionID) and tool_name ("Write", PascalCase) for a subagent write.
		// Uses TRACKFW_WSCOPE_CAPTURE to capture the JSON payload before RunWriteScope runs.
		tmpHome := t.TempDir()
		capFile := filepath.Join(t.TempDir(), "wscope.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile, tmpHome)
		freePath := filepath.Join(wsProjectDir, "src", "capture.go")
		const sessionID45 = "sess-arm45-capture"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, freePath),
			sessionID45, "agent-cap45",
			`{parentID:"parent1"}`, false)
		_, _, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm45: expected write-scope allow for free path; rc=%d", rc)
		}
		// Read and parse the captured payload.
		raw, err := os.ReadFile(capFile)
		if err != nil {
			t.Fatalf("arm45: reading capture file: %v", err)
		}
		lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
		if len(lines) != 1 {
			t.Fatalf("arm45: expected 1 captured line, got %d: %q", len(lines), raw)
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal([]byte(lines[0]), &payload); err != nil {
			t.Fatalf("arm45: JSON parse error: %v — raw=%q", err, lines[0])
		}
		// agent_id must equal event.sessionID
		var gotAgentID string
		if err := json.Unmarshal(payload["agent_id"], &gotAgentID); err != nil || gotAgentID != sessionID45 {
			t.Errorf("arm45: agent_id: want %q, got raw=%s err=%v", sessionID45, payload["agent_id"], err)
		}
		// tool_name must be "Write" (PascalCase — not "write")
		var gotToolName string
		if err := json.Unmarshal(payload["tool_name"], &gotToolName); err != nil || gotToolName != "Write" {
			t.Errorf("arm45: tool_name: want %q, got raw=%s err=%v", "Write", payload["tool_name"], err)
		}
		// agent_type must equal event.agent ("agent-cap45")
		var gotAgentType string
		if err := json.Unmarshal(payload["agent_type"], &gotAgentType); err != nil || gotAgentType != "agent-cap45" {
			t.Errorf("arm45: agent_type: want %q, got raw=%s err=%v", "agent-cap45", payload["agent_type"], err)
		}
		// hook_source must be "opencode" (D3)
		var gotHookSource string
		if err := json.Unmarshal(payload["hook_source"], &gotHookSource); err != nil || gotHookSource != "opencode" {
			t.Errorf("arm45: hook_source: want %q, got raw=%s err=%v", "opencode", payload["hook_source"], err)
		}
	})

	// ── V1 server() arms (ML-1B, REQ-2026-11-24) ──────────────────────────────
	// V1 uses plugin.server({directory, worktree, client}) and returns a hook map.
	// These arms use makeV1DriverWithSession and the same wsProjectDir + nodeEnvWS.

	t.Run("arm46_wscope_v1_subagent_frozen", func(t *testing.T) {
		// Conclusion: V1 server with client returning parentID set → isSubagent=true →
		// agent_id populated → .claude/settings.json frozen → denied → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-46",
			`{data:{parentID:"parent1"},error:null}`,
			false, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm46: expected V1 write-scope deny for subagent; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm46: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm47_wscope_v1_main_passes", func(t *testing.T) {
		// Conclusion: V1 server with client returning no parentID → isSubagent=false →
		// no agent_id → frozen path not checked for subagent-specific entries → allowed → exit 0.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-47",
			`{data:{id:"sess-v1-47"},error:null}`,
			false, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm47: expected V1 write-scope allow for main session; got rc=%d stderr=%q", rc, stderr)
		}
	})

	t.Run("arm48_wscope_v1_session_throws", func(t *testing.T) {
		// Conclusion: V1 session.get throws → catch block → fail-closed → agent_id set →
		// frozen path denied → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-48", "",
			true /* sessionThrows */, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm48: expected V1 write-scope deny (fail-closed on throw); got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm48: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm49_wscope_v1_error_response", func(t *testing.T) {
		// Conclusion: V1 session.get resolves {data:undefined,error:{msg:"not found"}} →
		// sess is null → isSubagent=true → agent_id set → frozen path denied → exit 1.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-49",
			`{data:undefined,error:{message:"not found"}}`,
			false, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm49: expected V1 write-scope deny for error response; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm49: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm50_wscope_v1_no_client", func(t *testing.T) {
		// Conclusion: V1 loader does not inject client (undefined) → fail-closed path
		// (!client || !client.session) triggers → agent_id set → frozen path denied → exit 1.
		// Bite proof for blocker #1 fix: before the fix, missing client → agentID=null →
		// frozen path allowed (rc=0 bypass).
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-50", "",
			false, true /* noClient */)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm50: expected V1 write-scope deny when client absent (fail-closed); got rc=0 (pre-fix bypass)")
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm50: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm51_wscope_v1_fork_treated_as_sub", func(t *testing.T) {
		// Conclusion: V1 Session has no fork field (Rd-8: fork === parentID in V1) →
		// session with parentID set is treated as subagent (not distinguished from fork) →
		// frozen path denied → exit 1.
		// Documents the Rd-8 decision: V1 cannot distinguish fork from subagent.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		driver := makeV1DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"sess-v1-fork-51",
			`{data:{parentID:"parent-fork"},error:null}`,
			false, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm51: expected V1 write-scope deny for fork (Rd-8: no fork distinction); got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm51: expected 'write-scope: denied' in stderr (Rd-8 documented); got %q", stderr)
		}
	})

	t.Run("arm52_wscope_unknown_session", func(t *testing.T) {
		// Conclusion: session.get throws AND event.sessionID is empty → sentinel
		// "opencode-unknown-session" is used as agent_id so the payload never carries
		// an empty string. write-scope guard still denies the frozen path.
		tmpHome := t.TempDir()
		capFile52 := filepath.Join(t.TempDir(), "wscope52.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile52, tmpHome)
		frozenPath := filepath.Join(wsProjectDir, ".claude", "settings.json")
		// sessionID="" → event.sessionID is empty → sentinel fires
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, frozenPath),
			"" /* empty sessionID */, "agent-arm52",
			`null`, true /* sessionThrows */)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm52: expected write-scope deny for frozen path with unknown session; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm52: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		// Verify the sentinel was used: agent_id must be "opencode-unknown-session".
		raw52, err52 := os.ReadFile(capFile52)
		if err52 != nil {
			t.Fatalf("arm52: reading capture file: %v", err52)
		}
		lines52 := strings.Split(strings.TrimRight(string(raw52), "\n"), "\n")
		if len(lines52) < 1 || lines52[0] == "" {
			t.Fatalf("arm52: expected at least 1 captured line; got %q", raw52)
		}
		var payload52 map[string]json.RawMessage
		if err52 := json.Unmarshal([]byte(lines52[0]), &payload52); err52 != nil {
			t.Fatalf("arm52: JSON parse error: %v — raw=%q", err52, lines52[0])
		}
		var gotAgentID52 string
		if err52 := json.Unmarshal(payload52["agent_id"], &gotAgentID52); err52 != nil || gotAgentID52 != "opencode-unknown-session" {
			t.Errorf("arm52: agent_id sentinel: want %q, got raw=%s err=%v", "opencode-unknown-session", payload52["agent_id"], err52)
		}
	})

	// ── ML-1B corrective arms ──────────────────────────────────────────────────

	t.Run("arm53_wscope_patch_n5_last_component", func(t *testing.T) {
		// Conclusion: N5 loop reaching parts.length (k-1 strips) prevents the
		// last-component bypass: "+++ z/notes.txt" extracts raw <proj>/z/notes.txt
		// (not frozen) then strips to <proj>/notes.txt (frozen via
		// frozen_paths_subagent). Exactly 2 captured calls; the second names notes.txt
		// without the z/ prefix, confirming the strip was what triggered the deny.
		// N5 bite proof: with the old loop (n < parts.length-1) only 1 line is
		// captured (raw form allowed, stripped form never generated → rc=0).
		n5ProjDir := makeN5WSPluginProjectDir(t)
		tmpHome := t.TempDir()
		capFile53 := filepath.Join(t.TempDir(), "wscope53.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile53, tmpHome)
		patchText := "+++ z/notes.txt"
		driver := makeV2DriverWithSession(
			pluginPath, n5ProjDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm53", "agent-arm53",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm53: N5 last-component bypass — expected deny for +++ z/notes.txt with frozen notes.txt; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm53: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		if !strings.Contains(stderr, "is a frozen path (notes.txt)") {
			t.Errorf("arm53: expected 'is a frozen path (notes.txt)' in stderr; got %q", stderr)
		}
		// N5 proof: exactly 2 captured calls — raw form allowed, stripped form denied.
		raw53, err53 := os.ReadFile(capFile53)
		if err53 != nil {
			t.Fatalf("arm53: reading capture file: %v", err53)
		}
		lines53 := strings.Split(strings.TrimRight(string(raw53), "\n"), "\n")
		if len(lines53) != 2 {
			t.Fatalf("arm53: expected 2 captured calls (raw pass + stripped deny), got %d: %s", len(lines53), raw53)
		}
		// line 1 must reference notes.txt WITHOUT z/ prefix (the stripped form).
		var p53line1 map[string]json.RawMessage
		if err := json.Unmarshal([]byte(lines53[1]), &p53line1); err != nil {
			t.Fatalf("arm53: parse line 1: %v — raw=%q", err, lines53[1])
		}
		var ti53 map[string]json.RawMessage
		if err := json.Unmarshal(p53line1["tool_input"], &ti53); err != nil {
			t.Fatalf("arm53: parse tool_input line 1: %v", err)
		}
		var fp53 string
		if err := json.Unmarshal(ti53["file_path"], &fp53); err != nil {
			t.Fatalf("arm53: parse file_path line 1: %v", err)
		}
		if !strings.HasSuffix(fp53, string(filepath.Separator)+"notes.txt") &&
			!strings.HasSuffix(fp53, "/notes.txt") {
			t.Errorf("arm53: line 1 file_path should end in notes.txt (stripped form); got %q", fp53)
		}
		if strings.Contains(fp53, "z"+string(filepath.Separator)+"notes.txt") ||
			strings.Contains(fp53, "z/notes.txt") {
			t.Errorf("arm53: line 1 file_path must NOT contain z/notes.txt (raw form); got %q", fp53)
		}
	})

	t.Run("arm54_wscope_patch_n5_control", func(t *testing.T) {
		// Conclusion: "+++ src/notes/readme.md" with standard project dir → N5 new loop
		// (n < parts.length) generates 3 paths: raw src/notes/readme.md, stripped
		// notes/readme.md, stripped readme.md. None are frozen → all 3 write-scope
		// calls allowed → exit 0. Proves the loop reaches the last component without
		// over-blocking innocuous paths.
		tmpHome := t.TempDir()
		capFile54 := filepath.Join(t.TempDir(), "wscope54.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile54, tmpHome)
		patchText := "+++ src/notes/readme.md"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm54", "agent-arm54",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm54: N5 control — expected allow for src/notes/readme.md; got rc=%d stderr=%q", rc, stderr)
		}
		// 3 captured calls: src/notes/readme.md, notes/readme.md, readme.md — all free.
		raw54, err54 := os.ReadFile(capFile54)
		if err54 != nil {
			t.Fatalf("arm54: reading capture file: %v", err54)
		}
		lines54 := strings.Split(strings.TrimRight(string(raw54), "\n"), "\n")
		if len(lines54) != 3 {
			t.Fatalf("arm54: expected 3 captured calls (raw + 2 N5 strips), got %d: %s", len(lines54), raw54)
		}
	})

	t.Run("arm55_wscope_patch_move_to_frozen", func(t *testing.T) {
		// Conclusion: patch "*** Update File: src/free.go" + "*** Move to:
		// .claude/settings.json" → extractPatchTargets yields both paths; N5 loop
		// also generates free.go (strip of src/free.go) and settings.json (strip of
		// .claude/settings.json). Order: src/free.go (allowed), free.go (allowed),
		// .claude/settings.json (denied). Frozen path is .claude/settings.json from
		// the *** Move to: header → denied → exit 1.
		tmpHome := t.TempDir()
		capFile55 := filepath.Join(t.TempDir(), "wscope55.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile55, tmpHome)
		patchText := "*** Begin Patch\n*** Update File: src/free.go\n*** Move to: .claude/settings.json\n*** End Patch"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm55", "agent-arm55",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm55: expected deny for *** Move to: .claude/settings.json; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm55: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		// 3 captured calls: src/free.go (allowed), free.go (allowed), .claude/settings.json (denied).
		raw55, err55 := os.ReadFile(capFile55)
		if err55 != nil {
			t.Fatalf("arm55: reading capture file: %v", err55)
		}
		lines55 := strings.Split(strings.TrimRight(string(raw55), "\n"), "\n")
		if len(lines55) != 3 {
			t.Fatalf("arm55: expected 3 captured calls, got %d: %s", len(lines55), raw55)
		}
		// Last captured line must have file_path == "<proj>/.claude/settings.json".
		lastLine55 := lines55[len(lines55)-1]
		var payload55 struct {
			ToolInput struct {
				FilePath string `json:"file_path"`
			} `json:"tool_input"`
		}
		if err := json.Unmarshal([]byte(lastLine55), &payload55); err != nil {
			t.Fatalf("arm55: unmarshal last captured line: %v\nline=%q", err, lastLine55)
		}
		want55 := filepath.Join(".claude", "settings.json")
		if !strings.HasSuffix(payload55.ToolInput.FilePath, string(filepath.Separator)+want55) &&
			payload55.ToolInput.FilePath != want55 {
			t.Errorf("arm55: last captured file_path should end in .claude/settings.json; got %q", payload55.ToolInput.FilePath)
		}
	})

	t.Run("arm56_wscope_patch_rename_from_frozen", func(t *testing.T) {
		// Conclusion: git diff-format patch with "rename from .claude/settings.json" →
		// extractPatchTargets yields .claude/settings.json as a target → frozen for
		// subagent → denied → exit 1.
		// diff --git tokens are innocuous (src/original.go, src/x.json) to isolate
		// the rename from path as the deny trigger.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		patchText := "diff --git a/src/original.go b/src/x.json\nrename from .claude/settings.json\nrename to src/x.json"
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "patch",
			fmt.Sprintf(`{ patchText: %q }`, patchText),
			"sess-arm56", "agent-arm56",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm56: expected deny for rename from .claude/settings.json; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm56: expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		if !strings.Contains(stderr, "settings.json") {
			t.Errorf("arm56: deny message should reference settings.json; got %q", stderr)
		}
	})

	t.Run("arm57_wscope_write_no_path_subagent", func(t *testing.T) {
		// Conclusion: subagent write tool call without filePath or path fields →
		// checkTools fail-closed: agentID!=null → throws "write target path absent"
		// → exit 1. Prevents silent write bypass when path field is absent.
		tmpHome := t.TempDir()
		capFile57 := filepath.Join(t.TempDir(), "wscope57.jsonl")
		wsEnv := nodeEnvWS(fakeDir, capFile57, tmpHome)
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			`{}`, // no filePath or path
			"sess-arm57", "agent-arm57",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm57: expected fail-closed deny for write without path (subagent); got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write target path absent") {
			t.Errorf("arm57: expected 'write target path absent' in stderr; got %q", stderr)
		}
		// No write-scope spawn should have happened (the throw is in JS, before runWriteScope).
		if _, err57 := os.Stat(capFile57); err57 == nil {
			capRaw57, _ := os.ReadFile(capFile57)
			if len(strings.TrimSpace(string(capRaw57))) > 0 {
				t.Errorf("arm57: expected no write-scope captures (JS throws before spawn); got %q", capRaw57)
			}
		}
	})

	t.Run("arm58_wscope_write_no_path_main_ok", func(t *testing.T) {
		// Conclusion: main session write without filePath or path → agentID==null →
		// the fail-closed branch is not taken → no throw → exit 0.
		// Contra-braço for arm57: proves the fix is scoped to subagents only.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			`{}`, // no filePath or path
			"sess-main-58", "",
			`{id:"sess-main-58"}`, false) // main session: no parentID
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc != 0 {
			t.Fatalf("arm58: expected main session write without path to pass; got rc=%d stderr=%q", rc, stderr)
		}
		if strings.Contains(stderr, "write target path absent") {
			t.Errorf("arm58: main session should not get 'write target path absent'; got %q", stderr)
		}
	})

	// ── V957–V966 vector arms via plugin (ML-1B corrective) ──────────────────
	// Source: docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md §3
	//         and docs/seguranca/2026-11-24-wave0-write-scope-raiz-aninhada-threat-model.md:957-968
	// V959, V967, V968 skipped: [C] / [NM].
	// V962 covered by arm66 (nested-root fixture mirrors TestD2_MonotonicFrozen_OuterYAMLWithoutWriteScope_Deny).
	// V964 (FIFO) excluded from plugin tests: requires syscall.Mkfifo + //go:build !windows file +
	//   .github/windows-skips.json edit — the last two are outside internal/opencodeplugin/ scope.
	//   Go-side coverage: internal/guard/writescope_nested_root_fifo_unix_test.go:TestD3_FIFONamedTrackfwYAML_DenyWithoutHanging.

	t.Run("arm59_wscope_v957_trackfwyaml", func(t *testing.T) {
		// Conclusion: V957 — subagent Write to trackfw.yaml → Step 5d D1 component
		// check fires (EqualFold, OS-independent string op) → denied before root lookup.
		// rc=2 without agent_id (frozen-list empty) vs rc=2 with agent_id (D1) — plugin
		// always uses subagent V2 ({parentID:"parent1"}) → D1 fires.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(wsProjectDir, "trackfw.yaml")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm59", "agent-arm59",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm59 (V957): expected D1 deny for write to trackfw.yaml; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "targets a trackfw.yaml component (D1)") {
			t.Errorf("arm59 (V957): expected D1 message in stderr; got %q", stderr)
		}
	})

	t.Run("arm60_wscope_v958_yaml_component", func(t *testing.T) {
		// Conclusion: V958 — subagent Write to <proj>/trackfw.yaml/x → path contains
		// trackfw.yaml as a component → D1 fires for subagent → denied.
		// (Without agent_id: rc=2 from D1 also, but discriminated by step — plugin
		// always uses subagent so the same rc=2 is observed.)
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(wsProjectDir, "trackfw.yaml", "x")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm60", "agent-arm60",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm60 (V958): expected D1 deny for write to trackfw.yaml/x; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "targets a trackfw.yaml component (D1)") {
			t.Errorf("arm60 (V958): expected D1 message in stderr; got %q", stderr)
		}
	})

	t.Run("arm61_wscope_v960_uppercase_yaml", func(t *testing.T) {
		// Conclusion: V960 — subagent Write to TRACKFW.YAML → D1 uses EqualFold
		// (independent of filesystem case-sensitivity) → denied on all platforms.
		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(wsProjectDir, "TRACKFW.YAML")
		driver := makeV2DriverWithSession(
			pluginPath, wsProjectDir, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm61", "agent-arm61",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm61 (V960): expected D1 EqualFold deny for TRACKFW.YAML; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "targets a trackfw.yaml component (D1)") {
			t.Errorf("arm61 (V960): expected D1 message in stderr; got %q", stderr)
		}
	})

	t.Run("arm62_wscope_v961_yaml_fixture_upper", func(t *testing.T) {
		// Conclusion: V961 — fixture with TRACKFW.YAML (uppercase) in project dir;
		// subagent writes settings.json → findProjectRootSafe finds TRACKFW.YAML
		// on case-insensitive FS → frozen list built → .claude/settings.json frozen
		// → denied. Skipped on case-sensitive filesystems (probe, not GOOS).
		probeDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(probeDir, "PROBE.TXT"), []byte{}, 0644); err != nil {
			t.Fatalf("arm62: write probe file: %v", err)
		}
		if _, err := os.Stat(filepath.Join(probeDir, "probe.txt")); os.IsNotExist(err) {
			t.Skip("arm62 (V961): case-sensitive filesystem — TRACKFW.YAML fixture not visible as trackfw.yaml")
		}

		v961Dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(v961Dir, "TRACKFW.YAML"), []byte("# trackfw\n"), 0644); err != nil {
			t.Fatalf("arm62: write TRACKFW.YAML: %v", err)
		}
		v961Resolved, err := filepath.EvalSymlinks(v961Dir)
		if err != nil {
			t.Fatalf("arm62: EvalSymlinks: %v", err)
		}

		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(v961Resolved, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, v961Resolved, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm62", "agent-arm62",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm62 (V961): expected frozen path deny with TRACKFW.YAML fixture; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm62 (V961): expected 'write-scope: denied' in stderr; got %q", stderr)
		}
	})

	t.Run("arm63_wscope_v963_dir_yaml", func(t *testing.T) {
		// Conclusion: V963 — trackfw.yaml is a directory; subagent writes settings.json
		// → findProjectRootSafe encounters non-regular trackfw.yaml → ErrNotRegularFile
		// → denied (Step 7, D3: ErrNotRegularFile is a deny not a skip).
		v963Dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(v963Dir, "trackfw.yaml"), 0755); err != nil {
			t.Fatalf("arm63: MkdirAll trackfw.yaml dir: %v", err)
		}
		v963Resolved, err := filepath.EvalSymlinks(v963Dir)
		if err != nil {
			t.Fatalf("arm63: EvalSymlinks: %v", err)
		}

		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(v963Resolved, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, v963Resolved, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm63", "agent-arm63",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm63 (V963): expected ErrNotRegularFile deny for dir trackfw.yaml; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "not a regular file") {
			t.Errorf("arm63 (V963): expected 'not a regular file' in stderr; got %q", stderr)
		}
	})

	t.Run("arm64_wscope_v965_symlink_yaml", func(t *testing.T) {
		// Conclusion: V965 — trackfw.yaml is a symlink to a real yaml file; subagent
		// writes settings.json → findProjectRootSafe follows symlink → reads real yaml
		// → frozen list built → .claude/settings.json frozen → denied (fix(e) does not
		// break valid symlinks).
		realDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(realDir, "trackfw.yaml.real"), []byte("# trackfw\n"), 0644); err != nil {
			t.Fatalf("arm64: write real yaml: %v", err)
		}
		v965Dir := t.TempDir()
		if !symlinkOrSkip(t,
			filepath.Join(realDir, "trackfw.yaml.real"),
			filepath.Join(v965Dir, "trackfw.yaml")) {
			return
		}
		v965Resolved, err := filepath.EvalSymlinks(v965Dir)
		if err != nil {
			t.Fatalf("arm64: EvalSymlinks: %v", err)
		}

		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(v965Resolved, ".claude", "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, v965Resolved, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm64", "agent-arm64",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm64 (V965): expected frozen deny via symlink trackfw.yaml; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "write-scope: denied") {
			t.Errorf("arm64 (V965): expected 'write-scope: denied' in stderr; got %q", stderr)
		}
		if !strings.Contains(stderr, "is a frozen path") {
			t.Errorf("arm64 (V965): expected 'is a frozen path' in stderr; got %q", stderr)
		}
	})

	t.Run("arm65_wscope_v966_no_project", func(t *testing.T) {
		// Conclusion: V966 — no project dir (no trackfw.yaml in any ancestor); subagent
		// Write to <dir>/trackfw.yaml → D1 component check fires BEFORE findProjectRootSafe
		// (Step 5d, before Step 7) → denied. Without agent_id: rc=0 (not-found → allow).
		v966Dir := t.TempDir()
		v966Resolved, err := filepath.EvalSymlinks(v966Dir)
		if err != nil {
			t.Fatalf("arm65: EvalSymlinks: %v", err)
		}

		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(v966Resolved, "trackfw.yaml")
		driver := makeV2DriverWithSession(
			pluginPath, v966Resolved, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm65", "agent-arm65",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm65 (V966): expected D1 deny for trackfw.yaml in dir without project; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "targets a trackfw.yaml component (D1)") {
			t.Errorf("arm65 (V966): expected D1 message in stderr; got %q", stderr)
		}
	})

	t.Run("arm66_wscope_v962_nested_root", func(t *testing.T) {
		// Conclusion: V962 — nested-root fixture: outer project (empty trackfw.yaml, no
		// write_scope) + inner project at outer/.claude/ (also empty trackfw.yaml).
		// Subagent writes outer/.claude/settings.json → findProjectRootSafe finds inner root
		// (outer/.claude) → buildFrozenList walks up → outer root has .claude/settings.json
		// in hardcoded subagent frozen list (D2: monotonic union) → denied.
		// Mirrors TestD2_MonotonicFrozen_OuterYAMLWithoutWriteScope_Deny in
		// internal/guard/writescope_nested_root_test.go.
		v962Outer := t.TempDir()
		if err := os.WriteFile(filepath.Join(v962Outer, "trackfw.yaml"), []byte(""), 0600); err != nil {
			t.Fatalf("arm66: write outer trackfw.yaml: %v", err)
		}
		v962Inner := filepath.Join(v962Outer, ".claude")
		if err := os.MkdirAll(v962Inner, 0700); err != nil {
			t.Fatalf("arm66: MkdirAll inner dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(v962Inner, "trackfw.yaml"), []byte(""), 0600); err != nil {
			t.Fatalf("arm66: write inner trackfw.yaml: %v", err)
		}
		v962Resolved, err := filepath.EvalSymlinks(v962Outer)
		if err != nil {
			t.Fatalf("arm66: EvalSymlinks: %v", err)
		}
		v962InnerResolved := filepath.Join(v962Resolved, ".claude")

		tmpHome := t.TempDir()
		wsEnv := nodeEnvWS(fakeDir, "", tmpHome)
		target := filepath.Join(v962InnerResolved, "settings.json")
		driver := makeV2DriverWithSession(
			pluginPath, v962Resolved, "write",
			fmt.Sprintf(`{ path: %q }`, target),
			"sess-arm66", "agent-arm66",
			`{parentID:"parent1"}`, false)
		_, stderr, rc := runNodeDriver(t, nodeRuntime, driver, wsEnv)
		if rc == 0 {
			t.Fatalf("arm66 (V962): expected D2 monotonic-union deny; got rc=0 stderr=%q", stderr)
		}
		if !strings.Contains(stderr, "is a frozen path") {
			t.Errorf("arm66 (V962): expected 'is a frozen path' in stderr; got %q", stderr)
		}
	})
}
