# Red team: actions fixadas por SHA (ML-2A, issue #720)

Data: 2026-12-30. Revisor: Hades. Alvo: branch `fix/update-reverte-actions-fixadas-por-sha`, HEAD `550a53c6`.

## Veredito

**Reprova na forma atual.** O teste de acoplamento aceita `uses:` mutável escrito com alias YAML na chave. Há três achados
bloqueantes pela regra do handoff (violam o AC4 ou deixam código mutável rodar com o teste verde). As três correções somam
poucas linhas em `internal/generators/action_pins_test.go` (diff no anexo) e foram medidas num clone: os vetores ficam vermelhos e
`-run TestActionPins_` segue sem falha.

O que está em disco hoje está correto: meu verificador independente leu 86 `uses:` e não achou erro, e os 10 SHAs conferem
com as tags.

## Método

Escrevi o verificador próprio (PyYAML sobre o grafo de nós, comentário lido da linha) a partir do AC3 e do AC4 antes de
abrir `action_pins_test.go`. Depois rodei um corpus de entradas sintéticas pelos dois, mais `actionlint` 1.7.12. As mutações
foram feitas em clone no scratchpad. A árvore real só recebeu este arquivo.

"Válido no GitHub" não foi medido no GitHub. Onde o afirmo, a base é o `actionlint`, o código público de `actions/runner`
(HEAD `55f52e57`) ou a documentação.

## Achados

| # | Severidade | Bloqueante | Achado |
|---|---|---|---|
| B1 | Alta | sim | Alias YAML como chave esconde `uses`, `steps` ou `jobs` do teste |
| B2 | Média | sim | `docker://imagem:tag` é aceito |
| B3 | Baixa | sim (AC4, 3º item) | U+2028 dessincroniza a linha lida e o comentário errado passa |
| N1 | Média | não | Composite actions locais não são lidas |
| N2 | Média | não | Consumidor com os dois workflows: o gate fica em `@v7` e o remédio do doctor não o corrige |
| N3 | Baixa | não | `check_pinned_action` aceita várias grafias de volta para tag |
| N4 | Baixa | não | `.github/workflows/*.YML` não é carregado |
| N5 | Baixa | não | Rejeições sem risco real (falso positivo, todas barulhentas) |

### B1. Alias como chave (bloqueante)

`mappingValues` compara `n.Content[i].Value == key`. Num nó de alias, `Value` é o nome da âncora, e não o texto da chave. O
alias só é resolvido nos valores.

Entrada (substituindo um passo real de `deploy-docs.yml`):

```yaml
      - name: &k uses
        run: "true"
      - *k : actions/setup-node@main
```

Medido no clone:

- `go test ./internal/generators/ -run TestActionPins_RepositoryWorkflowsAreCoupled` sai com rc=0.
- `actionlint` sai com rc=0 sobre o mesmo arquivo. No controle `*k : noatsign` ele acusa `specifying action "noatsign" in
  invalid format`, ou seja, ele lê a chave como `uses`.
- O mesmo vale com a âncora em `env:` e o alias no lugar de `steps` ou de `jobs`.
- Meu verificador reprova os três.

Base para o GitHub executar: o changelog de 2025-09-18 anuncia âncoras e aliases, e o `YamlObjectReader` do runner resolve
o alias antes de ler a chave (`MoveNext` faz o replay quando `AllowAnchors` está ligado). O valor dessa opção no serviço
hospedado não é público.

Adversário: quem abre um PR e conta com o gate para que o revisor não precise conferir os `uses:`. A grafia `*k :` chama
atenção num diff, e a exploração exige intenção; a severidade é alta porque o controle existe para esse caso e responde
verde.

Correção medida:

```go
if resolveAlias(n.Content[i]).Value == key {
```

Acrescentar os casos alias em chave de `uses`, `steps` e `jobs` a `TestActionPins_CheckerRejects`.

### B2. `docker://` por tag (bloqueante)

`scanActionUses` pula todo valor que começa com `docker://`, e o caso `local and docker are not external` fixa isso com
`docker://alpine:3`. `- uses: docker://alpine:latest` num workflow do repositório sai rc=0. É código de terceiro, por
referência mutável. Nem a ADR nem a REQ declaram essa isenção. Hoje não há nenhuma ocorrência.

Correção medida: isentar só `^docker://[^@]+@sha256:[0-9a-f]{64}$` e trocar o controle positivo para a forma com digest.
Se o arquiteto preferir aceitar o `docker://` por tag, isso precisa entrar na ADR como resíduo declarado.

### B3. U+2028 e comentário falso (bloqueante pela letra do AC4)

O parser YAML conta U+2028, U+2029, U+0085 e CR isolado como quebra de linha. O teste divide o conteúdo só em `\n`. Com
dois U+2028 num comentário no topo, `v.Line` aponta duas linhas abaixo do `uses:` real:

```yaml
# a<U+2028><U+2028>
jobs:
  j:
    steps:
      - uses: actions/checkout@3d3c…90b1 # v6.0.0
        env:
          uses: actions/checkout@3d3c…90b1 # v7.0.1
```

