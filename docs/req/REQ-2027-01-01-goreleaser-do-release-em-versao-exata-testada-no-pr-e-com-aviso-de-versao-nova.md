---
status: Done
date: 2027-01-01
author: "zeus-tf"
adr: "docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
roadmap: "docs/roadmaps/done/ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
---

# REQ: GoReleaser do release em versão exata, testada no PR e com aviso de versão nova

> Date: 2027-01-01 | Status: Done
| Linear Issue:
| Jira Issue:

## Motivation
Issue #724. O programa que compila e publica o trackfw é baixado em `version: latest` a cada tag. Fixar a versão resolve isso, mas
ninguém avisaria quando saísse uma nova. Esta REQ cobre as duas partes. Decisão na ADR abaixo.

Os `pip install` do `release.yml`, citados na issue, já foram fixados no #725.

## Acceptance Criteria
- [x] **AC1:** o `.tool-versions` tem uma única linha `goreleaser`, com a versão exata `2.20.6`. Todo passo com a
  `goreleaser-action` lê esse arquivo por `version-file` e não declara `version`.
- [x] **AC2:** em todo PR, um job do `quality.yml` roda o release simulado com a versão do `.tool-versions`, sem nenhum segredo.
  - Ele reprova se faltar um dos 6 pacotes, o `checksums.txt` ou a fórmula do Homebrew, ou se o binário Linux não executar.
  - O `parity` reprova quando esse job não termina com sucesso.
- [x] **AC3:** um teste Go reprova `latest`, `nightly`, faixa, versão ausente, linha duplicada, `version:` no passo e `version-file`
  ausente ou apontando para outro arquivo, `workdir`, `continue-on-error` no job simulado, e um arquivo de `extra_files` que
  não existe. Reprova também quando não encontra nenhum passo da action.
- [x] **AC4:** um workflow semanal, também acionável à mão, abre uma issue quando há versão estável mais nova, publicada há pelo
  menos 7 dias. Com a mesma versão já avisada pelo workflow, aberta ou fechada, não abre
  outra; uma issue de terceiro não cala o aviso. Falha de consulta deixa o workflow vermelho.
- [x] **AC5:** a lógica do aviso tem autoteste sem rede, executado pelo `make quality`, nos dois sentidos: avisa e não avisa.
- [x] **AC6:** `docs/cli-parity.md` explica como subir a versão. O `make quality` e o CI ficam verdes.
- [x] **AC7:** depois do merge, uma execução manual do workflow abre a issue da v2.20.7, e uma segunda execução não abre outra.

**Evidência (2027-01-01):** auditorias do arquiteto no roadmap, ML por ML, e barriers das Waves 0 a 2 aprovados.
- **AC1, AC3, AC5:** `make quality` rc=0 no commit `a5125582`. O corretivo ML-3B, posterior, foi medido pelo autoteste no
  macOS e em Linux e pelo CI.
- **AC2:** no PR #729 o job `goreleaser-snapshot` aprovou os 6 pacotes e executou o binário Linux. Na primeira execução do
  CI ele falhou, e o `parity` reprovou junto.
- **AC4, AC7:** a execução manual 53189680403 abriu a #730 (v2.20.7). A 53189738915 não abriu outra.
- **AC6:** 25 de 25 checks verdes no PR #729, mergeado em 2027-01-01 (`aeaeb30c`).

## Negative scope
- **Não** migra a chave `brews` do `.goreleaser.yaml`.
- **Não** instala o `cosign`.
- **Não** muda a proteção da branch nem a lista de checks obrigatórios.
- **Não** muda o que o release publica.

## Linked ADR
<!-- Reference the ADR that governs this requirement -->
ADR: docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md

## Blocked by ADRs
<!-- none -->

## Linked Roadmap
<!-- Reference the roadmap that implements this requirement -->
Roadmap: docs/roadmaps/done/ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md
