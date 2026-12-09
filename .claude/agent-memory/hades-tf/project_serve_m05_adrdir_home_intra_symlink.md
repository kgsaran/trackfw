---
name: serve-m05-adrdir-home-intra-symlink
description: adr_dirs=[~/] allows intra-home symlinks named ADR-*.md to be served; EvalSymlinks containment uses home as root so intra-home targets pass
metadata:
  type: project
---

**Finding M-05 — MEDIUM**: When `adr_dirs: [~/]` is configured, `serveGlobalADR` containment root = resolved home. Any file named `ADR-*.md` in the home that is a symlink to another file **also inside the home** (e.g., `.ssh/id_rsa`) is served by `/api/file?path=~/ADR-name.md`. Measured 2026-12-08, ML-2A red team.

**Why:** EvalSymlinks(symlink) = `.ssh/id_rsa`; filePathAllowed(`.ssh/id_rsa`, [home]) → TRUE (intra-home).

**How to apply:** Pre-conditions: (1) user set `adr_dirs: [~/]`; (2) file named `ADR-*.md` in home root is a symlink to intra-home target; (3) attacker can reach localhost port. D3+D4 limit remote browser exploitation to same-port origin. Not blocking: requires deliberate misconfiguration. Declared as residual in ADR with documentation warning.

[[project_serve_m04_loopback_driveby_uncovered]]