O teste fica verde com o comentário real divergindo da tabela. Sem os U+2028, o mesmo arquivo fica vermelho. O SHA
executado continua o correto, por isso a severidade é baixa. A entrada exige intenção.

Critério usado para bloquear B3 e não N3, que também é uma evasão construída de um AC: nenhum outro controle pega B3,
enquanto o teste Go com parser YAML pega as grafias de N3.

Correção medida: tornar violação qualquer conteúdo que, depois de normalizar CRLF, ainda contenha `\r`, U+0085, U+2028 ou
U+2029.

### N1. Composite actions locais

`uses: ./.github/actions/x` é pulado, e `loadWorkflows` não lê `.github/actions/`. Um `action.yml` local com
`uses: a/b@v1` sai rc=0. Não existe esse diretório hoje, e o AC3 fala só de workflows. O AC4 diz "um `uses:` externo deste
repositório", o que o arquiteto pode ler como mais amplo. Correção: carregar também `.github/actions/**/action.y*ml` e
varrer `runs.steps[*].uses`, ou reprovar `./` que não aponte para `./.github/workflows/`. O `dependabot.yml` com
`directory: "/"` também precisaria ser revisto se composite actions surgirem (não medido).

Variante fora do escopo: `actions/checkout` de outro repositório com `ref: main`, seguido de `uses: ./tp`, também passa. É
da mesma classe de um `run:` que baixa código.

### N2. Consumidor com `trackfw-gate.yml` e `trackfw-validate.yml`

Medido com o binário da branch, partindo de `@v7` nos dois: o `update` regrava o `validate`, imprime
`trackfw-gate.yml will not be written (ADR-2026-09-29 D2)` e, na linha seguinte, `✓ CI workflow updated`. O gate continua
em `actions/checkout@v7`. O `doctor` acusa `scaffold-divergent` com `remedy: trackfw update`, que não altera o arquivo.

