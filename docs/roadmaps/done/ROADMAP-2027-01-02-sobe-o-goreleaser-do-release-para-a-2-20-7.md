---
status: done
date: 2027-01-02
req: "docs/req/REQ-2027-01-02-sobe-o-goreleaser-do-release-para-a-2-20-7.md"
squad: "hades-tf, ares-tf"
---

# Roadmap: sobe o GoReleaser do release para a 2.20.7

> Created: 2027-01-02 | Status: done

## Context
<!-- Derived from REQ: REQ-2027-01-02-sobe-o-goreleaser-do-release-para-a-2-20-7.md -->
REQ: docs/req/REQ-2027-01-02-sobe-o-goreleaser-do-release-para-a-2-20-7.md

## Acceptance Criteria
<!-- Consolidated criteria for this roadmap. Detail per ML in the waves below. -->
- [x] AC1–AC4 da REQ atendidos, cada um com evidência medida
- [x] Wave 0 auditada antes da Wave 1

## Status Legend
⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked

## Wave 0 — Threat model
> Dependencies: none. Blocks all implementation.

### ML-0A — Procedência e diferença da v2.20.7
**Status:** ✅ Done
**Agente:** hades-tf
**Files affected:** `docs/seguranca/2027-01-02-wave0-goreleaser-2-20-7.md`
**Actions:** enumeração dos sítios que fixam a versão, procedência da release, diferença v2.20.6..v2.20.7 nos pontos que usamos,
alvos de falsificação nos dois sentidos e resíduo. O threat model do mecanismo já existe em
`docs/seguranca/2027-01-01-wave0-goreleaser-fixado.md`; este cobre só a troca de versão.
**Acceptance criteria:**
- [x] As quatro seções respondidas com evidência
- [x] Nenhuma linha de implementação escrita

**Wave gates:**
```bash
test -s docs/seguranca/2027-01-02-wave0-goreleaser-2-20-7.md
```

**Auditoria do arquiteto (2027-01-02):** aprovada. `gh release verify` repetido com sucesso, e o código do changelog na v2.20.7
confirma que nenhum e-mail entra nas notas com a nossa configuração. Resíduo aceito: um PR que rebaixe a versão passa no teste;
quem barra é a revisão do PR, que é de uma linha.

## Wave 1 — Implementação
> Dependencies: Wave 0 auditada.

### ML-1A — Troca da versão
**Status:** ✅ Done
**Agente:** ares-tf
**Files affected:** `.tool-versions`
**Actions:** trocar `goreleaser 2.20.6` por `goreleaser 2.20.7`. Os `2.20.6` nos testes e no autoteste são dados de exemplo e ficam.
**Acceptance criteria:**
- [x] AC1 da REQ
- [x] `goreleaser_pin_test.go` passa, e o aviso em `--dry-run` responde `nenhuma versao estavel acima de v2.20.7`

**Wave gates:**
```bash
grep -qx 'goreleaser 2.20.7' .tool-versions
go test ./internal/generators/ -run GoReleaser -count=1
python3 scripts/goreleaser-update-notice.py --self-test
```

## Wave 2 — Fechamento
> Dependencies: Wave 1.

### ML-2A — CI e PR
**Status:** ✅ Done
**Agente:** zeus-tf
**Files affected:** `docs/roadmaps/`, `docs/req/`, `docs/agents-working-context/`
**Acceptance criteria:**
- [x] CI verde, com a 2.20.7 instalada no `goreleaser-snapshot`
- [x] O PR leva `Closes #730`

**Fechamento (2027-01-02):** PR #732 mergeado (`ca1ad1dd`), com 25 de 25 checks verdes. A issue #730 fechou pelo merge.
