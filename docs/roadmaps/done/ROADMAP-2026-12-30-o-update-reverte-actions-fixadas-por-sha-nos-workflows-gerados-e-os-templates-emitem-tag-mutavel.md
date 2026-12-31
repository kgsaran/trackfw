---
status: done
date: 2026-12-30
req: "docs/req/REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md"
squad: "hades-tf, ares-tf, apolo-tf, hefesto-tf"
---

# Roadmap: o update reverte actions fixadas por SHA nos workflows gerados, e os templates emitem tag mutável

> Created: 2026-12-30 | Status: done

## Context
<!-- Derived from REQ: REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md -->
Issue #720. Decisão: adendo de 2026-12-30 da ADR-2026-08-28 (D1–D4).

REQ: docs/req/REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md

## Acceptance Criteria
- [x] AC1–AC11 da REQ atendidos, cada um com evidência medida
- [x] Wave 0 auditada antes da Wave 1
- [x] `make quality` rc=0 com a máquina ociosa e CI verde

## Status Legend
⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked

## Wave 0 — Threat model
> Dependencies: none. Blocks all implementation.

### ML-0A — Threat model dos pins por SHA
**Status:** ✅ Done
**Agente:** hades-tf
**Files affected:** `docs/seguranca/2026-12-30-wave0-actions-por-sha.md`
**Actions:** enumeração fechada dos sítios que emitem ou verificam `uses:`, ameaças medidas, alvos de falsificação nos dois
sentidos, resíduo declarado e contrato para a Wave 1.
**Acceptance criteria:**
- [x] A matriz tem fontes no formato arquivo:linha
- [x] As ameaças estão respondidas com evidência
- [x] Nenhuma linha de produto escrita
**Wave gates:**
```bash
test -s docs/seguranca/2026-12-30-wave0-actions-por-sha.md
```

**Auditoria do arquiteto (2026-12-30):** aprovada com 8 correções, registradas no fim do documento da Wave 0. A principal: o
pin do pypa é a tag `v1.14.3`, e não um HEAD sem tag. A enumeração achou um sexto sítio, `scaffold_doctor.go:155`.

## Wave 1 — Implementação
> Dependencies: Wave 0 auditada. É sequencial porque o ML-1B regenera dois workflows que o ML-1A também edita, e o teste de
> acoplamento do ML-1B lê os workflows que o ML-1A entrega.

### ML-1A — Workflows deste repositório por SHA e Dependabot
**Status:** ✅ Done
**Agente:** ares-tf
**Files affected:** `.github/workflows/check-annotations.yml`, `.github/workflows/deploy-docs.yml`, `.github/workflows/pr-closing-keyword.yml`, `.github/workflows/quality.yml`, `.github/workflows/release.yml`, `.github/workflows/trackfw-gate.yml`, `.github/workflows/trackfw-validate.yml`, `.github/workflows/windows-census.yml`, `.github/workflows/windows-probe.yml`, `.github/dependabot.yml`
**Contrato (SHAs medidos por dois caminhos em 2026-12-30; o executor mede de novo):**

| Action | SHA | Tag exata |
|---|---|---|
| `actions/checkout` | `3d3c42e5aac5ba805825da76410c181273ba90b1` | v7.0.1 |
| `actions/setup-go` | `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` | v7.1.0 |
| `actions/setup-node` | `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` | v7.2.0 |
| `actions/setup-python` | `6d4fd22b20465ccc0f7354476588e8df7c9ca0e0` | v7.1.0 |
| `actions/upload-artifact` | `ea165f8d65b6e75b540449e92b4886f43607fa02` | v4.6.2 |
| `actions/download-artifact` | `d3f86a106a0bac45b974a628896c90dbdf5c8093` | v4.3.0 |
| `actions/deploy-pages` | `368f82528645a54fb793d4d04e342629a3f51346` | v5.0.1 |
| `actions/upload-pages-artifact` | `184611a949513b20f61dfa428290541c8711cfdf` | v5.0.1 |
| `goreleaser/goreleaser-action` | `a4f02ab5355a589de60d917a659ce617ed19b3de` | v7.3.0 |
| `pypa/gh-action-pypi-publish` | `7245906fb61fa33a13554f9d5fb856fe61758086` | v1.14.3 |