O comportamento vem da ADR-2026-09-29 e não foi introduzido aqui. A consequência escrita no adendo de 2026-12-30 ("O
`trackfw update` corrige isso") não vale nesse caso. Sugestão: dizer na nota de release que quem tem os dois arquivos deve
remover um deles ou editar o gate à mão. Este repositório tem os dois; o teste `ManagedWorkflowsEqualProducerTemplate`
cobre a igualdade aqui.

### N3. Script de paridade

Função extraída e executada em `/bin/bash` 3.2.57, sempre com uma ocorrência boa na primeira linha. Passam (deveriam
reprovar): `uses: "actions/checkout@v7"`, com aspas simples, com dois espaços, `uses : …`, `Actions/Checkout@v7`,
`uses: >-` em bloco, e as linhas `- {uses: actions/checkout@v7} # uses: actions/checkout@<sha> # v7.0.1` e
`uses: actions/checkout@main # was uses: actions/checkout@<sha> # v7.0.1`. Esta última passa também sozinha, sem linha
boa antes. Falso positivo:
`run: echo uses: actions/checkout@x` reprova.

A volta para tag simples e a major inferior reprovam, como o AC6 pede. O script só olha os templates gerados, onde o teste
Go com parser YAML cobre as grafias acima. É uma segunda camada mais fraca, não um furo aberto. Se for endurecer, ancorar a
expressão estrita no início da linha e contar toda linha com chave `uses`.

### N4. Extensão em maiúsculas

`.github/workflows/zz.YML` com tag sai rc=0; `zz.yaml` reprova. Não medi se o GitHub executa `.YML`. Correção barata:
listar o diretório e comparar a extensão sem diferenciar maiúsculas. Subdiretório de `workflows/` também não é lido, mas o
GitHub o ignora.

### N5. Rejeições sem risco

Todas com SHA correto e rc≠0: comentário `# v1.2` ou tag sem `v`; texto depois da versão (`# v1.0.0 (pinned)`);
`- {uses: …} # v1.0.0`; `uses: >- # v1.0.0` em bloco; `uses: &a …` com âncora na mesma linha. Nenhuma ocorre hoje. A
primeira é a que pode aparecer: uma action nova que só publique `v1` ou `v1.2` deixaria o PR vermelho. `#v1.0.0` sem espaço
é aceito, o que é cosmético.

## O que tentei e não furou

Ficaram vermelhos: tag e branch em forma plana, entre aspas, em fluxo, em bloco, com `!!str`, com `? uses`, com
`uses :`, com escape `\u0040`, vinda de alias de valor, passo inteiro por alias, chave `uses` duplicada nas duas ordens,
`steps` duplicado, reusable workflow por job, subpath, `Actions/Checkout` com outro SHA, hex maiúsculo, SHA curto,
expressão `${{ }}`, CRLF, CR isolado com tag, merge key em job e em step.

Ficaram verdes e não são furo:

- Merge key na raiz ou em `jobs:`. O GitHub não suporta merge keys (fontes de terceiros e o código do runner, que trata
  `<<` como chave literal: desconhecida na raiz e id de job inválido sob `jobs:`). O `actionlint` também rejeitou os dois
  vetores, mas pelas mensagens de chave `x` inesperada e de `jobs` ausente, não por causa do `<<`.
- Multi-documento. O runner exige `DocumentEnd` seguido de `StreamEnd`, o que rejeita o segundo documento. O `actionlint`
  o aceita, então a base é só o código do runner.
- `container:`, `services:` e `image:` não aparecem em nenhum workflow. Também executam imagem de terceiro por tag, mas
  não são `uses:` e ficam fora da superfície da REQ; é isso que separa o caso de B2.
- `Jobs:`/`Steps:`/`Uses:` em maiúsculas. O `actionlint` rejeita, e o schema do runner usa comparação ordinal.
- `uses` dentro de `run:`, de `env:`, de `with:` e de comentário.

Ficaram verdes e são limite do desenho (ver resíduo): SHA arbitrário de 40 hex numa action fora da tabela, inclusive com o
mesmo comentário do pypa.

## Autenticidade dos 10 SHAs

Medido por `gh api`: a tag do comentário resolve para o SHA, e `compare/<sha>...<branch>` devolve `ahead` ou `identical`.

| Action | Tag | Alcançável de | Assinatura verificada |
|---|---|---|---|
| actions/checkout | v7.0.1 | main | sim |
| actions/setup-go | v7.1.0 | main | sim |
| actions/setup-node | v7.2.0 | main | sim |
| actions/setup-python | v7.1.0 | main | sim |
| actions/upload-artifact | v4.6.2 | main | sim |
| actions/download-artifact | v4.3.0 | main | sim |
| actions/upload-pages-artifact | v5.0.1 | main | sim |
| actions/deploy-pages | v5.0.1 | main | sim |
| goreleaser/goreleaser-action | v7.3.0 | master | sim |
| pypa/gh-action-pypi-publish | v1.14.3 (tag anotada) | release/v1 (ponta), release/v1.14, unstable/v1 | sim |

Nenhum imposter commit. O pypa monta a imagem `ghcr.io/pypa/gh-action-pypi-publish:<sha>`; ela existe (HTTP 200, mesmo
digest de `release-v1`), então a publicação não quebra por causa do pin por SHA. O job em si não foi executado.

## Dependabot

- `package-ecosystem: github-actions` com `directory: "/"` cobre `.github/workflows/`. Não há composite actions locais.
- PR que mexe em checkout ou setup-go (simulado no clone): vermelho, em `RepositoryWorkflowsAreCoupled` e
  `ManagedWorkflowsEqualProducerTemplate`.
- PR que mexe em outra action (setup-node simulado): **verde** no teste. Nada confere o SHA contra o comentário.
- `release.yml`, `deploy-docs.yml` e os `windows-*` não rodam em PR. Um bump neles entra sem execução e roda primeiro com
  os tokens de escrita. O revisor humano é o único controle.
- Permissões: nenhum workflow usa `pull_request_target`. `quality.yml` declara `contents: read`; o padrão do repositório é
  `read` (medido), então `trackfw-gate.yml` e `trackfw-validate.yml`, sem bloco `permissions`, também leem.
  `check-annotations.yml` roda por `workflow_run` com permissões só de leitura e checkout sem `ref`. A restrição de
  secrets em PR do Dependabot vem da documentação, não de medição.
- Comentário `# vX.Y.Z`: o `dependabot-core` tem um `VersionCommenter` no atualizador de GitHub Actions, o que indica que
  ele reescreve o comentário. Não medi o comportamento. Se não reescrevesse, o comentário ficaria velho nas 8 actions fora
  da tabela sem nada acusar.
- `pr-closing-keyword`: pelo cabeçalho do script, ele só reprova afirmação de fechamento em português ou corpo vazio,
  então um corpo em inglês do Dependabot deve passar. Não executei o caso.
- Sugestão: `cooldown` no `dependabot.yml`, para não propor uma release recém-publicada.

## Consumidor (binário da branch, HOME isolado)

| Partida | Só `gate` | Só `validate` | Os dois |
|---|---|---|---|
| `@v7` | SHA da tabela | SHA da tabela | `validate` atualizado, `gate` fica em `@v7` (N2) |
| SHA mais novo (`# v7.9.0`) | rebaixado para v7.0.1 | rebaixado para v7.0.1 | `gate` preservado, `validate` em v7.0.1 |
| CRLF com `@v7` | SHA da tabela, LF | SHA da tabela, LF | `gate` intocado |
| CRLF já atual | regravado em LF | regravado em LF | `gate` intocado |

O rebaixamento é o D4 da ADR. Vale avisar na nota de release: um Dependabot do consumidor que suba o pin num arquivo
gerenciado será desfeito pelo `update` seguinte.

## Resíduo que convém declarar na REQ ou na ADR

- O teste confere forma e coerência, não autenticidade. SHA de fork, SHA que não corresponde ao comentário, ou uma branch
  com nome de 40 hex passam em action fora da tabela.
- `release.yml:93`: o goreleaser-action está fixado, mas baixa `version: latest` num job com `GITHUB_TOKEN` e
  `HOMEBREW_TAP_GITHUB_TOKEN`. Mover a release do GoReleaser a montante muda o que roda no release. É o maior resíduo
  frente ao objetivo declarado.
- O pypa executa uma imagem por tag de registry (nomeada pelo SHA). Tag de container é mutável. Esse job publica no PyPI.
- `pip install` sem versão fixa em vários passos, inclusive no release.
- O template de consumidor baixa `releases/download/v${TRACKFW_VERSION}/install.sh` e o passa ao `sh`. A release mais
  recente (v11.9.3) tem `immutable: false` (medido), então o asset pode ser substituído.
- `actions/upload-pages-artifact` é composite, e a action interna dele está fixada por SHA. As demais, exceto o pypa, são
  `node20`/`node24`.
- `sha_pinning_required` está `false` no repositório (medido). Ligá-lo faria o próprio GitHub recusar referência mutável em
  execução e cobriria B1 e N1 por fora do teste. O efeito sobre o trampolim `./` do pypa não foi medido; testar antes.

## Não medido

- Nada foi executado no GitHub.
- Não rodei `scripts/check-ci-workflow-pin-parity.sh` inteiro (ele grava um arquivo na árvore); só a função
  `check_pinned_action`. Não rodei `make quality`, `make parity*`, `go test ./...` nem o `doctor` deste repositório
  (AC7).
- GitLab, AC2 e AC5 além do descrito ficaram fora.

## Registro

Um `rm -r` sobre o meu clone no scratchpad foi negado pelo guard `GUARDRAIL[fs]`. O comando inteiro não rodou. Refiz sem
remoção recursiva (`rm` de arquivo e `rmdir`).

## Anexo: diff medido das três correções

Aplicado só no clone. `go test ./internal/generators/ -run TestActionPins_` rc=0, sem `--- FAIL`; os vetores de B1, B2 e
B3 passaram a gerar violação. Os casos novos de `TestActionPins_CheckerRejects` para B1 e B3 não estão no diff.

```diff
@@ -39,7 +39,7 @@
 	}
 	var out []*yaml.Node
 	for i := 0; i+1 < len(n.Content); i += 2 {
-		if n.Content[i].Value == key {
+		if resolveAlias(n.Content[i]).Value == key {
 			out = append(out, resolveAlias(n.Content[i+1]))
 		}
 	}
@@ -55,6 +55,9 @@
 func scanActionUses(name, content string) (uses []actionUse, violations []string) {
 	content = strings.ReplaceAll(content, "\r\n", "\n")
 	lines := strings.Split(content, "\n")
+	if strings.ContainsAny(content, "\r\u0085\u2028\u2029") {
+		return nil, []string{name + ": unsupported line break character"}
+	}
 
 	var doc yaml.Node
 	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
@@ -92,7 +95,7 @@
 
 	for _, v := range values {
 		value := v.Value
-		if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "docker://") {
+		if strings.HasPrefix(value, "./") || regexp.MustCompile(`^docker://[^@]+@sha256:[0-9a-f]{64}$`).MatchString(value) {
 			continue
 		}
 		where := fmt.Sprintf("%s:%d", name, v.Line)
