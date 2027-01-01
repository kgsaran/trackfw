# Red team: GoReleaser em versão exata, release simulado e aviso

> Data: 2027-01-01 · Autor: hades-tf · ML-2A do roadmap `ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md`
> Alvo: commits `a198dc29` e `e6ce0ac5` · Issue #724

## Veredito

**Sem bloqueante.** Não achei caminho em que um engano ou um PR comum, com o código de hoje, devolva o release a uma
versão não exata, cale o aviso sem sinal ou faça o script aprovar um `dist` que o GoReleaser produziria por mudança
normal de configuração, com tudo verde.

Há sete achados não bloqueantes. Os três primeiros têm correção de poucas linhas nos arquivos desta REQ e convém
entrarem antes do PR.

## Achados

| # | Severidade | Achado | Evidência |
|---|---|---|---|
| 1 | Não bloqueante (não é desta REQ na origem, mas o AC2 depende disso) | Nada exige `if: always()` no job `parity` | medido |
| 2 | Não bloqueante | Bump de major da `goreleaser-action` passa verde sem ninguém reler o contrato do `version-file` | medido o verde; o efeito é hipótese |
| 3 | Não bloqueante | `ref:` no checkout e `go-version` no `setup-go` do job simulado passam | medido |
| 4 | Não bloqueante (falso positivo, vermelho e visível) | `TestGoReleaserPin_WorkflowMutations` quebra com edições legítimas | medido |
| 5 | Não bloqueante | Script aprova arquitetura trocada nos 5 binários que não executa | medido |
| 6 | Não bloqueante (documento) | Duas frases que o código não sustenta por inteiro | leitura e medição |
| 7 | Não bloqueante (exige ação de administrador) | Renomear ou transferir o repositório cala o aviso sem vermelho | leitura |

### 1. `parity` sem `if: always()`

Em cópia da árvore, removi `if: always()` do `parity` e, em outra, troquei por `if: github.event_name == 'push'`. Nos
dois casos `go test -run 'GoReleaserPin|ActionPins'` saiu `ok` e `check-workflow-yaml.py` deu `11 passed, 0 failed`.
Nenhum script de `scripts/` nem teste Go confere essa linha.