Só a referência do `uses:` muda. Nenhuma major sobe.
**Acceptance criteria:**
- [x] AC3 e AC5 da REQ
- [x] O diff dos workflows só tem linhas `uses:`

**Auditoria do arquiteto (2026-12-30):** aprovado. Checagem independente por parser YAML: 86 `uses:` externos, 10 pins
distintos, todos iguais ao commit da tag do comentário (`gh api`), e nenhuma mudança fora de linhas `uses:`.

### ML-1B — Tabela única de pins, templates, teste de acoplamento e contratos
**Status:** ✅ Done
**Agente:** apolo-tf
**Dependencies:** ML-1A.
**Files affected:** `internal/generators/action_pins.go`, `internal/generators/action_pins_test.go`, `internal/generators/scaffold.go`, `internal/generators/scaffold_doctor.go`, `internal/generators/ci_workflow_version_pin_test.go`, `internal/generators/scaffold_doctor_test.go`, `internal/generators/consumer_install_test.go`, `internal/generators/testdata/ci-trigger/`, `scripts/check-ci-workflow-pin-parity.sh`, `.github/workflows/trackfw-gate.yml`, `.github/workflows/trackfw-validate.yml`, `docs/cli-parity.md`
**Contrato:** o §Z do documento da Wave 0 (Z4–Z9), com as correções 2–8 da auditoria.
**Acceptance criteria:**
- [x] AC1, AC2, AC4, AC6 e AC7 da REQ, cada teste novo com a frase de reconciliação
- [x] `docs/cli-parity.md` documenta a forma do pin e como ele se atualiza
**Wave gates:**
```bash
test -s .github/dependabot.yml
go build ./...
go test ./internal/generators/ ./internal/discover/ ./internal/validator/ ./internal/commands/ ./internal/pathguard/ -count=1
bash scripts/check-ci-workflow-pin-parity.sh
```

**Auditoria do arquiteto (2026-12-30):** aprovado. Mutações por `go test -overlay`, sem tocar na árvore, com o controle verde:
SHA trocado na tabela, tag trocada na tabela, `scaffold_doctor.go:155` de volta para `@v7` e SHA literal no template. Todas
reprovam no teste esperado. Os goldens mudaram só nas linhas `uses:` e no comentário previsto.

**Pendência para o corretivo da Wave 2:** `scripts/check-unguarded-capture-rc.sh:88` cita duas capturas do script de paridade
que não existem mais.

## Wave 2 — Red team e qualidade
> Dependencies: Wave 1.

### ML-2A — Red team
**Status:** ✅ Done
**Agente:** hades-tf
**Files affected:** `docs/seguranca/2026-12-30-redteam-actions-por-sha.md`
**Acceptance criteria:**
- [x] O teste de acoplamento foi reimplementado a partir da leitura e falsificado nos dois sentidos

### ML-2B — Revisão de qualidade
**Status:** ✅ Done
**Agente:** hefesto-tf
**Files affected:** `docs/qualidade/2026-12-30-revisao-actions-por-sha.md`
**Acceptance criteria:**
- [x] Achados classificados; os bloqueantes viram ML corretivo

**Auditoria do arquiteto (2026-12-30), ML-2A e ML-2B:** aceitos. O red team achou três bloqueantes (B1–B3), e a revisão de
qualidade nenhum. O N2 foi reproduzido pelo arquiteto e entra no corretivo, porque a #720 cita os dois workflows.

### ML-2C — Corretivo do red team e da revisão
**Status:** ✅ Done
**Agente:** apolo-tf
**Dependencies:** ML-2A, ML-2B.
**Files affected:** `internal/generators/action_pins_test.go`, `internal/generators/ci_trigger_test.go`, `internal/generators/testdata/ci-trigger/`, `internal/generators/consumer_install_test.go`, `internal/generators/scaffold_doctor_test.go`, `internal/generators/ci_workflow_version_pin_test.go`, `internal/generators/scaffold.go`, `internal/generators/scaffold_doctor.go`, `internal/generators/scaffold_test.go`, `scripts/check-ci-workflow-pin-parity.sh`, `scripts/check-unguarded-capture-rc.sh`, `scripts/check-roadmap-barrier-contract.sh`, `.github/workflows/quality.yml`, `docs/cli-parity.md`, `docs/adr/ADR-2026-09-29-o-produto-entrega-um-workflow-de-governanca-por-projeto-e-nunca-adiciona-um-segundo-ao-lado-do-existente.md` (parágrafo "Limite", escrito pelo arquiteto na auditoria)
**Escopo:**
- red team: B1, B2 e B3, mais N1 (reprovar composite local), N2 (AC9) e N4;
- qualidade: R1 e R2 (AC10), R3, R4, O1 e O3.