@@ -225,7 +228,7 @@
 		{"clean CRLF", strings.ReplaceAll(steps(base), "\n", "\r\n"), ""},
 		{"clean quoted", steps(`- uses: "actions/checkout@` + strings.Repeat("a", 40) + `" # v7.0.1`), ""},
 		{"clean key without hyphen", steps("- name: x", "  uses: "+good), ""},
-		{"local and docker are not external", steps(base, "- uses: ./.github/actions/x", "- uses: docker://alpine:3"), ""},
+		{"local and docker are not external", steps(base, "- uses: ./.github/actions/x", "- uses: docker://alpine@sha256:"+strings.Repeat("d", 64)), ""},
 		{"run block and comments are not uses", steps(base, "# uses: a/b@v1", "- run: |", "    uses: a/b@v1"), ""},
 		{"alias of a pinned step", steps("- &s", "  uses: "+good, "- *s"), ""},
 
```

## Revalidação (ML-2D)

Data: 2026-12-30. Revisor: Hades. Alvo: HEAD `030c9004`. Base de comparação dos binários: `d3a9deba`.

### Veredito

**Reprova, por um item: R1.** As entradas originais de B1, B2, B3, N1, N2 e N4 estão fechadas, e não houve regressão no
corpus. O mecanismo do B3 sobrevive por outro caminho: um workflow em UTF-16 com comentário de versão divergente da tabela
deixa o teste verde, o que viola o terceiro item do AC4. O SHA executado continua o correto, e não achei referência mutável
que rode com o teste verde. A correção são três linhas, já medidas. R2 a R5 são baixos e não bloqueantes.

### Método

Corpus do ML-2A reusado (52 entradas), mais as entradas originais injetadas em `deploy-docs.yml` de um clone, com
`actionlint` como controle, e 50 vetores novos. Tudo no scratchpad.

### Vetores originais

| Item | Entrada | Saída | Veredito |
|---|---|---|---|
| B1 | âncora em `name:`, alias como chave `uses` | vermelho, `setup-node@main` não fixado (`actionlint` limpo) | fechado |
| B1 | o mesmo com `noatsign` (controle) | vermelho; `actionlint` também acusa | fechado |
| B1 | âncora em `env:`, alias como chave `uses` | vermelho | fechado |
| B1 | alias como chave `steps` | vermelho | fechado |
| B1 | alias como chave `jobs`, com passo `@main` | vermelho | fechado |
| B2 | `- uses: docker://alpine:latest` | vermelho, exige digest | fechado |
| B2 | `docker://alpine@sha256:<64 hex>` (contra-braço) | verde | correto |
| B3 | dois U+2028 no topo e comentário real `v6.0.0` | vermelho, quebra de linha não suportada | vetor original fechado; o mecanismo sobrevive (R1) |
| B3 | o mesmo sem U+2028 (controle) | vermelho, comentário diverge | correto |
| N1 | `- uses: ./.github/actions/x` | vermelho | fechado |
| N1 | checkout de outro repositório em `tp`, depois `uses: ./tp` | vermelho no `./tp` | fechado |
| N4 | `zz.YML`, `zz.Yaml`, `zz.yaml` com `a/b@v1` | os três vermelhos | fechado |
| N2 | tabela de consumidor, 4 partidas × 3 colunas, `ci: github-actions` | 12 de 12 no SHA da tabela, LF, igual ao template; `doctor` com 0 `scaffold-divergent` | fechado |
| N2 | os dois em `@v7`, `update --targets ci-workflow` | os dois no SHA | fechado |
| N2 | sem `ci:`, `ci: none` e `ci: gitlab-ci`, gate em `@v7` | gate fica em `@v7`; `doctor` não o compara nem manda rodar `update` | limite declarado na ADR-2026-09-29 (ver R4) |

