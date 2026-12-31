---
status: Done
date: 2026-12-30
author: "zeus-tf"
adr: "docs/adr/ADR-2026-08-28-gate-de-ci-gerado-nasce-pinado-na-versao-que-o-gerou-e-o-install-sh-honra-trackfw-version.md"
roadmap: "docs/roadmaps/done/ROADMAP-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md"
---

# REQ: o update reverte actions fixadas por SHA nos workflows gerados, e os templates emitem tag mutável

> Date: 2026-12-30 | Status: Done
| Linear Issue: 
| Jira Issue: 

## Motivation

Issue #720. Os templates de `trackfw-gate.yml` e `trackfw-validate.yml` emitem `actions/checkout@v7` e
`actions/setup-go@v7`. São tags mutáveis, em 6 sítios: `internal/generators/scaffold.go:1759,1792,1815` e
`internal/generators/scaffold_doctor.go:113,131,155`. O consumidor (o CMDB, a partir do #1149 dele) fixa os `uses:` por SHA e
reprova no pre-push qualquer `uses:` sem SHA. Cada `trackfw update` desfaz a fixação, e o pre-push dele reprova.

A mesma causa aparece nos workflows deste repositório. Medido em 2026-12-30: são 86 `uses:` de 10 actions distintas, todos
por tag ou branch. Um deles é por branch: `pypa/gh-action-pypi-publish@release/v1`. Não há `.github/dependabot.yml`. Além
disso, o `.github/workflows/trackfw-gate.yml` deste repositório diverge do template de produtor: os comentários "Braço 1–3"
ficaram em português, e o `trackfw doctor` acusa `scaffold-divergent`.

Decisão: o adendo de 2026-12-30 da ADR-2026-08-28 (D1–D4).

## Acceptance Criteria

- [x] **AC1:** cada `uses:` externo dos templates sai na forma `owner/repo@<40 hex> # vX.Y.Z`. Isso vale para os builders
  de gate e de discover, nas variantes de produtor e de consumidor, com `ci_trigger` `pull_request` e `manual`. Nenhuma
  saída contém `uses: <action>@v`.
- [x] **AC2:** os templates leem os pins de uma tabela única em Go. Um grep por SHA literal de 40 hex em `scaffold.go` e
  `scaffold_doctor.go` devolve 0.
- [x] **AC3:** cada `uses:` externo em `.github/workflows/*.yml` deste repositório tem a mesma forma do AC1. O SHA é o
  commit para o qual a tag resolve, medido com `gh api`, e o comentário traz a tag exata.
- [x] **AC4:** um teste Go reprova nos três casos abaixo, e cada caso tem um contra-braço medido:
  - o pin de uma action na tabela difere do pin da mesma action em `.github/workflows/`;
  - um `uses:` externo deste repositório não está fixado por SHA;
  - o comentário de versão difere entre a tabela e o workflow.
- [x] **AC5:** existe `.github/dependabot.yml` com `package-ecosystem: github-actions` para `/`.
- [x] **AC6:** a regressão continua sendo detectada.
  - `scripts/check-ci-workflow-pin-parity.sh` (`check_action_pins` e `check_checkout_pin`) verifica a forma SHA e reprova
    tanto a volta para tag quanto uma major inferior.
  - O cenário de falsificação da linha 376 passa a falsificar a forma nova.
  - Os testes que afirmavam `@v7` passam a afirmar a forma nova, sem nenhum skip.
- [x] **AC7:** o `.github/workflows/trackfw-gate.yml` e o `.github/workflows/trackfw-validate.yml` deste repositório são
  byte a byte iguais aos templates de produtor, e o `trackfw doctor` com o binário da branch não acusa
  `scaffold-divergent` neles.
- [x] **AC8:** o `docs/cli-parity.md` documenta a forma do pin e como ele se atualiza. O `make quality` e o CI ficam
  verdes, e o PR leva `Closes #720`.
- [x] **AC9:** num projeto com `trackfw-gate.yml` e `trackfw-validate.yml`, o `trackfw update` leva os **dois** para a forma
  por SHA, e depois dele o `doctor` não acusa `scaffold-divergent`. Com só o `trackfw-validate.yml`, o `trackfw-gate.yml`
  continua não sendo criado (adendo de 2026-12-30 da ADR-2026-09-29).
- [x] **AC10:** atualizar o pin de uma action dos templates exige mudar só os workflows e a tabela. Nenhum golden, hash ou
  teste repete o SHA, e a falha do teste diz qual arquivo editar.
- [x] **AC11:** (decisão do KG em 2026-12-31) os `pip install` do `release.yml` instalam só o que o release usa, com versão e
  hash fixos.
  - Os dois passos leem `.github/requirements/release.txt` com `--require-hashes` e `--only-binary :all:`.
  - O pacote `build` sai, porque nada no release o usa.
  - Um teste Go reprova um `pip install` fora dessa forma, no `release.yml` ou nos scripts que ele chama, e uma linha do
    arquivo sem `==` ou sem hash.
  - O Dependabot (`pip`) cobre o arquivo, e o job `package-smoke` do `quality.yml` instala por ele em todo PR.

**Evidência (2026-12-31):** as auditorias do arquiteto no roadmap, ML por ML; barriers das Waves 0 a 3 aprovados; e `make quality`
rc=0 no commit `802a9209`. AC8: 24 de 24 checks
verdes no PR #725, mergeado em 2026-12-31.

## Negative scope

- **Não** preserva um `uses:` editado à mão no `update` (D4; a opção 2 da issue foi rejeitada).
- **Não** muda o template do GitLab (`.gitlab-ci-trackfw.yml`), porque ele não tem `uses:`.
- **Não** fixa a imagem do runner (`ubuntu-latest`) nem a versão da toolchain Go. São outra superfície e outra causa.
- **Não** cria uma regra no `trackfw validate` que exija SHA no workflow do consumidor. O gate do consumidor é dele.
- **Não** remove o `trackfw-validate.yml` duplicado (ADR-2026-09-29); só o mantém igual ao template.
- **Não** fixa os outros `pip install` de `quality.yml`, `windows-census.yml` e `windows-probe.yml`. O pedido do KG cobre o
  `release.yml`; o `package-smoke` só muda para testar o arquivo do release antes da tag.
- **Não** toca em `internal/pathguard/testdata/corpus-pre-fix/`, que é corpus congelado.

## Linked ADR
<!-- Reference the ADR that governs this requirement -->
ADR: docs/adr/ADR-2026-08-28-gate-de-ci-gerado-nasce-pinado-na-versao-que-o-gerou-e-o-install-sh-honra-trackfw-version.md

## Blocked by ADRs
<!-- none -->

## Linked Roadmap
<!-- Reference the roadmap that implements this requirement -->
Roadmap: docs/roadmaps/done/ROADMAP-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md
