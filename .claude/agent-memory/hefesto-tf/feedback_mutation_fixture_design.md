---
name: feedback_mutation_fixture_design
description: How to write mutations correctly — keep the positive path green; a mutation that replaces a control breaks the positive path, so its kill measures nothing
metadata:
  type: feedback
---

**Rule:** mutate by adding a bypass while keeping the positive path green. A mutation that replaces the control breaks the legitimate path, and its "kill" of the positive test measures nothing — it only shows the production code is needed, not that a specific security property is enforced.

**Why:** in ML-2B for REQ-2026-11-23, the first attempt at Mutation 5 (accept non-enumerated file) replaced the enumeration loop entirely with `filepath.Join(adrDir, rest)`. This broke `TildePathServed` (the positive test), which made the mutation look like it was "killed". But the kill was for the wrong reason — the control itself was removed, not bypassed. The correct mutation adds a fallback *after* the loop, keeping the loop and EvalSymlinks check intact. Only then does `NonADRFilename404` correctly fail (non-enumerated file is served by the fallback).

**How to apply:**
1. Keep the positive-path test green under any mutation.
2. A Go unused-variable or unused-import error is a build failure, not a kill. Count only `--- FAIL: TestX` lines.
3. For "bypass enumeration" mutations: add the bypass as a fallback after the guard, not as a replacement.