### Corpus: regressão

Nenhum vetor passou de vermelho para verde. Mudaram de verde para vermelho: `docker://` por tag, composite local, os três de
alias como chave. O de CR isolado e o de U+2028 seguem vermelhos com outra mensagem. Os 86 `uses:` reais passam no meu
verificador independente. Seguem verdes, pelos motivos já registrados: merge key na raiz e em `jobs:`, multi-documento,
`#v1.0.0` sem espaço. As rejeições N5 continuam.

### Superfície nova

| Alvo | Entradas | Resultado |
|---|---|---|
| `isLocalReusableWorkflow` | `@ref`, subdiretório, `..` para fora, `\`, `.GitHub`, `./`, sem `./`, `$/…@main`, passo com `./.github/workflows/x.yml` | vermelhos; `x.yml`, `x.YML` e `..` que volta a `workflows/` passam, e o arquivo é lido |
| `digestPinnedImage` | nome vazio, 65 hex, `\n` final, `Docker://`, `tag@sha256` | corretos; espaço no valor passa (R2) |
| Alias, âncora, merge | âncora na chave e alias depois, alias em `uses` de job, alias para `<<` em passo e job, âncora redefinida, `steps:` e job por alias | todos vermelhos |
| Chave complexa ou com tag | `? [uses]`, `!!binary`, `!foo`, `!!int`, U+00A0 e BOM antes de `uses` | os que o `actionlint` lê como `uses` ficam vermelhos, e `? jobs` com `@main` também; nos verdes ele diz que o passo não tem `uses` |
| Quebras de linha | o `yaml.v3` conta CR, LF, U+0085, U+2028 e U+2029, e a lista cobre todas | BOM UTF-8 não desloca linha; BOM UTF-16 sim (R1) |

### `PIN(...)` nos templates

Em cada um dos 6 sítios de `actionRef` troquei a chamada, por `go test -overlay`, por `PIN(...)` literal, por `@v7` e por
nome sem referência: 18 mutações, mais `PIN` só na variante `manual` de cada builder. As 20 reprovam em
`TestActionPins_GeneratedTemplatesUsePinnedForm` e `TestActionPins_TemplatesFollowTheTable`. Os goldens e os hashes não
distinguem o literal do pin, mas não são a única guarda. O `PIN` literal não passa no pacote.

Uma variante a mais, `PIN` só quando `ciTrigger == ""` (ramo que não existe no código, inserido pela mutação), passa em
`-run TestActionPins_` e reprova no pacote inteiro nos dois builders, pelos testes de `update` e de `doctor`. No total são 22
mutações e nenhuma sobrevive ao pacote.

### `generateGitHubActionsWorkflow`: sistema de arquivos

Binários de `d3a9deba` e `030c9004`, HOME isolado (0 arquivos escritos nele nos dois).

| Gate | Com `validate.yml` (antes → agora) | Sem `validate.yml` (igual nos dois) |
|---|---|---|
| symlink para fora ou pendurado | gate pulado; `validate` agora atualizado; nada fora | recusado, nada fora |
| diretório | gate pulado; `validate` atualizado | erro `is a directory`, resto do `update` segue |
| FIFO | `update` pula o gate, sem travar | **trava** (preexistente) |
| sem permissão de escrita | antes pulado; agora aviso `permission denied`, rc=0, resto segue | aviso, rc=0 |
| hardlink para fora | **antes intocado; agora o arquivo de fora é reescrito** (R3) | reescrito (preexistente) |
| `.github` symlink num subdiretório usado como cwd | — | recusado, nada fora |

