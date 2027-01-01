---
status: Open
date: 2027-01-01
author: "zeus-tf"
adr: "docs/adr/ADR-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
roadmap: "docs/roadmaps/wip/ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md"
---

# REQ: GoReleaser do release em versão exata, testada no PR e com aviso de versão nova

> Date: 2027-01-01 | Status: Open
| Linear Issue:
| Jira Issue:

## Motivation
Issue #724. O programa que compila e publica o trackfw é baixado em `version: latest` a cada tag. Fixar a versão resolve isso, mas
ninguém avisaria quando saísse uma nova. Esta REQ cobre as duas partes. Decisão na ADR abaixo.

Os `pip install` do `release.yml`, citados na issue, já foram fixados no #725.

## Acceptance Criteria
- [ ] **AC1:** o `.tool-versions` tem uma única linha `goreleaser`, com a versão exata `2.20.6`. Todo passo com a
  `goreleaser-action` lê esse arquivo por `version-file` e não declara `version`.
- [ ] **AC2:** em todo PR, um job do `quality.yml` roda o release simulado com a versão do `.tool-versions`, sem nenhum segredo.
  - Ele reprova se faltar um dos 6 pacotes, o `checksums.txt` ou a fórmula do Homebrew, ou se o binário Linux não executar.
  - O `parity` reprova quando esse job não termina com sucesso.
- [ ] **AC3:** um teste Go reprova `latest`, `nightly`, faixa, versão ausente, linha duplicada, `version:` no passo e `version-file`
  ausente ou apontando para outro arquivo, `workdir`, `continue-on-error` no job simulado, e um arquivo de `extra_files` que
  não existe. Reprova também quando não encontra nenhum passo da action.
- [ ] **AC4:** um workflow semanal, também acionável à mão, abre uma issue quando há versão estável mais nova, publicada há pelo
  menos 7 dias. Com a mesma versão já avisada pelo workflow, aberta ou fechada, não abre
  outra; uma issue de terceiro não cala o aviso. Falha de consulta deixa o workflow vermelho.
- [ ] **AC5:** a lógica do aviso tem autoteste sem rede, executado pelo `make quality`, nos dois sentidos: avisa e não avisa.
- [ ] **AC6:** `docs/cli-parity.md` explica como subir a versão. O `make quality` e o CI ficam verdes.
- [ ] **AC7:** depois do merge, uma execução manual do workflow abre a issue da v2.20.7, e uma segunda execução não abre outra.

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
Roadmap: docs/roadmaps/wip/ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md
