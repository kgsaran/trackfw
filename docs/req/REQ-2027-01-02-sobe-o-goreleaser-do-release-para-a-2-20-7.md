---
status: Done
date: 2027-01-02
author: "zeus-tf"
adr: "docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
roadmap: "docs/roadmaps/done/ROADMAP-2027-01-02-sobe-o-goreleaser-do-release-para-a-2-20-7.md"
---

# REQ: sobe o GoReleaser do release para a 2.20.7

> Date: 2027-01-02 | Status: Done
| Linear Issue: 
| Jira Issue: 

## Motivation
Issue #730, aberta pelo aviso semanal. O `.tool-versions` fixa a v2.20.6, e a v2.20.7, só de correções, saiu em 2026-12-22. Subir
agora, antes da próxima tag, mantém pequena a distância entre a versão testada e a atual.

Nas notas, nada muda a nossa configuração. A mudança de nome e e-mail do autor no changelog só vale para `use: github`, que não usamos.

## Acceptance Criteria
- [x] **AC1:** o `.tool-versions` passa a `goreleaser 2.20.7`, e nenhum outro arquivo de produto, workflow ou teste muda.
- [x] **AC2:** a procedência da v2.20.7 foi conferida: release imutável, checksum do pacote Linux e diferença para a v2.20.6 lida
  nos pontos que usamos (archives, checksums, brew, changelog, git), com atenção ao e-mail do autor nas notas.
- [x] **AC3:** no PR, o job `goreleaser-snapshot` instala a 2.20.7 e aprova os 6 pacotes, e o CI fica verde.
- [x] **AC4:** o PR leva `Closes #730`.

**Evidência (2027-01-02):** PR #732 mergeado (`ca1ad1dd`), com 25 de 25 checks verdes. O `goreleaser-snapshot` instalou a v2.20.7,
aprovou os 6 pacotes e executou o binário Linux. AC2 em `docs/seguranca/2027-01-02-wave0-goreleaser-2-20-7.md`.

## Negative scope
- **Não** migra a chave `brews`, **não** instala o `cosign` e **não** gera tag.

## Linked ADR
<!-- Reference the ADR that governs this requirement -->
ADR: docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md

## Blocked by ADRs
<!-- none -->

## Linked Roadmap
<!-- Reference the roadmap that implements this requirement -->
Roadmap: docs/roadmaps/done/ROADMAP-2027-01-02-sobe-o-goreleaser-do-release-para-a-2-20-7.md
