---
status: done
date: 2027-01-01
req: "docs/req/REQ-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
squad: "hades-tf, ares-tf"
---

# Roadmap: GoReleaser do release em versão exata, testada no PR e com aviso de versão nova

> Created: 2027-01-01 | Status: done

## Context
<!-- Derived from REQ: REQ-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md -->
Issue #724. Decisão: `docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md` (D1–D5).

REQ: docs/req/REQ-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md

## Acceptance Criteria
- [x] AC1–AC6 da REQ atendidos, cada um com evidência medida
- [x] Wave 0 auditada antes da Wave 1
- [x] AC7 medido depois do merge

## Status Legend
⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked

## Wave 0 — Threat model
> Dependencies: none. Blocks all implementation.

### ML-0A — Threat model do GoReleaser fixado e do aviso
**Status:** ✅ Done
**Agente:** hades-tf
**Files affected:** `docs/seguranca/2027-01-01-wave0-goreleaser-fixado.md`, `docs/adr/ADR-2026-08-28-gate-de-ci-gerado-nasce-pinado-na-versao-que-o-gerou-e-o-install-sh-honra-trackfw-version.md` (resíduo atualizado pelo arquiteto)
**Actions:** enumeração fechada dos sítios, ameaças medidas, alvos de falsificação nos dois sentidos, resíduo declarado e contrato
para a Wave 1.
**Acceptance criteria:**
- [x] As quatro seções respondidas com evidência
- [x] Nenhuma linha de implementação escrita
**Wave gates:**
```bash
test -s docs/seguranca/2027-01-01-wave0-goreleaser-fixado.md
```

**Auditoria do arquiteto (2027-01-01):** aprovada. O escape por BOM foi reproduzido com a regra da action em Node. O contrato da
seção 5 vale para a Wave 1, com um ajuste: a conferência dos `extra_files` (item 5) fica no teste Go, que já tem parser YAML, e
não no script.

## Wave 1 — Implementação
> Dependencies: Wave 0 auditada. É sequencial: o `Makefile` e o `docs/cli-parity.md` do ML-1B citam o script e o teste do ML-1A.

### ML-1A — Versão exata, release simulado no PR e gate
**Status:** ✅ Done
**Agente:** ares-tf
**Files affected:** `.tool-versions`, `.github/workflows/release.yml`, `.github/workflows/quality.yml`, `scripts/check-goreleaser-snapshot.sh`, `internal/generators/goreleaser_pin_test.go`
**Acceptance criteria:**
- [x] AC1, AC2 e AC3 da REQ, com a frase de reconciliação por teste novo

**Auditoria do arquiteto (2027-01-01):** aprovado. Seis mutações em cópia da árvore reprovam, e três casos válidos passam, entre eles
trocar só o `.tool-versions` para 2.20.7. O script aprova o `dist` real da v2.20.6 com `--no-exec`, e sem a flag reprova fora de
Linux. O job no GitHub, com o binário Linux executado, só é medido no CI do PR.

### ML-1B — Aviso de versão nova
**Status:** ✅ Done
**Agente:** ares-tf
**Dependencies:** ML-1A.
**Files affected:** `.github/workflows/goreleaser-update-notice.yml`, `scripts/goreleaser-update-notice.py`, `Makefile`, `docs/cli-parity.md`
**Acceptance criteria:**
- [x] AC4 (menos a execução real, que é o AC7), AC5 e a documentação do AC6
**Wave gates:**
```bash
test -s .tool-versions
go build ./...
go test ./internal/generators/ ./internal/pathguard/ -count=1
python3 scripts/check-workflow-yaml.py
python3 scripts/goreleaser-update-notice.py --self-test
bash scripts/check-goreleaser-snapshot.sh --self-test
bash scripts/check-parity-contract-coverage.sh
bash scripts/check-output-encoding-declared.sh
bash scripts/check-orphan-gates.sh
```

**Auditoria do arquiteto (2027-01-01):** aprovado. Código lido na íntegra; autoteste 27/27 com Python 3.12; a consulta real com
`--dry-run` anuncia a v2.20.7. A execução no GitHub é o AC7.

## Wave 2 — Red team
> Dependencies: Wave 1.

### ML-2A — Red team
**Status:** ✅ Done
**Agente:** hades-tf
**Files affected:** `docs/seguranca/2027-01-01-redteam-goreleaser-fixado.md`
**Acceptance criteria:**
- [x] O gate e o aviso foram atacados nos dois sentidos, com veredito escrito

**Auditoria do arquiteto (2027-01-01):** aceito. Nenhum bloqueante. Os achados 1 a 4, 6 e 7 e dois resíduos baratos vão para o ML-2B.

### ML-2B — Corretivo do red team
**Status:** ✅ Done
**Agente:** ares-tf
**Dependencies:** ML-2A.
**Files affected:** `internal/generators/goreleaser_pin_test.go`, `scripts/goreleaser-update-notice.py`, `docs/cli-parity.md`
**Escopo:** achados 1 (`if: always()` no `parity`), 2 (major da action), 3 (chaves de `with` do checkout e do setup-go), 4 (falsos
positivos nas mutações), 6 e 7 (textos). Dos resíduos: um segundo arquivo de configuração do GoReleaser e o `--dry-run` esquecido no
workflow do aviso.
**Fora, com motivo:** achado 5, porque uma edição normal não produz esses casos.
**Acceptance criteria:**
- [x] Cada sabotagem do escopo vira caso que reprova
- [x] As três mudanças legítimas do achado 4 passam
**Wave gates:**
```bash
test -s docs/seguranca/2027-01-01-redteam-goreleaser-fixado.md
go test ./internal/generators/ ./internal/pathguard/ -count=1
python3 scripts/goreleaser-update-notice.py --self-test
bash scripts/check-parity-contract-coverage.sh
```

**Auditoria do arquiteto (2027-01-01):** aprovado. Em cópia da árvore, oito sabotagens reprovam com a mensagem esperada, e o controle
e quatro mudanças legítimas passam. Autoteste do aviso: 28/28.

## Wave 3 — Fechamento
> Dependencies: Wave 2.

### ML-3A — `make quality`, CI e PR
**Status:** ✅ Done
**Agente:** zeus-tf
**Files affected:** `docs/roadmaps/`, `docs/req/`
**Acceptance criteria:**
- [x] `make quality` rc=0 e CI verde
- [x] O PR leva `Closes #724` (PR #729)

### ML-3B — Corretivo: checksum antes da extração
**Status:** ✅ Done
**Agente:** ares-tf
**Files affected:** `scripts/check-goreleaser-snapshot.sh`
**Causa:** medida no CI do PR #729. O GNU tar recusa o pacote com bytes a mais no fim; o tar do macOS aceita. O script
extraía antes de conferir o checksum, e no Linux o pacote adulterado era reprovado com o motivo errado.
**Ação:** conferir presença e listagem dos 6 pacotes, depois os checksums, e só então extrair.
**Acceptance criteria:**
- [x] `--self-test` rc=0 no macOS e num container Linux (GNU tar)
- [x] A versão anterior do script reprova no mesmo container, só no caso "package tampered"

**Fechamento (2027-01-01):** PR #729 mergeado (`aeaeb30c`), com 25 de 25 checks verdes. A issue #724 fechou pelo merge.
AC7: a execução 53189680403 abriu a #730 e a 53189738915 não abriu outra.
