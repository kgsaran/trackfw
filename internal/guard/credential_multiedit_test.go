package guard

// credential_multiedit_test.go — Equivalence of credential guard behavior for
// Write, Edit, MultiEdit, and NotebookEdit tool types.
//
// Asserts AC 2 of ML-1A (REQ-2026-11-24): for each Write/Edit deny case already
// present in credential_test.go, the MultiEdit (signal in edits[0].new_string)
// and NotebookEdit (signal in new_source) equivalents produce the same rc.
//
// Two deny cases found in credential_test.go (search criteria: tool_name Write|Edit, rc≠0):
//   - TestRunCredential_ClaudeCodeWriteJWTDevNull_EE4Fix  → Write / tool_input.content
//   - TestRunCredential_ClaudeCodeEditJWTDevNull_EE4Fix   → Edit  / tool_input.new_string
//
// Signal in both: jwtToken + " > /dev/null" (bypass-sensitive: "> /dev/null" in
// write content must NOT trigger the ephemeral exemption for write payloads).
//
// Mechanism: credExtractCmdAndCwd finds no "command" field in MultiEdit/NotebookEdit
// payloads (no fs_write-style carve-out); shellCmd="" → credIsAllEphemeral returns
// false for the redirect scan on ""; Layer 1 scans the full payload and finds the JWT.
// A future tool_name carve-out analogous to fs_write that keeps shellCmd="" for
// MultiEdit or NotebookEdit would not regress these tests (Layer 1 fires before shellCmd).
// What these tests guard against: a tool_name carve-out that sets shellCmd to
// a non-empty string for MultiEdit or NotebookEdit and thereby enables the
// ephemeral exemption for the "> /dev/null" embedded in the write content.

import (
	"strings"
	"testing"
)

// TestRunCredential_MultiEditNotebookEdit_BlockEquivalence is a table test
// asserting that Write, Edit, MultiEdit, and NotebookEdit produce the same exit
// code (rc=2) when their write-content field carries jwtToken + " > /dev/null"
// in block mode, and that stderr confirms layer-1 payload detection.
//
// Asserts AC 2 (ML-1A REQ-2026-11-24): Layer 1 scans the full payload; for all
// four write tool types with no shell command field, shellCmd=""; the "> /dev/null"
// in the write content cannot trigger the ephemeral exemption; JWT → rc=2.
// Field that carries the signal is noted per row.
func TestRunCredential_MultiEditNotebookEdit_BlockEquivalence(t *testing.T) {
	dir := makeCredProjectDir(t, "credential_guard:\n  mode: block\nroadmap_dir: docs/roadmaps\n")

	signal := jwtToken + " > /dev/null"

	rows := []struct {
		tool    string
		payload string
		field   string // JSON field that carries the credential signal
	}{
		{
			tool:    "Write",
			payload: `{"tool_name":"Write","tool_input":{"file_path":"/tmp/x.py","content":"` + signal + `"}}`,
			field:   "tool_input.content",
		},
		{
			tool:    "Edit",
			payload: `{"tool_name":"Edit","tool_input":{"file_path":"/tmp/x.py","new_string":"` + signal + `","old_string":"old"}}`,
			field:   "tool_input.new_string",
		},
		{
			tool:    "MultiEdit",
			payload: `{"tool_name":"MultiEdit","tool_input":{"file_path":"/tmp/x.py","edits":[{"old_string":"x","new_string":"` + signal + `","replace_all":false}]}}`,
			field:   "tool_input.edits[0].new_string",
		},
		{
			tool:    "NotebookEdit",
			payload: `{"tool_name":"NotebookEdit","tool_input":{"notebook_path":"/tmp/x.ipynb","new_source":"` + signal + `"}}`,
			field:   "tool_input.new_source",
		},
	}

	for _, row := range rows {
		row := row
		t.Run(row.tool, func(t *testing.T) {
			code, _, errOut := runCred(t, dir, row.payload)
			t.Logf("tool=%s field=%s rc=%d", row.tool, row.field, code)
			if code != 2 {
				t.Fatalf("deny arm %s: field=%s carries JWT+redirect; want rc=2 (block mode), got %d (stderr=%q)",
					row.tool, row.field, code, errOut)
			}
			// Layer 1 fires on the payload: stderr must say "detected in tool payload."
			if !strings.Contains(errOut, "detected in tool payload.") {
				t.Fatalf("deny arm %s: want 'detected in tool payload.' in stderr, got %q", row.tool, errOut)
			}
		})
	}
}

// TestRunCredential_MultiEditNotebookEdit_CleanAllow is the counter-arm:
// asserts that Write, Edit, MultiEdit, and NotebookEdit with clean (no-credential)
// content give rc=0 in block mode.
//
// Asserts AC 2 contra-braço (ML-1A REQ-2026-11-24): Layer 1 finds no pattern
// in clean write-content → rc=0 for all four write tool types.
func TestRunCredential_MultiEditNotebookEdit_CleanAllow(t *testing.T) {
	dir := makeCredProjectDir(t, "credential_guard:\n  mode: block\nroadmap_dir: docs/roadmaps\n")

	rows := []struct {
		tool    string
		payload string
		field   string
	}{
		{
			tool:    "Write",
			payload: `{"tool_name":"Write","tool_input":{"file_path":"/tmp/x.py","content":"hello world"}}`,
			field:   "tool_input.content",
		},
		{
			tool:    "Edit",
			payload: `{"tool_name":"Edit","tool_input":{"file_path":"/tmp/x.py","new_string":"hello world","old_string":"old"}}`,
			field:   "tool_input.new_string",
		},
		{
			tool:    "MultiEdit",
			payload: `{"tool_name":"MultiEdit","tool_input":{"file_path":"/tmp/x.py","edits":[{"old_string":"x","new_string":"hello world","replace_all":false}]}}`,
			field:   "tool_input.edits[0].new_string",
		},
		{
			tool:    "NotebookEdit",
			payload: `{"tool_name":"NotebookEdit","tool_input":{"notebook_path":"/tmp/x.ipynb","new_source":"hello world"}}`,
			field:   "tool_input.new_source",
		},
	}

	for _, row := range rows {
		row := row
		t.Run(row.tool, func(t *testing.T) {
			code, _, errOut := runCred(t, dir, row.payload)
			t.Logf("tool=%s field=%s rc=%d", row.tool, row.field, code)
			if code != 0 {
				t.Fatalf("allow arm %s: clean content; want rc=0, got %d (stderr=%q)",
					row.tool, code, errOut)
			}
		})
	}
}