Com FIFO no gate e `validate.yml` presente, o `update --targets ci-workflow` e o `doctor` travam nos dois binários.
Preexistente, e git não versiona FIFO.

### Achados novos

| # | Severidade | Bloqueante | Achado e correção |
|---|---|---|---|
| R1 | Baixa | **sim** (AC4, 3º item) | Workflow em UTF-16 com BOM e comentário real `v6.0.0` deixa `-run TestActionPins_` **verde**. O parser decodifica, o teste divide os bytes crus, e caracteres escolhidos formam as linhas ASCII esperadas. |
| R2 | Baixa | não | `digestPinnedImage` aceita `docker://alpine:latest x@sha256:<64>` e `docker://evil:latest --platform=@sha256:<64>`. |
| R3 | Baixa | não | Com os dois workflows, o `update` passou a escrever através de hardlink no gate. |
| R4 | Baixa | não | Sem `ci: github-actions`, o remédio de duplicação manda remover o `validate.yml`, que é o único atualizado, e manter o gate que o `update` não toca. |
| R5 | Baixa | não | Gate symlink com `validate.yml` presente: o `doctor` manda `trackfw update`, que pula o symlink. Preexistente. |

**R1.** É a mesma causa do B3: a linha que o teste lê não é a linha que o parser informa. Bloqueia pela mesma regra que
bloqueou o B3. Medido no clone com um `.github/workflows/zz.YML` novo, em UTF-16LE: `-run TestActionPins_` sai com rc=0, e o
`scripts/check-workflow-yaml.py` também (`10 passed, 0 failed`), porque o glob dele só lê `.yml` e `.yaml` em minúsculas. Num
arquivo `.yml`, o script sai com rc=1 ao decodificar, e o git mostra `Binary files differ`; isso reduz o risco, mas não faz o
teste Go do AC4 reprovar. Não medi se o GitHub aceita workflow em UTF-16 ou com extensão `.YML`.

Correção em `scanActionUses`, antes do `ReplaceAll`, com `import "unicode/utf8"`. Levar para
`TestActionPins_CheckerRejects` os cinco vetores UTF-16 (limpo, tag, U+2028, e os dois de linhas forjadas, LE e BE):

```go
if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
	return nil, []string{name + ": not UTF-8 text"}
}
```

**R2.** O `actionlint` aceita as duas formas. Pela leitura, o `docker pull` falharia com os argumentos extras, mas não medi.
Correção: `^docker://[^@\s]+@sha256:[0-9a-f]{64}$`.

R1 e R2 medidos no clone: os cinco vetores UTF-16 e os dois de `docker://` ficam vermelhos, o resto do corpus não muda e
`-run TestActionPins_` passa. O R2 cabe no mesmo corretivo: é a mesma função, e a ADR diz que `docker://` só fica isento com
digest.

**R3.** O git não transporta hardlink, então um repositório hostil não monta o caso; é preciso um link criado na máquina.
Correção: escrever num temporário no mesmo diretório e fazer `rename` ou recusar `nlink > 1`. O mesmo vale para o `validate.yml`: com ele em
hardlink, o arquivo de fora é reescrito pelos dois binários (medido, preexistente).

**R4.** Correção: condicionar o texto do remédio a `ci: github-actions`; nos outros casos, dizer que o gate não é gerenciado.

**R5.** Correção: no `doctor`, não imprimir `remedy: trackfw update` quando o `Lstat` mostrar que o destino não é regular.

N3 e N5 não mudaram de severidade.

### Não medido

- Nada rodou no GitHub: leitura de UTF-16, `docker://` com espaço e `.YML` ficam sem medição.
- Se o job `parity-other-gates`, que roda o `check-workflow-yaml.py`, é check obrigatório para merge.
- `make quality`, `make parity*`, `go test ./...` e os gates de script, fora o `check-workflow-yaml.py`.
- Windows (junção, hardlink NTFS) e o `doctor` deste repositório (AC7).
- As 20 primeiras mutações de `PIN` rodaram com `-run TestActionPins_`, o que basta para provar que o pacote reprova.

## ML-3B: red team das dependências Python do release (2026-12-31)

Alvo: commit `74a08d6e`. **Veredito: REPROVADO, com um bloqueante (D1).** Nos `run:` do `release.yml` o teste pega as
grafias plausíveis de `pip install`. Ele não lê os scripts que o `release.yml` chama: um `pip install` sem hash acrescentado
num deles, num PR comum, passa verde. Hoje nenhum script instala nada, então a lacuna é do gate, não uma instalação viva.

**Critério:** uso a definição de bloqueante do handoff (referência mutável que alguém escreveria por engano ou num PR comum e
passa verde), restrita a dependências Python, que são o objeto deste red team, no `release.yml` e nos scripts que ele chama.
Pela letra do AC11 ("um `pip install` do `release.yml`"), D1 seria não bloqueante; adotei o critério do handoff.

### Método