**Fora, com motivo:** N3, porque o script só lê os templates gerados e o teste Go já pega essas grafias; N5 e O6, porque são
barulhentos ou cosméticos; O4, porque o R1 elimina o conflito.
**Acceptance criteria:**
- [x] AC9 e AC10 da REQ
- [x] Cada vetor de B1, B2, B3, N1 e N4 vira caso de teste que reprova

**Auditoria do arquiteto (2026-12-30):** aprovado. O AC9 foi repetido com binário próprio: os dois workflows saem por SHA e o
doctor não acusa divergência. Sem `ci: github-actions`, o `trackfw-gate.yml` não é tocado; o limite está escrito no adendo da
ADR-2026-09-29.

### ML-2D — Revalidação do red team
**Status:** ✅ Done
**Agente:** hades-tf
**Dependencies:** ML-2C.
**Files affected:** `docs/seguranca/2026-12-30-redteam-actions-por-sha.md`
**Acceptance criteria:**
- [x] B1–B3, N1, N2 e N4 reexecutados sobre o código corrigido, com veredito
**Wave gates:**
```bash
go build ./...
go test ./internal/generators/ ./internal/discover/ ./internal/validator/ ./internal/commands/ ./internal/pathguard/ -count=1
bash scripts/check-ci-workflow-pin-parity.sh
bash scripts/check-unguarded-capture-rc.sh
```

**Auditoria do arquiteto (2026-12-30):** aceito. Os seis itens originais estão fechados. O veredito reprova por R1 (workflow em
UTF-16), que é a mesma causa do B3 e vai para o ML-2E.

### ML-2E — Corretivo final: UTF-16, digest com espaço e remédio do doctor
**Status:** ✅ Done
**Agente:** apolo-tf
**Dependencies:** ML-2D.
**Files affected:** `internal/generators/action_pins_test.go`, `internal/generators/scaffold_doctor.go`, `internal/generators/scaffold_doctor_ci_key_test.go`, `internal/generators/scaffold_doctor_test.go`, `docs/cli-parity.md`
**Escopo:** R1, R2 e R4 da revalidação.
**Resíduo aceito (R3, R5 e FIFO):** já existiam antes deste trabalho e têm outra causa, o tratamento de arquivo não regular ou com
hardlink. O git não transporta hardlink nem FIFO. Nenhum deles deixa action mutável.
**Acceptance criteria:**
- [x] Os cinco vetores UTF-16 e os dois de `docker://` com espaço reprovam em `TestActionPins_CheckerRejects`
- [x] Sem `ci: github-actions`, o aviso de duplicação não manda remover o único workflow que o `update` mantém

**Auditoria do arquiteto (2026-12-30):** aprovado. Mutações por overlay: sem a recusa de encoding, com o digest frouxo e sem
resolver alias na chave, o teste reprova nos casos esperados.

## Wave 3 — Dependências Python do release
> Dependencies: Wave 2. Escopo acrescentado pelo KG em 2026-12-31: o mesmo mecanismo da #720, uma referência mutável executada
> pelo CI, agora nos `pip install` do `release.yml`. É sequencial: o ML-3B revisa o que o ML-3A entrega.

**Ameaça (complemento da Wave 0):** o job `publish-pypi` publica no PyPI, e hoje instala `build` e `packaging` na versão do
dia. Uma versão comprometida rodaria nesse job, antes da publicação. O `verify-channels` instala `packaging` do mesmo jeito.

**Medido em 2026-12-31:** nenhum script do release importa `build` nem chama `python -m build`. O `build_wheel.py` e o
`verify-pypi-channel.py` só usam `packaging`, que não tem dependências.

