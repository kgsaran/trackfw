# Changelog

Todas as mudanças notáveis deste projeto são documentadas neste arquivo.

O formato segue [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
e este projeto adere a [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [11.9.3] - 2026-12-10

Correção de segurança no `trackfw serve`. O painel deixa de expor a pasta pessoal do usuário e deixa de responder a páginas de outra origem.

### Breaking Changes

Nenhum comando ou flag muda. Mas o `serve` passa a validar o cabeçalho `Host`: só aceita IP, `localhost` ou o valor de `--host`. Quem abre o painel por outro nome de DNS recebe 403 e precisa passar esse nome em `--host`.

### Fixed

- **Pasta pessoal exposta** (#717):
  - O `/api/chain` trazia o caminho absoluto, com o nome do usuário, de um ADR global configurado com `~/...` em `adr_dirs`. Agora o ADR aparece como `~/...`.
  - O vínculo escrito com `~` passa a encontrar o nó.
  - No Windows com Git Bash, a compressão para `~` cobre tanto o `HOME` quanto o `USERPROFILE`.
- **Drawer do ADR global** (#717):
  - O drawer agora abre o ADR global.
  - O `/api/file` só serve um id que o próprio servidor enumerou, e o alvo real precisa ser um `ADR-*.md` comum dentro do `adr_dir`.
  - Um symlink para fora, ou para `~/.ssh` com `adr_dirs: [~]`, recebe 404.
- **Outra origem** (#717):
  - O `Access-Control-Allow-Origin: *` saiu dos endpoints.
  - A validação do `Host` fecha o DNS rebinding.

## [11.9.2] - 2026-12-08

Duas correções. Os guards de escrita passam a cobrir o `MultiEdit` do Claude Code e o OpenCode. E um repositório novo ganha uma rota governada até a primeira `main` publicada.

### Breaking Changes

Nenhum comando ou flag muda. Para receber o matcher novo dos hooks, rode `trackfw update`. Enquanto o matcher antigo estiver lá, o `trackfw validate` avisa com `has outdated matcher`.

### Fixed

- **`MultiEdit` no Claude Code:** o guard de write-scope e o guard de credencial não interceptavam o `MultiEdit`. O matcher dos dois passa a ser `Write|Edit|MultiEdit|NotebookEdit`. O guard de credencial também cobre agora o `NotebookEdit`. O `trackfw update` migra os matchers antigos sem deixar guard duplicado (#707, #713).
- **Write-scope no OpenCode:** o plugin `trackfw-guard.js` passa a aplicar o write-scope em `write`, `edit`, `patch` e `apply_patch`.
  - Cada alvo do patch é verificado, inclusive as formas que o `git apply -pN` re-enraíza.
  - O plugin identifica subagente no OpenCode 2.x e no 1.x. Se não conseguir identificar a sessão, trata a chamada como subagente (#707, #713).
- **Repositório novo** (#711):
  - Numa pasta sem git, o `trackfw init` roda `git init -b main`.
  - O `trackfw commit` aceita o primeiro commit na `main`.
  - O `trackfw push` publica a branch padrão uma única vez, e só para um remoto vazio.
  - O guard nega os atalhos que contornariam esse fluxo: `gh repo create --push`, o `--orphan` de `switch`, `checkout` e `worktree`, e o `symbolic-ref` de escrita.

## [11.9.1] - 2026-11-25

Correções de segurança nos guards e duas correções relatadas por consumidor da v11.9.0.

### Breaking Changes

Nenhum comando ou flag muda. Os guards ficaram mais estritos: veja *Changed*.

### Changed

- **Guard de credencial:** o modo efetivo é o mais estrito da cadeia de `trackfw.yaml`. Um `mode: warn` no projeto não rebaixa mais o bloqueio do hook global (#706).

### Fixed

- **Guard de write-scope re-enraizado por `trackfw.yaml` aninhado:** um subagente podia criar `.claude/trackfw.yaml`, mudar a raiz que o guard usa e, na escrita seguinte, alterar `.claude/settings.json`, onde ficam os próprios hooks. Agora o subagente não escreve nenhum caminho com componente `trackfw.yaml`, inclusive nas grafias NTFS (`:stream`, ponto e espaço finais, nome curto 8dot3). Os caminhos congelados e os leases passam a valer para todos os ancestrais com `trackfw.yaml`. Um `trackfw.yaml` que não é arquivo regular, ou que não pode ser lido, bloqueia em vez de contar como ausente (#706).
- **Guard de credencial:** um `trackfw.yaml` num subdiretório, ou o cwd num subdiretório, podia afrouxar ou desligar o guard. O mesmo foi corrigido no wrapper de shell (#706).
- **`gemini_cli_legacy`:** o aviso agora sugere `trackfw agents install --targets antigravity --scope project`. Sem `--scope`, o comando caía em `global` fora de um terminal e não resolvia o aviso (#705, #709).
- **Teste de orçamento de alias:** o teste lia o `trackfw.yaml` real e exigia os valores deste repositório, por isso reprovava em qualquer projeto com config própria. Agora ele afirma só que a leitura termina sem erro, e um teste com yaml de consumidor confere os valores lidos (#704, #709).

### Internal

- Home nova do site, em inglês e português, com a visão do produto, o fluxo, cenários e imagens geradas pelo binário (#702).

## [11.9.0] - 2026-11-23

Onboarding verificável: cada comando que o README e o site mandam rodar funciona com o binário e é conferido por teste. O `init` passa a ler o `trackfw.yaml` como o leitor o lê (#700).

### Breaking Changes

Nenhum comando ou flag muda. Três mudanças de comportamento pedem atenção e estão em *Changed*.

### Changed

- **Site em inglês na raiz.** A documentação em inglês fica em `https://kgsaran.github.io/trackfw/`, e a em português em `/trackfw/pt/`. Links antigos para páginas internas em português (`/trackfw/guide/...`) passam a abrir a versão em inglês, e os links antigos para `/trackfw/en/...` deixam de existir (#700).
- **`init --brownfield` não rebaixa projeto existente.** Num projeto sem `trackfw.yaml`, grava `governance_mode: lenient` e `lenient_until`. Com o arquivo existente, avisa e não altera a governança: para ativar o modo lenient, edite o `trackfw.yaml` (#700).
- **Âncoras YAML no `trackfw.yaml` passam a valer.** Chaves herdadas por merge key (`<<: *defaults`) eram ignoradas em silêncio e agora são lidas, com a chave explícita vencendo a herdada. Se o seu `trackfw.yaml` usa âncoras, confira os valores herdados (#700).

### Fixed

- **`init` honra as flags com e sem terminal:** `--brownfield` era ignorado sem TTY (agentes de IA, CI), e `--ai-tools` era ignorado num terminal interativo (#700).
- **`init` não duplica chaves do `trackfw.yaml`:** uma chave escrita com aspas, com espaço antes do `:` ou com BOM ganhava um segundo valor padrão, que vencia o do usuário. O mesmo vale para a seção `pre-commit` do `lefthook.yml` (#700).
- **`trackfw.yaml` com âncora cíclica ou bomba de alias** derrubava o binário (estouro de pilha) ou o travava por mais de 30 s. Agora o comando falha em milissegundos com "malformed YAML" (#700).
- **README e site:** comandos que saíam com erro (`adr new` e `req new` sem título, `roadmap move REQ-...`), saída prometida do `validate`, âncoras quebradas e estrutura gerada pelo `init` corrigidos; o Quick start ficou contíguo e o bloco de Windows saiu de *Installation* (#700).
- **`trackfw guard` sem subcomando** lista os três guards (`git-branch`, `write-scope`, `credential`) (#700).

### Internal

- O teste do Quick start executa uma lista única de comandos e exige que ela apareça, como bloco contíguo, no README e no guia do site, com a saída prometida no bloco de saída (#700).

## [11.8.1] - 2026-11-22

`agents install` e `skills install` com escopo global deixam de alterar o projeto em que o comando roda (#697).

### Breaking Changes

Nenhum contrato muda: comandos e flags continuam iguais. Quem dependia do efeito colateral descrito em *Changed* precisa passar `--scope project`.

### Changed

- **`agents install` e `skills install` com `--scope global` (o default) não escrevem no projeto.** Antes, os dois reescreviam no diretório atual os arquivos de regras (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.github/copilot-instructions.md`, `.windsurfrules` e os demais) e os hooks de guard, mesmo com escopo global. Agora o comando informa no stderr que as regras e os hooks do projeto não foram alterados; a saída do `--json` continua válida. Para atualizar o projeto, rode `trackfw agents install --scope project` (ou `skills install`) ou `trackfw update`. O aviso de guard global do Antigravity no install só aparece com `--scope project`; o `validate` e o `doctor` continuam emitindo esse aviso (#697).

## [11.8.0] - 2026-11-21

O guard do trackfw chega ao Google Antigravity e ao OpenCode, e o Gemini CLI passa a ser tratado como legado para contas individuais (#692, #691). Esta versão também corrige um guard que podia ser desligado por opções herdadas do shell (#687) e fecha a compatibilidade com o Windows (#688).

### ⚠️ Atualize todos os binários antes de rodar `trackfw update`

O `trackfw update` desta versão regrava as linhas de hook do guard na forma nova (#687). Um binário **11.7.0 ou anterior** não reconhece essa forma: o `validate` dele reporta uma violation por linha (6 num projeto com Claude Code, Codex e Gemini CLI, medido) e sai com erro. Atualize o trackfw em CI, hooks e nas máquinas do time antes de rodar o `update`. O caminho inverso não quebra: a 11.8.0 valida sem violations os hooks gerados pela 11.7.0.

### Breaking Changes

Nenhum contrato muda: comandos e flags continuam iguais, e o binário 11.8.0 aceita os hooks gerados por versões anteriores. A incompatibilidade de um binário antigo com os hooks novos está no aviso acima. As regras novas do `validate` são só de aviso e não podem ser escaladas para violação pelo `trackfw.yaml`.

### Added

- **Guard no Google Antigravity:** guard de credencial e de git-branch no projeto (`.agents/hooks.json`) e no global (`~/.gemini/config/hooks.json`; no Windows, sob `USERPROFILE`), auditados pelo `validate` e pelo `doctor` (#692).
- **Guard no OpenCode via plugin:** `trackfw-guard.js` gerado no projeto e no global. O `validate` e o `doctor` avisam quando o plugin está ausente ou desatualizado, e o `update harness` o reporta como `missing` (#692).
- **Regra `gemini_cli_legacy`** (sempre aviso): projeto com guard do Gemini CLI e sem guard do Antigravity (#692).
- **Regra `antigravity_ide_global_guard`** (sempre aviso): a IDE do Antigravity ignora o hook de projeto; o aviso aparece quando ela está instalada sem guard global (#692).
- **Regra `windows_sh_missing`** (sempre aviso): no Windows sem `sh` no PATH, lista os scripts de conveniência `.sh` do projeto e avisa que os gates do `barrier` não vão rodar; guards e hooks do git não entram (#688).

### Changed

- **Gemini CLI como legado:** o trackfw continua gerando e auditando os guards dele, para quem usa chave de API paga. O login Google individual é recusado pelo próprio Gemini CLI (`IneligibleTierError`) desde a migração para o Antigravity (#692).
- **Guards globais do Codex** são gravados e auditados onde o Codex lê: `CODEX_HOME` e, no Windows, `USERPROFILE` (#688).

### Fixed

- **Linha de hook do guard resiste a opções herdadas do shell:** `errexit`/`nounset` (`bash -e`, `BASH_ENV`, `SHELLOPTS`) e, no PowerShell, `$ErrorActionPreference='Stop'` e `Set-StrictMode` derrubavam a linha antes de o guard rodar, e o comando era liberado. Rode `trackfw update` para regravar os hooks na forma nova (#687).
- **Windows:** erros de execução que viravam exit 0 passam a falhar de fato; a forma cmd.exe foi verificada no cmd.exe real (#688).

### Internal

- Job `go` do CI estável: timeout por pacote no `make test`, que o CI e o release passam a chamar, e correção do `Text file busy` e da corrida de cache do `pwsh` nos testes de guard (#694, #690).
- Agregador `parity` exige `success` de cada job em `needs` (#683); limpeza garantida de `mktemp` nos scripts, com gate próprio (#681).
- Testes no Windows: skips registrados e verificados por gate, smoke de npm/PyPI e arm64 nativo (#688).

## [11.7.0] - 2026-11-11

O produto passa a falar inglês: roadmap gerado, mensagens do CLI, dashboard, comandos slash e regras de agente. A saída fica em inglês em qualquer locale (#679). Segunda e última parte da REQ de idioma; o leitor bilíngue saiu na 11.6.0.

### ⚠️ Atualize todos os binários antes de usar roadmaps novos

Roadmaps gerados a partir desta versão usam `**Wave gates:**`. Um binário **anterior à 11.6.0** não reconhece esse cabeçalho e conta **zero gates** na wave, o que faz o `barrier` passar sem executar nada. Em CI, hooks e máquinas de outros membros do time, use 11.6.0 ou superior antes de criar roadmaps com esta versão. Roadmaps existentes em português continuam válidos e não precisam de edição.

### Breaking Changes

Nenhum contrato muda: comandos, flags e os formatos que o trackfw lê continuam iguais, e o acervo segue válido. Duas mudanças de saída merecem atenção e estão em *Changed*.

### Changed

- **Saída sempre em inglês.** Os catálogos pt-BR e es-ES foram removidos, e `LANG`/`LC_ALL`/`LANGUAGE` não mudam mais o idioma das mensagens (#679).
- **Forma do roadmap gerado:** `⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked`, `**Files affected:**`, `**Actions:**`, `**Acceptance criteria:**` e `**Wave gates:**`. Scripts próprios que procuravam `⬜ Pendente` ou `**Gates da wave:**` em roadmaps **recém-gerados** precisam casar a forma nova; o leitor aceita as duas (#679).
- **Mensagens do CLI, dashboard do `serve`, comandos slash, regras de agente e `update` em inglês** (#679). Os nomes de preset não mudam; as descrições estão em inglês.
- **Modelo de `/trackfw:roadmap` sem indentação e com `## Acceptance Criteria`**: um roadmap escrito pelo modelo passa no `validate` em `wip/` (#679).

### Added

- **Guard `internal/i18nguard`:** reprova literal em português no código de produto e no dashboard, com lista fechada de exceções (#679).

## [11.6.0] - 2026-11-10

Leitor bilíngue de roadmap: o parser aceita os marcadores em inglês e em português, e um gate que antes sumia em silêncio passa a parar o barrier com erro (#677). Primeiro passo da REQ de idioma; o gerador em inglês vem na próxima versão.

### Breaking Changes

Nenhum para roadmaps em andamento. Em roadmaps já fechados (`done/`), 21 waves do acervo deste repositório passam a reportar erro de gates em `roadmap show`; o barrier não roda sobre `done/`.

### Added

- **Marcadores de status, critério e gates lidos em inglês e em português** (#677).
- **`roadmap show --json` expõe `gates {commands, error}` por wave** (#677).

### Changed

- **Gates fail-closed (D8):** cabeçalho de gates mascarado por cerca ou comentário HTML não fechado, duplicado, quase-cabeçalho com cerca ligada, cerca ligada que não é exatamente ```` ```bash ```` e critério caducado com justificativa só de caracteres invisíveis passam a ser erro, em vez de zero gates em silêncio (#677).

## [11.5.1] - 2026-11-07

Guard de credencial: a mensagem diz de onde veio o achado, e o glob passa a ser resolvido pela pasta da ferramenta (#672).

### Breaking Changes

Nenhum.

### Fixed

- **O guard de credencial atribuía ao comando um achado que vinha de um arquivo lido por ele** (#672).
  Agora a mensagem diz `detected in file <path> referenced by the command` quando a credencial está no
  conteúdo de um arquivo, e `detected in tool payload` quando está no próprio comando. O caminho é
  sanitizado (caracteres de controle, bidi e UTF-8 inválido viram `?`); o sinal de atenção do board
  diz a origem sem o caminho.
- **`cat arquivo.txt` era bloqueado e `cat *.txt` passava** (#672). O glob relativo era expandido na
  pasta do processo, e o argumento nomeado, na pasta da ferramenta (`tool_info.cwd` ou `cwd` na raiz
  do payload). Os dois usam a pasta da ferramenta, e o caminho dela é tratado como literal: `[`, `*` e
  `?` no nome da pasta não viram padrão.
- **As fixtures de teste do próprio repositório disparavam o guard** (#672): o token é montado em tempo
  de execução, e um teste impede que um literal volte.

### Changed

- **Cobertura da segunda camada documentada** no `trackfw guard credential --help` e em
  `docs/cli-parity.md`: argumentos de `cat`, `head`, `tail`, `jq` e `grep`, e alvos de redirecionamento.
  Leitura recursiva de diretório (`grep -r`), `rg`, `find -exec`, `xargs` e copiar-e-ler não são cobertos.

### Internal

- CI vermelho só por conteúdo (#669): dispensa do `shim-byte-identity` para diff inerte, prazo do
  PowerShell calibrado pelo aquecimento com nova tentativa, porta livre nos testes do `serve` e
  `grep -q` fora de `pipefail`.

## [11.5.0] - 2026-11-05

Guards relatados pelo primeiro usuário externo (#662, #663).

### Breaking Changes

Nenhum na interface. O guard de git passa a bloquear comandos que antes deixava passar por estarem dentro
de um invólucro de shell. Se algum fluxo seu dependia disso, use `trackfw push`, `trackfw commit` ou
`trackfw branch new`.

### Added

- **O guard de credencial reconhece mais tipos** (#662): PAT fine-grained do GitHub (`github_pat_`),
  tokens `gho_`/`ghu_`/`ghs_`/`ghr_`, chaves da Anthropic (`sk-ant-`), da OpenAI (`sk-proj-` e `sk-`),
  do Google (`AIza`), do Slack (`xox?-`) e chave privada PEM, além de JWT e AWS. A mensagem diz o tipo.
  O README lista o que é detectado e o que não é (caminho de arquivo, atribuição genérica).

### Fixed

- **`credential_guard.mode: block` era ignorado com `trackfw.yaml` em CRLF** (#662). O guard e o
  `trackfw validate` agora usam o mesmo leitor do `mode`, que também trata BOM, tab e comentário.
- **O guard de git deixava passar `git push` e os demais subcomandos bloqueados quando envolvidos por um
  shell** (#663). Passam a ser bloqueados:
  - `bash -c`, `sh -c`, `zsh -c`, `eval`, `pwsh -c` (e abreviações), `powershell -Command` e `cmd /c`;
  - prefixos como `env`, `command -p`, `nohup`, `time`, `timeout`, `nice`, `doas`, `stdbuf` e atribuição
    `FOO=1`;
  - substituição `$( )`, crase e `<( )`, inclusive com `|`, `&&` ou `case` dentro;
  - `\git` e `g\it`.

  Profundidade acima de 2 é negada. Os limites declarados estão no README: shell lendo stdin,
  `-EncodedCommand`, expansão de variável, `python -c`/`node -e` e `pwsh git push`.

## [11.4.0] - 2026-11-04

Relatos do primeiro usuário externo (#657 a #661), com 11.3.0 no Windows 11.

### Breaking Changes

Nenhum. O padrão de `rules.wip_limit` passa de `error` para `warning`, mas antes o `error` era ignorado
na prática (o limite sempre saía como aviso); quem configurar `error` passa a ter o limite de verdade.

### Added

- **`trackfw init --scope project|global`** (#657). Antes de escrever qualquer arquivo, o `init` confere
  todos os destinos, no projeto e nas AI tools. Uma recusa, como um `~/.claude` em junction do OneDrive ou
  um diretório do projeto em symlink, aborta **sem alterar o projeto** e sugere `--scope project`. Antes,
  o `init` abortava no meio e deixava o projeto pela metade.
- **Regra `adr_req_has_content`** (#659), um aviso para ADR ou REQ cujas seções obrigatórias só têm o
  comentário do modelo. Configurável como as outras.

### Fixed

- **`trackfw validate` não diz mais só "fail open" quando o binário falta no PATH** (#658). Na forma atual
  PowerShell/POSIX, o hook bloqueia todo comando (exit 2); nas formas legadas e cmd.exe, pode deixar
  passar. A mensagem diz as duas coisas e cita os canais de instalação certos.
- **`rules.wip_limit` passa a ser respeitado** (#660). O limite de `wip/` estourado sempre saía como aviso,
  mesmo com `error` configurado. O padrão agora é `warning`, e o README explica o limite.
- **`trackfw init` sem TTY não grava mais `pkg_manager: npm` em projeto sem `package.json`** (#661).

## [11.3.0] - 2026-11-02

### Breaking Changes

Nenhum.

### Added

- **`trackfw req new --adr <ADR>`** vincula a REQ a um ADR existente, gravando o `adr:` do frontmatter e a
  linha `ADR:`. O nome é validado antes de qualquer escrita e resolvido por nome exato entre os ADRs do
  projeto. ADR inexistente ou ambíguo dá erro sem criar arquivo. Com isso, o Quick start do README passa de
  ponta a ponta, e um teste fixa a sequência.

### Fixed

- **`trackfw req new` não reescreve mais uma REQ existente.** Antes, rodar o comando de novo com o mesmo
  título reescrevia a REQ do zero e apagava as edições, saindo 0. Agora o arquivo fica intacto, o vínculo
  com o roadmap é reparado linha a linha e o comando sai 0 com aviso. Com `--adr` diferente do vinculado,
  ele recusa.
- **As mensagens de bloqueio do guard `git-branch` saem em inglês** e não citam mais `CLAUDE.md §1`, uma
  seção que o `trackfw init` não gera. A orientação continua a mesma: qual comando do trackfw usar e que
  nada antes do comando foi executado. As citações a `§` na ajuda de `branch prune` e de `agents models`
  também saíram.
- **O assistente de identidade do `trackfw init` abre no padrão anunciado** ("neutral"). Antes, o cursor
  abria no preset grego, e um Enter o aplicava.

### Changed

- **README:** primeira tela nova, Quick start verificado por teste e GIF regravado (`demo.tape`).

## [11.2.5] - 2026-11-01

### Breaking Changes

Nenhum.

### Fixed

- **`trackfw validate` não libera mais em silêncio quando o `powershell.exe` demora a responder** (#649, #652).
  No Windows, com o `trackfw` resolvendo para o shim `.ps1`, a sonda de execution policy usava o prazo de
  5 s das outras sondas. O início a frio do PowerShell 5.1 chega a 15 s, e o prazo estourado era lido como
  "não é Restricted", sem aviso. A sonda passa a ter prazo próprio de 20 s.
  - Se a política continuar ilegível, o `validate` emite um **aviso**, que não bloqueia, com
    `Get-ExecutionPolicy` para conferir.
  - A política Restricted continua sendo violação.
  - O aviso não impede mais a sonda do Git Bash, que detecta um binário sem `guard` à frente no PATH.
  - A sonda roda uma vez por validação, em vez de uma por chamador.

### Internal

- A matriz de guard sob PowerShell aquece cada binário antes dos casos afirmados e reporta timeout como
  timeout. Isso fecha a reprovação intermitente do `windows-full-suites` em
  `TestGuardLineShellMatrix/git-branch/powershell/RC0-allow` (#649).

## [11.2.4] - 2026-11-01

### Breaking Changes

Nenhum.

### Fixed

- **A memória dos agentes gerados volta para a raiz do repositório** (#646, #650). O Claude Code cria
  `<cwd de quem despacha>/.claude/agent-memory/<agente>/` no momento do despacho. Os agentes gerados para o
  Claude Code passam a gravar e ler a memória em `<raiz>/.claude/agent-memory/<agente>/`, e o arquiteto gerado
  instrui a despachar com o cwd na raiz. `init` e `update` acrescentam `*/**/.claude/agent-memory/` ao
  `.gitignore`, sem ignorar a memória da raiz e respeitando uma negação do consumidor que alcance subpastas.
  O `trackfw doctor` ganha o achado `stray-agent-memory`, que lista as pastas de memória fora da raiz. O comando
  de remoção sugerido usa o caminho absoluto entre aspas, e uma pasta com conteúdo ilegível nunca é declarada
  vazia. O exit code do `doctor` não muda.
- **`trackfw release tag` confere o `npm/package-lock.json`** (#647), nos dois campos de versão (o da raiz e o
  de `packages[""]`), lendo a chave `version` exata. São 4 arquivos e 5 conferências.
- **`scripts/trackfw-validate.sh` e os hooks do husky ficam executáveis mesmo quando já existiam sem o bit de
  execução** (#647). A gravação é atômica e não segue symlink nem hardlink.
- **`trackfw update harness` emite o aviso de `agent_models` global ausente uma vez por execução** (#647). Antes,
  saía uma vez por destino do catálogo.

## [11.2.3] - 2026-10-31

### Breaking Changes

Nenhum.

### Fixed

- **`trackfw barrier --wave N` deixa de reprovar uma wave já auditada quando as seguintes são commitadas**
  (#641, #644). O `ml_scope` passa a aceitar os `Files affected` das waves 0..N e das waves posteriores já
  iniciadas (algum ML ✅, 🔄, ❌ ou terminado); wave ⬜ continua fora, mesmo com wave iniciada acima dela. Os
  outros roadmaps tocados pela branch seguem a mesma regra. Waves de rótulo fracionário são ordenadas pelo
  rótulo (`1 < 1b < 2`).
- **Conteúdo dentro de comentário HTML (`<!-- -->`) não conta no roadmap** (#644): não é status do ML, critério
  de aceite, bloco de gates nem `Files affected`. Afeta `barrier`, o board do `serve` e o `roadmap show`. Um
  marcador de comentário citado entre crases continua sendo texto. Uma wave cujo único bloco de gates está
  comentado fica sem gates.

## [11.2.2] - 2026-10-31

### Breaking Changes

Nenhum.

### Fixed

- **`branch new`, `branch prune`, `ship` e `release` resolvem a branch padrão certa sem `origin/HEAD` local**
  (#633, #640). Com git anterior à 2.48 (ou `remote.origin.followRemoteHEAD never`), um repositório cuja branch
  padrão é `master` era tratado como `main`. Quando o `symbolic-ref` falha, o trackfw consulta
  `git ls-remote --symref origin HEAD`; o nome devolvido pelo remoto passa por lista de permissão e, se recusado,
  cai no literal `main`.
- **O corpo do PR gerado pelo `ship` compara com a base remota** (`refs/remotes/origin/<base>`, com fallback para
  a local), e não lista mais commits que já estão nela quando a branch local está atrás (#640).

### Internal

- O teste do invólucro de atenção não depende de privilégio de symlink e passa numa conta Windows sem
  `SeCreateSymbolicLinkPrivilege` (#634, #640).

## [11.2.1] - 2026-10-30

### Breaking Changes

Nenhum.

### Fixed

- **O `trackfw-validate.yml` gerado para consumidores voltou a instalar o trackfw** (#637, #638). Ele usava
  `go install github.com/kgsaran/trackfw/cmd/trackfw@v<versão>`, que o Go recusa desde a v2 porque o module path
  não tem sufixo de major; o job `governance-go-install` falhava antes do `trackfw validate`. Agora instala pelo
  `install.sh` da própria tag, com `TRACKFW_VERSION` pinado, como o `trackfw-gate.yml`. O job id foi mantido.
  Rode `trackfw update` para receber o arquivo novo; `trackfw doctor` acusa o antigo como `scaffold-divergent`.
- **`trackfw-gate.yml` e `.gitlab-ci-trackfw.yml` baixam o `install.sh` da tag pinada**, não de
  `releases/latest` (#638).
- **README e site deixam de oferecer `go install ...@latest`**, que instalava a v1.1.0 sem erro (#638).
  `go install` não é canal de instalação (ADR-2026-10-30); use `install.sh`, `install.ps1`, Homebrew, npm ou PyPI.
- **`--json` não escreve nada depois do documento** em `validate`, `update` e `update harness` (#635). Com
  violação ou alvo falho, o stdout leva só o JSON e o resultado vai no código de saída; antes, uma linha de texto
  ia para o stderr depois do documento.

### Internal

- Suítes de teste isolam `HOME` e falham rápido, com mensagem clara, quando falta `git` no PATH;
  `make check-prereqs` confere as ferramentas do `make quality` (#631).
- Site: o exemplo de `release tag` não cita `--dry-run`, que não existe (#630).

## [11.2.0] - 2026-10-29

### Breaking Changes

Nenhum. Duas checagens do `ml_scope` ficaram mais estritas (ver Changed). No corpus deste repositório elas não
reprovam nada, mas podem bloquear o barrier de um consumidor que use um desses padrões.

### Added

- **`install.ps1`: instalador PowerShell publicado na release, com o mesmo contrato do `install.sh`** (#627).
  `irm https://github.com/kgsaran/trackfw/releases/latest/download/install.ps1 | iex`, ou baixe, leia e execute.
  - Checksum SHA-256 do `checksums.txt` conferido antes de extrair: se faltar, se estiver duplicado ou se divergir,
    a instalação aborta sem deixar binário.
  - `TRACKFW_VERSION` validada no valor inteiro; `TRACKFW_ARCH` só aceita `amd64` ou `arm64`; `TRACKFW_INSTALL_DIR`
    recusa `;` e variantes Unicode.
  - Destino padrão `%LOCALAPPDATA%\Programs\trackfw`, sem administrador.
  - Acrescenta o destino ao PATH do usuário de forma idempotente, preservando `REG_EXPAND_SZ`. Para não alterar o
    PATH, use `TRACKFW_NO_MODIFY_PATH=1`.
  - Avisa sobre outras cópias no PATH e sobre `%USERPROFILE%\bin\trackfw.exe`, que o Git Bash põe à frente.
  - Compatível com Windows PowerShell 5.1 e PowerShell 7. Medido no CI `windows-latest` x64 e numa VM Windows 11
    ARM64 contra a 11.1.0.
- **Seção Windows no README**, com a matriz rota × arquitetura × shell. Cada célula diz se foi medida (com a fonte)
  ou não verificada (#627).

### Fixed

- **A página do PyPI estava vazia.** A wheel passa a gravar o README como descrição
  (`Description-Content-Type: text/markdown`), e um gate falha se ele faltar (#627).
- **`barrier` `ml_scope` lia como vazia a declaração `**Files affected:**` em lista.** Eram 191 de 836 declarações
  neste repositório. Os itens de lista agora fazem parte da declaração, que termina em linha em branco, novo campo,
  cabeçalho, cerca ou critério `- [.]` (#627).
- **`barrier` `ml_scope` montava o escopo a partir de um roadmap só.** Numa branch com mais de uma REQ, um roadmap
  reprovava os arquivos do outro. O escopo agora é a união dos roadmaps tocados pela branch, cada um com as waves
  já iniciadas (#627).
- **Documentação:**
  - o comando do Homebrew passa a ser `brew install kgsaran/trackfw/trackfw`;
  - a linha de hook do README ganha `emulate -R sh`, que o #595 exigia, e um teste fixa a linha contra o código;
  - o `VISION.md` e o site (pt e en) passam a descrever a 11.x;
  - o `docs/cli-parity.md` vira o contrato do binário único, sem paridade entre runtimes no presente (#627).

### Changed

- **`barrier` `ml_scope`:** `req:` e `adr:` só concedem escopo dentro de `req_dir` e `adr_dirs`. Antes,
  `req: "go.mod"` concedia `go.mod`. Um padrão sem segmento literal (`**`, `*`, `/`) agora bloqueia, com mensagem
  que nomeia o roadmap, o ML e o token (#627).
- **CI:** `windows-install-ps1` passa a ser check obrigatório da `main` (#628).

## [11.1.0] - 2026-10-26

### Breaking Changes

Nenhum.

### Added

- **`credential_guard_presence_warning`: aviso de presença do credential guard nos CLIs sem regra de presença** (#619).
  Em Claude, Codex, Gemini, Cursor, Copilot e Kiro, o `trackfw validate` passa a avisar quando o arquivo de hook de
  projeto existe mas falta o credential guard no campo de comando de um par (evento, matcher) que bloqueia a execução,
  por exemplo o guard só em `PostToolUse`. O aviso informa o arquivo, o evento, o matcher e a instrução `trackfw update`.
  O rc não muda. Windsurf e Amazon Q continuam com violation, e as duas regras leem uma tabela única por CLI. Com
  `origin/main` legível, `rules: credential_guard_presence_warning: off` só silencia se estiver commitado na `main`.
  (D17 do ADR-2026-10-04, #623)

## [11.0.2] - 2026-10-25

### Breaking Changes

Nenhum.

### Fixed

- **O `trackfw validate` só reconhece o guard no campo de comando de hook** (#618). Antes, o marcador do guard era
  procurado em qualquer string do JSON. Isso tinha dois efeitos:
  - **fail-open:** uma linha de guard num campo como `note`, com um `command` que não roda o guard, passava como fiação
    instalada no Windsurf e no Amazon Q;
  - **falso positivo:** texto em `autoMode`, `permissions.allow` ou `env` gerava aviso ou violation com uma instrução
    (`update harness`) que não resolvia.

  Agora a coleta segue o esquema de cada CLI. O Copilot global usa a chave `bash`. O arquivo global do Windsurf
  (`~/.codeium/windsurf/hooks.json`) passa a ser lido. (D16 do ADR-2026-10-04, #620)

## [11.0.1] - 2026-10-25

### Breaking Changes

Nenhum.

### Fixed

- **O `trackfw update` e o `trackfw init` não tiram mais do projeto o guard que o guard global cobre** (#613). Na 11.0.0,
  com o guard global instalado, o `update` removia do projeto as entradas de `credential` e `git-branch` nos pares de
  shell, e o `init` nem chegava a emiti-las. Os settings de projeto são versionados, então o CI e os clones sem global
  ficavam sem guard, e o `validate` da mesma versão reprovava com `guard_wiring_removed`. Agora a fiação de projeto é
  sempre emitida e migrada, com ou sem global (D15 do ADR-2026-10-04, que substitui a D14). Numa máquina com o global, o
  guard roda duas vezes por evento, a ~11–12 ms por chamada. O validador do Windsurf também deixa de aceitar a ausência
  da fiação de projeto por causa do global, e o veredito local passa a ser igual ao do CI. (#615)
  **Se você rodou o `update` da 11.0.0 com o global instalado:** rode o `trackfw update` da 11.0.1 para devolver a
  fiação, e commite o resultado.
- **`trackfw barrier`: o `ml_scope` aceita o roadmap em qualquer estado do `roadmap_dir`.** Um roadmap reaberto
  (`done/` → `wip/`) ou movido de estado na branch fazia o barrier sair `blocked`, por causa da remoção do caminho
  antigo. (#615)
- **O `trackfw discover` e o `trackfw context` passam a enxergar `analyzing/`.** As duas listas de estados estavam
  copiadas à mão sem `analyzing`, e a contagem e a detecção do modo `by_agent` ignoravam essa pasta. Agora há uma lista
  canônica única, `config.RoadmapStates()`. (#615)

## [11.0.0] - 2026-10-24

### Breaking Changes

- **`trackfw barrier` ganha a checagem `ml_scope`.** O barrier reprova a wave quando ela toca um arquivo que não está no
  `**Files affected:**` de nenhum ML das waves 0..N, nem no conjunto de orquestração (roadmap, REQ, ADR,
  `docs/agents-working-context/`, `vault/notes/`, `.claude/agent-memory/` e os logs). Os `Files affected` são lidos do
  roadmap commitado (`HEAD`), e não do disco, e arquivos untracked também contam. Um roadmap em `wip` com data a partir de
  2026-07-18 em que algum ML não declara `Files affected` passa a sair `blocked`. Sem `origin/main`, a checagem também sai
  `blocked`.
  **Migração:** declare `**Files affected:**`, com os caminhos entre crases, nos MLs dos roadmaps em `wip`. Roadmaps com
  data anterior a 2026-07-18 ficam isentos, com o motivo na evidência. (#606, REQ-2026-10-23)
- **`trackfw validate` acusa valor de tipo errado no `trackfw.yaml` (`config_value_type`, severidade `error`).** Antes,
  `ci: [github-actions]`, `agents: x`, `rules.<regra>: [x]` ou `credential_guard.mode: [x]` eram ignorados em silêncio, e a
  chave valia como ausente. Agora cada caso é uma violation com o nome qualificado da chave e o tipo esperado. A leitura do
  arquivo passa por uma tabela única, e um teste por AST impede leitura fora dela.
  **Migração:** corrija o tipo do valor apontado na mensagem. (#609, REQ-2026-10-24)

### Added

- **`trackfw guard write-scope`:** um hook `PreToolUse` para `Write|Edit|NotebookEdit` no Claude Code que nega escrita em
  caminhos congelados, julgando pela raiz do projeto do **arquivo alvo**, e não pelo cwd.
  - **Toda sessão:** fica congelado o `docs/agents-working-context.md`, quando traz o marcador `<!-- trackfw:frozen -->`.
  - **Só subagentes:** ficam congelados também o `trackfw.yaml`, os settings e hooks de todo CLI cabeado,
    `.trackfw/leases/` e `docs/agents-working-context/`.

  O `trackfw.yaml` pode acrescentar caminhos (`write_scope.frozen_paths` e `write_scope.frozen_paths_subagent`). Hardlink
  para o arquivo congelado é detectado. Todo erro sai com 2. O `trackfw init` e o `trackfw update` cabeiam o hook no
  `.claude/settings.json`, e o `validate` avisa quando a fiação falta (`write_scope_not_wired`). (#606, REQ-2026-10-23)
- **Permissão de escrita por despacho:** `.trackfw/leases/<agent_type>.json`, no formato v1, tem `allow` com caminhos
  absolutos e `expires` obrigatório. O guard lê o `agent_type` do payload do subagente e nega a escrita fora do `allow`.
  Toda permissão encontrada, na raiz da sessão e na do alvo, precisa liberar. Permissão expirada, inválida ou com o
  `agent_type` divergente nega. O `.trackfw/leases/` entra no `.gitignore`. (#606)
- **`ci_trigger: pull_request | manual`** no `trackfw.yaml`. Com `manual`, o `trackfw-gate.yml` e o `trackfw-validate.yml`
  usam `workflow_dispatch`, e o `.gitlab-ci-trackfw.yml` usa `rules: - if: '$CI_PIPELINE_SOURCE == "web"'`. O padrão
  continua byte a byte igual. O doctor compara contra o template do gatilho configurado. Valor inválido é violation, e o
  `update` recusa sem tocar no arquivo. Com `manual`, o `validate` avisa que o gate não roda em PR (`ci_trigger_manual`).
  (#609, #607)

### Changed

- **Os subagentes gerados deixam de escrever no working context.** Os 11 papéis que não são o arquiteto reportam início,
  fim e pendências no relatório final. O bloco de regras do `CLAUDE.md`, do `AGENTS.md` e do `GEMINI.md` diz que quem
  registra é a sessão que orquestra. Rode `trackfw agents update` para receber os arquivos novos. (#606)
- **`.trackfw-log` e o working context passam a ser um arquivo por entrada** (`<dir>/.trackfw-log-entries/*.entry` e
  `docs/agents-working-context/*.md`). Assim, duas branches nunca escrevem no mesmo arquivo e o conflito some em qualquer
  forge, inclusive no merge pela web do GitHub, que ignora `merge=union`. O `.trackfw-log` legado continua sendo lido,
  congelado. (#602, REQ-2026-09-02)

### Fixed

- **O `trackfw update` não removia gerações antigas do guard.** No Cursor, os pares `preToolUse`/`postToolUse` ×
  `Read`/`Write` acumulavam 4 formas legadas mais a atual, e o guard rodava 5 vezes. Nos demais CLIs, N formas legadas
  viravam N cópias da atual. As gerações agora vivem num registro único (`internal/guardforms`), e a migração termina com
  exatamente uma entrada por (evento, matcher). Com o guard global instalado, só os pares que ele cobre deixam de ter
  entrada de projeto. Antes, Read/Write ficavam sem guard. (#604, #599)
- **O arquiteto gerado não sobrepõe o `model` do subagente**, e o TOML do Codex escapa como TOML 1.0. Referências de
  terceiros não corrompem TOML nem JSON. (#598, #600, REQ-2026-09-26)

## [10.1.0] - 2026-10-22

Sem breaking changes.

### Added

- **`trackfw attention signal` e `trackfw attention cleanup`**: hooks de atenção nativos em Go, sem
  dependência de Bash, jq ou Python. Os seis emissores migram os comandos legados e preservam os hooks
  personalizados nos arquivos compartilhados. Os scripts antigos passam a delegar ao binário. A
  entrada é limitada a 1 MiB e 2 s, e as operações ficam confinadas ao projeto. (#591, REQ-2026-09-05)
- **Instalação no Windows documentada:** o README ganha a seção *Installing on Windows* e declara
  suporte a ARM64. O `scripts/install.sh` passa a listar outras cópias do trackfw encontradas no PATH,
  sem executá-las. No Windows, o Claude Code roda os hooks pelo Git Bash, e o `/etc/profile` dele põe
  `~/bin` na frente do PATH. Uma cópia antiga nesse diretório intercepta o guard em silêncio. (#592)

### Fixed

- 🔴 **Sob zsh, o guard deixava passar o que devia bloquear (fail-open).** A linha de hook gerada
  abortava no zsh antes de chamar o binário, por causa das opções EQUALS (`zsh:1: 2 not found`) e
  NOMATCH. Assim, o deny saía com código 1 e não bloqueava a ação. Isso foi medido no Codex. A linha
  agora começa com `emulate -R sh 2>${null-/dev/null}; ` e dá 0/2/2/2 (allow/deny/erro/ausente) em sh,
  bash, dash, zsh (inclusive com `errexit`, `nounset` e `cshnullglob`), PowerShell 5.1 e Git Bash.
  **Para migrar:** rode `trackfw update harness`. Ele converte as formas antigas e o wrapper manual
  `/bin/bash -c '…'`, sem duplicar e preservando hooks personalizados. O `validate` trata a forma
  anterior como legado e mostra um aviso. Custos conhecidos: no PowerShell 5.1, o prefixo gera duas
  linhas de CommandNotFound no stderr. Bash com `errexit` herdado (`BASH_ENV`, `bash -e`) sai com 127.
  (#595, REQ-2026-10-20)
- **Codex e Gemini: o guard não sai mais duplicado no mesmo evento.** Em `InjectCodexHooks` e
  `InjectGeminiHooks`, o merge rodava antes da migração, o que deixava dois comandos iguais no grupo
  dos guards de git-branch e de credencial. (#595)
- **O sinal de atenção mostra a pergunta real do AskUserQuestion**, lida de
  `tool_input.questions[0].question`. Antes, esse campo do payload real era ignorado. (#592)
- **`guard_binary_probe` não confunde mais o estouro do próprio prazo de 5 s com "trackfw ausente do
  PATH".** Quando a sonda estoura o prazo, a regra não acusa nada, em vez de afirmar que o hook vai falhar aberto.
  (#590, #589)

## [10.0.0] - 2026-10-18

### ⚠️ BREAKING

- **`trackfw branch new` cria a branch a partir da branch padrão do remoto, não mais do HEAD
  atual.** Antes de criar, o comando faz `fetch` de `origin` (avisa e segue se falhar) e parte de
  `origin/<branch padrão>` — `main`, `master` ou o que o remoto declarar —, sem rastreá-la
  (`--no-track`). Uma branch nova deixa de herdar em silêncio os commits da branch em que você estava,
  e nasce atualizada mesmo quando a `main` local está atrás.
  **Para migrar:** quem empilha de propósito passa a usar `trackfw branch new <tipo>/<slug> --from HEAD`
  (ou `--from <branch|tag|sha>`). Alterações não commitadas que conflitem com a base fazem o comando
  parar com orientação (commit, stash ou `--from HEAD`); sem remoto `origin`, idem.
  `--dry-run` passa a mostrar a base que seria usada. (#585, REQ-2026-09-12)

### Changed

- **O guard bloqueia `git worktree add <caminho>` quando isso cria uma branch implícita** a partir do
  HEAD (sem `-b`, sem branch/commit existente, inclusive com `--orphan` ou `--lock --reason`). Continuam
  liberados `git worktree add <caminho> <branch-existente>`, `<caminho> <commit>` e `--detach`. (#585)
- `trackfw push` e `trackfw ship` passam a orientar `trackfw branch new` em vez de `git checkout -b`. (#585)

### Security

- **`--from` do `branch new` não vira mais opção do `git`.** O valor é resolvido para um commit
  (`git rev-parse --verify --end-of-options`) antes do checkout, que recebe o SHA; valores começando com
  `-` ou que não resolvem são recusados sem tocar no repositório. (Encontrado no red-team antes da
  release — nenhuma versão publicada tinha o `--from`.) (#585)

## [9.8.0] - 2026-10-18

### Changed

- **O guard bloqueia `git add` com escopo implícito, ligado por padrão.** `git add` e `git stage` sem caminho
  (`-A`, `--all`, `-u`, `--update`, sem operando) ou com alvo que é a raiz inteira (`.`, `./`, `..`, `:/`,
  `:(top)`, só exclusões como `:!x`) — inclusive misturado com outros caminhos, depois de `sudo`, entre
  parênteses ou com redirecionamento — são bloqueados com a orientação de listar com `git status --short` e
  estagiar por caminho. Passam: arquivos e diretórios nomeados (inclusive `git add -A docs/`), `-p`/`-i` e
  `-n`. A denylist nativa do Amazon Q ganha o mesmo padrão e o template de skill passa a instruir caminho
  explícito. Formas que dependem de expansão do shell (`$(…)`, aliases, `git add '*'`) ficam declaradas fora de
  alcance. (#576, REQ-2026-09-05)
- **`model:` dos agentes do Claude sai sempre entre aspas** (`model: "claude-opus-5"`), para que valores como
  `null`, `true` ou `0x10` continuem sendo texto. Quem já tem agentes instalados vê essa diferença no próximo
  `trackfw update harness` ou `agents update`. (#582, REQ-2026-08-30)

### Fixed

- **Valor de `agent_models` validado antes de gravar.** Fora de `[a-zA-Z0-9._:@/+-]` (espaço, `&&`, `#`, `{`,
  aspas), `init`, `agents install`/`update`, `update harness` e `agents third-party` falham nomeando a chave e
  não gravam nenhum arquivo; `trackfw agents models` marca a linha como `[invalid]` e sai com código ≠ 0. Ids
  Bedrock (`…-v1:0`), Vertex (`…@data`) e `openai/gpt-5` continuam aceitos. (#582, REQ-2026-08-30)
- **Nome e descrição do agente em YAML válido.** Um `display_name` como `Zeus: danger` em
  `~/.trackfw/identity.json` quebrava o frontmatter dos agentes; agora é escrito com aspas quando necessário
  (nomes comuns ficam iguais) e caractere de controle no arquivo é recusado. (#582)
- **Razão de bloqueio de `git reset --hard` saía como JSON inválido.** (#576)

## [9.7.0] - 2026-10-17

### Added

- **Regra `project_foreign_write_windows` (só aviso).** No Windows, o `trackfw validate` lê a DACL da raiz do
  projeto e do `.trackfw\` e avisa quando outro usuário pode escrever, apagar ou trocar permissões ali — por ACE no
  próprio diretório ou herdável para arquivos ou subpastas. O aviso nomeia o caminho e os SIDs e imprime o
  remédio: mover o projeto para dentro do perfil ou, com `icacls`, conceder a você mesmo (`/grant`) **antes** de
  remover o SID alheio (`/remove:g`), para não se trancar fora do projeto. Erro ao ler a DACL também vira aviso.
  Fora do Windows, a regra não existe. (#567, #572, REQ-2026-09-03)

### Fixed

- **Proveniência de terceiros no Windows.** Um artefato aprovado e íntegro era acusado como sem proveniência
  quando o caminho tinha nome curto 8.3 (`C:\Users\RUNNER~1\…`), e o adulterado caía no ramo errado. A chave
  agora é calculada na mesma forma canônica dos dois lados; chave com `..` nunca casa com entrada forjada.
  (#565, REQ-2026-09-03)
- **Guard de entrada do instalador de integrações recusa travessia com `\`.** Destinos relativos e sob `~/`
  com segmento só de pontos/espaços (`..`, `.. `, `...`) separados por `/` ou `\` são recusados já na entrada,
  não só na segunda camada. (#566, REQ-2026-09-03)
- **Agentes renderizados a partir de fonte CRLF saem em LF.** Num checkout do Windows os assets embutidos chegam
  em CRLF; os caminhos de skill e de agente sem identidade emitiam CRLF. (#570, REQ-2026-09-03)
- **0600 no Windows deixa de ser fingido.** O NTFS ignora o modo pedido; o trackfw declara o limite e o aviso
  acima diz a verdade sobre quem pode escrever. (#567)

## [9.6.0] - 2026-10-15

### Added

- **Regra `home_divergence_windows` (só aviso).** No Windows, quando `HOME` e o home do sistema (`USERPROFILE`)
  divergem, o `trackfw validate` avisa nomeando os dois caminhos, onde o trackfw grava e audita o guard do Claude Code,
  e quais CLIs seguem sob `HOME` por não terem sido medidos (Codex, Gemini, Cursor, Copilot, Kiro; Windsurf não
  medido). Diferença só de caixa ou de barra final não conta. Fora do Windows, silêncio. (#562, REQ-2026-09-01)

### Fixed

- **Guard global, agentes e skills globais do Claude Code no lugar que o Claude Code lê.** No Windows, com `HOME` ≠
  `USERPROFILE`, o `trackfw update harness` gravava o guard sob `HOME`, o Claude Code lê `USERPROFILE`, e o
  `trackfw validate` dizia que estava tudo certo — o guard ficava inerte sem aviso. Agora escritor e auditor usam o
  mesmo resolvedor: `CLAUDE_CONFIG_DIR` (absoluto; `settings.json` na raiz dele, em qualquer SO) → no Windows,
  `USERPROFILE\.claude` → senão `~/.claude` como antes. Vale também para `~/.claude/agents` e `~/.claude/skills`.
  O guard antigo sob `HOME` é relatado, nunca apagado; `CLAUDE_CONFIG_DIR` relativo é recusado. Rode
  `trackfw update harness` para regravar. Fora do Windows e sem `CLAUDE_CONFIG_DIR`, nada muda. (#562, REQ-2026-09-01)

## [9.5.0] - 2026-10-12

### Added

- **`trackfw branch prune --remote`.** Apaga no `origin` as branches remotas já integradas, só quando há PR mergeado
  (não fork, na branch padrão) cujo head contém o tip remoto, e sempre com
  `git push --force-with-lease=refs/heads/<b>:<sha avaliado>` — se a branch avançou depois da avaliação, não apaga.
  Opt-in; sem `--apply` só relata. Mantém PR aberto, base de PR aberto, branch protegida e a branch padrão. Fetch que
  falhou ou estourou o prazo, forge indisponível ou truncado, proteção ilegível ou URL de push diferente da de fetch
  bloqueiam toda remoção remota. A heurística de conteúdo nunca autoriza apagar no remoto. O guard passa a apontar esse
  comando para `git push --delete`/`-d`/`:<branch>` (continua bloqueando). (#559, REQ-2026-10-10)
- **Prazo nas operações de rede: `TRACKFW_NETWORK_TIMEOUT` (padrão 60 s) e `TRACKFW_PUSH_TIMEOUT` (padrão 30 min).**
  Valores `0`, negativos, acima de 24 h ou inválidos geram aviso e usam o padrão.

### Fixed

- **Um `git fetch` pendurado travava `push`, `ship`, `branch prune` e `release tag` sem limite** (70 min medidos).
  `fetch`, `ls-remote` e as chamadas não interativas ao `gh` têm prazo; o `git push` tem teto próprio e, em HTTPS,
  limite de inatividade; em macOS e Linux, fora de terminal interativo, o processo neto (`ssh`) é encerrado junto. No estouro, `push`/`ship`/`prune` seguem com aviso
  que nomeia o prazo; `release tag` recusa quando não consegue confirmar que a tag não existe no remoto (antes, a falha
  do `ls-remote` era lida como "tag ausente") e avisa estado incerto se a publicação estourar. A chamada à API do
  Linear também ganhou prazo. `gh pr create`, interativo, continua sem prazo. (#559, closes #556)
- **`branch prune` usa a branch padrão do forge**, depois a de `origin/HEAD`, e não mais o literal `main`: num
  repositório `master` ele recusava tudo. (#559)

## [9.4.3] - 2026-10-10

### Fixed

- **Remover a fiação do guard passa a ser violação.** Apagar `hooks.PreToolUse` do `.claude/settings.json`, ou
  trocar `trackfw guard credential`/`git-branch` por `true`, deixava a saída do `trackfw validate` idêntica byte a
  byte. A nova regra `guard_wiring_removed` compara cada tupla (arquivo, evento, matcher, guard) dos arquivos de hook
  de projeto com a cópia em `origin/<branch padrão>`: tupla presente lá e ausente no disco é violação, também em
  LENIENT MODE e fora da isenção de baseline. Cobre ainda matcher estreitado e chave de desligamento ativa
  (`disableAllHooks`, `hooksConfig.enabled: false`, `"enabled": false` no Kiro, `[features] hooks = false` no Codex
  rastreado). Hook que nunca foi instalado continua silencioso, e as formas legadas que o `trackfw update` emite são
  reconhecidas como equivalentes. `.claude/settings.local.json` com `disableAllHooks: true` é verificado no disco. As regras de `git_branch_guard`
  passam a ser ancoradas também. Resíduos declarados no ADR-2026-10-10 (escopo global, `origin` removido ou
  redirecionado). (#557, REQ-2026-09-02)

## [9.4.2] - 2026-10-09

### Fixed

- **Verificação de conteúdo dos canais na release.** O passo que inspeciona os pacotes publicados usava `pip download`:
  lia o índice simples do PyPI (cache de 600 s — reprovou falsamente na 9.3.3 e na 9.4.1) e baixava só a wheel da
  plataforma do runner, inspecionando 1 de 8. Agora lista as wheels pela JSON API, baixa as 8 de
  `files.pythonhosted.org` conferindo o sha256, tenta de novo com prazo de 900 s (também no `npm pack`) e reprova na
  hora conteúdo errado, hash divergente ou plataforma inesperada. (#552, REQ-2026-10-09)

## [9.4.1] - 2026-10-09

### Fixed

- **`trackfw roadmap new` não sobrescreve mais a roadmap que o `trackfw req new` criou.** Com roadmap de mesmo nome em
  qualquer estado (e, em `by_agent`, em qualquer agente), o comando avisa, não escreve e repara o vínculo; `--req` de
  outra REQ não cria vínculo falso; `--force` só recria no mesmo caminho. O protocolo gerado (AGENTS.md, GEMINI.md,
  CLAUDE.md, Copilot, Windsurf, Cursor) passa a ensinar `req new` → `roadmap move` → `branch new` — rode
  `trackfw update` para atualizar o texto. O vínculo REQ↔roadmap é gravado com `/` também no Windows. (#550,
  REQ-2026-09-09)
- **`push`/`ship` só avisam sobre branches do `origin`.** Em repositório com dois remotes, branches de `upstream` eram
  apresentadas como trabalho não mesclado; e `origin/fix/HEADER-...` era silenciada por conter "HEAD". Relatado por
  @lourivalgarciajunior. (#549, closes #547)

## [9.4.0] - 2026-10-08

### Added

- **`req_done_open_criteria` mostra quantas REQs isentas são herdadas do upstream.** Num fork com remote `upstream`
  (diferente do `origin`), a linha agregada ganha `(K inherited from upstream/<ramo>)`, por basename contra o
  `req_dir` do próprio upstream. Sem `upstream`, a saída é byte-idêntica. Nenhuma decisão da regra muda. Relatado
  por @lourivalgarciajunior. (#545, closes #542, REQ-2026-10-08)

### Fixed

- 🔴 **Credential guard no Windsurf e no Amazon Q.** `init`/`update` instalam o guard em Windsurf `pre_run_command` e
  `pre_write_code` (projeto e harness global `~/.codeium/windsurf/hooks.json`) e em Amazon Q `preToolUse`
  `execute_bash` e `fs_write`; o `validate` deixa de silenciar esses arquivos. (#543, REQ-2026-10-06)
- 🔴 **Bypasses do credential guard em modo `block`, inclusive no Claude Code.** O guard lê o payload por JSON
  (`command`/`command_line` em qualquer profundidade, com BOM); a isenção de `> /dev/null` vale só para `echo`/`printf`
  simples. Antes passavam: Write/Edit com credencial e `> /dev/null` no conteúdo, `cat "arquivo"` entre aspas,
  `| tee arquivo > /dev/null`, `dd`, `python -c`. Em `block`, um `curl` com token literal e saída em `/dev/null` passa
  a bloquear. (#543)
- 🔴 **Windows: caminho Git Bash e redirecionamento com letra de unidade.** `cat /c/Users/...` (e `/C/`, `/cygdrive/c/`)
  e `> C:\...` agora são varridos; um ADS nomeado (`arq:stream`) varre o arquivo base. Tradução só no Windows e
  fora do PowerShell. Relatado por @lourivalgarciajunior. (#546, closes #544)

## [9.3.3] - 2026-10-08

### Fixed

- 🔴 **O `trackfw init --ai-tools <cli>` instala o hook de guard de cada CLI pedido na primeira execução.** Antes, 7 de 8
  CLIs (Codex, Gemini, Kiro, Copilot, Cursor, Windsurf, Amazon Q) ficavam sem guard na 1ª execução, porque a detecção
  rodava antes de o `init` criar os arquivos que ela procura; o Kiro não recebia nunca. O `agents|skills install`
  tinha o mesmo defeito. A injeção agora é feita pelo nome do CLI pedido. (#539, REQ-2026-10-07)
- 🔴 **No PowerShell, toda saída ≠ 0 do `trackfw` faz o hook negar.** A linha da 9.3.2 só falhava fechada com o binário
  ausente; um `trackfw` presente que saía 1 ou 3 (ex.: versão antiga sem `guard`) atravessava e o guard liberava.
  Linha nova da família PowerShell/POSIX: `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard <nome>;
  LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>${null-/dev/null}; exit $LASTEXITCODE` — sai 0 só quando
  o `trackfw` sai 0, e 2 em todo outro caso, em sh, bash, Git Bash e PowerShell 5.1. Rode `trackfw update` e
  `trackfw update harness` para migrar; o `validate` avisa a linha anterior. Relatado por @lourivalgarciajunior.
  (#540, fecha #538)

## [9.3.2] - 2026-10-07

### Fixed

- 🔴 **A linha de hook dos guards falha fechada quando o `trackfw` não está no PATH** de quem executa o hook (app
  GUI no macOS, máquina nova, binário removido). Antes, o hook saía com 127 — erro não bloqueante — e o guard
  desligava sem aviso. Linha nova (ADR-2026-10-04, D11), medida 2/2/0 (ausente/nega/libera) em sh, bash, Git
  Bash, PowerShell 5.1 e `cmd`:
  - Claude Code, Codex, Gemini, Cursor, Copilot, Windsurf:
    `$LASTEXITCODE=2 2>${null-/dev/null}; trackfw guard <nome>; LASTEXITCODE=$((2*!!$?)); exit $LASTEXITCODE`
  - Kiro, Amazon Q: `trackfw guard <nome> || exit 2`

  Rode `trackfw update` (e `trackfw update harness` para os hooks globais) para migrar; o `validate` avisa
  configs com a linha anterior. No PowerShell 5.1 a linha imprime um `CommandNotFound` no stderr a cada
  execução (custo aceito). (#536, fecha #535)

### Changed

- O JSON gerado para configs de hook deixa de escapar `>` e `&` como `\u003e`/`\u0026`. (#536)

## [9.3.1] - 2026-10-07

### Fixed

- **O `validate` não avisa mais "PowerShell is not covered" nos grupos `Read` e `Write|Edit`** do credential
  guard do Claude Code. O aviso de matcher da 9.3.0 só vale para grupos de hook de shell (matcher com
  `Bash`); a saída canônica do `trackfw init` gerava dois avisos que o `trackfw update` não limpava.
  Relatado por @lourivalgarciajunior. (#533, fecha #530)

## [9.3.0] - 2026-10-07

### Added

- **`trackfw guard git-branch` e `trackfw guard credential`.** Os guards de hook passam a ser
  subcomandos do binário, em Go, em vez de scripts `.sh`. O comportamento é o do `.sh` (paridade
  verificada por gate contra a versão congelada do script), e todo erro sob `guard` sai com 2, inclusive
  subcomando inválido. Os hooks executam no Windows, onde antes o `.sh` não rodava na maioria dos CLIs
  de agente. (#527, REQ-2026-09-05)
- **Linha de hook por família de shell.** Claude Code, Codex, Gemini, Cursor, Copilot (campo `command`)
  e Windsurf recebem `trackfw guard <nome>; exit $LASTEXITCODE`; Kiro e Amazon Q, `trackfw guard <nome>`.
  O sufixo preserva o exit 2 no PowerShell, que sem ele vira 1. (#527)
- **O `validate` relata se o hook pode executar**, não só se o arquivo existe: linha exata por CLI;
  sonda de `trackfw guard --help` no `trackfw` resolvido; no Windows, o shim `.ps1` do npm sob
  `ExecutionPolicy Restricted` e o `trackfw` que o Git Bash de login resolve (o perfil põe `~/bin` na
  frente do PATH). Regra nova `trackfw_binary_in_project_root`: `trackfw.exe`/`.cmd`/`.bat` na raiz do
  projeto (o `cmd.exe` procura no cwd antes do PATH). Windsurf e Amazon Q passam a ser lidos. (#527, #528)
- Provado com CLI de agente real no Windows 11: **Claude Code** e **Codex** negam `git push` pelo guard e
  liberam `git status`. Kiro não medido (sem CLI para ARM64); Copilot e Amazon Q não verificados. (#528)

### Changed

- 🔴 **Os `.sh` dos guards viram invólucros** que chamam `trackfw guard <nome>`. Sem `trackfw` no PATH, ou
  com um `trackfw` sem o subcomando `guard`, eles saem 2 (falha fechada). Atualize o `trackfw` antes de
  rodar `trackfw update`. (#527)
- **`trackfw update` migra** as configs de hook antigas para a linha nova, e o matcher `Bash` dos guards
  do Claude Code para `Bash|PowerShell`. (#527, #528)
- 🔴 **Novas violations no `validate`** podem aparecer em projetos existentes: binário `trackfw` na raiz,
  `trackfw` sem `guard` no PATH quando a config já usa a linha nova, e o shim `.ps1` sob `Restricted`.
  Configs que ainda apontam para o `.sh` recebem um aviso (warning). (#527, #528)
- **Remoção de aspas na palavra de comando do guard git-branch:** `"git" push`, `git "push"`, `g""it push`
  e `"C:\Program Files\Git\bin\git.exe" push` passam a ser bloqueados. Revê em parte a ADR-2026-08-12;
  `${IFS}`, chaves, barra invertida e `$(…)` continuam fora. (#527)

### Fixed

- **O hook do Claude Code não disparava no Windows**: lá a ferramenta de shell é `PowerShell`, e o
  matcher era só `Bash`. (#528)
- **`&` não separava comando no guard git-branch** (`echo ok & git push` passava); `& git push` e
  `git.exe push` também passam a ser bloqueados. Redirecionamentos como `2>&1` continuam liberados. (#527)
- **Barra invertida dentro de aspas duplas** segue a regra POSIX no guard (só escapa `$`, `` ` ``, `"`,
  `\` e newline). (#527)
- **O sinal de atenção do credential guard** só é gravado dentro da raiz do projeto, sem seguir symlink. (#527)

## [9.2.0] - 2026-10-04

### Added

- **Critério de aceite caducado.** Um critério que ficou permanentemente inverificável (o artefato foi
  removido, ou o número literal caducou) agora fecha sem afirmar algo falso. A caixa continua `- [ ]` e
  ganha, logo abaixo, uma linha indentada `Caducou: <motivo>`. O `barrier` conta esse critério como
  **lapsed**, e não como unmet, e mostra a justificativa (`line N: Caducou: …`; `lapsed_details` no
  JSON). Um ML só de critérios caducados continua bloqueado. Não há estado novo de roadmap. (#519,
  fecha #514)
- **Regra `req_done_open_criteria` (warning).** Acusa REQ `Done` com critério `- [ ]` sem `Caducou:`. O
  corte é em 2026-10-04, a data de entrada da regra, e REQs anteriores ficam isentas numa única linha
  agregada. (#519)
- **`trackfw roadmap show --json`** ganha o campo `lapsed`. (#519)
- **`trackfw branch prune` consulta o estado do PR no GitHub.** Uma consulta por execução, com `--repo`
  derivado do `origin`; um PR mergeado cujo head contém o tip libera a branch. Branch nunca empurrada
  nunca é apagada. Sem `gh` ou com resposta truncada, o comando mantém o veredito por conteúdo e diz
  por quê. O aviso de "unmerged changes" do `push`/`ship` usa a mesma avaliação. Medido num
  repositório real: de 52 branches, a liberação passou de 1 para 49. (#515, fecha #481)
- **`make falsify-recalibrate RUN=<id>`.** Recalibra os pesos do balanceador de falsificação a partir de
  um run de CI, que agora grava o arquivo de tempos em todo shard. O gerador imprime
  `N de M rotulos sem peso calibrado (X%)`. (#517, fecha #403)

### Changed

- 🔴 **Só `[x]`/`[X]` contam como critério atendido.** `[~]`, `[-]`, `[?]` e qualquer outra caixa
  contavam como atendidos, sem justificativa. Agora contam como pendentes, e o `barrier` nomeia a linha
  ("unrecognized checkbox"). (#519)
- 🔴 **`roadmap show --json`: o campo `unmet` não inclui mais critérios caducados.** Quem precisa do
  total antigo soma `unmet + lapsed`. Isso só afeta documentos que usam `Caducou:`. (#519)
- **`trackfw branch new` só aceita roadmap em `wip/`.** Uma branch existente é governada por `wip/` ∪
  `blocked/`, e por `done/` só pelo vínculo escrito ou quando a própria branch moveu o roadmap. Quando
  a base não é resolvível, o comando avisa (`branch_done_scope_unverifiable`). (#500, fecha #494 e
  #490)
- **A exigência de `## Wave 0` ganhou corte por data.** Ela vale só para roadmap datado a partir de
  2026-09-18 (a ADR que a criou), no `move … done` e na regra `roadmap_wave0_required`, com isenção
  visível. Roadmaps antigos voltam a poder ir para `done/`. (#519)
- **ADR é identificado pelo prefixo `ADR-`** num primitivo único, usado também pelo `serve` e pelo
  `discover`. (#503, fecha #471)
- **O gerador pergunta antes de escrever um segundo workflow de governança** no projeto. (#482)

### Fixed

- **Barrier:**
  - um gate que reentra no mesmo (roadmap, wave) é recusado, em vez de recursar sem limite (#486);
  - uma linha de gate incompleta reprova antes de executar, e um marcador dentro de exemplo deixa de
    virar gate (#495, fecha #491).
- **Cerca de código não terminada** deixa de apagar em silêncio um ML pendente (#492, fecha #476), e o
  `ParseWaves` passa a respeitar a máscara de cerca (#475, fecha #470).
- **`doctor`:** o aviso de workflow duplicado sai de dentro do `switch cfg.CI` (#488, fecha #484).
- **`discover`:** a declaração do `trackfw.yaml` vence a sonda de caminho convencional (#498).
- **Guard de branch sem `jq`:** extrai o comando por um parser JSON em awk e falha fechado. A tabela de
  testes roda com e sem `jq` (#510, fecha #507).
- **`traceid_orphan_req`** deixa de reprovar estado correto, e o baseline deixa de ser o mecanismo de
  convivência (#477).
- **Driver de falsificação paralelo:** cada chunk tem limite de tempo, com `FAIL` nomeado e a árvore de
  processos impressa (#506, fecha #504).
- **Gate de pins no Windows:** o `pin7` afirma o comportamento guardado da regra (o bit de execução
  não é representável no NTFS), e os pins 8–20 voltam a rodar lá (#522, fecha #421).

### Internal

- O ratchet da lista de falhas conhecidas de Windows aperta numa direção só (#479). O teste do
  `branch new` usa uma fixture sintética (#509).
- `CONTRIBUTING.md` publicado: Discussion antes de implementar issue com `req-aberta`, e gate vermelho
  não mergeia (#512). O README diz que os hooks nativos de Windows estão planejados, não em andamento
  (#521).

## [9.1.0] - 2026-09-29

### Added

- `trackfw roadmap show --json` emite as waves e o **status de ML normalizado**. As 292 grafias de
  status encontradas no corpus viram **3 categorias**, e o consumidor deixa de reimplementar o
  dialeto — cujas regras não são óbvias (marcador pelo primeiro token, vocabulário fechado, `U+FE0F`
  tolerado, marca combinante recusada, cerca de código ignorada, CRLF normalizado). (#461, parte 2 da #407)

### Fixed

- **`trackfw init` reexecutado deixa de destruir o `trackfw.yaml`.** Ele sobrescrevia a config com o
  template fixo, sem ler nem mesclar. O dano não era a perda do arquivo: num repositório real, a
  perda de `governance_mode: lenient` fez o `validate` ir de **170 warnings / exit 0** para
  **156 violations / exit 1** — um repositório conforme passou a ser reprovado. Agora o `init`
  preserva todo valor existente, **inclusive os comentários**, e acrescenta só as chaves ausentes.
  (#467, fecha #445)
- **`trackfw context` deixa de reportar `ADRs (0)` onde o `status` reporta 145.** O `context` lia
  apenas a raiz de cada `adr_dirs`, sem descer nas subpastas de estado — e chegava a declarar zero
  ADRs e **nomear um ADR** na mesma saída. Como o `context` é o comando que a documentação manda o
  agente rodar primeiro, o efeito era induzir a conclusão de que não há decisões arquiteturais
  registradas. Corrigido por ponto único compartilhado com o `status`, com dedup por caminho
  absoluto. (#469, fecha #450)
- `trackfw adr list` deixa de responder *"No ADRs found"* e `req new` deixa de criar rascunho de ADR
  duplicado, em projetos com ADRs em subpastas de estado. (#469)
- A direção **Roadmap → REQ** passa a classificar vínculo stale, com o predicado correto — não o
  espelho literal da direção inversa. (#464, fecha #452)
- O gate da **Wave 0** aceita prosa entre `**Gates da wave:**` e a cerca de código, e a mensagem
  passa a **dizer a causa** em vez de culpar o conteúdo do gate. (#462, fecha #460)
- A **contenção de escrita** passa a recusar **junção do Windows**, não só symlink. (#463, fecha #444)
- O `trackfw-validate.yml` deste repositório alinha o gatilho ao template, eliminando execução
  duplicada por push em PR. (#459)

### Internal

- As 3 variáveis MSYS do shim do `gh` ganham guarda: elas não eram exercitadas por CI nenhum, e
  removê-las não reprovava nada. (#466, fecha #308)
- Governança: fechamento das REQs de #452, #445, #450 e da contenção do Windows. (#465, #468, #472)

### Notas de atualização

Nenhuma mudança quebra compatibilidade, mas **dois números observáveis mudam** — e este projeto já
aprendeu que número que muda sozinho entre versões gera issue:

- **A contagem de ADRs sobe** em repositórios cujos ADRs vivem em subpastas de estado. É a correção
  aparecendo, não regressão: eles sempre estiveram lá e não eram contados. O `Governance score` sobe
  **20 pontos** nesses projetos, pela mesma razão.
- **`trackfw init` reexecutado não redefine mais a config.** Quem dependia do `init` para restaurar
  os defaults precisa apagar o `trackfw.yaml` antes — comportamento antigo não era intencional.

**Limite conhecido, declarado:** qualquer `.md` dentro de `adr_dirs` continua sendo contado como ADR
(um `NOTAS.md` soma 1 à contagem). É critério de identificação, causa distinta da corrigida aqui, e
está registrado em #471.


## [9.0.1] - 2026-09-27

### Fixed

#### 🔴 O sinal de atenção silenciava no Windows quando `trackfw.yaml` estava em CRLF

`trackfw init` e `discover --init` gravam `scripts/trackfw-attention-signal.sh` a partir de um
literal embutido no binário. Esse literal extraía o `roadmap_dir` do `trackfw.yaml` **sem** remover
o `\r` das terminações de linha do Windows — os dois `tr -d` do pipeline removem apenas aspas, e a
validação de caminho rejeita caminho absoluto e `..`, mas **não** caracteres de controle.

O efeito não era erro: era **silêncio**. Com `roadmap_dir: docs/roadmaps` em CRLF, o valor saía
`docs/roadmaps\r`, o `mkdir -p` criava um diretório **com CR no nome**, o `.trackfw-attention.json`
era gravado lá, e o `trackfw serve` procurava em `docs/roadmaps/` — sem encontrar.

Corrigido em **três** sítios (`attentionSignalScript`, `attentionCleanupScript` e
`credentialGuardProjectTail`), que compartilhavam o bloco byte-idêntico.

**Quem é afetado:** qualquer projeto no Windows cujo `trackfw.yaml` tenha sido salvo com terminações
CRLF — o que o Bloco de Notas faz por padrão. **Remédio:** atualizar para a 9.0.1 e rodar
`trackfw update`, ou normalizar o `trackfw.yaml` para LF.

#### A correção do CRLF nunca alcançava o script que o produto distribui

A correção equivalente de `v8.x` havia sido aplicada apenas na cópia versionada do repositório do
trackfw, não no literal embutido. Como o gate que a protegia varria somente `scripts/*.sh`, o sítio
que **distribui** ficava fora do seu campo de visão, e uma reexecução do gerador desfazia a correção
silenciosamente.

Agora o gate varre também os literais embutidos, e um teste compara **os 5 pares** literal ↔ cópia
versionada, reprovando na divergência.

### Internal

- O discriminante do gate de CRLF passou a ignorar linhas de comentário: uma menção à forma de
  normalização **em comentário** fazia o gate aprovar um pipeline não corrigido.

---

## [9.0.0] - 2026-09-27

> **Três mudanças de comportamento sobem juntas nesta major.** Nenhuma delas é adição de
> funcionalidade — o intervalo desde a `v8.0.1` tem **34 commits e zero `feat`**. O major existe
> porque a primeira delas **muda o código de saída** de quem já está onboardado, e SemVer trata isso
> como incompatível independentemente do tipo de commit.

### ⚠️ Mudança 1 de 3 — `governance_mode: lenient` exige `lenient_until`

**Consumidores onboardados por `trackfw discover`** cujo `trackfw.yaml` declara
`governance_mode: lenient` **sem** `lenient_until` passam a ser tratados como `strict` a partir
desta versão.

**Efeito:** `trackfw validate` que antes saía `RC=0` (leniente sem prazo) pode passar a sair `RC≠0`,
reprovando violações que ficavam silenciosas.

**Remédio em uma linha:** declare um prazo explícito — `lenient_until: "YYYY-MM-DD"` com data dentro
dos próximos 730 dias — ou remova `governance_mode: lenient` para operar em modo estrito desde já.

### ⚠️ Mudança 2 de 3 — o casamento branch↔roadmap passa a aceitar por sobreposição de tokens

`branch_has_wip_roadmap` e `trackfw branch new` erravam **nas duas direções**, e a direção *restrito
demais* não tinha critério de aceite nenhum até esta versão: **29 de 205** branches governadas deste
repositório eram rejeitadas apesar de terem roadmap legítimo — **14%**. Reportado de fora, na #273,
por um consumidor cuja medição independente chegou ao mesmo lugar.

O casamento agora é a **união** de duas regras: a substring que já existia **mais** sobreposição de
tokens (mínimo de 2 tokens de 3+ caracteres).

🔴 **O modo é ADITIVO, e isso é garantia estrutural, não empírica:** o conjunto novo é
**superconjunto por construção** do anterior. Nenhuma branch que era aceita passa a ser rejeitada.

**Remédio:** nenhum. Se algo era aceito antes, continua. Se era rejeitado sem motivo, passa a ser
aceito.

**Efeito colateral declarado:** `trackfw branch new` grava o vínculo em
`<roadmap_dir>/.trackfw-branch-links.json`. É **estado por checkout** e o `trackfw init` passa a
acrescentá-lo ao `.gitignore` gerado. Quem já está onboardado e não vai rodar `init` de novo: o
arquivo é local, e um clone, um fork ou o CI nunca o têm — por desenho. A inferência pelo nome da
branch é o caminho para essa população.

### ⚠️ Mudança 3 de 3 — ID pelado deixa de contar como vínculo de REQ

Um campo como `roadmap: ROADMAP-2026-01-01-alguma-coisa` (só o identificador, sem caminho) **contava
como vínculo** e não conta mais; o mesmo vale para placeholders como `none` e
`<!-- preencher depois -->`. A regra passa a exigir um caminho real.

**Efeito:** `trackfw validate` pode acusar `has no linked Roadmap` em REQs que antes passavam.
Medido no corpus deste repositório: de **12 para 13** REQs acusadas, e **zero vínculo legítimo
perdido**.

**Remédio:** substitua o identificador pelo caminho —
`roadmap: "docs/roadmaps/wip/ROADMAP-….md"`. Se a REQ genuinamente não tem roadmap, considere se ela
não deveria estar fechada: das 13 órfãs deste repositório, **12 eram decisões já encerradas**.

🔴 **REQs criadas antes de 2026-09-03 estão isentas por data de corte**, e a isenção é **anunciada em
voz alta** pelo `validate` — não é silenciosa. O corte está declarado em
`internal/validator/validator_req_roadmap_cutoff.go`.

### Added

- `trackfw req new` cria a REQ **e o roadmap no mesmo ato**, com o vínculo escrito nos dois sentidos.
  `--no-roadmap` continua permitindo o caminho de decisão pura, sem atrito.
- `trackfw roadmap new --from-req` passa a escrever o vínculo **de volta** na REQ.

### Fixed

- `trackfw req move` passa a sincronizar o campo `req:` do roadmap pareado, como o `roadmap move` já
  fazia. Em layout com subpastas de estado, o vínculo ficava apontando para um caminho inexistente —
  **78 violações de `stale state path`** congeladas no baseline de um consumidor (#439).
- `roadmap move ""` movia o primeiro roadmap encontrado (`strings.Contains(x, "")` é sempre
  verdadeiro), e o nome **completo e exato** movia o irmão maior quando o stem era prefixo dele.
- `npm/package-lock.json` estava em **7.6.0** enquanto o `package.json` ia em 8.0.1 — duas majors de
  defasagem. Os dois passam a ser escritos juntos.

---

## [8.0.1] - 2026-09-17

Duas correções, ambas com efeito em quem já usa a v8. **Patch de propósito:** correção de segurança
deve alcançar também quem pina `~8.0.0`, que não receberia uma minor.

### ⚠️ Duas mudanças de comportamento — leia antes de atualizar

O número da versão não sinaliza isso, então está aqui. **Nos dois casos a falha é uma recusa
nomeada, que diz o que fazer — não uma quebra silenciosa.**

**1. `trackfw sync --to=jira` recusa a combinação `jira_base_url` na config + `JIRA_TOKEN` no ambiente.**

Se você mantém a URL do Jira no `trackfw.yaml` e o token como secret de CI — que é a boa prática —,
defina `TRACKFW_JIRA_ALLOW_MIXED_ORIGIN=1` **no ambiente do CI** (não no `trackfw.yaml`). Uma linha,
uma vez.

Motivo: nessa combinação, **um PR que edita apenas o `trackfw.yaml`** redirecionava o POST autenticado
e entregava o `Authorization: Basic base64(email:token)` para um host escolhido. O atacante não
precisava tocar em código nem ler o secret. As combinações `(config, config)` e `(env, env)`
continuam funcionando sem nenhum passo extra.

**2. `req_dir` apontando para fora da raiz do projeto passa a ser recusado.**

Vale para `sync`, `validate` e `status` — não só para o `sync`. Inclui travessia por `../`, caminho
absoluto fora da árvore e **symlink** que aponte para fora (a verificação é física, não lexical).

Se você usa REQs num diretório compartilhado fora do repositório, este release o bloqueia. **Não
medimos se esse uso existe** — se for o seu caso, abra issue: a saída provavelmente é a mesma do item
1, opt-in fora da árvore em vez de recusa dura.

### Fixed

- **`jira_base_url` do repositório virava destino de POST autenticado sem validação** (#380). A URL
  passa a ser validada (`url.Parse`, `https` exigido, `url.JoinPath` no lugar de concatenação) e há
  política de redirect: o stdlib do Go já removia o `Authorization` em redirect para hostname
  diferente, mas **preservava** em redirect para o mesmo hostname em porta diferente — esse caminho
  agora é bloqueado.
- **`trackfw sync` enumerava REQs por caminho literal `docs/req/*.md`**, ignorando o `req_dir`
  configurado e o layout `by_agent` (#268). Num projeto com `req_dir` diferente, o `sync` via zero
  REQs reais e podia **criar issue no Linear/Jira a partir de arquivos residuais**, injetando o id de
  volta neles. Passou a resolver pelo mesmo ponto único que o `validate` usa.

### Internal

- Gate de mutação de árvore deixou de usar lista fixa de gates e passou a classificar na execução, de
  modo que um gate novo nasce dentro da cobertura; e passou a comparar **conteúdo** em vez do código
  de status do `git status --porcelain`, que é cego a alterações em arquivo já modificado.
- `Run-Capture` da suíte de Windows drenava stdout e stderr em sequência, travando o job até o
  timeout em vez de reprovar (#372).

## [8.0.0] - 2026-09-16

**Uma implementação, em Go, entregue por três canais.** As reimplementações em Node.js e Python
foram removidas: `npm` e `PyPI` passam a empacotar o binário Go em vez de reimplementá-lo.

Consolida `8.0.0-rc1`, `8.0.0-rc2` e `8.0.0-rc3`, publicadas entre 13 e 16/09.

### ⚠️ Breaking Changes — dois, em canais diferentes

| canal | o que quebra | quem é atingido |
|---|---|---|
| npm | `require('trackfw')` | quem usava o pacote como **biblioteca** |
| PyPI | `python -m trackfw` | quem invocava **por módulo** em vez do executável |

O campo `main` saiu do `npm/package.json`: o pacote não exporta mais módulo Node.js. A wheel do PyPI
não contém nenhum arquivo `.py`, então não há `__main__.py` para `python -m`.

**Quem usa o CLI — `trackfw ...` no PATH, `npx trackfw` — não é afetado.** O comando de instalação e
a interface de linha de comando não mudaram.

### Por que a mudança

Os CLIs de Node.js e Python nasceram para atender empresas com restrição para baixar executáveis:
elas já têm `npm` e `pip` liberados. O objetivo sempre foi **entregar o mesmo produto por outro
canal**, não ter três produtos. Manter três implementações em paridade custava caro e produzia
divergência real — o `trackfw init` dos três gerava scripts diferentes entre si. Agora o binário
chega pelo canal que a política da empresa já autoriza, e **divergência entre runtimes deixou de ser
possível por construção**.

### Removed

- `npm/src/` e `pypi/trackfw/` — as reimplementações.
- `npm/tests/` e `pypi/tests/`, e 27 gates cujo objeto era comparar os três runtimes. Antes da
  remoção, 25 pins comportamentais foram extraídos para um gate próprio, para que a deleção não
  levasse junto o que eles afirmavam sobre o Go.
- **−137.887 linhas.**

### Added

- Pacotes de plataforma npm (`@trackfw-bin/<os>-<arch>`) e wheels binárias no PyPI, por plataforma,
  incluindo **Windows ARM64** nos dois canais.
- `scripts/install.sh` passa a **suportar Windows** (Git Bash / MSYS2 / Cygwin).

### Fixed

- 🔴 **Em Windows ARM64, o instalador entregava o binário `amd64`.** O Git Bash é um processo x64
  **emulado**: `uname -m` devolve `x86_64` e `PROCESSOR_ARCHITECTURE` devolve `AMD64` — ambos
  descrevem a emulação, não a máquina. A arquitetura passou a ser lida do sufixo de `uname -s`.
  Sem sinal reconhecível, o instalador **recusa nomeando** em vez de assumir `amd64`.
- **Tags de pré-lançamento publicavam como release estável.** O `.goreleaser.yaml` não declarava
  `prerelease` e o default do GoReleaser é `false`; a `8.0.0-rc1` virou o `latest` do GitHub e o
  `install.sh` sem pin entregou a RC no lugar da 7.6.0 por três dias.
- **A verificação de canais reprovava por latência de CDN**, acusando pacotes recém-publicados como
  ausentes. Agora espera com backoff até um prazo declarado.

### Verificado nesta release

- Os três canais publicados e verificados por conteúdo, não só por existência: o shim npm sem `src/`,
  a wheel sem `.py` e com o binário embarcado.
- **Windows 11 ARM64 real:** npm, PyPI e `install.sh` instalam e executam; a arquitetura do binário
  entregue foi conferida no cabeçalho PE (`machine=0xAA64`), não pela saída de `--version` — um
  binário emulado responde `--version` igual ao nativo.

### Limites conhecidos

- Os hooks de guarda **não disparam** em todos os CLIs de agente no Windows; ver a seção
  *Windows support (partial)* no README antes de adotar em Windows.
- O braço x64 do Windows é verificado por simulação do discriminante — não há máquina Windows x64
  entre os instrumentos de medição.

## [8.0.0-rc3] - 2026-09-16

> **Release Candidate.** No npm, sob o dist-tag `rc`, **não** `latest`.
> `npm install trackfw` continua instalando a 7.6.0.

Sem breaks novos — os dois declarados na `8.0.0-rc1` seguem valendo.

Esta RC existe para **provar o verificador de canais** corrigido abaixo: ele só roda numa tag, então
não há como exercitá-lo sem publicar.

### Fixed

- **`scripts/install.sh` passa a suportar Windows.** Publicávamos `windows_amd64` e `windows_arm64`
  desde a `8.0.0-rc1`, e o instalador recusava a plataforma com *"Sistema operacional nao
  suportado"*. Instala em `$HOME/bin` (sem exigir elevação), em Git Bash / MSYS2 / Cygwin.
- 🔴 **Em Windows ARM64, o instalador entregava o binário `amd64`.** O Git Bash é um processo x64
  **emulado**: `uname -m` devolve `x86_64` e `PROCESSOR_ARCHITECTURE` devolve `AMD64` — ambos
  descrevem a emulação, não a máquina. A arquitetura passou a ser lida do sufixo de `uname -s`
  (`MINGW64_NT-10.0-…-ARM64`). Verificado pelo cabeçalho PE do binário instalado
  (`machine=0xAA64`), não pela saída de `--version` — um binário emulado responde `--version` igual
  ao nativo. Sem sinal reconhecível o instalador **recusa nomeando**, em vez de assumir `amd64`.
- **A verificação de canais reprovava por latência de CDN.** Na publicação da `8.0.0-rc2` o job
  acusou 4 de 6 pacotes npm como ausentes segundos após o `publish`; nenhum faltava — os seis só
  ficaram disponíveis **717 segundos** depois. Agora há retry com backoff e deadline de 900 s, e a
  mensagem distingue *"não propagou no prazo"* de *"o publish falhou"*. Esgotar o prazo continua
  reprovando.

### Internal

- O workflow de release ganhou `workflow_dispatch` para poder ser exercitado **sem criar tag**. Os
  cinco jobs que publicam exigem `github.event_name == 'push'`, que só um push de tag produz — um
  disparo manual não tem como publicar.
- O job de release construía `bin/trackfw` de forma incorreta (`go build ./...` não emite binário
  nomeado), o que abortou a publicação da `8.0.0-rc2` na primeira tentativa.

## [8.0.0-rc2] - 2026-09-16

> **Release Candidate.** No npm, publicada sob o dist-tag `rc`, **não** `latest`.
> `npm install trackfw` continua instalando a 7.6.0.
> Para testar: `npm install trackfw@rc` / `pip install trackfw==8.0.0rc2` /
> `TRACKFW_VERSION=v8.0.0-rc2 curl -fsSL .../install.sh | sh`.

Os breaking changes são os mesmos declarados na `8.0.0-rc1` — nenhum break novo nesta RC.
**Esta é a primeira RC construída a partir da árvore sem as reimplementações**: a `rc1` ainda
continha `npm/src/` e `pypi/trackfw/`.

### Fixed

- **Tag de pré-lançamento publicava como release estável.** O bloco `release:` do
  `.goreleaser.yaml` não declarava `prerelease`, e o default do GoReleaser é `false` — então a
  `v8.0.0-rc1` foi publicada como release normal e virou o `latest` do GitHub. Como o `install.sh`
  resolve a versão por `/releases/latest`, **quem instalou sem pin entre 13 e 16/09 recebeu a RC no
  lugar da 7.6.0**. O release foi remarcado como pré-lançamento e a origem corrigida com
  `prerelease: auto`, mais o gate `check-goreleaser-prerelease.sh`. npm e PyPI não foram afetados.
- **A suíte de falsificação podia declarar sucesso e sair com erro.** A mensagem
  `Falsification checks passed` estava 370 linhas antes do fim de `check-gates-falsify.sh`, então os
  últimos cenários rodavam depois dela. A mensagem foi para o fim real e o total passou a vir de um
  contador de execução, com guarda de piso.
- **`package-smoke` testava uma wheel que não existe mais.** O smoke construía a wheel com
  `python -m build --wheel pypi/`, que exige `pypi/trackfw` como pacote fonte. Passou a usar
  `pypi/scripts/build_wheel.py` — o mesmo mecanismo do release —, exercitando a wheel binária que a
  v8 realmente publica.
- **Gate exigia `node` no PATH sem nunca executá-lo.** `check-release-tag-parity.sh` abortava se
  `node` estivesse ausente, embora só testasse o binário Go desde a remoção — um contribuidor sem
  Node instalado não conseguia rodar `make quality`.

### Removed

- `npm/src/` e `pypi/trackfw/` (as reimplementações), `npm/tests/` e `pypi/tests/`, e 27 gates cujo
  objeto era comparar os três runtimes. Antes da remoção, 25 pins comportamentais foram extraídos
  para `check-validate-rule-pins.sh`. **−137.887 linhas.**
- Braços Node e Python das suítes de Windows. Os braços Go foram mantidos: eles medem comportamento
  do produto no Windows, não divergência entre implementações.

### Internal

- Os checks obrigatórios do repositório passaram a refletir os jobs que existem: `node`,
  `python (3.10)` e `python (3.12)` foram removidos do branch protection antes do merge, porque um
  check obrigatório sem job correspondente deixa **todo** PR pendente para sempre.

## [8.0.0-rc1] - 2026-09-13

> **Release Candidate.** No npm, este pacote é publicado sob o dist-tag `rc`, **não** `latest`.
> `npm install trackfw` continua instalando a 7.6.0. Para testar a RC: `npm install trackfw@rc` /
> `pip install trackfw==8.0.0rc1`.

### ⚠️ Breaking Changes — dois breaks, canais diferentes

**npm — `require('trackfw')` deixa de funcionar**

O campo `main` foi removido do `npm/package.json`. O pacote npm não exporta mais nenhum módulo
Node.js — ele é uma casquinha que resolve e executa o binário Go. **Código que importava
`require('trackfw')` como biblioteca quebra nesta versão.**

Quem usava apenas o CLI (`npx trackfw` / `trackfw` no PATH) não é afetado.

**PyPI — `python -m trackfw` deixa de funcionar**

O pacote PyPI passa a ser uma wheel binária sem nenhum arquivo Python. O `__main__.py` que
permitia `python -m trackfw` não existe mais. **Scripts ou pipelines que invocam
`python -m trackfw` em vez do executável `trackfw` quebram nesta versão.**

Quem já usava o executável `trackfw` diretamente não é afetado.

| canal | o que quebra | quem é atingido |
|---|---|---|
| npm | `require('trackfw')` | quem usava o pacote como biblioteca |
| PyPI | `python -m trackfw` | quem invocava por módulo em vez do executável |

### O que muda para quem instala

O **mecanismo** de entrega muda; o **comando de instalação** e a **interface de linha de comando**
permanecem iguais.

- **npm (`npm install trackfw@rc`):** a casquinha resolve `@trackfw-bin/<plataforma>` na
  instalação e executa o binário Go. O pacote deixa de ser Node.js puro. Quem tinha restrição de
  política para baixar executáveis avulsos continua atendido — o binário chega pelo canal que `npm`
  já tem autorizado.
- **PyPI (`pip install trackfw==8.0.0rc1`):** o pacote passa a ser uma wheel binária
  `py3-none-<plataforma>`, sem nenhum arquivo Python. `python -m trackfw` não existe mais; use o
  executável `trackfw` adicionado ao PATH pelo pip.
- Quem tinha restrição a **binário em qualquer forma** (independentemente do canal) é afetado pelos
  dois pontos acima — esta migração não resolve esse caso.

### Added

- **Casquinha npm + pacotes de plataforma** (`@trackfw-bin/<plataforma>`): resolução dinâmica do
  binário Go via `optionalDependencies`. Seis plataformas: `linux-x64`, `linux-arm64`,
  `darwin-x64`, `darwin-arm64`, `win32-x64`, `win32-arm64`.
- **Wheels binárias PyPI** (`py3-none-<plataforma>`), formato `gh-bin`, zero Python. Geradas por
  `scripts/build_wheel.py` com normalização PEP 440 (`8.0.0rc1` derivado de `8.0.0-rc1`).
- **Manifests de plataforma gerados** (`gen-platform-manifests.sh`): os seis
  `@trackfw-bin/<plataforma>/package.json` são gerados a partir de `internal/version/version.go`,
  eliminando drift de versão por construção (resolve #338).
- **Release workflow reescrito** (`release.yml`): publica N+1 pacotes npm (shim + plataformas) e N
  wheels sem sdist, em ordem correta, com `--tag rc` no npm e exclusão de sdist no PyPI via
  `build_wheel.py` (sem `python -m build`); falha parcial entre canais é detectada e reportada.
- **Gate `check-manifest-version-gate.sh`**: cruza versão Go ↔ manifests gerados ↔ CHANGELOG ↔
  `npm/package.json` ↔ `pypi/pyproject.toml` — reprovado se qualquer um divergir.
- **Gate `check-channels-content.sh`**: verifica conteúdo (não só presença) nos canais npm e PyPI
  pós-publicação, com `--self-test`, `--local` e `--published`.
- **Gate `check-platform-matrix-parity.sh`**: valida coerência entre `.goreleaser.yaml` e
  `gen-platform-manifests.sh` — falsificação em dois braços.
- **Gate `check-shim-byte-identity.sh`** e **`check-install-restriction.sh`**: CI-strict (falham
  explicitamente quando Go/Node/npm estão ausentes, em vez de SKIP silencioso).
- **Gate `check-no-literal-nul-in-source.sh`**: detecta byte NUL literal em fontes texto (dois
  arquivos com NUL legado declarados em lista de exceção com prazo estrutural).

### Fixed

- `package-smoke` no CI agora instala Go e compila o binário antes de executar o smoke (#355).
- `build_wheel.py` falha com erro explícito se o pacote `packaging` estiver ausente (sem fallback
  silencioso para grafia errada).
- `parity-falsify-shard` e `parity-other-gates` declaravam `packaging` como dependência implícita
  — agora explícita nos jobs de CI.
- `.goreleaser.yaml` alinhado com `gen-platform-manifests.sh`: seis plataformas (era cinco, faltava
  `windows/arm64`).

### Internal

- `npm install --tag rc` (não `latest`) no job `publish-npm-shim` — RC nunca vai para `latest`.
- `verify-pypi-channel.py` normaliza PEP 440 antes de comparar com o registry.
- `check-workflow-yaml.py` valida estrutura do YAML de CI como gate permanente.

### Mudanças de empacotamento

- **npm:** o pacote `trackfw` não contém mais `src/` nem nenhum arquivo JavaScript de implementação.
  A única entrega é `bin/trackfw.js` (a casquinha) e `@trackfw-bin/<plataforma>` (o binário).
- **PyPI:** o pacote `trackfw` não contém mais nenhum arquivo `.py`. `python -m trackfw` não existe
  mais; use o executável `trackfw` adicionado ao PATH pelo pip.
- **pip em plataforma não coberta:** a instalação falha em resolução com
  "no matching distribution found". Antes da v8, caía num sdist que instalava a implementação
  Python. A falha agora é limpa e explícita em vez de silenciosa.

### Limites medidos — o que não foi exercitado nesta RC

Estas limitações são declaradas para que você saiba o que a RC cobre antes de adotar em produção.

- **Cobertura real de plataforma:** os testes em máquina real cobriam **Windows arm64** e
  **macOS arm64** apenas. Nenhum teste real cobriu x64 em qualquer SO (Linux, macOS ou Windows).
  A afirmação de suporte a x64 é inferida a partir dos artefatos do goreleaser, não medida.
- **Exec bit da wheel PyPI não exercitado em máquina limpa:** o bit de execução do binário na wheel
  (`external_attr` no zip) não foi verificado numa instalação limpa de pip. Sem ele, `pip install`
  conclui com sucesso mas o comando `trackfw` falha com "permission denied". Aplica-se a Linux e
  macOS; não se aplica a Windows. Um teste em máquina limpa é recomendado antes de adotar a release
  final em produção nessas plataformas.

## [7.6.0] - 2026-09-12

### ⚠️ Leia antes de atualizar

Três comandos passam a **recusar** entrada que antes aceitavam em silêncio. Nos três casos o
comportamento antigo era o defeito — mas se algum fluxo seu dependia dele, ele para agora.

1. 🔴 **`req new` e `roadmap new` em projeto `by_agent` com mais de um agente** exigem `--agent`.
   Antes, sem a flag, o artefato era escrito **no primeiro agente da lista** — sem aviso, e quase
   sempre no lugar errado. Agora o comando falha com
   `by_agent project has multiple agent namespaces (alpha, beta): use --agent to specify one`.
   Projetos `flat`, ou `by_agent` com um único agente, não mudam.

   Também mudou o `roadmap move`: o agente de destino é **explícito no contrato**, não inferido.

2. 🔴 **`trackfw barrier` fecha por padrão.** O trust-check **falhava aberto**: quando a checagem
   não conseguia concluir, a barreira liberava. Agora ela bloqueia. Se a sua barreira passava por
   esse caminho, ela vai começar a reprovar — e essa reprovação é a informação que faltava.

3. **`trackfw serve` rejeita zone ID de IPv6** (`fe80::1%eth0`) na URL passada ao browser.

### Security

- 🔴 **Leitura arbitrária de arquivo no `trackfw serve`** — `/api/file` e a rota de estáticos
  autorizavam pelo caminho **léxico**, antes de resolver symlink. Um link dentro do diretório de
  roadmaps apontando para fora dele era servido. Reproduzido nos três binários com um segredo
  plantado. Agora o caminho **físico** é canonizado antes da autorização.

- 🔴 **`install.sh` extraía o tarball sem conferir o checksum publicado.** O `checksums.txt` era
  baixado e ignorado. Um tarball adulterado em trânsito era instalado sem reclamação. Agora a
  conferência é pré-condição da extração, e a ausência do `checksums.txt` **aborta** a instalação
  em vez de seguir. Releases anteriores publicam o arquivo — instalar versão antiga continua
  funcionando.

- **Injeção de comando ao abrir o browser** no `serve`: a URL era montada como string de shell.
  Agora é passada por `argv`, nos três CLIs.

- **`barrier` falhava aberto** no trust-check (ver seção acima).

### Fixed

- **`by_agent` resolvia o agente errado nos três CLIs.** `roadmap new --req` agora herda o agente
  da REQ; `req new` e `roadmap new` resolvem o namespace em Node e Python, que não resolviam.
  O campo `squad:` deixa de vazar para a REQ. No Go, `roadmap new --req` volta a usar o título
  posicional.
- **`trackfw-log` parou de gravar o agente** na transição — voltou a gravar.
- **Gates de Windows**: `git` e `gh` não eram resolvíveis pelo processo filho nativo — 68 e 48
  rótulos fechados, sem regressão. Chaves preservadas no MSYS.
- **Self-test do ratchet** sai por canal próprio; saída não-ASCII declara codificação (cp1252).
- **`serve` no Node**: `context` aguarda o `validate` antes de responder.

### Internal

- **Quatro gates que estavam corretos no dia 1 haviam parado de medir** — `direction-b2`,
  `s25-go`/`s26-go`, `check-integration-cli-parity` e `check-cli-parity`. Nenhum era detectável
  lendo diff; todos foram recuperados por teste de mutação.
- **Quatro gates novos**: `check-agents-install-yaml-parity` (35 asserções),
  `check-symlink-privilege-guard` (295 arquivos, zero sítios desguardados),
  `check-install-checksum` (9 cenários) e `check-serve-api-file-security` (15 cenários).
- **O CI deixou de testar só onde funciona**: cp1252, Windows sem privilégio de symlink e
  consumidor externo novo entraram no ciclo. O job `consumer-smoke-by-agent` perdeu o
  `continue-on-error` — ele reprovava e ninguém via.
- Auditoria externa (Codex/hades) em duas varreduras; triagem por mecanismo em
  `docs/qualidade/`. Cinco achados, cinco REQs já abertas, zero REQ nova.

## [7.5.1] - 2026-09-09

### Fixed

- 🔴 **`update harness` reescrevia o script do guard e reportava `updated=0`** (issue #300). Nenhum
  alvo do manifesto era dono de `~/.trackfw/scripts/trackfw-git-branch-guard.sh` — o script era
  escrito como **efeito colateral** do alvo de fiação, e a contagem só enxergava a fiação.

  **Isto desacreditava a instrução em destaque da 7.5.0.** Quem seguia o `trackfw update harness`
  via `updated=0` e concluía, razoavelmente, que o comando não fez nada — quando ele **tinha
  funcionado**.

  Agora o script é **alvo de primeira classe**, aparece nomeado no relatório, e o comando é
  **idempotente**: conteúdo idêntico ⇒ `skipped` **sem reescrever** (o `mtime` deixa de mudar à toa).
  O mesmo vale para o `trackfw-credential-guard.sh`, que foi **medido** com o mesmo padrão.

  ⚠️ **Se você rodou `trackfw update harness` na 7.5.0 e viu `updated=0`, o comando provavelmente
  funcionou.** Para confirmar, `trackfw validate` não deve mais acusar divergência do guard.

## [7.5.0] - 2026-09-09

### ⚠️ Leia antes de atualizar

🔴 **Quem já usa o trackfw precisa rodar `trackfw update harness` depois de atualizar.**

O guard de git instalado na sua máquina emitia um JSON que o Claude Code **recusa na raiz do objeto**
— todo comando bloqueado produzia `Hook JSON output validation failed — (root): Invalid input`, e a
explicação do bloqueio se perdia. A correção está nesta versão, **mas o script instalado só é
regravado pelo `update harness`**. Sem esse comando, o erro continua e parece que a correção não
funcionou.

**Suporte a Windows continua parcial e declarado.** O job `windows-full-suites` do nosso CI segue
vermelho por ~26 falhas conhecidas e triadas por mecanismo. Isso é estado registrado, não regressão —
o detalhe está no README.

### Fixed

- **Guard de git emitia schema de hook rejeitado pelo Claude Code** (#297). Passou a emitir
  `hookSpecificOutput` com `permissionDecision`/`permissionDecisionReason`, nos 7 sítios (script,
  3 geradores, 3 referências do `validate`). A estratégia de dois formatos foi preservada: `exit 2`
  continua sendo o que faz o guard funcionar em Codex/Windsurf/Cursor.
- 🔴 **O guard podia congelar a sessão do agente** (#299). O dreno de stdin usava `[ -t 0 ]` como
  discriminante — que separa *terminal* de *pipe*, não *"vai receber EOF"* de *"não vai"*. Qualquer
  runtime que segurasse stdin aberta travava o guard **para sempre**, com o sintoma "o agente
  congelou" e nenhuma pista apontando para o guard. Agora o dreno tem limite, e **o fail-closed foi
  preservado**: ao desistir, o guard ainda decide e ainda bloqueia.
- 🔴 **Segurança — a guarda de destino aceitava caminho inseguro no Windows** (#293).
  `filepath.IsAbs("/tmp/x")` é falso no Windows (sem letra de unidade), então a guarda classificava o
  caminho como relativo e o **forçava sob a raiz de escopo** em vez de rejeitar. Predicado de
  ancoragem independente de SO extraído para `internal/pathanchor` e consumido por
  `validator` e `integrations`.
- **O vínculo de rastreabilidade não sobrevivia ao `roadmap move`** (#289). O `validate` afirmava
  `which does not exist` sobre arquivos que existiam — o caminho gravado inclui a pasta de estado, e
  a pasta *é* o estado. Agora resolve por basename e emite aviso **verdadeiro** de `stale state path`.
  Efeito colateral corrigido: `req_roadmap_lifecycle` era **fail-open** exatamente no caso que existe
  para detectar.
- **`update --json` do Python emitia separador nativo no campo `path`** (#293, issue #292). Go e Node
  emitiam `/`; o Python montava identificadores canônicos com `os.path.join`. Corrigido — os 3
  runtimes agora produzem saída idêntica.

### Added

- **Gate de forma do JSON do hook** (#299). O defeito acima nasceu porque **nada verificava a forma
  emitida** — e era invisível, porque o guard continua *funcionando* com JSON errado: o bloqueio
  acontece, só a explicação se perde. O gate verifica por execução real e decode estruturado, e
  **reprova se um sítio derivado não estiver contabilizado** — um emissor novo não passa em silêncio.

### Changed

- **CI: o job `parity` caiu de 20m41s para ~7m50s** (#291, #294, #295). Paralelismo em processo,
  matriz de jobs a custo zero, e empacotamento por **tempo medido** em vez de contagem de linha.
  🔴 Cobertura preservada em todas as etapas — uma versão intermediária que dava 3,03x rodando **81%
  da suíte** foi reprovada. O número pior sobre o conjunto inteiro vale mais que o melhor sobre um
  pedaço.

### Internal

- Governança: REQ do `parity` encerrada com o piso declarado (#296).

## [7.4.0] - 2026-09-06

### ⚠️ Leia antes de atualizar

Esta versão **muda o veredito do `trackfw validate`** para projetos existentes. Nenhuma API mudou —
mas gates que antes passavam podem passar a acusar, **porque deixaram de ser cegos**:

- **`req_has_adr` e `req_has_roadmap` detectavam campo vazio por literal**, e 5 de 7 grafias
  escapavam (sem espaço, dois espaços, tab, CRLF, três espaços). Neste repositório, a contagem de
  REQs sem ADR saltou de **11 para 67** ao corrigir. **O salto é acerto, não regressão** — mas o seu
  pipeline pode acusar mais depois de atualizar.
- **Config de guard ilegível deixou de ser silêncio.** Um `.claude/settings.json` corrompido,
  ilegível ou em UTF-16 antes era ignorado sem aviso; agora vira violation nomeada.

Se o seu CI depende de `trackfw validate` sair zero, **rode uma vez antes de fixar a nova versão.**

### Added

- `trackfw doctor` ganha **modalidade remota**, com estado próprio para "não avaliado" — ausência de
  credencial nunca vira aprovação. Nos 3 CLIs.
- Sonda de reprodução de defeitos de Windows, com separação explícita entre ramificações de causa.

### Fixed

**Windows — a campanha por causa raiz**

- **CRLF é entrada válida** em parser **e renderizadores**, nos 3 CLIs. O defeito eram 7 funções de
  fronteira por runtime casando `---\n` literal — não um parser. A escrita continua LF, e isso é
  contrato verificado por gate.
- **Separador POSIX** em artefato autorado cujo consumidor não é o sistema de arquivos.
- **Caminho POSIX ancorado deixa de ser classificado como relativo no Windows** — `filepath.IsAbs`
  respondia à autoridade errada, e a detecção de hook de guard enfraquecia na plataforma.
- **`roadmap move` deixa de gravar CRLF** dentro do arquivo de REQ do usuário.
- Dedup do guard **canonicaliza o separador**, e passa a reconhecer a entrada existente no Windows.
- Bit de execução em NTFS, `cwd` preso, shebang, `bash` resolvido por caminho absoluto provado,
  e saída não-ASCII declarando codificação.

**Governança que não media**

- **`req_has_adr` deixa de ser vácuo** (ver aviso acima).
- **Config de guard ilegível deixa de ser silêncio**: falha de leitura, de decodificação e de parse
  viram violations distintas — e um FIFO no lugar do arquivo deixa de **travar** o `validate`.
- `check-referential-integrity`, tripwire de disco e o corpus da barreira deixam de aprovar sobre
  árvore vazia ou truncada.
- Resolvedor de REQ cobre o layout canônico, com ciclo fechado por artefato.
- `status` de Go e Node ganham o bucket `Other` que só o Python tinha.

### Changed

- Os checks do harness de Windows passam a **invocar o produto** em vez de medir a plataforma ou uma
  réplica interna.
- `.gitattributes` declara `eol=lf` para os fontes e `merge=union` para o `.trackfw-log`.

### Windows — a campanha por causa raiz, em números

Falhas na suíte completa de Windows no CI, medidas de forma consistente (mesmo comando nas duas
pontas de cada delta):

```
246 → 217 → 162 → 134 → 101 → 100 → 62 → 60 → 39
```

**84% fechado.** Cada passo com causa raiz medida, não por tentativa. As 39 restantes estão mapeadas
por mecanismo em `docs/portabilidade/2026-09-04-retriagem-do-residuo-de-windows-por-mecanismo.md`.

A suíte de reprodução dos sete defeitos estruturais reportados na issue #216 está **zerada**:
`Reproduzidos: 0 · Inconclusivos: 0`.

### Suporte a Windows — parcial, e declarado

O suporte a Windows **melhorou muito nesta versão e não está completo**. Os hooks de guard são
scripts POSIX, e **em vários CLIs de agente eles não executam no Windows** — medido no código dos
fornecedores: Gemini e Codex usam PowerShell; no Copilot escrevemos o campo errado. Eles são escritos
e reportados como instalados, **e nunca disparam**.

Ver a seção **Windows support (partial)** do README antes de adotar. Hooks nativos estão em curso.


> Entradas anteriores a esta versão foram reconstruídas a partir do
> histórico de commits (convenção `feat`/`fix`/`refactor`) para fins de
> backfill. A partir de `2.16.0`, este arquivo é atualizado como parte
> obrigatória do protocolo de release (ver `CLAUDE.md`).

## [7.3.0] - 2026-08-28

Um comando novo de auditoria, a revisão de segurança movida para **antes** da
implementação, e cinco correções em mecanismos que davam sinal verde enquanto o
controle estava inerte. **Sem breaking changes** — atualização direta.

### Added

- **`trackfw audit-surface <ref>`** — responde *"o que neste PR roda na minha
  máquina?"* **sem checkout**, lendo hook wiring e arquivos de instrução direto do
  object database. Um checkout de PR hostil executa hook na máquina do mantenedor
  **sem exigir comando nenhum do trackfw** — basta abrir o repositório e usar a
  ferramenta. O comando fecha a janela entre o checkout e o primeiro uso.

  A unidade reportada é a tupla **(trigger, matcher, caminho, digest)**, porque as
  três variantes de ataque produzem diff de wiring **limpo**: só o script muda
  (diff do `settings.json` é zero), o wiring reaponta para outro script existente,
  ou o matcher alarga de `"Bash"` para `"*"`. Varre os **8 runtimes** de escopo de
  projeto por padrão de path — ausência é informação, não exclusão. Arquivos de
  instrução (`CLAUDE.md`, `AGENTS.md`, slash commands) têm rótulo próprio: não
  executam, **instruem**.

- **Wave 0 de modelo de ameaça no harness** — o gerador de roadmap passa a emitir
  uma wave de red team **antes** da implementação, com quatro seções verificáveis:
  completude de enumeração, modelo de ameaça, alvos de falsificação nas duas
  direções e residual declarado. O gate da wave é **fail-closed**: uma Wave 0
  gerada e não preenchida **reprova** no `trackfw barrier`.

  `trackfw barrier` passa a aceitar `--wave 0`, e o asset do arquiteto exige a wave
  antes de despachar implementação.

- **`doctor` cobre os artefatos de scaffold** — 9 slash commands, scripts de
  attention, `trackfw-validate.sh` e workflows de CI passam a ser comparados com o
  template, com propriedade dada pelo **caminho**. Antes, um projeto podia ficar
  com o slash command defasado e **nada acusava**: só o `update` revelava, e ele
  corrige no mesmo passo, então o usuário nunca sabia.

- **Estado `scaffold-wrong-mode`** — artefato com conteúdo correto e **bit de
  execução ausente** passa a ser reportado, verificado por `mode & 0o100`.

### Fixed

- **`barrier` executava o gate de roadmap não confiável.** Um roadmap chegado por
  PR de terceiro fazia o mantenedor executar shell que ele nunca aceitou — e
  *"bloqueado" não significava "não executou"*: os gates rodavam **antes** de o
  veredito ser composto. Agora o conteúdo é comparado com `origin/main` e o gate de
  roadmap não confiável sai como **`not_evaluated`**, com o consentimento do fluxo
  normal vindo do slash command, não de flag digitada.

- **`roadmap new` aceitava newline no título**, permitindo forjar uma seção
  Markdown inteira com bloco de gate próprio. Rejeitado nos dois caminhos (`new` e
  `--from-req`), antes de escrever qualquer arquivo.

- **O pin de modelo dos agentes dependia do diretório de invocação.** `agent_models`
  de escopo global passa a ser resolvido **exclusivamente** de
  `~/.trackfw/trackfw.yaml`, em **19 call sites** dos 3 CLIs. Antes, rodar
  `agents update` de outro diretório revertia o pin **em silêncio** — e dois
  caminhos escritos (`.windsurf/hooks.json`, `.amazonq/cli-agents/…`) nem sequer
  eram declarados na saída do comando.

  Config global malformada **não é fatal**: reusar a política do carregador de
  projeto faria um arquivo global quebrado derrubar todo comando do trackfw, em
  todo diretório.

- **`update --dry-run` abortava em symlink pendurado.** O sandbox copiava a árvore
  inteira do projeto — um `.venv` com interpretador removido derrubava a operação.
  Agora copia **apenas os destinos declarados**; o que está fora do conjunto deixa
  de existir como problema.

- **`update` não restaurava o bit de execução.** `os.WriteFile` e
  `fs.writeFileSync` aplicam `perm` **apenas** na criação do arquivo; em arquivo
  existente o conteúdo é reescrito e o modo não é tocado. O `doctor` acusaria e o
  remédio não remediaria — em loop.

### Internal

- Suíte de falsificação vai a **181 cenários** e **23 gates**. Novos:
  `check-push-force-parity.sh`, `check-audit-surface.sh`, e cobertura de
  `not_evaluated`, resolução por escopo, sandbox por inclusão e bit de execução.
- `check-artifact-parity.sh` passa a comparar contra **conteúdo esperado**, não só
  entre os 3 runtimes: uma regressão **sincronizada** passava em silêncio.

### Nota de atualização

Rode **`trackfw update`** e **`trackfw agents update --force`** depois de atualizar.
Se você usa `agent_models`, mova a chave do `trackfw.yaml` do projeto para
**`~/.trackfw/trackfw.yaml`** — o comando avisa qual é o caso quando não encontra a
configuração no lugar certo.

## [7.2.0] - 2026-08-22

Um comando novo, contratos de paridade transformados em gates executáveis e três
correções de segurança em regras que decidem se um controle está **ativo**.
**Sem breaking changes** — atualização direta.

### Added

- **`trackfw push`** — empurra commits já criados, sem commitar e sem abrir PR.
  Fecha o beco sem saída em que `trackfw commit` deixava o usuário: com o commit
  feito, `git push` é bloqueado pelo guard e `trackfw ship` recusa com
  `nothing is staged`. O vocabulário de entrega passa a ser composicional:

  ```
  trackfw commit -m "..."   commita
  trackfw push              empurra
  trackfw ship -m "..."     commit + push + PR (composição)
  ```

  `push` **reusa** os gates do `ship` em vez de reimplementá-los — bloqueio em
  `main`/`master`, padrão de nome de branch, governança (`wip/` ou `done/`, com a
  isenção `chore`/`docs`), aviso de squash pendente e o gate de
  `--force-with-lease`, que só executa com PR/MR aberto verificado via CLI de
  forge. Flags: `--dry-run` e `--force-with-lease`. **Nunca** aceita `-m`.

- **`trackfw agents models`** e versão de modelo por tier no `trackfw.yaml`, com
  composição por alvo no render de agentes para Codex (TOML) e Cursor
  (frontmatter).

- **Gates cross-CLI para os três contratos de maior risco** e mecanismo que
  transforma contrato pinado em `cli-parity.md` em **gate nomeado**, com checker
  de cobertura bloqueante — um contrato afirmado sem gate deixa de ser aceito.

- **Caminho governado para push forçado e tag de release**: `trackfw ship
  --force-with-lease` (exige PR aberto) e `trackfw release tag`, que publica a tag
  anotada via API do forge preservando a anotação. O guard passa a bloquear a
  classe destrutiva de comandos de working tree.

- **Regra de verbosidade do arquiteto** no asset do agente e no `CLAUDE.md`
  semeado.

### Fixed

- **`validate` era cego ao hook de guard na forma relativa antiga.** Um
  `.claude/settings.json` apontando `scripts/trackfw-credential-guard.sh` resolve
  a partir da raiz e **falha em silêncio** fora dela — o guard não executava, com
  status não-bloqueante, e o único sinal era ruído no terminal. A regra modelava
  resolvibilidade como propriedade do **caminho**, quando é propriedade do par
  **(caminho, cwd)**. Cursor, Copilot e Kiro, para os quais o caminho relativo é a
  forma correta, continuam limpos.

- **`validate` era cego a `$PWD`, que falha do mesmo jeito.** Corrigido pela
  classificação por **semântica de ancoragem** — não por casamento com o que o
  gerador emite. Três classes: ancorado (silêncio; inclui caminho absoluto e `~/`
  não aspeado), dependente do cwd (acusa; inclui `$PWD/`, `${PWD}/`, `"$PWD/"`,
  `./`, `../`) e indecidível (silêncio declarado). A mensagem explica **por que** a
  forma não ancora, em vez de dizer apenas que é inválida.

- **`release tag` confiava em conteúdo local** para versão e mensagem da tag; agora
  ancora ambas no commit do forge, com `--no-replace-objects` para fechar o desvio
  por `refs/replace/`.

- **A mensagem do guard para `git push` bruto** passa a ensinar `trackfw push`
  como caminho primário. A mensagem do `git reset --hard` continua indicando
  `trackfw ship -m`, que é o comando correto ali — depois de `reset --soft` o
  trabalho está *staged*, não commitado.

- **Panic com `agent-models` configurado** — `nil map` na construção de
  `ProjectConfig`.

### Internal

- Higiene de estado dos artefatos de governança e abertura do contrato pinado.
- Suíte de falsificação vai a **165 cenários** e **23 gates**; gates novos:
  `check-push-parity.sh` e `check-push-force-parity.sh`.

### Nota de atualização

Rode **`trackfw update harness`** depois de atualizar: a mensagem do guard que
ensina `trackfw push` só chega ao seu ambiente por ela. Até lá o guard continua
bloqueando normalmente — apenas indicando o comando antigo.

## [7.1.0] - 2026-08-19

Dois comandos novos e uma série de correções de segurança e de higiene acumuladas
desde a `7.0.0`. **Sem breaking changes** — atualização direta.

### Added

- **`trackfw doctor`** — diagnostica divergências entre o disco e o manifesto de
  integrações, em escopo de projeto e global, e distingue **três** classes com
  remédios diferentes, que nunca são fundidas:
  - `unregistered-write` — os bytes são do trackfw e batem com o template do
    catálogo; só falta o registro no manifesto. Adotar é seguro.
  - `hand-modified` — o manifesto é dono do destino, mas o arquivo foi editado
    depois. Adotar **perde a edição**, e a saída avisa disso.
  - `unknown-content` — o conteúdo não bate com o template nem tem entrada no
    manifesto. É o estado que faz o `install` recusar com `unmanaged artifact`,
    e o remédio **nomeia essa recusa** e declara as duas causas possíveis
    (arquivo de terceiro, ou artefato do trackfw que derivou) em vez de acusar
    adulteração.

  O comando **nunca escreve nada** — só imprime o comando de correção.
- **`trackfw branch prune`** — remove branches locais já integradas, com
  **dry-run por padrão**. Detecta corretamente **squash-merge**, que não deixa
  ancestralidade e por isso engana o `git branch -d`. Nunca apaga a branch
  atual, a branch padrão, nem branch presa em worktree.

### Fixed

- 🔒 **`trackfw serve` amarra em loopback por padrão.** Antes escutava em todas
  as interfaces, expondo a cadeia de governança na rede local sem autenticação.
  A exposição agora exige opt-in explícito, com aviso.
- 🔒 **Guard global de branch cabeado e verificado.** O script era escrito em
  `~/.trackfw/scripts/` e **nada jamais o invocava** — e a regra de integridade
  só avaliava configs que o referenciassem, então nunca rodava para ele.
  Consequência real: o script global ficou 3 versões atrasado com `validate`
  verde o tempo todo. Agora é cabeado nos mesmos CLIs do credential-guard, com
  **no-op fora de projeto trackfw**, e a verificação de integridade dispara por
  **existência do artefato**, não por fiação.
- 🔒 **Handler global de erro no CLI Node.** Erro não tratado vazava stack
  trace, caminhos absolutos de instalação e versão do runtime.
- **Ordem de persistência invertida: manifesto antes dos artefatos.** Uma
  interrupção no meio da gravação deixava o disco à frente do manifesto, um
  estado que exigia decisão humana (`unmanaged artifact`). A direção invertida é
  auto-reparável por um `install`/`update` seguinte.
- **Sete débitos acumulados** da entrega de plugins e da release `7.0.0`,
  incluindo brechas de contorno do guard de branch (`git switch -c`, prefixos
  `env`/`command`, `git worktree add -b`, flags fora da primeira posição).
- **`trackfw ship` e `trackfw branch new` aceitam branches `chore` e `docs`**
  sem exigir roadmap correspondente.

### Internal

- Novo gate `check-doctor-parity.sh` comparando as **três saídas reais** do
  `doctor` (texto e `--json`), não apenas testes por stack. Ele encontrou dois
  defeitos reais de paridade que nenhum teste por runtime pegaria.
- Suíte de falsificação cresceu para **133 cenários**: todo gate tem braço de
  baseline e braço de detecção, com prova de não-vacuidade.

## [7.0.0] - 2026-08-16

> ⚠️ **Versão com Breaking Change.** O subsistema de plugins foi **removido**. Leia a seção
> **Removed** antes de atualizar.

### Removed

- 🔴 **BREAKING — subsistema de plugins removido por completo: download, gestão e execução.**
  Saem `trackfw plugins add`, `plugins search`, `plugins list` e `plugins remove`, o pacote de
  download, o registry externo e a execução de binários de terceiro pelo trackfw.

  **Motivo: o trackfw era, ele próprio, uma superfície de cadeia de suprimento (supply chain).**
  Não houve incidente — o que havia era o caminho aberto, e ele era completo:

  1. o `plugins add` baixava um **binário** de terceiro do GitHub Releases;
  2. **sem verificação de assinatura**, **sem checksum publicado pelo autor** e **sem pinagem de
     release** — nada provava que aquele artefato era o que o autor publicou;
  3. a partir de um **registry apontando para a branch `main` de um repositório externo**, ou seja,
     um alvo **mutável** que podia mudar de conteúdo entre uma execução e outra;
  4. gravava o binário e o tornava **executável (`chmod 0755`)**;
  5. e, por fim, **qualquer argumento desconhecido** passado ao `trackfw` executava um binário
     `trackfw-<argumento>` encontrado no `PATH` — inclusive por **erro de digitação**.

  Comprometer o repositório do plugin, ou o registry, significava executar código arbitrário na
  máquina de quem usasse o trackfw — **sob a marca do trackfw**.

  **Por que remover em vez de proteger.** Um gate de duas fases (quarentena → revisão de segurança →
  instalação) chegou a ser projetado e avaliado. A análise mostrou que ele entregaria bem menos do
  que aparentava:

  - **seria gate de revisão, não de supply chain.** Sem verificação de origem, o checksum prova que
    o binário instalado é *o que foi revisado* — e **não** que o autor publicou aquilo;
  - **o revisor não consegue ler um binário** como lê um texto: o parecer certificaria proveniência
    aceita, nunca ausência de malícia;
  - **a detecção de instalação clandestina era estruturalmente impossível**, porque os plugins vivem
    num diretório por-máquina compartilhado entre todos os projetos;
  - e a permissão de execução tardia seria **redução de janela, não controle**.

  **Removemos a superfície em vez de manter uma mitigação parcial que passaria falsa sensação de
  proteção.** Um gate que parece proteger e não protege é pior que a ausência declarada dele.

  **O que muda para você.** Instalar e executar ferramentas `trackfw-*` passa a ser **inteiramente
  responsabilidade sua**, invocando o binário direto no shell, sem intermediação do trackfw. Não há
  substituto embutido: se um sistema de extensão fizer sentido no futuro, nascerá com o gate
  desenhado desde o início, e não acrescentado depois.

  Detalhe completo em
  `docs/adr/ADR-2026-08-15-remocao-do-subsistema-de-plugins-em-vez-de-gate-de-binario-de-terceiro.md`
  e no parecer de segurança `docs/seguranca/2026-08-15-gate-de-plugins-binario.md`.

### Added

- **Gate de duas fases para instalação de skill/agent de terceiro via URL** — `trackfw <skills|agents>
  third-party fetch <url>` baixa para **quarentena** e **nunca instala**; a instalação só é consumada
  por `third-party install --checksum <sha256>`, mediante aprovação **vinculada por checksum** (o que
  fecha a janela entre revisar um conteúdo e instalar outro). Proveniência versionada em
  `.trackfw/thirdparty-provenance.json`, nova regra `thirdparty_artifact_has_provenance` no
  `trackfw validate`, e escopo `project` por padrão para que o artefato seja auditável no repositório.
  **Limite declarado:** a checagem de conteúdo é um *tripwire* para o caso descuidado, **não** um
  filtro contra adversário competente — paráfrase, indireção e homóglifo de outro alfabeto passam,
  por decisão registrada.
- **Bloqueio técnico de `git commit`/`git push`/criação de branch brutos por subagente** — novo
  comando `trackfw commit -m "<mensagem>"` (3 CLIs), que recusa commit direto em branch protegida e
  commit em `feat/fix/refactor` sem roadmap correspondente em `wip/`. Guard ligado por hook técnico
  nos 7 runtimes suportados: Claude Code, Codex CLI, Gemini CLI, GitHub Copilot, Cursor, Windsurf e
  Amazon Q Developer.
- **`trackfw changelog`** — consulta o `CHANGELOG.md` pelo próprio CLI.
- **`trackfw commit --suggest`** — imprime um esqueleto de mensagem em Conventional Commits derivado
  do diff staged (heurística estrutural, sem chamada de modelo).
- **Contexto de convenções do projeto para os agentes especialistas** — chave `agent_conventions` no
  `trackfw.yaml`, composta nos arquivos de regras dos agentes. `trackfw discover` sugere o framework
  de teste detectado, mas **nunca** grava a chave automaticamente.
- **`trackfw validate` detecta scripts de hook ausentes ou desatualizados** (`git-branch-guard`,
  escopo de projeto e global).

### Changed

- **Comando desconhecido agora é erro, com sugestão** — e a saída é **byte-idêntica nos 3 CLIs**,
  em `stderr`, com exit 1:

  ```
  Error: unknown command "vaildate" for "trackfw"
  Did you mean "validate"?
  Run 'trackfw --help' for usage.
  ```

  Substitui o comportamento anterior, em que um argumento desconhecido executava um binário do
  `PATH`. Um erro de digitação agora **sugere o comando certo** em vez de executar algo.

### Fixed

- **`trackfw branch new` e `trackfw ship` aceitam branches `chore` e `docs`**, sem exigir REQ +
  roadmap — alinhando os dois ao que o `trackfw commit` já fazia para branches de housekeeping. Em
  ambos, **vocabulário** e **gate** passaram a ser coisas separadas: o conjunto de tipos aceitos
  cresceu, mas o gate de governança **continua valendo integralmente** para `feat`, `fix` e
  `refactor`.

  Sem isso, o próprio **protocolo de release do projeto ficava inexecutável** pelos caminhos
  sancionados: a criação de branch de release era recusada por um comando e a publicação pelo outro,
  enquanto a via crua está bloqueada pelo guard de git. Efeito colateral não previsto do bloqueio
  técnico de git bruto, que só apareceu na primeira release publicada depois dele.

  Ganho colateral: `scripts/check-ship-parity.sh`, o primeiro contrato de paridade **comportamental**
  do `trackfw ship` — antes só se verificava que o nome do comando aparecia no `--help`.

### Notas de atualização

- **O bloqueio técnico de git bruto só passa a valer após `trackfw update`** (projetos existentes) ou
  `trackfw init` (projetos novos). Não é retroativo.
- Deny é global em todos os 7 runtimes, inclusive para o agente arquiteto/orquestrador — isolamento
  por subagente fica como débito técnico documentado.
- **Se você usava `trackfw plugins add`:** não há caminho de migração automático. Instale a ferramenta
  por conta própria e invoque o binário diretamente.

## [6.10.0] - 2026-08-14

### Added

- **Roteamento de model tier para Codex CLI e Cursor** (#167) — o catálogo canônico de
  agentes já declarava um tier de custo por agente (`model: opus` para `architect`,
  `model: sonnet` para os demais 9 especialistas), mas esse tiering só era efetivo para
  Claude Code e Antigravity CLI. Agora:
  - **Codex CLI**: `.codex/agents/trackfw-*.toml` passa a emitir `model = "gpt-5.4"`
    (tier `opus`) ou `model = "gpt-5.4-mini"` (tier `sonnet`) — antes o campo nunca era
    emitido, e o agente customizado sempre rodava no modelo default da sessão.
  - **Cursor**: `.cursor/agents/trackfw-*.md` passa a emitir `model: claude-opus-5[effort=high]`
    (tier `opus`) ou `model: composer-2.5[fast=true]` (tier `sonnet`) — antes emitia
    `opus`/`sonnet` verbatim, sintaxe não documentada como aceita pela Cursor.
  - `gemini` e `kiro` (mesma representação de agente compartilhada com o Cursor)
    permanecem byte-a-byte inalterados — comportamento coberto por teste de regressão
    dedicado nos 3 CLIs.

### Notas de atualização

- **A mudança só chega aos seus agentes depois de `trackfw agents update --targets codex,cursor`.**
- Sem Cursor CLI/Codex CLI instalados no ambiente de desenvolvimento, o fechamento desta
  REQ (ver `docs/req/REQ-2026-08-14-...md`) se apoiou em confirmação documental contra a
  documentação oficial de cada ferramenta, não em teste end-to-end ao vivo — risco
  residual caso a sintaxe aceita mude após 2026-08-14.

### Breaking Changes

Nenhum. Mudança aditiva: agentes já instalados só são afetados após `trackfw agents update`.

## [6.9.1] - 2026-08-13

### Fixed

- **Definições dos agentes auditores eram internamente contraditórias** (#165) — `code-quality`
  (Hefesto), `security` (Hades) e `ux` (Atena) declaravam *"You do not modify code"* enquanto o mesmo
  arquivo **ordenava** que eles acrescentassem entrada em `docs/agents-working-context.md`, e o
  `tools:` **não concedia** `Write`/`Edit`. Outras duas frases (*"Do not **edit code** without a
  requirement…"* e *"refuse to **implement** anything without…"*) pressupunham que o papel edita e
  implementa. **O arquivo exigia escritas que não concedia.**

  Efeito prático observado: sob a mesma redação, um auditor escrevia seus pareceres normalmente
  enquanto outro **recusava** microlotes de documentação equivalentes — roteamento imprevisível,
  dependente de como o pedido era redigido.

  Agora: `tools:` concede `Write, Edit`; a proibição é explicitamente de **código de produto**
  (`internal/`, `npm/src/`, `pypi/trackfw/` e testes); e o que o papel **pode** escrever está
  **afirmado** — relatório, working context e documentação designada pelo orquestrador — com a
  ressalva de que recusar isso é erro de escopo na direção oposta.

### Notas de atualização

- **A correção só chega aos seus agentes depois de `trackfw agents update`.** Sem `--force` é
  suficiente, desde que você não tenha editado os arquivos em `~/.claude/agents/` à mão.
- Agentes que **implementam** código (`backend`, `qa`, `dba`, `frontend`, `infra`, `iac`, `data`,
  `tooling`, `architect`) **não** foram alterados.

### Breaking Changes

Nenhum. Não há mudança de comportamento do CLI: apenas o conteúdo dos arquivos de definição de
agente gerados por `trackfw agents install`/`update`.

## [6.9.0] - 2026-08-13

Ciclo de trabalho sobre o **credential guard**, iniciado a partir de um bug de produção e conduzido
por medição: o que se descobriu foi que o guard **falhava aberto** — quando o hook não conseguia
rodar, a ferramenta prosseguia.

### Added

- **`credential_guard_hook_resolvable`** (#160) — o `validate` passa a detectar hook de
  credential-guard registrado cujo script **não existe** ou **não é executável**. Cobre a classe do
  incidente que abriu este ciclo.
- **`credential_guard_script_integrity`** (#162) — detecta **sobrescrita** do script, comparando o
  conteúdo em disco com o template desta versão do binário. Severidade **`warning`**: o script não
  carrega marcador de versão, então a regra **não consegue** distinguir *drift* legítimo (não rodou
  `trackfw update` após um bump) de adulteração — a mensagem é causalmente neutra por isso.
- **`credential_guard_mode_downgrade`** (#162) — detecta rebaixamento de `credential_guard.mode`
  comparando com o **último commit**, de forma direcional (`block` no `HEAD` → não-`block` no disco).
- **Gate de paridade byte-a-byte** do script do credential-guard entre os 3 CLIs (#162) — não existia;
  o teste anterior reconstruía Node/Python por regex do texto-fonte, **sem executar os runtimes**, e
  era cego a deriva de ordem de composição.
- Documentação de **usuário final** no `README.md` (#162, #163) sobre o que estas verificações
  **não** cobrem.

### Changed

- **Hooks de attention e wiring de caminho** (#156, na v6.8.0) — contexto do ciclo.
- **Severidade das 3 regras de credential-guard é resolvida pela mais estrita entre o `HEAD` e o
  disco** (#163). As outras ~38 regras seguem **inalteradas**, com teste de zero-delta.
- **Invocações de `git` do validador** passam a rodar com o ambiente **sem nenhuma variável `GIT_*`**
  e ancoradas em `git -C <root>` (#163).

### Fixed

- **Auto-silenciamento das regras de credential-guard** (#163) — elas podiam ser desligadas pela
  **mesma edição não commitada** que deveriam denunciar, via `rules:` no `trackfw.yaml`. Sem commit,
  **sem rastro**.
- **Bypass por variáveis de ambiente** (#163) — `GIT_DIR`/`GIT_WORK_TREE`, e qualquer `GIT_*` capaz de
  fazer o `git` falhar (ex.: `GIT_CONFIG_COUNT` malformado), derrotavam a ancoragem **em silêncio**.
- **Guard de vacuidade `credential-guard-present`** ganha prova negativa dedicada (#158) — o gate que
  existia para impedir falso verde era, ele próprio, não provado.

### ⚠️ Breaking Changes — leia antes de atualizar

**Violações das 3 regras de credential-guard não são mais suprimíveis via `.trackfw-baseline.json`.**

Se o seu projeto **tolera** hoje uma dessas violações pelo baseline, ela passa a ser **reportada**.
É intencional: um controle que pode ser silenciado por um arquivo não versionado não é controle.

Duas saídas legítimas, ambas deixando rastro:

```yaml
# trackfw.yaml — commite esta mudança
rules:
  credential_guard_hook_resolvable: off
```

ou corrija a causa (normalmente `trackfw update`, que regenera o script e o wiring).

### Notas

- **Isto é detecção, não prevenção.** Foi **medido** que não há prevenção técnica possível, no escopo
  do trackfw, contra um agente com escrita irrestrita ao workspace: em 4 dos 6 CLIs de agente, um
  hook que falha simplesmente deixa a chamada prosseguir.
- **`governance_mode: lenient` continua convertendo tudo em warning**, inclusive estas regras. O
  problema está **reduzido, não resolvido** — tratado separadamente.
- Sem `HEAD` (repositório sem commits, `trackfw.yaml` não versionado) não há âncora, e a resolução
  cai no disco.

## [6.8.0] - 2026-08-12

### Added

- **Migração in-place dos comandos de hook estendida a Codex e Gemini** (#156) — o helper que
  reescreve entradas antigas de `settings.json`/`hooks.json` existia apenas para o Claude Code
  (`migrateClaudeHookCommand`). Generalizado para `migrateHookCommand`/`_migrate_hook_command`
  (Go/Node/Python) e ligado aos injectors de Codex e Gemini, que também são *merge-based*. Sem isso,
  qualquer mudança futura nas strings desses CLIs faria `trackfw update` **acrescentar** a entrada
  nova ao lado da antiga quebrada, em vez de corrigi-la.
- **Documentação do mecanismo de resolução de caminho por CLI** (#156) — nova seção em
  `docs/cli-parity.md` registrando os 4 mecanismos distintos, por que a heterogeneidade é
  intencional, e as pré-condições do fix do Codex que **não constam da documentação do fornecedor**.

### Fixed

- **Hooks de attention do Claude Code falhavam com "No such file or directory" após `cd`** (#156) —
  mesma classe de bug corrigida em 6.7.1 para o `credential-guard`, que aquele release deixou
  explicitamente fora de escopo. `trackfw-attention-signal.sh` e `trackfw-attention-cleanup.sh`
  passam a usar `$CLAUDE_PROJECT_DIR/scripts/...` (Go/Node/Python). Frequência de disparo é menor
  que a do credential-guard porque os hooks de attention casam apenas o matcher `AskUserQuestion`.
- **Hooks do Codex CLI não resolviam a partir de subdiretório** (#156) — o Codex não expõe env var
  de raiz de projeto para hooks de repositório e executa os comandos com o `cwd` **da sessão**, que
  não é necessariamente a raiz. Os 6 comandos passam a ser emitidos como
  `"$(git rev-parse --show-toplevel)/scripts/..."`, forma recomendada pela própria documentação do
  fornecedor. Verificado empiricamente com `codex-cli` real, incluindo controle negativo (o caminho
  relativo antigo falha a partir de subdiretório; o novo funciona).
- **Hooks do Gemini CLI passam a resolver contra a raiz do projeto** (#156) — os 8 comandos passam a
  usar `$GEMINI_PROJECT_DIR/scripts/...`, forma usada em 100% dos exemplos oficiais. Mudança segura
  por construção: a variável resolve para a raiz independentemente de o `cwd` derivar ou não.

### Changed

- **Nada muda para Cursor, GitHub Copilot CLI e Kiro** (#156) — verificação em documentação primária
  mostrou que Cursor executa hooks de projeto a partir da raiz por design, e que o wiring do Copilot
  **já estava correto** por usar o campo nativo `"cwd": "."`. Kiro ficou como `INDETERMINADO`: a
  documentação oficial não descreve o diretório de trabalho da *Shell Command action*, e o padrão
  adotado é não alterar o que não se pode verificar. Registrado em `docs/cli-parity.md`.

### Notas de atualização

- Projetos com `settings.json`/`hooks.json` gerados por versões anteriores precisam rodar
  `trackfw update` para que a migração in-place reescreva as entradas antigas.
- O fix do Codex só produz efeito em projeto marcado como `trusted` em `~/.codex/config.toml` —
  fora disso o Codex ignora hooks de projeto silenciosamente. Comportamento do fornecedor, não do
  trackfw.

### Breaking Changes

Nenhum. As entradas antigas são migradas in-place; nenhuma ação manual é necessária além de rodar
`trackfw update`.

## [6.7.1] - 2026-08-09

### Fixed

- **`credential-guard` no Claude Code falhava com "No such file or directory" após `cd` para
  subdiretório** (#154) — o comando registrado em `.claude/settings.json` era um caminho relativo
  puro, resolvido contra o cwd *dinâmico* do hook (que rastreia `cd`s do agente durante a sessão),
  não a raiz do projeto. Passa a usar `$CLAUDE_PROJECT_DIR/scripts/trackfw-credential-guard.sh`
  (Go/Node/Python), env var que o Claude Code garante fixa na raiz do projeto. `settings.json` já
  gerados por versões antigas são migrados in-place ao rodar `trackfw update`/`init` de novo, em
  vez de acumular uma segunda entrada quebrada ao lado da corrigida. Escopo: só o wiring do Claude
  Code, CLI onde o bug foi reportado e reproduzido.
- **`pypi/trackfw/__init__.py` com fallback de versão desatualizado** (#154) — literal `6.6.0`
  esquecido no bump de release para `6.7.0`, quebrando `scripts/check-cli-parity.sh`.

## [6.7.0] - 2026-08-09

### Added

- **Cobertura de `Read`/`Write`/`Edit` no `credential-guard`** (#152) — o wiring gerado por
  `update harness`/`init`/`update` (Go/Node.js/Python, 6 CLIs nativos) passa a registrar o hook
  também para os tools de leitura/escrita de arquivo equivalentes a `Read`/`Write`/`Edit`, além do
  `Bash`/shell já coberto: Claude (`Read`/`Write|Edit`), Gemini
  (`read_file|read_many_files`/`write_file|replace`), Kiro (`read`/`write`), GitHub Copilot
  (`view`/`create|edit`), Cursor (`Read`/`Write` via eventos genéricos `preToolUse`/`postToolUse`).
  Codex documentado como limitação explícita — não expõe tool de leitura interceptável por hook;
  escrita/edição coberta via `apply_patch`.
- **Segunda camada de detecção do `credential-guard` — conteúdo de arquivo referenciado** (#152) —
  além de escanear o payload cru do tool call, o script agora resolve e escaneia (teto de 1MB) o
  conteúdo de alvos de redirect não-efêmeros e de argumentos de arquivo existente quando o comando
  é `cat`/`head`/`tail`/`jq`/`grep` — cobre o padrão `head -c 50 arquivo-com-segredo` sem exigir um
  resolvedor de dataflow completo.

### Changed

- **`credential-guard` em escopo global: modo default `warn` → `block`** (#152) — sem exigir novo
  arquivo de config: reusa a leitura de `credential_guard.mode` de `trackfw.yaml` já existente no
  escopo de projeto quando presente no cwd; sem essa config explícita, o fallback passa a bloquear
  em vez de só avisar. Quem já define `credential_guard: mode: warn` explicitamente no próprio
  `trackfw.yaml` não tem nenhuma mudança de comportamento.

## [6.6.0] - 2026-08-08

### Added

- **`trackfw adr new/list --scope project|global`** (#149) — novo flag nos 3 CLIs (default
  `project`, comportamento atual 100% preservado). `--scope global` escreve/lista em
  `~/.trackfw/adr/ADR-YYYY-MM-DD-<slug>.md` — mesmo diretório-base de `~/.trackfw/scripts/`
  (credential-guard) — sem exigir `trackfw.yaml`/raiz de projeto no cwd. Python ganhou
  `adr list`, que não existia antes desta feature. `--dir`/`--status` pré-existentes do
  Python (drift antigo) ficam intactos, passam a ser mutuamente exclusivos com
  `--scope global`.
- **Auto-registro de `~/.trackfw/adr` em `adr_dirs` via `trackfw update`** (#150) — o
  comando (escopo projeto, 3 CLIs) passa a registrar `~/.trackfw/adr` em `adr_dirs` do
  `trackfw.yaml` do projeto, mas somente se esse diretório existir e contiver ao menos um
  `ADR-*.md`. Escrita cirúrgica e idempotente, preserva comentários/demais chaves do arquivo
  byte a byte; nunca escreve "no escuro" contra um diretório vazio/inexistente.
- **Escolha de escopo (local/global) ao gerar ADR draft em `req new`** (#150) — no fluxo
  interativo (Go+Node.js) que detecta domínios e gera ADR drafts via probes, um único prompt
  por sessão de REQ pergunta se os ADRs são locais (default) ou globais. Sem TTY,
  comportamento inalterado. Python não tem esse fluxo de probes/ADR-draft — gap de paridade
  pré-existente, agora documentado em `docs/cli-parity.md`.

## [6.5.1] - 2026-08-08

### Fixed

- **`trackfw update harness` não gerava o script global de credential-guard** (#147) —
  o wiring de hooks `*-credential-guard` (Claude/Codex/Gemini/Cursor/Copilot/Kiro)
  apontava para `~/.trackfw/scripts/trackfw-credential-guard.sh`, mas nenhum dos 3 CLIs
  (Go/Node.js/Python) chamava a função que gera esse arquivo — hooks instalados
  apontando para um script inexistente, falhando com "No such file or directory".
  `update harness` passa a gerar o script uma vez no início do fluxo (pulado em
  `--dry-run`).
- **JSON de `trackfw update harness --json` corrompido pelo fix acima (Go)** (#147) —
  `GenerateGlobalCredentialGuardScript` imprimia um checkmark de sucesso via
  `fmt.Printf` incondicionalmente, vazando texto solto para o stdout antes do JSON.
  Corrigido para escrever silenciosamente, alinhado ao padrão já usado por
  `harnessClaudeSkillTarget`.

### Changed

- **Remoção de geradores legados órfãos** (#147) — `InstallCodex`/`InstallCopilot`/
  `InstallCursor`/`InstallGemini`/`InstallWindsurf`/`InstallAmazonQ` (Go) e o wrapper
  `installGlobalSkill()`, código pré-catálogo sem chamadores em produção, superados
  pelo sistema `internal/integrations`. Em Node.js/Python só as funções
  `installCodex`/`install_codex` foram removidas — os dicts de fixture usados pelos
  testes de reconhecimento de conteúdo legado foram preservados.

## [6.5.0] - 2026-08-07

### Added

- **Hook de guarda contra materialização de credenciais reais por subagentes** (#141) —
  `trackfw-credential-guard.sh`, novo hook gerado nos 3 stacks, detecta padrão de JWT
  (`eyJ...`) e AWS access key (`AKIA...`) em comandos Bash e os conecta aos 6 CLIs da wave
  nativa (Claude Code, Codex, Gemini CLI, GitHub Copilot, Cursor, Kiro). Modo avisador por
  padrão (`credential_guard.mode: warn`, default), bloqueio opt-in via `trackfw.yaml`
  (`mode: block`, exit 2). Novo gate de paridade estrutural
  (`scripts/check-agent-hooks-parity.sh`) protegendo os `hooks.json`/`settings.json`
  gerados por CLI contra divergência entre Go/Node.js/Python.
- **Credential-guard em escopo global via `trackfw update harness`** (#143) — 6 alvos novos
  (`<tool>-credential-guard`), opt-in puro (não muda o comportamento de `trackfw init`/`update`),
  instala o hook em `~/.claude/settings.json`/`~/.codex/hooks.json`/`~/.gemini/settings.json`/
  `~/.cursor/hooks.json`/`~/.copilot/settings.json`/`~/.kiro/hooks/`, protegendo qualquer
  projeto do usuário, com ou sem `trackfw.yaml`. Dedup por leitura: o wiring por-projeto
  detecta instalação global já existente e evita duplicar a proteção no mesmo comando.
  Novo gate `scripts/check-harness-hooks-parity.sh` cobrindo os 6 arquivos de hook globais.

### Fixed

- **Divergência de versão no fallback do pacote Python e schema legado de hooks do Cursor**
  (#142) — `pypi/trackfw/__init__.py` estava com fallback desatualizado (`6.3.1`), bloqueando
  `make quality`/`make parity` de ponta a ponta; alinhado a `6.4.1`. Wiring legado de
  attention-signal/cleanup do Cursor migrado do schema inválido (nível raiz) para o schema real
  confirmado pela documentação oficial (`hooks.preToolUse`/`hooks.postToolUse`, aninhado), com
  migração automática para projetos que já tinham o trackfw instalado.

Breaking Changes: nenhuma.

## [6.4.1] - 2026-08-05

### Fixed

- **Template canônico do agente Architect ainda instruía `git checkout -b` cru** (#139) —
  `trackfw branch new <type>/<slug>` (v6.4.0) foi criado exatamente para mover o gate
  `branch_has_wip_roadmap` para antes da criação da branch, mas o parágrafo "Git authority" do
  template — deployado como `~/.claude/agents/trackfw-architect.md` via `trackfw update harness` —
  nunca mencionava o comando. Agora instrui `trackfw branch new` como forma preferencial, com
  fallback documentado para `git checkout -b` cru quando o comando não existir (binário anterior a
  v6.4.0) ou falhar por motivo diferente do bloqueio esperado por falta de roadmap.

### Internal

- Scaffold de governança do próprio repositório (slash commands `architect`/`barrier`, workflow de
  CI `trackfw-gate.yml`, scripts de attention hooks) atualizado para os artefatos gerados pela
  v6.4.0 (#138).

Breaking Changes: nenhuma.

## [6.4.0] - 2026-08-05

### Added

- **OpenCode (opencode.ai) como 10º target de integração** (#126, #134, #135) — `agents`/`skills
  install|uninstall|update`, `trackfw init --ai-tools opencode` e o harness de `update` passam a
  suportar OpenCode nos 3 CLIs, permitindo rotear agentes trackfw para modelos open-source/locais
  configurados pelo usuário (Ollama, LM Studio, etc.). O frontmatter do agente é reconstruído do
  zero (`description` + `mode: subagent` fixo, sem `model:`/`tools:`/`memory:`) porque o schema do
  OpenCode trata `tools:` como chave reservada — reutilizar o frontmatter original derruba o
  carregamento do projeto inteiro no OpenCode real (confirmado contra o binário 1.18.13). Skills
  não precisam de tratamento especial (schema já compatível). Documentado em `docs/cli-parity.md`.
- **`trackfw branch new <tipo>/<slug>`** (#125) — bloqueia a criação de uma branch de
  feature/fix/refactor antes de existir um REQ+roadmap correspondente em `wip/`, prevenindo
  "trabalho órfão" sem rastreabilidade de governança. Complementa a regra `branch_has_wip_roadmap`
  do `trackfw validate` com um gate preventivo no momento da criação da branch.

### Fixed

- **Dispatch de subagente sem `subagent_type` explícito** (#123) — o template do agente Architect
  nomeava especialistas em prosa (`squad:`) sem instruir o harness a passar `subagent_type`
  explicitamente, fazendo alguns harnesses (ex: Windsurf) invocarem `general-purpose` em vez do
  especialista nomeado. Corrigido com uma seção de "contrato de dispatch" agnóstica de preset de
  identidade.
- **`json.MarshalIndent` do Go escapava HTML, divergindo de Node.js/Python** (#128, #130) — 3
  targets do catálogo (Kiro, Amazon Q, Antigravity legacy) recebiam `<`, `>` e `&` como
  `<`/`>`/`&` só no Go, quebrando paridade byte-a-byte. Corrigido com
  `json.Encoder.SetEscapeHTML(false)`.
- **`discover --init` não gerava os scripts de attention hooks em Go/Node.js** (#121, #124) —
  lacuna de paridade pré-existente com o Python; e os 3 scripts (Go, Node.js, Python) divergiam em
  conteúdo entre si sem nenhum gate de paridade cobrindo isso (#122, #133) — unificados e agora
  cobertos por `check-attention-scripts-parity.sh`.
- **Job `parity` do CI só rodava 4 dos 15 scripts de `make parity`** (#129, #132) — a suíte
  inteira de 101 cenários de falsificação (prova de que os gates não são vazios) nunca rodava de
  forma automatizada; o job agora roda `make parity` diretamente.

Breaking Changes: nenhuma.

## [6.3.1] - 2026-08-04

### Fixed

- **`req list`/`req move` não enxergavam `REQDir` com subpastas, e `req move` não movia o arquivo**
  (#116) — os 3 CLIs descobriam REQs só num nível de `req_dir`, ignorando layouts por-estado
  (`req_dir/<estado>/`) e by_agent (`req_dir/<agente>/<estado>/`), mesmo com `trackfw context` já
  enxergando os mesmos arquivos. `req move` também nunca movia o arquivo fisicamente, só reescrevia
  `status:` no lugar, divergindo do padrão já usado por `roadmap move`. Agora os 3 CLIs descobrem
  REQs nos 3 layouts sem flag adicional, e `req move` move fisicamente o arquivo quando ele já está
  numa subpasta de estado reconhecida — permanecendo in-place, sem migração forçada, para REQs
  soltas em `req_dir/`. Fecha também uma lacuna de paridade pré-existente: o CLI Python não tinha
  `req list`.
- **`make quality` falhava sob locale `pt_BR.UTF-8`** (#117) — o gate de falsificação pinava
  byte-a-byte a mensagem de sucesso do `validate` contra um literal em inglês hardcoded, mas os 3
  CLIs imprimem essa mensagem via i18n, dependente do locale do processo. O gate agora fixa o
  locale nas comparações, tornando-o determinístico independente da máquina onde roda.
- **`req move` no CLI Node.js despejava stack trace em vez de mensagem de erro limpa** (#118) —
  erros de `req move` (REQ não encontrada, status inválido, etc.) subiam como rejeição de Promise
  não tratada. Agora produz `Error: <mensagem>` em stderr e código de saída não-zero, como Go e
  Python já faziam.

Breaking Changes: nenhuma. REQs soltas em `req_dir/` continuam com comportamento in-place idêntico
ao anterior — nenhum projeto existente é migrado automaticamente para o layout por-estado.

## [6.3.0] - 2026-08-03

### Fixed

- **5 scanners artesanais de `trackfw.yaml` eliminados** (#109) — `update` e `sync`, nos 3 CLIs,
  liam o arquivo linha a linha com uma gramática diferente da do carregador central (mesma classe
  de defeito eliminada em #106 para `validate`, viva em outro endereço). Chave aninhada homônima
  sequestrava o valor da raiz em silêncio; valor entre aspas, comentário à direita e escalar com
  dois-pontos interno quebravam a leitura. Os 3 CLIs passam a resolver os mesmos 11 campos
  (`hooks`, `ci`, `backend`, `frontend`, `pkg_manager`, `linear_api_key`, `linear_team_id`,
  `jira_base_url`, `jira_email`, `jira_token`, `jira_project`) pelo carregador único.
- **`trackfw update` do Python não lia `hooks`/`ci`/`backend`/`frontend`/`pkg_manager`** (#109) —
  Go e Node decidiam quais git hooks e qual workflow de CI gerar com base nesses campos; o Python
  não tinha o leitor. Fechado — mesmo efeito observável nos 3 CLIs, provado por teste que demonstra
  a mudança (não apenas testes existentes permanecendo verdes).

### Changed

- **Namespaces `Update` e `Sync` no contrato de config** (#109) — `ProjectConfig` ganha os dois
  namespaces tipados; chaves no `trackfw.yaml` permanecem planas na raiz, com os nomes atuais.
  Documentado em `docs/cli-parity.md` e `README.md`.
- **3 cenários novos de proteção de falsificação** (#109) — um por CLI em
  `scripts/check-gates-falsify.sh`, provados por reintrodução temporária do scanner eliminado:
  cada cenário falha se o scanner artesanal voltar.

Breaking Changes: nenhuma. Preservação mecânica de `linear_api_key`/`jira_token` (roteamento pelo
carregador, sem mudança de tratamento) e de todos os textos de erro de `sync`/`update`.

## [6.2.0] - 2026-08-02

### Added

- **Regra `adr_accepted_when_req_done`** (#103) — ADR não aceito referenciado por REQ `Done` passa
  a ser violação (`error`). Fecha a lacuna que deixou um ADR em `Proposed` governar sete REQs
  concluídas sem nenhum gate detectar. Introduz noção canônica de "ADR não aceito" cobrindo
  `Draft` **e** `Proposed`, e com isso corrige a `blocked_by_draft_adr`, que era cega a `Proposed`
  — ou seja, só funcionava para stubs gerados por `req new`, não para ADRs criados por `adr new`.
- **Comando `status` unificado nos 3 CLIs** (#105) — Go/Node exibiam uma visão acionável e o
  Python um inventário de contagens; agora os três produzem a **mesma** saída, somando as duas
  visões. Inclui bloco `📊 Inventory` com ADRs, REQs discriminadas por status real
  (`Open`/`Done`/`Closed`) e roadmaps pelos **seis** estados.

### Fixed

- **`analyzing` omitido na contagem do Python** (#105) — o comando `status` enumerava 5 dos 6
  estados, em três pontos do código. Roadmap em `analyzing/` sumia da contagem, em silêncio.
- **Backticks tornavam a referência invisível** (#104) — ``ADR: `docs/adr/X.md` `` produzia um token
  que não terminava em `.md`, e a referência não era encontrada. 13 REQs do repositório usam essa
  forma; três ficavam inalcançáveis por qualquer regra que dependesse do extrator.
- **Python ignorava a própria chave de i18n** (#104) — `validate.ok` existia nos três locales, mas
  o CLI Python imprimia `"✓ Governance OK"` hardcoded. Os três agora imprimem a mesma mensagem.
- **Delimitador não pareado e ordenação do fallback de agentes** (#105) — `ADR: "X.md'` resolvia em
  Go/Node e não no Python; e `_list_dirs` não ordenava, deixando a ordem dos agentes dependente da
  ordem de criação no filesystem.
- **Sequência YAML em bloco não indentada descartada por Go e Node** (#105) — `agents:\n- zeus` é
  YAML válido, mas os dois tratavam linha sem indentação como top-level e **descartavam a lista em
  silêncio**. O Python lia corretamente. Afetava `adr_dirs`, `agents`, `acceptance_markers` e
  `link_fields`.
- **Lista YAML inline descartada pelos três** (#105) — `agents: [zeus, apolo]` era ignorada sem
  aviso.
- **Config malformada era descartada em silêncio** (#106) — passa a falhar com mensagem clara e
  exit não-zero, idênticos nos três CLIs. Config ausente, vazia ou só com comentários continua
  caindo nos defaults, sem erro.
- **`validate` contornava o carregador de config** (#106) — lia `trackfw.yaml` com leitores
  artesanais próprios. Com `wip_limit: "3"`, o carregador lia 3 e o `validate` reportava 1.

### Changed

- **Parser de config passa a usar biblioteca YAML** (#106) — `gopkg.in/yaml.v3` (Go, promovida de
  indirect), `yaml` 2.x (Node) e **`PyYAML` (Python — primeira dependência de runtime do pacote,
  que era zero-dep)**. Substitui ~1085 linhas de parser artesanal. Qualquer YAML válido passa a
  ser aceito, incluindo mapas inline, listas aninhadas e âncoras.

  As três bibliotecas divergem em coerção de tipo — `yes` vira booleano só no Python, `010` vira
  `8` em Go/Python e `10` no Node, datas viram tipo data em Go/Python. Por isso todo escalar é
  **normalizado para string na fronteira do parser**, lendo o nó bruto: os consumidores existentes
  não mudam e os três CLIs concordam por construção.
- **Remoção do parâmetro morto `roots`** de `referenceExists` nos 3 CLIs (#104) — era recebido e
  nunca usado, enquanto três chamadores em cada CLI o passavam de boa-fé.

### Internal

- Proteção de falsificação em CI ampliada de **24 para 92 cenários** em
  `scripts/check-gates-falsify.sh`, cobrindo contratos gerador↔validador, paridade de saída entre
  CLIs e coerção de schema YAML.
- `scripts/check-validate-parity.sh` ganhou fixture violadora e guard de vacuidade por regra —
  antes passava sem discriminar nada, porque o repositório não tinha artefato que violasse.
- CI passa a instalar as dependências Python declaradas em `pypi/pyproject.toml` nos jobs `python`
  e `parity`, e o smoke de pacote deixou de usar `--no-deps`, o que também valida a declaração de
  dependências.

## [6.1.0] - 2026-08-01

### Added

- **Dashboard: abas ADRs e REQs** (#94) — ADRs e REQs deixam de ser alcançáveis apenas como nós
  do grafo da aba Chain e ganham listas navegáveis, com busca textual (case- e acento-insensitive)
  e filtro de status derivado dinamicamente dos valores presentes na resposta. Clicar numa linha
  reusa o drawer existente. Nenhum endpoint novo: as listas derivam de `/api/chain`.

### Fixed

- **Segurança — XSS armazenado no drawer** (#95) — `openDrawer` renderizava a saída de
  `marked.parse()` diretamente em `innerHTML`, sem sanitização. Uma ADR maliciosa vinda de um PR
  executava script quando o mantenedor abria o drawer para revisar. Introduz DOMPurify 3.4.12 com
  SRI, sanitizando num ponto único, e fail-safe que degrada para texto puro quando o sanitizador
  não carrega — nunca HTML bruto.
- **`roadmap new` gerava artefato que o próprio `validate` rejeitava** (#96) — o gerador emitia
  `**Acceptance criteria:**` (negrito) enquanto o validador exige o heading `## Acceptance
  Criteria`. Todo roadmap novo falhava na primeira transição para `wip`, nos 3 CLIs. Os geradores
  passam a emitir também o heading consolidado, preservando os blocos por microlote.
- **Falso-positivo `ref_targets_exist` em `roadmap new --from-req`** (#97) — o campo `req:` do
  frontmatter recebia apenas o basename, e o validador o resolve relativo ao cwd. Passa a gravar
  o caminho relativo completo, nos 3 CLIs. Corrige junto o falso-**negativo** do caminho simples,
  em que `roadmap new --req <path>` gravava `req: ""` vazio e nenhuma violação disparava.
- **Links `.md` relativos no drawer retornavam 403** (#98) — o interceptador passava o href bruto
  para `openDrawer`. Passa a resolver o href contra o diretório do documento aberto, cobrindo
  `./X.md`, `X.md` e `../` encadeados. Link que resolva para fora dos diretórios permitidos exibe
  o caminho resolvido em mensagem explicativa, em vez de `Forbidden` cru.
- **Cadeia de suprimentos do dashboard** (#99) — `marked`, `chart.js` e `d3` ganham `integrity`
  (SRI), `crossorigin` e `referrerpolicy`. O `htmx` é **removido** por não ter nenhum uso,
  eliminando o `unpkg.com` da cadeia. O Tailwind permanece sem SRI de forma deliberada — a URL é
  não-versionada e um hash fixo quebraria o dashboard no próximo release deles; a razão está
  documentada no próprio `index.html`.

### Changed

- **Remoção do parâmetro morto `roots`** de `referenceExists` / `_reference_exists` nos 3 CLIs
  (#97). O parâmetro era recebido e nunca usado, enquanto três chamadores em cada CLI o passavam
  de boa-fé. A validação permanece estrita: um `req:` com basename continua reprovando.

### Internal

- Proteção de falsificação em CI ampliada de **24 para 42 cenários** em
  `scripts/check-gates-falsify.sh`, cobrindo o contrato gerador↔validador do heading de critérios
  de aceite e do campo `req:` do frontmatter, nos 3 CLIs e nos dois caminhos de geração.

## [6.0.0] - 2026-07-30

### Por que esta versão é major

Duas mudanças na superfície de versão do CLI quebram consumidores:

1. **O CLI Go deixa de imprimir o prefixo `v`.** `trackfw v5.0.0` passa a
   `trackfw 6.0.0`, em `version` e em `--version`. O `v` é convenção de *tag
   Git*, não de string de versão — o SemVer especifica que `v1.2.3` não é uma
   versão semântica, e `npm/package.json` e `pypi/pyproject.toml` não podem
   carregá-lo. A **tag Git permanece `v<x.y.z>`**.
2. **`trackfw -v` deixa de funcionar no CLI Go.** O atalho era aceito apenas
   pelo Go, exposto por default do cobra e não por decisão de design. `-v` e
   `--verbose` passam a ser **reservados** para um futuro modo verboso, alinhado
   à convenção de `docker`, `kubectl`, `ansible`, `ssh` e `curl`.

**Migração:**

- Scripts que parseiem a saída de `trackfw version` ou `trackfw --version` devem
  esperar `trackfw <semver>` **sem** o prefixo `v`, nos três runtimes.
- Substitua `trackfw -v` por `trackfw --version` ou `trackfw version`, que
  funcionam nos três runtimes desde a `5.0.0`.

### Changed
- **Saída de versão unificada nos três CLIs.** `version` e `--version` passam a
  imprimir **a mesma linha**, `trackfw <semver>`, byte-idêntica entre as duas
  superfícies e entre os três runtimes. Antes, o Go emitia o prefixo `v` e o
  `--version` do Node.js imprimia o número puro, sem o nome do programa —
  comportamento default do `.version()` do commander.
- **`-v` reservado para verbose.** Nenhum runtime o vincula a `--version`; os
  três o rejeitam com código de saída não-zero. A reserva é **contratual**:
  nenhum runtime o aceita como no-op, porque uma flag aceita sem efeito é
  indistinguível de uma flag quebrada.

### Fixed
- **O gate de paridade deixa de assinar divergências.** `check-cli-parity.sh`
  usava uma regex específica para o Node.js, que codificava a divergência do
  `--version` como comportamento esperado, e `^trackfw .+` para os outros dois —
  frouxa o bastante para aceitar `trackfw v5.0.0` e `trackfw 5.0.0` igualmente.
  Era por isso que o prefixo `v` sobrevivia a todas as auditorias. Os três
  passam a usar a mesma asserção literal, mais comparação byte-a-byte das seis
  saídas.

### Internal
- Seção `## Version output` em `docs/cli-parity.md` pina o formato literal, a
  equivalência entre as duas superfícies, a fonte da string por runtime, a
  asserção do gate e a reserva do `-v`.
- Registrada a fronteira do que **não** é unificado: mensagem e exit code de
  flag desconhecida seguem divergindo (cobra 1, commander 1, argparse 2), por
  serem gerados pelos frameworks e valerem para toda flag. Unificá-los exigiria
  sobrescrever o tratamento de erro dos três globalmente.
- Contagem de cenários de falsificação sobe de 21 para **24**, incluindo dois
  seams que provam **braços independentes** da asserção de versão (formato e
  comparação de bytes) e um seam com **guarda de vivacidade**, que compila o
  binário corrompido e confirma que ele exibe o defeito — não apenas que o
  arquivo mudou.

## [5.0.0] - 2026-07-30

### Por que esta versão é major

Quatro mudanças observáveis quebram consumidores que parseiam saída do CLI:

1. **Campo `wave` do documento JSON do barrier passa de número para string.**
   `{"wave": 2}` vira `{"wave": "2"}`. Necessário para suportar rótulos com
   sufixo (`2-bis`), que não são inteiros.
2. **Mensagens de erro do barrier mudam de `wave number` para `wave label`.**
   O texto é pinado literalmente em `docs/cli-parity.md` e agora nomeia o token
   rejeitado em vez de despejar a linha inteira.
3. **`## Wave 0` passa a ser rejeitada.** A gramática exige parte inteira ≥ 1.
   Roadmaps que usassem `Wave 0` deixam de ser auditáveis pelo barrier.
4. **`trackfw roadmap move` no CLI Python deixa de imprimir
   `Roadmap movido para: <caminho>`** e passa a imprimir
   `✓ moved <basename> → <diretório>`, alinhado a Go e Node.js. Era divergência
   de paridade pré-existente: idioma, forma e conteúdo diferiam dos outros dois
   runtimes.

**Migração:** consumidores de `trackfw barrier --json` devem tratar `wave` como
string. Scripts que casem mensagens de erro do barrier ou a saída de
`roadmap move` no Python precisam atualizar os padrões. Roadmaps com `Wave 0`
devem renumerar a partir de 1.

### Added
- **Rótulo de wave com sufixo no barrier**, nos três CLIs. Gramática
  `<inteiro>[-<sufixo>]` com sufixo `[a-z0-9]+`: `2`, `2-bis`, `2-hotfix`.
  Resolve o caso real de wave corretiva acrescentada **depois** que uma wave já
  foi executada e commitada, sem renumerar as waves seguintes já citadas em
  mensagens de commit. Rótulos são identidades distintas — `--wave 2` nunca casa
  com `Wave 2-bis`. Ordenação pinada: `2` < `2-bis` < `2-hotfix` < `3`.
- **`trackfw roadmap move` sincroniza a referência `roadmap:` da REQ pareada**,
  nos três CLIs. Antes, mover um roadmap deixava toda REQ que apontava para ele
  com referência inválida, e `trackfw validate` reprovava com
  `ref_targets_exist` — o comando de governança produzia um estado que o próprio
  validador rejeita. Cinco cardinalidades pinadas: zero REQs (no-op silencioso),
  uma, várias (ordenadas por basename), aponta para outro roadmap (não tocada) e
  referência já correta (nenhuma escrita, idempotente byte-a-byte).
- Novo gate de paridade `scripts/check-roadmap-move-parity.sh` com 5 cenários
  cross-runtime, todos com vacuity-guard, e cenário de falsificação que corrompe
  a implementação (nunca a asserção) com guarda contra padrão de `sed` obsoleto.
- Cenários de paridade do rótulo de wave em `scripts/check-barrier.sh`:
  heading malformada nas **duas** posições (antes e depois da wave alvo),
  identidade `2-bis` vs `2`, `Wave 0` e argumento `--wave` inválido.

### Fixed
- **`trackfw init --ai-tools <tool>` abortava o scaffold de um projeto novo**
  quando o harness global do usuário continha um artefato trackfw desatualizado.
  O preflight de `install` retornava erro para artefato `outdated` + `owned` e,
  como o lote é atômico com rollback, descartava a operação inteira. Agora o
  artefato é **pulado** com aviso em stderr, os bytes preservados e o restante do
  lote aplicado, com exit 0. Artefato `modified` continua sendo erro sem
  `--force` — bytes do usuário nunca são pulados em silêncio.
- **Heading de wave malformada abortava apenas quando posicionada antes da wave
  solicitada** no Node.js e no Python. Uma heading inválida depois da wave alvo
  não era visitada, e o barrier retornava exit 1 `blocked` em vez de exit 2 —
  fazendo um roadmap malformado ser lido como "wave reprovada", o que a decisão
  12 do ADR do barrier proíbe explicitamente. A detecção passa a ser pré-passo
  completo nos três runtimes.
- **Ordenação de REQs sincronizadas divergia nos três runtimes**, cada um por um
  motivo diferente: Go concatenava globs por agente e por estado; Node.js usava
  `readdirSync` sem `sort`; Python ordenava por caminho completo em vez de
  basename. Pinada como lexicográfica por basename.

### Internal
- Contrato de escopo de `install` documentado em `docs/cli-parity.md`, com o
  registro explícito de que as decisões D1/D4 do ADR de escopo de instalação
  permanecem em vigor: `trackfw init --ai-tools` sem TTY instala em escopo
  **global**, por decisão deliberada.
- ADR do barrier emendado com as decisões **15** (wave identificada por rótulo,
  não por inteiro) e **16** (heading fora da gramática aborta o documento
  inteiro — é feature, não defeito: ignorá-la deixaria os MLs daquela wave sem
  auditoria).
- Contagem de gates de falsificação sobe de 19 para 21 cenários, e de 12 para 14
  gates provados não-vacuosos.

## [4.0.0] - 2026-07-29

### Por que esta versão é major

Os cinco aliases de integração deprecated foram **removidos** do CLI Go:
`trackfw copilot`, `trackfw cursor`, `trackfw gemini`, `trackfw windsurf` e
`trackfw amazonq`. O fluxo canônico passa a ser exclusivamente `trackfw agents`
e `trackfw skills`.

Contexto que reduz o impacto real da quebra:

- Os aliases existiam **apenas no CLI Go**. Node.js e Python nunca os
  registraram, então usuários desses runtimes não são afetados.
- As superfícies de instalação marcadas como `legacy` no catálogo **não** foram
  removidas. Elas não são aliases de CLI e continuam listáveis e atualizáveis
  explicitamente, preservando o caminho de migração.

**Migração:** substitua `trackfw <tool>` por
`trackfw agents install --targets <tool>` ou
`trackfw skills install --targets <tool>`.

### Added
- `trackfw barrier <roadmap> --wave <n> [--json]` nos três CLIs: núcleo
  determinístico de liberação de wave, agnóstico de stack. Verifica MLs
  concluídos, evidências dos critérios de aceite, gates declarados no roadmap e
  `trackfw validate`. Retorna `passed` ou `blocked`, com exit code 2 reservado
  para erro de uso — distinto de reprovação.
- Slash command `/trackfw:barrier` com o checklist operacional completo,
  explicitando que a barrier verde do CLI é necessária mas não suficiente: as
  inspeções especializadas e a auditoria de diff não são avaliadas pelo binário.
- `trackfw update harness`: atualização do harness global em escopo próprio, sem
  exigir projeto. Quatro estados (`updated`, `skipped`, `missing`, `failed`),
  `--dry-run`, `--json`, `--targets` e `--install-missing`.
- Quatro gates de paridade cross-runtime, todos com cenário de falsificação:
  `check-barrier.sh`, `check-slash-parity.sh`, `check-rules-parity.sh` e
  `check-update-parity.sh`.

### Changed
- **Autoridade Git concentrada no orquestrador.** Os 11 agentes especialistas
  passam a declarar que não executam operações Git e que atuam somente por
  handoff autocontido. Apenas `trackfw_architect` cria branch, audita diff,
  commita e faz push.
- **`trackfw update` deixa de mutar estado global.** Antes, rodá-lo em vinte
  projetos repetia a mesma escrita global vinte vezes.
- Superfície única `trackfw help [assunto|chave]` nos três CLIs, com resolução
  determinística e sugestão em caso de assunto desconhecido. As flags nativas
  `--help` seguem preservadas.

### Fixed
- Paridade real entre os três runtimes em saída JSON, mensagens de erro, ordem de
  chaves e conjuntos de targets — divergências que as suítes por runtime não
  detectavam porque cada uma passava isoladamente.
- Bloco `Architecture Directives` estava duplicado dentro do gerador Go.
- Mapa duplicado de slash commands no Node.js: `--force` instalava 6 dos 9.
- Em projeto novo, `GEMINI.md`, `.github/copilot-instructions.md`,
  `.windsurfrules` e `.amazonq/developer/guidelines.md` voltam a ser criados de
  forma idempotente.
- `check-update-parity.sh` mutava o `CLAUDE.md` do repositório e retornava exit 0
  ao fazê-lo; agora há cenário que compara `git status --porcelain` antes e
  depois de rodar os gates.

### Internal
- Cenários de falsificação: 13 → 19. Gates provados não-vacuosos: 8 → 12.

## [3.1.0] - 2026-07-27

### Added
- `trackfw ship` com fluxo governado de commit, push e abertura de PR/MR, agnóstico de forge.
- Harness convergente para os CLIs e integrações de agentes/skills.

### Fixed
- Robustez dos gates de governança e paridade entre Go, Node.js e Python.
- Integridade referencial e ciclo de vida das REQs, incluindo estado `analyzing`.
- Convergência de templates, flags Python, parsing de valores YAML e contrato de schemas.
- `stale_wip` determinístico e configurável, diagnóstico explícito de erros de I/O e identity parity
  derivado do catálogo canônico.

### Changed
- Estrutura e frontmatter dos roadmaps canonicalizados, com documentação e artefatos sincronizados.

Nenhuma mudança breaking após a versão 3.0.0.

## [3.0.0] - 2026-07-25

### Por que esta versão é major

Até a `2.16.0`, `agents` e `skills` eram instalados **silenciosamente no
projeto atual**: `--scope` tinha default fixo `project` e nenhum dos três CLIs
perguntava onde instalar. O único prompt existente cobria apenas quais CLIs e
quais itens, e sequer disparava quando `--targets` era informado — a invocação
mais comum. Corrigir isso exigiu inverter o default, e inverter um default
muda o comportamento observável de comandos que já existiam.

São três quebras de contrato distintas. Nenhuma delas emite aviso: o comando
continua "funcionando", só que fazendo outra coisa.

1. **Destino de gravação** — `install`/`update` sem `--scope` em modo
   não-interativo passam a gravar em `~/.claude/...` em vez de `.claude/...`.
   Pipelines que instalam e depois verificam ou commitam artefatos no
   repositório param de encontrá-los.
2. **`uninstall` passa a falhar** — sem `--scope` em modo não-interativo, o
   comando retorna erro em vez de remover. É deliberado: com o novo default,
   um `uninstall` de CI apagaria os artefatos do diretório home do usuário.
   Preferimos falhar a destruir.
3. **Contrato de saída do `list`** — `list --json` sem `--scope` passa a
   reportar `"scope": "global"` e destinos `~/...`. Automações que consomem
   esse JSON para inspecionar estado leem valores diferentes para a mesma
   pergunta.

O `package-smoke` deste próprio repositório quebrou pelo item 1 durante o
desenvolvimento — foi o primeiro consumidor a sentir a mudança, e é um que
controlamos. Assumimos que existem outros que não controlamos, e é por isso
que esta é uma major e não uma minor: a atualização precisa ser deliberada.

### Migração

Pipelines de CI e scripts não-interativos devem passar `--scope`
explicitamente:

```diff
- trackfw agents install --targets claude
+ trackfw agents install --targets claude --scope project
```

Use `--scope project` para manter o comportamento anterior (artefatos no
repositório) ou `--scope global` para adotar o novo padrão. Uso interativo em
terminal não requer mudança: o CLI pergunta, com `global` pré-selecionado.

### Changed
- **BREAKING**: `agents|skills install|update` sem `--scope` em modo
  não-interativo instalam em escopo `global` (`~/.claude/...`) em vez de
  `project` (`.claude/...`).
- **BREAKING**: `agents|skills uninstall` sem `--scope` em modo não-interativo
  agora falha exigindo a flag, em vez de assumir um escopo.
- **BREAKING**: `agents|skills list` sem `--scope` reporta escopo `global` e
  os destinos correspondentes.

### Added
- Prompt interativo de escopo em `agents`, `skills` e `init` — pergunta onde
  instalar (`~/.claude` vs `.claude`), com `global` pré-selecionado, sempre
  que stdin for um TTY e `--scope` não tiver sido informado.
- Os caminhos de destino resolvidos são impressos antes da gravação, em todo
  comando mutante de `agents`/`skills` e na etapa de AI tools do `init`.

### Fixed
- `scripts/smoke-integration-packages.sh` passa `--scope project` explícito —
  primeiro consumidor a exigir a migração descrita acima.

## [2.16.0] - 2026-07-25
### Added
- Identidade personalizável de agentes nos 3 CLIs — 10 presets temáticos
  (`greek`, `norse`, `potter`, `thrones`, `chaves`, `pioneers`, `starwars`,
  `tolkien`, `turma`, `egyptian`) + modo `custom` + apelido do usuário.
  `@agent-<slug>-tf` funcional; roteamento por linguagem natural via
  `description` ([#64](https://github.com/kgsaran/trackfw/pull/64))
- `trackfw agents install` também oferece o wizard guiado de identidade
  (antes só existia em `init`), com rótulos por especialidade do catálogo e
  tela de confirmação antes de gravar
  ([#65](https://github.com/kgsaran/trackfw/pull/65))

## [2.15.1] - 2026-07-24
### Fixed
- Resolve() cross-platform no Windows (paridade Node+Go+Python) ([#62](https://github.com/kgsaran/trackfw/pull/62))

## [2.15.0] - 2026-07-20
### Added
- Slash command /trackfw:architect e diretrizes obrigatórias de arquitetura ([#58](https://github.com/kgsaran/trackfw/pull/58))
- Sinalização de atenção automática via hooks nativos dos 7 CLIs ([#57](https://github.com/kgsaran/trackfw/pull/57))
- Suporte a ADRs globais compartilhados e diretivas de IA ([#56](https://github.com/kgsaran/trackfw/pull/56))
### Fixed
- Hardening de qualidade Q1-Q8 pós-PR59 ([#60](https://github.com/kgsaran/trackfw/pull/60))
- Correções e hardening pós-auditoria dos PRs #56 e #57 ([#59](https://github.com/kgsaran/trackfw/pull/59))

## [2.14.0] - 2026-07-19
### Added
- Render Antigravity valido para o agy (tools + model tier) ([#52](https://github.com/kgsaran/trackfw/pull/52))

## [2.13.0] - 2026-07-19
### Added
- Add agents and skills lifecycle parity ([#50](https://github.com/kgsaran/trackfw/pull/50))
### Fixed
- Make npm publish step idempotent ([#48](https://github.com/kgsaran/trackfw/pull/48))

## [2.12.4] - 2026-06-24
### Fixed
- Prefer real git branch over ci env
- Ignore github ref names in temp fixtures
- Ignore GitHub branch env outside git worktrees
- Allow npm same-version publish step

## [2.12.3] - 2026-06-24
### Fixed
- Make npm publish step idempotent ([#48](https://github.com/kgsaran/trackfw/pull/48))

## [2.12.2] - 2026-06-24
### Added
- Native agent integration and v2.12.2 release prep ([#47](https://github.com/kgsaran/trackfw/pull/47))

## [2.12.1] - 2026-06-20
### Changed
- Internal maintenance release (no user-facing changes).

## [2.12.0] - 2026-06-20
### Added
- Attention hooks auto-injetados para 6 CLIs de agentes IA ([#45](https://github.com/kgsaran/trackfw/pull/45))
- Gate pré-trabalho branch_has_wip_roadmap + fallback Node.js→husky ([#44](https://github.com/kgsaran/trackfw/pull/44))

## [2.11.0] - 2026-06-19
### Changed
- Comprime SKILL.md, rules block e architect.md (~450 tokens/sessão) ([#43](https://github.com/kgsaran/trackfw/pull/43))

## [2.10.0] - 2026-06-19
### Added
- Slash command /trackfw:architect + guia de arquitetura (3 CLIs) ([#42](https://github.com/kgsaran/trackfw/pull/42))
- Estado 'Analyzing' no kanban + regras de ciclo de vida de ML ([#41](https://github.com/kgsaran/trackfw/pull/41))

## [2.9.1] - 2026-06-18
### Fixed
- Exibe próximo ML pendente no card kanban quando nenhum ML está ativo ([#40](https://github.com/kgsaran/trackfw/pull/40))

## [2.9.0] - 2026-06-18
### Added
- Kanban progress + agent rules inject + trackfw update (v2.9.0) ([#39](https://github.com/kgsaran/trackfw/pull/39))

## [2.8.0] - 2026-06-15
### Added
- --init instala hook framework automaticamente quando nenhum é detectado ([#38](https://github.com/kgsaran/trackfw/pull/38))

## [2.7.1] - 2026-06-14
### Fixed
- Corrige ordem das colunas kanban e erro 'node not found' no chain view

## [2.7.0] - 2026-06-14
### Added
- V2.7.0 — dashboard web trackfw serve (Go + Node.js + Python) ([#37](https://github.com/kgsaran/trackfw/pull/37))

## [2.6.0] - 2026-06-14
### Added
- Req_has_adr / req_has_roadmap / blocked_has_req configuráveis via applyRule ([#36](https://github.com/kgsaran/trackfw/pull/36))

## [2.5.4] - 2026-06-13
### Fixed
- FindRoadmap autodescobre agentes by_agent em vez de fallback default
- Context + validateADRsAreReferenced REQ by_agent
- Context REQ by_agent
- Context REQ by_agent

## [2.5.3] - 2026-06-13
### Fixed
- REQ indexing by_agent — resolve_req_files + _index_reqs_by_agent + salvaguarda one-sided
- REQ indexing by_agent — resolveReqFiles + salvaguarda one-sided
- REQ indexing by_agent — resolveREQFiles + traceid + salvaguarda one-sided

## [2.5.2] - 2026-06-13
### Fixed
- Suporte a roadmap_namespacing: by_agent + salvaguarda zero-entradas — ML-1A
- Suporte a roadmap_namespacing: by_agent + salvaguarda zero-entradas — ML-1C Python
- Salvaguarda zero-entradas + teste by_agent — ML-1B Node.js

## [2.5.1] - 2026-06-13
### Fixed
- Rule/file preenchidos no --json + help traceid — ML-1B Node.js
- Rule/file preenchidos no --json + help traceid — ML-1B
- Rule/file preenchidos no --json + help traceid — ML-1C

## [2.5.0] - 2026-06-13
### Added
- Trackfw discover + --init + --bootstrap-log — ML-4C
- Trackfw discover + --init + --bootstrap-log — ML-4A
- Trackfw discover + --init + --bootstrap-log — ML-4B
- Req_id bidirecional com 5 violations — ML-5B
- Namespacing by_agent — ML-3A
- Req_id bidirecional com 5 violations — ML-5A
- Req_id bidirecional com 5 violations — ML-5C
- Namespacing by_agent — ML-3C
- Namespacing by_agent — ML-3B
- Paths configuráveis adr_dirs/req_dir/roadmap_dir — ML-2A
- Paths configuráveis adr_dirs/req_dir/roadmap_dir — ML-2B
- Paths configuráveis adr_dirs/req_dir/roadmap_dir — ML-2C
### Fixed
- Flag --json output estruturado — ML-1C
- Flag --json output estruturado — ML-1B

## [2.4.1] - 2026-06-13
### Fixed
- Trim de aspas em valores YAML — ML-2C
- Trim de aspas em valores YAML — ML-2A
- Trim de aspas em valores YAML — ML-2B
- Ratchet aplica set-difference em warnings — ML-1C
- Ratchet aplica set-difference em warnings — ML-1A

## [2.4.0] - 2026-06-13
### Added
- Trackfw help e configure — ML-4C
- Trackfw help e configure — ML-4B
- Trackfw help e configure — ML-4A
- Trackfw baseline + ratchet em validate — ML-3C
- Trackfw baseline + ratchet em validate — ML-3B
- Trackfw baseline + ratchet em validate — ML-3A
- Field mapping + severity per rule — ML-2C
- Field mapping + severity per rule — ML-2B
- Field mapping + severity per rule — ML-2A
- Novos campos link_fields, acceptance_markers, rules com parser aninhado — ML-1C
- Novos campos link_fields, acceptance_markers, rules com parser aninhado — ML-1A
- Novos campos linkFields, acceptanceMarkers, rules com parser aninhado — ML-1B

## [2.3.0] - 2026-06-13
### Added
- Commands metrics/context/sync/plugins (ML-3D)
- Commands roadmap (new/move/list/show) + discover --init (ML-3C)
- Commands validate + status com breakdown by_agent (ML-3B)
- Cli.py entry point + comandos adr/req/log (ML-3A)
- Generators/req.py — geração de REQ com frontmatter (ML-2B)
- Generators/init_gen.py — scaffold flat/by_agent (ML-2D)
- Generators/roadmap.py — new + move flat/by_agent (ML-2C)
- Generators/adr.py — geração de ADR sequencial (ML-2A)
- Validator.py com wip-limit, stale-wip, req-adr (ML-1C)
- I18n com suporte pt-BR/en-US/es-ES (ML-1B)
- Config.py singleton + __main__ entry point (ML-1A)
### Fixed
- Adr_dirs recursivo, stale git log, existência de refs, pasta×status, unicidade — ML-1C Python
- Adr_dirs recursivo, stale git log, existência de refs, pasta×status, unicidade — ML-1B Node.js
- Adr_dirs recursivo, stale git log, existência de refs, pasta×status, unicidade — ML-1A Go
- Corrige workflow PyPI — remove _cli.py, atualiza __init__.py na tag

## [2.1.1] - 2026-06-13
### Added
- Site VitePress bilíngue pt-BR/en-US + GitHub Actions deploy
### Fixed
- Use trackfw.yaml config paths instead of hardcoded defaults

## [2.1.0] - 2026-06-13
### Added
- Trackfw roadmap new --from-req para geração assistida de MLs
- Trackfw context --format=md|json — Go + npm
- Frontmatter YAML em ADR/REQ/ROADMAP — Go + npm
- JSON Schema para ADR/REQ/ROADMAP + validateFrontmatterPresence — Go + npm
- Commit-msg hook com validação de REQ em feat/fix branches
- Integração PM via trackfw sync --to=linear/jira
- Registry search e resolução de nomes via kgsaran/trackfw-plugins
- WIP limit configurável por squad via trackfw.yaml
- Modo lenient de governança via --brownfield
- Cycle time, throughput e WIP age a partir do .trackfw-log
- Servidor HTTP local de visualização ADR→REQ→ROADMAP
- ADR-001 + REQ + roadmap — trackfw como trilho de governança para agentes de IA

## [2.0.0] - 2026-06-13
### Added
- Add --title/--req flags to roadmap new and non-TTY fallback to init
- Detecta HookFramework+CISystem e --init instala gates (ML-4A+4B)
- Comando trackfw discover com scan de repositório e --init / --bootstrap-log
- Suporte a roadmap_namespacing by_agent em generators e validator
- Trackfw init gera campos de paths no trackfw.yaml
- Pacote central de configuração com paths configuráveis
### Fixed
- Agent detection + REQ count recursivo corrige e2e no CMDB
### Changed
- Substituir paths hardcoded por config.Load() em todos os pacotes

## [1.1.0] - 2026-06-12
### Added
- Suporte multilingual automático pt-BR / en-US / es-ES
- Framework de backend por linguagem + scaffold pom.xml Java

## [1.0.4] - 2026-06-12
### Added
- Reescreve pacote npm como Node.js puro

## [1.0.3] - 2026-06-12
### Added
- Fat package — binários embutidos, sem postinstall
### Fixed
- Suporte a TRACKFW_BINARY_URL para mirrors corporativos
- Usa tar.gz no Windows — elimina dependência do PowerShell Expand-Archive

## [1.0.2] - 2026-06-12
### Fixed
- Busca binário recursivamente após extração + erros explícitos no Windows

## [1.0.1] - 2026-06-12
### Fixed
- Remove campos manuais linked ADR/roadmap — vínculos via probe discovery
- Substituir inputs manuais de ADR/roadmap por selects com arquivos existentes

## [1.0.0] - 2026-06-12
### Added
- Sistema de plugins com list/add/remove e dispatch automático
- Registra transições de estado e exibe histórico com trackfw log
- Adiciona subcomando show com busca parcial por nome
- Detecta roadmaps em WIP por mais de 7 dias (stale)
- Propaga README raiz para pacotes npm e PyPI
- ML-3B — seção de REQs bloqueadas por ADRs Draft
- ML-3A — verificar REQs bloqueadas por ADRs Draft
- ML-2B — wizard req new com etapa de probes contextuais
- ML-2A — REQContent com DependsOnADRs e seção Blocked by ADRs
- ML-1B — NewADRDraft para geração de ADRs Draft via wizard
- ML-1A — catálogo de probes e detecção de domínio

## [0.2.0] - 2026-06-11
### Added
- Templates Wave 1 — 55 arquivos para 5 ferramentas de IA
- Generators, CLI commands and init wizard for 5 AI tools

## [0.1.3] - 2026-06-11
### Added
- Trackfw agents command com 10 agentes especializados
- Instala SKILL.md global em ~/.claude/skills/trackfw/
- Adiciona comando 'trackfw skills' para instalar slash commands
### Changed
- Remove todos os nomes mitológicos do corpo dos agentes
- Renomeia agentes para nomes funcionais

## [0.1.2] - 2026-06-11
### Added
- Gera .claude/commands/trackfw/ com 7 slash commands no trackfw init
- Adiciona publicação automática no npm e PyPI ao release
### Fixed
- Slash commands idempotentes — não sobrescreve arquivos existentes

## [0.1.1] - 2026-06-11
### Added
- Perguntas iterativas no adr new e req new

## [0.1.0] - 2026-06-11
### Added
- Adiciona subcomando 'roadmap list' com agrupamento por estado
- Skill /trackfw:implement + CLAUDE.md com regras de conduta para agentes
- /trackfw:roadmap gera roadmap via IA nativa do Claude Code
- Geração por IA via huh.Select + Anthropic/OpenAI + fallback template
- Wizard interativo nas seções + req list
- Wizard interativo nas seções + adr list
- Wizard condicional por tipo de projeto + geração de CLAUDE.md
- Homebrew tap + 14 testes unitários Go
- Adiciona regras de acceptance criteria e wip único
- Expõe comandos trackfw como slash commands no Claude Code e Gemini CLI
- Adiciona wrapper PyPI para distribuição via pip install
- Adiciona wrapper npm para distribuição via npm install
- Adiciona pipeline GoReleaser + GitHub Actions
- Scaffold trackfw CLI — governed delivery framework
### Fixed
- Inferir nome do projeto do diretório atual
- Corrige 4 bugs no CLI trackfw
- Rastreia npm/bin/ no git e corrige .gitignore
### Changed
- Remover integração AI do binário — delegada ao slash command /trackfw:roadmap
- Renomeia comandos para namespace trackfw:
- Atualiza module path para github.com/kgsaran/trackfw
