---
name: f4-n5-allsession-marker-apparent-false-positive-is-correct-under-e3
description: N5 strips any leading path component (git apply -p1 default); sub/docs/agents-working-context.md deny is correct under E3; ADR E3 silently covers main sessions
metadata:
  type: project
---

Probe: main session, `patch` with `+++ sub/docs/agents-working-context.md`, marker present → denied. This initially looks like a false positive but is correct under E3's model.

**Key fact:** `git apply -p1` (the default) removes ANY first path component, not just `a/`/`b/`. Confirmed: `man git-apply`: "Remove <n> leading path components ... default is 1." Under `-p1`, `+++ sub/docs/agents-working-context.md` represents a write to `docs/agents-working-context.md` — the actual frozen file. The deny is correct.

**Counter-arm N5-M3:** main session, direct `write` to `$PROJ/sub/docs/agents-working-context.md` → allow. Confirms N5 is the mechanism (not frozen-path check itself). The direct write path is a genuinely different file.

**N5-M5 confirmation:** `+++ b/docs/agents-working-context.md` (git diff prefix) + main session → denied (also correct under same `-p1` model). `sub/` and `b/` are both "first component stripped by `-p1`".

**NOT a false positive:** Under E3's declared threat model ("`git apply -pN`"), both probes represent writes to the same frozen file. ADR E3: "O re-enraizamento só nega quando um sufixo cai num caminho congelado."

**Documentation gap (non-blocking):** ADR E3 justifies N5 strip "para subagente … pela D1 (`trackfw.yaml` aninhado)". This justification is subagent-specific. The case of main sessions + all-session frozen paths (introduced by the `<!-- trackfw:frozen -->` marker mechanism in REQ-2026-11-24) is not explicitly declared. If OpenCode's patch applier strips only `a/`/`b/` (not measured — model sessions forbidden), `sub/X` might be a real FP. An ADR E3 amendment is recommended to make this explicit, but it is NOT blocking.

**Why:** Found 2026-11-27 during ML-2A red team barrier (REQ-2026-11-24). Initial classification as BLOQUEANTE was revised after `man git-apply` confirmed `-p1` strips any component. See `docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md` §F4.
**How to apply:** When auditing N5 behavior or reviewing related ADR amendments, remember: "looks like FP" under a git-diff-only mental model is "correct protection" under the actual `git apply -p1` model. Verify the applier's default strip count before classifying.
