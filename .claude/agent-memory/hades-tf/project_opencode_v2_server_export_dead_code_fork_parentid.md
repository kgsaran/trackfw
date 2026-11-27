---
name: opencode-v2-server-export-dead-code-fork-parentid
description: OpenCode v2.x: server export is dead code; fork sets parentID; correct subagent predicate is parentID!=null && fork==null
metadata:
  type: project
---

Under OpenCode v2.3.2:

1. **`server` export is dead code.** The `Module` schema in `packages/core/src/plugin/module.ts@v2.3.2:81-93` accepts only `{id, effect}` or `{id, setup}`. The `server` field is not in either variant and is ignored. `fromPromise` only uses `id` + `setup`. The V1 `server` function in trackfw-guard.js is never called under v2.x.

2. **Fork sets `parentID`.** `packages/core/src/session.ts@v2.3.2:379-382`: `SessionEvent.Forked` is published with `parentID: parent.id`. `Session.Info` has BOTH `parentID: optional` AND `fork: optional` as SEPARATE fields (`packages/schema/src/session.ts@v2.3.2:32-39`). Subagent created via `Session.create` has `parentID` set but `fork == null`.

3. **Correct subagent predicate (V2):** `parentID != null && fork == null`. Using only `parentID != null` produces false positives for fork sessions.

4. **Async execute.before is safe.** `packages/plugin/src/promise/adapter.ts@v2.3.2:693-699`: `toolHook["execute.before"]` wraps callbacks with `Effect.tryPromise`, catching both sync throws and rejected promises. The trigger's `yield* result` propagates the failure channel and blocks the tool. Behavior is identical to current sync throw.

5. **V1 fork FP (declared residual, LOW).** `SessionV1.Info` has `parentID` but no `fork` field. Under a hypothetical v1.x runtime, fork sessions are indistinguishable from subagents. Not a concern for current v2.x deployment.

**Why:** found 2026-11-27 during ML-0B for REQ-2026-11-24 (write-scope MultiEdit + OpenCode).
**How to apply:** when implementing the OpenCode subagent predicate (ML-1B), use `parentID != null && fork == null`; include fork counter-arm test.
