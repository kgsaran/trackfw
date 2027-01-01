# Wave 0 — Modelo de ameaças: GoReleaser em versão exata, release simulado e aviso

> Data: 2027-01-01 · Autor: hades-tf · ML-0A do roadmap `ROADMAP-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md`
> Issue #724 · ADR D1–D5 · Nenhuma linha de implementação escrita.

Veredito: a ADR se sustenta e a Wave 1 pode começar, desde que o contrato da seção 5 entre nos MLs. Não há discordância
de desenho. Há dois furos que a redação atual deixa abertos (escape por BOM no `.tool-versions` e supressão do aviso por
issue de terceiro) e um limite do release simulado que a ADR não declara (`extra_files`).

## 1. Enumeração fechada

Comando base: `git grep -n -i goreleaser` sobre `internal scripts npm pypi Makefile Formula *.md`, excluindo REQ,
roadmaps, ADRs, `docs/seguranca`, vault, contexto de agentes, memória, `testdata` e `CHANGELOG.md`; mais leitura de
`.github/`.

### 1.1 Escolhe, baixa ou executa o GoReleaser

| Sítio | Evidência |
|---|---|
| Único passo com a action | `.github/workflows/release.yml:91-97` (`version: latest` na linha 93; `GITHUB_TOKEN` e `HOMEBREW_TAP_GITHUB_TOKEN` no `env`) |
| Quem atualiza o SHA da action | `.github/dependabot.yml`, ecossistema `github-actions` |

Não há outra execução: nenhum `run:`, script ou alvo do `Makefile` chama `goreleaser`, `go run`/`go install` do módulo,
`goreleaser.com` nem imagem `docker://`. Os templates gerados para usuários (`internal/generators`) não citam o
GoReleaser, e `goreleaser-action` não está em `internal/generators/action_pins.go`.

### 1.2 Consome a saída (quebra se o pacote mudar de forma)

- `release.yml:102-108`: sobe `dist/*.tar.gz` como `goreleaser-dist`.
- `release.yml:156-180`: npm, por nome `trackfw_<versão>_<os>_<arch>.tar.gz` e binário na raiz do pacote.
- `release.yml:296-330`: PyPI, mesma convenção (`tar xzf ... "$binary"`).
- `scripts/install.sh:181,217,262` e `scripts/install.ps1:113`: nome dos pacotes e `checksums.txt` publicados.

### 1.3 Afirma ou governa a forma da configuração

- `.goreleaser.yaml` (`brews`, `prerelease: auto`, `extra_files`).
- `scripts/check-platform-matrix-parity.sh` e `scripts/check-goreleaser-prerelease.sh` (`Makefile:179-204`).
- `internal/generators/action_pins_test.go`: exige um único SHA e comentário de versão por action em todos os
  workflows. O passo novo do `quality.yml` precisa repetir `a4f02ab5...de3 # v7.3.0` exatamente.
- `docs/cli-parity.md:8689` (cita os hooks do `.goreleaser.yaml` como fora da checagem de `pip`).
- `docs/pre-release-v0.1.0.md`: documento histórico, sem ação.
- Cópias de `version: latest` em `internal/roadmapdoc/testdata/` e `scripts/testdata/`: corpus congelado, não tocar.

Única ocorrência viva de `version: latest`: `release.yml:93`.

### 1.4 O que o roadmap esqueceu

1. **Nenhum arquivo obrigatório falta** nos "Files affected". Conferido: `check-orphan-gates.sh` aceita o
   `quality.yml` como consumidor do script novo; `check-required-status-checks.py` só exige D contido em W, e o job
   novo não entra em `.github/required-status-checks.txt`; `parity` já está na proteção da `main` (medido pela API em
   2027-01-01); `check-needs-success.sh:210` usa lista sintética no autoteste e não precisa mudar.
2. **Gates que alcançam os arquivos novos** e não estão nos "Wave gates": `check-output-encoding-declared.sh`
   (script `check-*.sh` que chama `python3` precisa de `export PYTHONIOENCODING=utf-8`), os gates de shell que varrem
   `scripts/*.sh` e blocos `run:`, `check-workflow-yaml.py` e `check-parity-contract-coverage.sh` (seção nova no
   `cli-parity.md` sem anotação `trackfw-contract` reprova).
   `check-ci-workflow-job-id-collision.sh` (`Makefile:122`) só mede os ids dos workflows **gerados**, em
   `scaffold.go` e `scaffold_doctor.go`: não exige registro dos jobs novos. Já `check-annotations.yml` observa o
   workflow "Quality" e reprova, só depois do merge, job `success` com anotação `failure`
   (`check-job-annotations.py`): o job novo é alcançado automaticamente. O workflow do aviso não está na lista
   `workflows:` desse gate, e não precisa entrar.