Efeito, pela documentação do GitHub ([status checks](https://docs.github.com/en/pull-requests/reference/status-checks),
não medido aqui): sem `always()`, um `goreleaser-snapshot` vermelho faz o `parity` ser pulado, e job pulado conta como
sucesso em check obrigatório. O job simulado não é check obrigatório, então o PR seria mesclável. Vale igual para os
outros três itens do `needs`, que já existiam. A ADR-2026-11-12 parte do `parity` com `if: always()` (linhas 24 e 33);
não encontrei nela, nem no `check-needs-success.sh`, gate que exija a linha.

Não é bloqueante porque exige apagar ou trocar de propósito a linha que faz o agregador funcionar. Menor correção, em
`checkParityCoupling`: exigir que o `if` do `parity` seja `always()` ou `${{ always() }}`, com uma mutação
correspondente. Ensaiado em cópia: as duas árvores sabotadas passam a reprovar e as demais seguem `ok`.

### 2. Bump de major da action

O Dependabot atualiza o SHA nos dois workflows de uma vez. A action não está na tabela de `action_pins.go`. Em cópia,
com `# v8.0.0` e SHA fictício em `release.yml` e `quality.yml`, os testes `GoReleaserPin` e `ActionPins` passaram.

A garantia de versão exata depende de `src/version.ts` e `context.ts` do SHA v7.3.0, lidos por mim: o `version-file`
vence, e sem ele o padrão é `~> v2`. Se uma major futura renomear ou ignorar `version-file`, entrada desconhecida gera
só aviso, o simulado roda a mais nova e fica verde. Nada no job confere qual versão rodou: `metadata.json`,
`artifacts.json` e `config.yaml` do `dist` real não a registram. Isto é hipótese sobre uma versão que não existe.

Menor correção, em `checkGoReleaserStep` ou ao lado: exigir que o comentário do `uses` da action comece por `# v7.`.
Um bump de major passa então a reprovar até alguém reler o contrato e trocar o número.

### 3. Job simulado medindo outra coisa

Os testes aceitam, no job `goreleaser-snapshot`:

- `ref: main`, `ref: ${{ github.base_ref }}` ou `repository:` no checkout. Com `ref`, o simulado mede a base e não o
  PR, inclusive o `.tool-versions` antigo. Com `ref: main`, o pacote inteiro de testes saiu `ok`.
- `go-version: '1.20'` no `setup-go`. O `go-version` vence o `go-version-file` (lido em `src/main.ts` do SHA fixado).

Passam também `env:` no job ou no passo do simulado. Nenhum workflow do repositório usa `ref:` no `quality.yml` hoje,
então não há o que copiar por engano. Menor correção: em `checkSnapshotJob`, aceitar em `with` do checkout só
`fetch-depth` e `persist-credentials`, e do `setup-go` só `go-version-file` e `cache` (a mesma lista fechada já usada
no passo da action).

### 4. Fragilidade do teste contra mudança legítima

As mutações usam trechos literais dos workflows e chamam `t.Fatalf` quando não os acham.

| Edição legítima em cópia | Resultado |
|---|---|
| `.tool-versions` em `2.20.7` | `ok` |
| comentário após `persist-credentials: false` | `ok` |
| acrescentar job ao `needs` do `parity` (antes ou depois do simulado) | FAIL em `out_of_needs` |
| `timeout-minutes` entre o id do job simulado e `runs-on` | FAIL em `job_continue-on-error`, `job_if`, `job_permissions`, `job_secret` |
| renomear o passo `Upload goreleaser artifacts` | FAIL em sete ou mais subtestes |
| `runs-on: ubuntu-24.04` ou passo extra depois da conferência | reprovado pela regra, de propósito |

A falha é ruidosa e diz o trecho que sumiu. Subir a versão e trocar o SHA da action pelo Dependabot não quebram nada
destes testes. Menor correção:

- nas duas mutações de `needs`, retirar só o termo `goreleaser-snapshot` da linha `needs:` e da linha
  `check-needs-success.sh` (por expressão regular na linha, não por texto inteiro);
- ancorar as chaves de job só em `  goreleaser-snapshot:\n`;
- inserir os passos de mutação antes de `      - uses: goreleaser/goreleaser-action`.

Ensaiado nas cópias com job novo no `needs`, `timeout-minutes` e passo renomeado: as três passaram a `ok`.

### 5. O script de conferência contra um `dist` ruim

Cópias do `dist` real da v2.20.6, com o script da árvore e `checksums.txt` refeito:

| Defeito | Resultado |
|---|---|
| `linux_arm64` com o binário do `darwin_amd64` | OK |
| `trackfw.exe` do Windows em formato Mach-O | OK |
| sétimo pacote `.zip` | OK |
| fórmula do Homebrew com conteúdo `garbage` | OK |
| linha extra no `checksums.txt` para arquivo inexistente | reprova |
| `checksums.txt` com CRLF | reprova |

Nenhum dos quatro "OK" sai de uma edição normal do `.goreleaser.yaml`: o GoReleaser compila cada alvo e gera a
fórmula. Não peço correção. Se quiserem fechar a arquitetura, `go version -m` no binário extraído mostra `GOOS` e
`GOARCH`.

O ramo que executa o binário foi exercido com o binário real (`darwin_arm64` no lugar do `linux_amd64`,
`--any-host`): aprovou com `trackfw 11.9.3-SNAPSHOT-fa7b143f`.

### 6. Documentação contra o código

- Autoteste `api-500-releases`: a frase fala em "página interrompida", mas o `gh` falso só devolve rc=1 para a chamada
  inteira e não simula paginação. A medição abaixo mostra que a afirmação é verdadeira para erro HTTP e conexão
  cortada; o autoteste, sozinho, não a prova.
- Cabeçalho de `goreleaser_pin_test.go`: "accepts any text ... (latest, nightly, a range) without looking it up". A
  action consulta a lista para faixa, `latest` e `nightly` (`src/github.ts`). O certo é "sem validar".

### 7. Repositório renomeado cala o aviso

O job do aviso tem `if: github.repository == 'kgsaran/trackfw'`. Depois de renomear ou transferir o repositório, o job
é pulado: nenhum vermelho, nenhuma issue. É um "cala sem sinal", mas não classifico como bloqueante porque nenhum PR
nem engano de código o produz; exige ação de administrador, da mesma classe do desligamento aos 60 dias que a ADR já
aceita. O `docs/cli-parity.md` também não menciona a condição. Menor correção: uma frase no documento. Trocar o `if:`
por um passo que falhe fora do repositório daria sinal, ao custo de ficar vermelho em forks com Actions ligado.

## O aviso

### Paginação do `gh`, que o ML-1B declarou não medida

`gh` 2.108.0, `gh api --paginate --slurp` contra servidor local falso, página 1 com `Link: rel="next"`:

| Página 2 | rc | stdout | `gh_list` |
|---|---|---|---|
| 200 com lista | 0 | `[[..],[..]]` | aceita |
| HTTP 500, 404 ou 403 | 1 | parcial | vermelho pelo rc |
| conexão cortada | 1 | parcial, sem fechar | vermelho pelo rc |
| 200 com objeto | 0 | `[[..],{..}]` | vermelho (página não é lista) |
| 200 vazia | 0 | `[[..],]` | vermelho (não é JSON) |
| 200 com JSON truncado | 0 | `[[..],[{"n":]` | vermelho (não é JSON) |

A coluna `gh_list` vem da leitura do código aplicada à saída medida. **Não há truncamento silencioso** nos casos
testados. O rc sozinho não bastaria (três casos saem 0); quem os pega é a conferência do JSON.

### Calar, duplicar, controle por terceiro

- O único workflow com `issues: write` é o do aviso, e o padrão do repositório é leitura. Não há outro caminho para um
  terceiro pôr o marcador numa issue do `github-actions[bot]`.
- Do upstream só entram no corpo a versão validada por `fullmatch` e a data convertida.
- Consulta real: 7 páginas, 612 releases, cerca de 10 s (o limite por chamada é 120 s). O label `dependencies` existe.
  `--dry-run` anuncia a v2.20.7. Autoteste 27/27; o do script de conferência também passa.
- Duplicata só se alguém apagar o marcador do corpo da issue do bot.

## Resíduo (além do já declarado na ADR e na Wave 0)

- Passo `run:` que reescreve o `.tool-versions` antes da action (`sed -i`) ou chama `make release`: passa. É edição
  deliberada de quem já pode editar o workflow.
- `.config/goreleaser.yaml` vence `.goreleaser.yaml` (medido com o binário 2.20.7). Se um segundo arquivo for criado
  ali, o teste de `extra_files` e os gates antigos seguem lendo o arquivo morto. Mover o arquivo, sem copiar, fica
  vermelho.
- `--dry-run` deixado no workflow do aviso, ou o `schedule` removido: silêncio sem gate (o documento já declara que o
  workflow real não tem gate).
- Filtro `paths:` em `on.pull_request` passa nos testes, mas deixa o check obrigatório pendente e não verde.

## Não medido

- O job `goreleaser-snapshot` no GitHub, com o binário Linux executado, e o teste Go no Windows: só o CI do PR mede.
- O tratamento de job pulado como sucesso: documentação, não ensaio.
- O comportamento de uma major futura da action.
- A criação real da issue (AC7). Nada foi escrito no GitHub.

## Método

Reimplementação a partir da leitura: teste temporário chamando os verificadores com workflows editados em memória, e
cópias da árvore por `git archive` no scratchpad para rodar os testes reais. A árvore do repositório não foi alterada
além deste documento.
