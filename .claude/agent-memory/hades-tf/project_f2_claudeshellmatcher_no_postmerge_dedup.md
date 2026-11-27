---
name: f2-claudeshellmatcher-no-postmerge-dedup
description: mergeClaudeHookArray stops at first matching envelope; writeScopeMatcher has post-merge dedup but claudeShellMatcher does not — two separate Bash groups produce credential duplicate on first update pass
metadata:
  type: project
---

Two separate "Bash" envelopes (each with one guard command) produce a transient credential duplicate after `trackfw update` pass 1, converging to baseline on pass 2.

**Root cause:** `mergeClaudeHookArray` stops at the FIRST matching envelope when merging. If two "Bash" groups exist, it adds `credential` to the first (which only has `git-branch`), leaving the second envelope (which has `credential`) intact. Result: credential in both envelopes.

**D13 pre-merge (migrateDedupGuardInNestedArray)** runs BEFORE the merge. At the time it runs, credential exists only in Env2 (the second "Bash" group). D13 sets `seenCmd=true` for it and keeps it — no duplicate yet. The merge then adds credential to Env1 (which only had git-branch). Now credential is in BOTH envelopes. D13 already ran and doesn't see the new duplicate; the post-merge dedup (which exists for `writeScopeMatcher` but NOT for `claudeShellMatcher`) would catch it, but it isn't there.

**Post-merge dedup** (agentfiles.go:480-485) exists only for `writeScopeMatcher` ("Write|Edit|MultiEdit|NotebookEdit"), NOT for `claudeShellMatcher` ("Bash|PowerShell"). This asymmetry is the gap.

**Measurement:** Scenario A (two "Bash" rename path) and Scenario B (two "Bash|PowerShell" direct) both yield count=7 on pass 1, count=6 (baseline) on pass 2. Single "Bash" with both guards: converges directly on pass 1 (count=6).

**Security impact:** ZERO — guard running twice is redundant, not less secure.

**Idempotence:** second `update` converges. Only the first pass after a manual split is affected.

**Regra Dura:** same mechanism as ML-1A2. Requires new ML in REQ-2026-11-24. See F2-ML in roadmap pending table.

**Fix direction:** add post-merge dedup for `claudeShellMatcher` analogous to lines 480-485, or generalize to all matchers.

**Why:** Found 2026-11-27 during ML-2A red team barrier (REQ-2026-11-24). See `docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md` §F2.
**How to apply:** When auditing `agentfiles.go` merge/dedup logic, check that every `mergeClaudeHookArray` target matcher also has a corresponding post-merge dedup pass.