- Controle: `go test -run TestReleasePythonDeps_ ./internal/generators/ -count=1` verde.
- 72 workflows-vetor e 15 arquivos de requisitos passados às funções reais (`go test -overlay`, teste só no scratchpad).
- Oráculo independente: os `run:` dos vetores executados em `bash -eo pipefail` com `pip`, `python`, `uv`, `npm`, `curl` e
  outros substituídos por registradores. Ele responde "houve instalação sem hash?", sem usar o tokenizador do teste. Vetores
  com `shell:`, `uses:`, `container:` ou `${{ }}` ficaram fora do oráculo (avaliados por leitura).
- pip 26.2.2 real, Python 3.12, `--no-index` com a wheel `packaging-26.4` baixada. O sha256 confere com o do arquivo.

### 1. Código de terceiro sem versão ou hash fixo no release

`pip install` (`release.yml:306` e `:412`) está fixado. Não há `pip`, `npx`, `go run x@v` nem `curl | sh` nos scripts chamados,
incluído o `lib-crlf-normalize.sh`. A única ocorrência de `pip install` neles é texto de erro (`build_wheel.py:63,67`).
O `curl` de `check-channels-content.sh:146,160` e o `npm pack` de `:171` baixam os artefatos do próprio trackfw para inspeção
(`zipfile`/`tarfile`), sem executá-los. O `npm/package.json` não tem script de ciclo de vida, e o `go.mod` pede `1.25.2` exato.

O que continua flutuando:

| Onde em `release.yml` | O que flutua | Classe |
|---|---|---|
| `:93` | GoReleaser `version: latest` | #724, não reanalisado |
| `:369` | imagem do `gh-action-pypi-publish` | resíduo aceito |
| `:153`, `:233` | `node-version: '20'` (último 20.x) e o npm que vem nele, que roda com `NODE_AUTH_TOKEN` (`:212`, `:269`) | resíduo de toolchain |
| `:294`, `:408` | `python-version: '3.12'` e o pip que vem nele, que é quem confere o hash | resíduo de toolchain |
| `:33`, `:59`, `:119`, `:224`, `:285`, `:397` | `runs-on: ubuntu-latest`, com `bash`, `curl` e `gh` (`:423`) da imagem | resíduo de plataforma |

### 2. Achados

| # | Severidade | Vetor | Medido | Menor correção |
|---|---|---|---|---|
| D1 | **Bloqueante** (scripts) | `pip install build` num script chamado pelo workflow (`bash scripts/x.sh`), num alvo `make`, numa action local (`uses: ./.github/actions/x`) ou num workflow reutilizável (`uses: ./…yml` no job) | teste verde nos quatro; o oráculo registrou `pip install build` sem hash em script e `make` (os dois `uses:` avaliados por leitura: o teste só lê `jobs.*.steps[*].run`) | no teste, ler os scripts que o `release.yml` cita, os que eles carregam com `.`/`source` e o `Makefile` (`make test`), e reprovar linha não comentada com `pip…install`, com exceção nomeada para as duas mensagens de `build_wheel.py:63,67`; reprovar também `uses: ./` no `release.yml` (não há nenhum hoje) |
| D2 | Não bloqueante | outros instaladores: `uvx`, `uv tool run`, `poetry`, `pdm`, `hatch`, `conda`, `python -m easy_install`, `python setup.py install`, `gem`, `npx`, `npm install -g npm@latest`, `go install …@latest`, `curl \| sh`, `docker run …:latest` | teste verde em todos; oráculo: sem hash em todos | se o KG quiser o mesmo mecanismo fechado para todo o release, lista fechada de comandos proibidos; no mínimo, o `cli-parity.md` dizer que só `pip` é verificado |
| D3 | Não bloqueante | o `package-smoke` só prova o hash se `packaging` não estiver instalado no runner | com `packaging==26.4` já instalado e hash trocado no arquivo: `Requirement already satisfied`, rc=0; em instalação limpa: `DO NOT MATCH THE HASHES`, rc=1 | acrescentar `--force-reinstall` aos três passos e às opções aceitas pelo checker. Medido com `packaging` já instalado e hash trocado: rc=1, `DO NOT MATCH THE HASHES`. O mesmo vale para `release.yml:306` e `:412` |
| D4 | Não bloqueante (falso positivo) | legítimos reprovados: `2>&1`, `> /dev/null`, `if python -m pip install …; then`, `--no-deps`, `--no-cache-dir`, `--disable-pip-version-check`, `-r ./.github/…`, `-r "$GITHUB_WORKSPACE/…"`, `venv/bin/python -m pip`, `PIP_…=1` antes do comando, `pip --version`, `ensurepip`, `echo` com "pip", "pipeline" ou `${PIPESTATUS[@]}` | todos reprovam; o oráculo não registrou instalação sem hash em nenhum | nenhuma obrigatória: é o desenho fechado. `PIPESTATUS`/`pipeline` se resolvem casando `pip` como palavra, à custa de mais superfície |
| R1 | Resíduo | arquivo de requisitos: `# c` + byte `0x1C`, `0x1D` ou `0x1E` + `build` | o checker vê um comentário (lista vazia); o pip vê o requisito `build` (`No matching distribution found for build`) | aceitar só ASCII imprimível, `\n` e `\t` |
| R2 | Resíduo | arquivo de requisitos com `# -*- coding: utf-7 -*-` e `+AAo-build` | checker vazio; o pip decodifica pelo cookie (PEP 263) e vê `build` | reprovar `coding[:=]` no arquivo |
| R3 | Resíduo | `` echo `date`#; pip install build `` ou `echo $(date)#; pip install build` numa linha de `run:` | teste verde nos dois; no bash o `#` continua a palavra e o `pip install` executou (oráculo). Em `(true)#;` o bash trata como comentário, igual ao teste | só abrir comentário quando o `#` estiver no início ou depois de espaço, `\n`, `;`, `&` ou `\|` |
| R4 | Resíduo | `shell: python` ou `shell:` customizado, nome montado (`'p'+'ip'`), `run: ${{ matrix.cmd }}`, `$GITHUB_PATH`/`PYTHONPATH` sombreando `python` | teste verde | nenhuma |