### ML-3A — `release.yml` instala por versão e hash
**Status:** ✅ Done
**Agente:** ares-tf
**Files affected:** `.github/requirements/release.txt`, `.github/workflows/release.yml`, `.github/workflows/quality.yml`, `.github/dependabot.yml`, `internal/generators/release_python_deps_test.go`, `docs/cli-parity.md`
**Contrato:** `packaging==26.4`, wheel com sha256 `81383611a09c1bc0b08b76e0fd5829d7c6824c65b27a6aee339da133f4233ea2` (lido na API
do PyPI; o executor mede de novo).
**Acceptance criteria:**
- [x] AC11 da REQ, com a frase de reconciliação por teste novo
- [x] Instalação real em venv Python 3.12 com o arquivo entregue, e reprovação com o hash alterado
**Wave gates:**
```bash
test -s .github/requirements/release.txt
go build ./...
go test ./internal/generators/ ./internal/pathguard/ -count=1
python3 scripts/check-workflow-yaml.py
bash scripts/check-ci-workflow-pin-parity.sh
```

**Auditoria do arquiteto (2026-12-31):** aprovado. Instalação refeita em venv próprio, rc=0. Mutações por overlay, com o controle
verde: `release.yml` antigo, sem exigir `--require-hashes`, sem exigir `--only-binary`, sem a guarda de "nada medido" e hash
opcional. Todas reprovam no teste esperado.

### ML-3B — Red team das dependências do release
**Status:** ✅ Done
**Agente:** hades-tf
**Dependencies:** ML-3A.
**Files affected:** `docs/seguranca/2026-12-30-redteam-actions-por-sha.md`
**Acceptance criteria:**
- [x] O teste do ML-3A foi atacado com grafias alternativas de `pip install`, com veredito escrito

**Auditoria do arquiteto (2026-12-31):** aceito. Veredito reprovado por D1: o teste não lê os scripts que o `release.yml` chama.
Nenhum deles instala pacote hoje. D1, D3 e R1–R3 vão para o ML-3C.

### ML-3C — Corretivo do red team do release
**Status:** ✅ Done
**Agente:** ares-tf
**Dependencies:** ML-3B.
**Files affected:** `internal/generators/release_python_deps_test.go`, `.github/workflows/release.yml`, `.github/workflows/quality.yml`, `docs/cli-parity.md`
**Escopo:** D1 (scripts chamados pelo `release.yml`, `make` e `uses: ./`), D3 (`--force-reinstall`, para o pip conferir o hash mesmo
com o pacote já instalado) e R1–R3 (byte de controle, cookie `coding` e `#` depois de substituição de comando).
**Fora, com motivo:** D2, porque são instaladores que não são pip, e o AC11 cobre o pip; D4, porque reprovar a mais é barulhento e não deixa
passar referência mutável; R4, porque é ofuscação deliberada de quem já pode editar o workflow e o teste.
**Acceptance criteria:**
- [x] Cada vetor de D1, D3 e R1–R3 vira caso de teste que reprova
- [x] Os scripts que o `release.yml` chama hoje passam, e a lista medida não é vazia

**Auditoria do arquiteto (2026-12-31):** aprovado. Numa cópia do repositório, 13 mutações nos arquivos reais (scripts, Makefile,
`release.yml` e `release.txt`) reprovam; o controle e um comentário com `pip install` passam. Desvio aceito: `make test` não é
proibido, porque o `release.yml` já o usa; o teste lê a receita dele no Makefile.

## Wave 4 — Fechamento
> Dependencies: Wave 3.

### ML-4A — `make quality`, CI e nota de release
**Status:** ✅ Done
**Agente:** zeus-tf
**Files affected:** `docs/roadmaps/`, `docs/req/`
**Acceptance criteria:**
- [x] `make quality` rc=0 e CI verde
- [x] O PR leva `Closes #720` e avisa que o doctor acusa `scaffold-divergent` em quem ainda tem `@v7` até rodar `trackfw update`

**Fechamento (2026-12-31):** PR #725 mergeado (`be4087b5`), com 24 de 24 checks verdes. A issue #720 fechou pelo merge.
