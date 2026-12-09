---
name: serve-m04-loopback-driveby-uncovered
description: M-04 (CORS-* on serve) was scoped to non-loopback network exposure; loopback drive-by (browser local → localhost:4080) is not covered; fileHandler serves whole subtree, not just ADR-*.md
metadata:
  type: project
---

M-04 (2026-09-11, `docs/qualidade/2026-09-11-auditoria-hades-codex-dos-fontes.md` lines 82–95) discussed CORS-* in context of "serve exposto em rede" and "quando `--host` não é loopback". A local browser making `fetch('http://localhost:4080/api/chain')` via a visited page is NOT covered by M-04.

**Why:** Line 88 says the warning is printed "quando o host não é loopback" — the case where the local browser visits localhost while the serve is running in loopback-default mode was not analyzed. This creates T-PATH-2 (read chain data cross-origin including HOME paths) in default config.

**How to apply:** When reviewing any CORS-* residual on `serve`, do not route to M-04 as covering it. M-04's recommendation (line 95: "restringir CORS à origem do próprio servidor ou removê-lo quando não for necessário") is the right reference but the loopback drive-by needs its own REQ. The panel is same-origin and does NOT need ACAO to function.

**Also in this finding:** `fileHandler` (`api_file.go`) serves the entire subtree of allowed dirs with no `.md` or `ADR-*.md` filter. `docs/adr/secret.txt` → rc=200 measured. `walkADRFilePaths` enumerates only `ADR-*.md` (criterion D1). The divergence means any fix that adds global ADR dirs to `buildAllowedDirs` without derivation-per-request via `WalkADRFilePaths` is dangerous with `adr_dirs: [~]`.

**Measured:** 2026-12-08, REQ-2026-11-23 Wave 0, ML-0A, `trackfw 11.9.2`.

[[serve-chain-nodeId-absolute-leak]]