A correção de R3 faz `(true)#; …` passar a ser reprovado, um falso positivo novo e inofensivo. R1 a R3 exigem editar de propósito o arquivo ou o workflow. As correções de R1, R2 e R3 foram medidas numa cópia: os vetores
passam a reprovar e os testes `TestReleasePythonDeps_*` existentes continuam verdes.

**Por que D2 não bloqueia:** pelo mesmo critério, os instaladores Python que o teste não vê (`uvx`, `poetry`, `pdm`,
`hatch`, `conda`) não existem no release e exigiriam acrescentar também a ferramenta (`pipx` é reprovado); `setup.py` e
`easy_install` não têm o que instalar neste repositório. `npm`, `npx`, `go` e `curl` não são dependências Python: ficam como
lacuna do mesmo mecanismo da #720, para o KG decidir o escopo.

### `env:`, `working-directory`, `$GITHUB_ENV`, `shell:` e `ensurepip`

- `env:` com `PIP_*` em workflow, job ou step: o teste **não lê** (verde). Não vira instalação sem hash, porque
  `--require-hashes` está na linha de comando. Medido: `PIP_REQUIREMENT=extra.txt` sem hash faz o comando falhar (rc=1), também
  com `PIP_REQUIRE_HASHES=0`; `PIP_NO_BINARY=:all:` e `PIP_ONLY_BINARY=:none:` não mudaram o resultado.
- `working-directory` (step ou `defaults` do job) e `cd` antes do comando: verde. O `-r` relativo passa a ler outro arquivo, que
  o checker não vê. O pip ainda exige hash, então não é referência mutável; é um arquivo fora do teste e do Dependabot.
- `$GITHUB_ENV` e `export` com `PIP_*`: reprovados, porque a palavra contém "pip". Com `PYTHONPATH` ou `$GITHUB_PATH`: verdes (R4).
- `shell: pwsh` com continuação por crase: reprovado. `shell: python` e customizado: R4.
- `python -m ensurepip`: reprovado. Instala só o pip embutido no interpretador.

### 3. Arquivo de requisitos contra o pip

Divergências que o checker aceita: só R1 e R2. Marcador de ambiente, NBSP, BOM, variável `${…}` no nome, hash colado em `#` e
espaço depois da `\` são reprovados. Continuação em comentário no fim da linha: o checker e o pip descartam o mesmo trecho.

### 4. O que o `package-smoke` prova

Roda em todo `pull_request`, sem filtro de caminho, e está em `.github/required-status-checks.txt`. Instala o mesmo arquivo em
Python 3.12 e depois o `build_wheel.py`, que falha sem `packaging` (sem fallback), roda em seguida. A wheel gerada não tem
`Requires-Dist`, então o `pip install "$WHEEL"` de `smoke-integration-packages.sh:152` não puxa nada do índice. A afirmação do
`cli-parity.md` ("exercita o arquivo no próprio PR") vale, com a condição de D3. Ele não exercita o `verify-pypi-channel.py` nem
o `check-channels-content.sh --published`, que também usam `packaging` e têm fallback sem ele.

**Dependabot:** o fetcher do `dependabot-core` (`main`, lido em 2026-12-31) aceita qualquer `.txt` do diretório cujas linhas
casem com `VALID_REQ_TXT_REQUIREMENT`. Executei essa expressão sobre o `release.txt` com Ruby 2.6: casa, e extrai nome, versão
e hash.

### Não medido

- Nada rodou no GitHub Actions: nem `release.yml`, nem `package-smoke`, nem um PR do Dependabot.
- Se o Python 3.12 do `setup-python` já traz `packaging` (condição de D3).
- Se `python` (que instala) e `python3` (que roda os scripts) são o mesmo interpretador no runner. Se não forem, o
  `verify-pypi-channel.py` cai no fallback sem `packaging` e o hash conferido não é o do pacote usado.
- A correção proposta para D1 não foi implementada; as de R1 a R3 só foram aplicadas numa cópia.
- pip da versão que o runner usa, se diferente da 26.2.2; Linux (medi em macOS).
- Branch protection real: li só o arquivo de required checks.
- Cache do `setup-go` no job `release` e permissão `id-token: write` no nível do workflow: fora deste escopo.