3. **Autoteste do script novo:** os outros `check-*.sh --self-test` rodam em `parity-rest`, mas o `Makefile` é do
   ML-1B. Para o `make quality` exercitar o autoteste, o ML-1B acrescenta também essa linha (recomendado, item 13).
4. **Dependência entre os MLs "sem arquivo comum":** a anotação `gate=` da seção nova (ML-1B) que citar o teste do
   ML-1A só passa com o arquivo no disco.
5. Os `pip install` do `release.yml` citados na issue **já estão** fixados por hash (`release.yml`, passos "Install
   build tools" e "Install packaging", `--require-hashes`), com gate em
   `internal/generators/release_python_deps_test.go`. Nada a fazer nesta REQ.

## 2. Modelo de ameaças

O adversário principal é o implementador apressado: quem deixa o gate verde sem que ele meça. O externo entra pelo
aviso (dados de terceiro e issues públicas).

### 2.1 Quem esvazia o controle sem violar regra escrita

Medido com cópia fiel de `parseToolVersions` (action no SHA fixado, `src/version.ts`) em Node, e `strings.Fields` em Go.

| `.tool-versions` | A action usa | Gate ingênuo em Go |
|---|---|---|
| `<BOM>goreleaser latest` + `goreleaser 2.20.6` | **`latest`** | `strings.Fields` não trata BOM como espaço: vê uma linha só, `2.20.6`, e **passa** |
| `goreleaser latest` + `goreleaser 2.20.6` | `latest` | passa se ler a última linha ou "alguma linha válida" |
| `goreleaser<U+00A0>latest` ou `goreleaser<U+2028>latest` + linha boa | `latest` | depende da implementação de espaço |
| `goreleaser 2.20.6 latest` | `v2.20.6` | reserva do asdf/mise, ignorada pela action |
| `goreleaser 2` / `v2.20` | `v2` / `v2.20` (vira consulta de faixa) | passa se a regex for frouxa |
| `goreleaser 2.21.0-abc-nightly` | `v2.21.0-abc-nightly` (semver válido, baixado direto) | passa se a regex aceitar sufixo |
| `goreleaser 2.20.6#x` + CRLF | `v2.20.6#x` | falha fechada no download |

Para versão exata, `src/github.ts` não consulta lista nenhuma: monta a tag e baixa. Por isso o gate é a única barreira.

Outras formas de esvaziar, com o texto do roadmap cumprido:

- **`workdir:`** no passo: o `version-file` é resolvido relativo a ele (`version.ts`), então `workdir: x` lê
  `x/.tool-versions`. O AC3 não cita `workdir`.
- `distribution: goreleaser-pro`, `install-only: true` seguido de `run: goreleaser ...`, ou `args` diferente
  (`check`, `--skip=...`, `--config outro.yaml`).
- `Version-File:`/`Version:`: nomes de entrada não diferenciam maiúsculas no GitHub; `uses:` com outra caixa também
  resolve.
- `continue-on-error: true` no job ou no passo: o `needs.<job>.result` continua `success` e o `parity` fica verde.
- Tirar o job do `needs` **e** da linha `check-needs-success.sh` do `parity`: o script compara os dois conjuntos entre
  si (`check-needs-success.sh`, contrato), então a remoção nos dois lados passa calada.
- Um segundo caminho de execução (`go run github.com/goreleaser/goreleaser/v2@latest` num `run:`): o AC3 só olha passos
  da action.

### 2.2 Job de release simulado no PR

- **O que executa código do PR:** o job compila o código do PR e executa o binário Linux; um PR pode acrescentar
  `before.hooks` ao `.goreleaser.yaml` ou mudar a versão do GoReleaser. É o mesmo nível de confiança do `make test`.
- **Permissões e segredos:** `quality.yml:17-18` dá `contents: read`. O job não deve ampliar nem referenciar
  `secrets.`. Nenhum token é necessário: medido sem `GITHUB_TOKEN` e sem `HOMEBREW_TAP_GITHUB_TOKEN`, rc=0. O
  `actions/checkout` grava por padrão o token em `.git/config`, legível pelo binário executado: usar
  `persist-credentials: false`.
- **PR de fork:** `pull_request` (não `pull_request_target`) entrega token só de leitura e nenhum segredo. Um PR pode
  editar o próprio workflow; isso é controle da plataforma, não deste desenho. Política de aprovação de fork: não medida.
- **Cache:** pela regra de escopo do GitHub (documentação, não medida aqui), cache gravado por um PR não é restaurado
  pela `main` nem pela tag. Em `push` na `main` o job grava cache como os demais; o `release.yml:70-74` já restaura
  cache da `main`. Risco pré-existente.

### 2.3 O que o release simulado não exercita

Medido: `--snapshot` anuncia `skipping announce, publish, and validate`.

- Criação da release no GitHub, envio da fórmula ao tap, validade do `HOMEBREW_TAP_GITHUB_TOKEN`, `skip_upload: auto`,
  `prerelease: auto`, `changelog`, validação de tag semver e de árvore limpa.
- **`extra_files`:** medido, com `scripts/install.sh` removido de uma cópia, `release --snapshot --clean` sai **rc=0**.
  Renomear `install.sh`/`install.ps1` só apareceria na tag, e os instaladores não seriam publicados. A ADR não declara
  isso; o script de conferência cobre com `test -f`.
- Nome versionado real: no simulado é `11.9.3-SNAPSHOT-<sha>`. O script não pode fixar a versão.
- Os passos de npm e PyPI que consomem os pacotes: só a forma (nome e binário na raiz) é conferível no PR.
- A tag não exige CI verde do commit: `release` depende só do job `quality` do `release.yml`. O teste Go roda ali
  (`make test`); o release simulado, não.

D3 confirmado por medição: chave desconhecida no `.goreleaser.yaml` derruba o release simulado (`field
chave_inexistente not found in type config.Project`, rc=1). A remoção futura de `brews` reprovaria.

### 2.4 Aviso de versão nova

| Ameaça | Exploração | Mitigação |
|---|---|---|
| Injeção por nome de tag | git aceita `$()`, crase e `;` em nomes de tag; interpolar em `run:` executa no runner com `issues: write` | Aceitar só `v[0-9]+\.[0-9]+\.[0-9]+` com correspondência total (`fullmatch`, dígitos ASCII); nada de `${{ }}` com dado externo em `run:`; sem `shell=True`; corpo enviado como JSON |
| Texto de terceiro no corpo | copiar as notas da release gera menções `@` e referências cruzadas em nome do bot | Corpo só com versão validada, data e URL **montada a partir da tag validada** |
| **Supressão por issue de terceiro** | repositório público: qualquer conta abre antes uma issue com o título previsível e o aviso se cala | Deduplicar só entre issues de autor `github-actions[bot]`, por marcador no corpo (`<!-- goreleaser-update: vX.Y.Z -->`), `state=all`, paginando, ignorando itens com `pull_request` |
| Duplicidade | índice de busca atrasado; execução manual junto da agendada; humano edita o título | Usar a API de listagem, não `search`; `concurrency` fixa; marcador no corpo |
| Falha silenciosa de consulta | HTTP 200 com lista vazia ou truncada vira "nada novo" verde | Vermelho em erro HTTP, JSON inesperado, lista vazia e **versão fixada ausente da lista** |
| Só olhar `releases/latest` | última com menos de 7 dias esconde uma anterior já elegível | Listar tudo; maior versão **numérica** entre as elegíveis (`2.9 < 2.20`) |
| Nightly e pré-release | medido: `v2.21.0-<sha>-nightly` publicados quase diariamente, `prerelease: true` | Excluir `prerelease`, `draft` e qualquer tag fora do padrão |
| Versão retirada | a issue continua aberta mandando subir para algo que não existe mais | A espera de 7 dias reduz; o corpo manda confirmar que a release existe. Versão **fixada** retirada reprova (linha acima) |
| Versão de major nova | `v3` pode remover `brews` ou mudar a CLI | Avisar, com destaque "major"; o release simulado é quem decide |
| Privilégio excessivo | token com escrita de conteúdo | `permissions: {contents: read, issues: write}`, só `github.token`, gatilhos `schedule` e `workflow_dispatch` sem entradas |
| Rótulo inexistente | `gh issue create --label x` falha | Sem rótulo, ou um existente (`dependencies`, `enhancement`) |

Estado medido para o AC7: estável mais nova `v2.20.7`, publicada em 2026-12-22 (10 dias), `immutable: true`.

### 2.5 `.tool-versions` na raiz

- Não vai para pacote algum (npm empacota `./npm`, PyPI `pypi/`) e o produto não o lê.
- Quem usa asdf com o plugin `goreleaser`: dentro do repositório o shim passa a exigir a 2.20.6 instalada. Quem usa
  mise: pode avisar ou instalar sozinho. **Não medido** (nenhum dos dois está na máquina). Sem o plugin, ou com o
  GoReleaser do Homebrew sem shim, nada muda.
- A fixação vale para o CI. Execução local não é controlada.

## 3. Alvos de falsificação nos dois sentidos

"FN" é o gate passar com o defeito; "FP" é reprovar o que é válido.

| Sítio | Sabotagem (deve reprovar — contra FN) | Controle (deve passar — contra FP) | Gate |
|---|---|---|---|
| `.tool-versions` | todas as linhas da tabela 2.1; ausente; vazio; duas linhas iguais; `latest`, `nightly`, `~> v2` | linha exata; comentário de linha inteira; outra ferramenta; checkout CRLF | `goreleaser_pin_test.go` |
| Passo no `release.yml` | `version: latest` junto do `version-file`; sem `version-file`; `./.tool-versions`; `workdir`; `distribution`; passo removido; chave em caixa diferente | forma atual fixada com `args: release --clean` | idem |
| Job no `quality.yml` | `continue-on-error`; `if:`; fora do `needs`; fora da linha `check-needs-success.sh`; `args: check`; `secrets.` no job | forma correta | idem |
| `run:` de workflows | `go run .../goreleaser/v2@latest`, `curl ... goreleaser.com`, `goreleaser release` solto | `run: scripts/check-goreleaser-snapshot.sh dist`; comentário citando goreleaser | idem |
| `check-goreleaser-snapshot.sh` | pacote a menos; pacote a mais; binário ausente ou fora da raiz; `checksums.txt` ausente, incompleto ou divergente; fórmula ausente; binário Linux que sai com erro ou imprime outra versão; `extra_files` ausente; `dist` inexistente | `dist` real do simulado | `--self-test` no próprio job |
| Aviso | tag `v2.21.0;$(id)`; nightly; 6 dias; issue do bot já fechada; API 500; lista vazia; versão fixada ausente | versão estável com 8 dias avisa; issue de **terceiro** com o mesmo marcador não suprime; `2.9.0` não é maior que `2.20.6` | `--self-test` no `make quality` |

## 4. Resíduo declarado

Este desenho **não** cobre:

- A publicação (GitHub, Homebrew) antes da tag, nem o upload dos `extra_files`.
- Não medido: o que uma release real faz quando um `glob` de `extra_files` não casa nada (só o modo simulado foi
  medido, e ele pula a publicação).
- Não medido: a action baixando o GoReleaser sem token num runner real (o simulado foi medido com o binário local).
- Assinatura do GoReleaser: sem `cosign`, a confiança é na release imutável e no `checksums.txt` da mesma origem.
- `checksums.txt` que não baixa: a action avisa e executa (`verifyChecksum`, `core.warning`). Vale nos dois workflows.
- A action não confere `immutable`; o aviso também não precisa conferir.
- A action em si e o Go baixado pelo `setup-go`.
- Execução local por desenvolvedor; scripts e `Makefile` que venham a chamar o GoReleaser por caminho que a varredura
  de `run:` não vê (nome montado em tempo de execução).
- Tag criada sobre commit cujo release simulado falhou.
- O prazo de 7 dias é regra do aviso; um PR pode subir para uma versão publicada hoje.
- Versão retirada depois de adotada: o release falha fechado no download.
- Workflow agendado desligado após 60 dias sem atividade; falha dele só notifica por e-mail quem o GitHub escolher.
- `brews` obsoleto.

## 5. Contrato para a Wave 1

### ML-1A

1. `.tool-versions`: conteúdo exato `goreleaser 2.20.6` mais uma quebra de linha.
2. `release.yml`: no passo existente, remover `version`, acrescentar `version-file: .tool-versions`. `with` fica só com
   `version-file` e `args`.
3. `quality.yml`: job `goreleaser-snapshot` em `ubuntu-latest`, sem `if:`, sem `continue-on-error`, sem `permissions`
   ampliadas e sem `secrets.`; checkout com `fetch-depth: 0` e `persist-credentials: false`; `setup-go` por
   `go.mod`; a mesma action no mesmo SHA com `version-file` e `args: release --snapshot --clean`; em seguida
   `scripts/check-goreleaser-snapshot.sh --self-test` e `scripts/check-goreleaser-snapshot.sh dist`.
4. `quality.yml`, `parity`: acrescentar o job ao `needs` **e** aos argumentos de `check-needs-success.sh`.
5. `check-goreleaser-snapshot.sh`: versão lida de `dist/metadata.json`; conjunto **exato** de 6 `tar.gz`
   (linux, darwin, windows × amd64, arm64), sem faltar nem sobrar; `trackfw`/`trackfw.exe` não vazio na raiz de cada
   um; `checksums.txt` com os 6 e `sha256sum -c` aprovado; `dist/homebrew/Formula/trackfw.rb` não vazio; os
   `extra_files` **lidos do `.goreleaser.yaml`** (cada `glob` casa ao menos um arquivo, e nunca lista fixa no script); binário `linux_amd64` **extraído do pacote** executa `version` e a saída contém a versão;
   `--self-test` com `dist` sintético nos dois sentidos, incluindo um `glob` trocado por caminho inexistente; qualquer
   falta de ferramenta ou de `dist` reprova. A saída dos braços negativos é capturada (`out=$(... 2>&1)`, como em
   `check-needs-success.sh`), nunca emitida: um `::error::` solto deixa o job verde e o
   `check-annotations` vermelho depois do merge. Vale também para o autoteste do item 13.
6. `goreleaser_pin_test.go`, formato do `.tool-versions`: após normalizar CRLF, o arquivo inteiro tem só ASCII
   imprimível, tab e `\n` (rejeita de propósito comentário acentuado: não afrouxar); aplicar a regra da action
   (remover `#.*$` de cada linha e aparar) e exigir exatamente uma linha cujo primeiro termo é `goreleaser`, casando
   `^goreleaser [0-9]+\.[0-9]+\.[0-9]+$`.
7. Mesmo teste, workflows (reaproveitar `loadWorkflows`, parser YAML, aliases; `uses` e chaves de `with` sem
   diferenciar caixa): em todo passo da action, `with` é exatamente `{version-file: .tool-versions, args}`; `args` é
   `release --clean` ou `release --snapshot --clean`; existe ao menos um passo no `release.yml` e um no `quality.yml`
   (zero medido reprova); o job do simulado satisfaz os itens 3 e 4; nenhum `run:` invoca ou instala o GoReleaser
   fora da action (comando `goreleaser`, módulo `goreleaser/goreleaser`, `goreleaser.com`, `docker://goreleaser`).
8. O teste passa no Windows (`windows-full-suites`). Cada teste novo com a frase de reconciliação.

### ML-1B

9. `goreleaser-update-notice.yml`: `schedule` semanal e `workflow_dispatch` sem entradas;
   `permissions: {contents: read, issues: write}`; `concurrency` fixa; SHAs iguais aos da tabela do repositório;
   `GH_TOKEN: ${{ github.token }}` só no passo; nenhum dado externo interpolado em `run:`.
10. `goreleaser-update-notice.py`: só biblioteca padrão; lê a fixada do `.tool-versions` com a regra estrita do item 6
    (reprova se não casar); lista as releases paginando; filtra `draft`, `prerelease` e tag fora de
    `v[0-9]+\.[0-9]+\.[0-9]+` (`fullmatch`); elegível = `published_at` há 7 dias ou mais; escolhe a maior numérica
    acima da fixada; marca major nova.
11. Deduplicação: marcador no corpo, só autor `github-actions[bot]`, `state=all`, paginado, sem PRs. Título com a
    versão. Corpo sem texto da release.
12. Vermelho em: erro HTTP, JSON inesperado, lista vazia, versão fixada ausente, falha ao listar ou criar issue.
13. `--self-test` sem rede com os casos da tabela 3, e encoding UTF-8 explícito. `Makefile`, em `parity-rest`: esse
    autoteste **e** `scripts/check-goreleaser-snapshot.sh --self-test` (script do ML-1A).
14. `docs/cli-parity.md`: como subir a versão (editar só o `.tool-versions`, conferir que a release existe, ler as
    notas, PR com o simulado verde) com anotação `trackfw-contract` apontando o teste e o script; declarar
    `extra_files` e publicação como não exercitados.

### Wave gates sugeridos a acrescentar

`scripts/check-parity-contract-coverage.sh`, `scripts/check-output-encoding-declared.sh`,
`scripts/check-orphan-gates.sh`.
