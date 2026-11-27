---
status: Accepted
date: 2026-11-24
author: "zeus-tf (threat model da hades-tf, ML-0A da REQ-2026-11-23 write-scope)"
---

# ADR: Guards resolvem trackfw.yaml de forma monotônica: subagente não cria raiz nem afrouxa regra

> Date: 2026-11-24 | Status: Accepted

## Context

O guard write-scope (`internal/guard/writescope.go`) resolve a raiz pelo primeiro ancestral do alvo que tem
`trackfw.yaml` (`findProjectRoot`). O contrato vem do ADR-2026-10-23 (adendo "D3, contrato do ML-3A"): a raiz é a do
alvo, para que um agente num worktree seja julgado pelas regras do checkout principal.

O threat model da Wave 0 (`docs/seguranca/2026-11-24-wave0-write-scope-raiz-aninhada-threat-model.md`) mediu o efeito
que esse contrato não declarava:
- um subagente escreve `.claude/trackfw.yaml` (rc=0);
- a raiz passa a ser `.claude/`, e a lista de congelados é resolvida contra ela;
- a escrita seguinte em `.claude/settings.json`, onde ficam os hooks, passa (rc=0; antes da planta, rc=2).

O arquiteto reproduziu no binário: baseline 2, planta 0, braço 0, contra-braço sem planta 2.

Variantes do mesmo mecanismo:
- **Diretório:** um diretório chamado `trackfw.yaml` também re-enraíza, porque `os.Lstat` não confere o tipo.
- **Caixa:** `TRACKFW.YAML` também re-enraíza num sistema de arquivos que não diferencia maiúsculas.
- **FIFO:** um FIFO com esse nome trava a leitura.

O guard de credencial tem a mesma causa, porque o `trackfw.yaml` lido decide a regra:
- `RunCredentialGlobal` lê o modo de `<cwd>/trackfw.yaml`, e um `mode: warn` plantado rebaixa `block` para `warn`
  (pre=2, braço=0).
- `RunCredential` também lê só `<cwd>/trackfw.yaml`, sem subir. Pela leitura do código, com o cwd num subdiretório
  sem yaml o guard se desliga, e um `mode: warn` plantado no subdiretório se sobrepõe ao `block` da raiz.

Os comandos (`config`, `validate`, `serve`, `barrier`, `ship`, `push`, `commit`) leem o yaml do cwd, sem subir, e não
decidem permissão de subagente. Ficam fora.

## Decision

**D1: o subagente não escreve `trackfw.yaml` em lugar nenhum.**
- **Regra:** quando o payload tem `agent_id`, o write-scope nega qualquer escrita cujo caminho tenha um componente igual
  a `trackfw.yaml`. A comparação usa `strings.EqualFold` sempre, independente do sistema operacional.
- **Ordem:** a checagem roda depois de normalizar o caminho e antes de resolver a raiz. Assim vale também fora de
  qualquer projeto.
- **Windows:** a normalização remove ponto e espaço finais de cada componente, porque o Windows cria `trackfw.yaml` a
  partir de `trackfw.yaml.`.
- **Fluxo NTFS (emenda da Wave 2, R-8b):** antes de remover ponto e espaço, a normalização corta o componente no
  primeiro `:`. No Windows, `trackfw.yaml::$DATA` é o próprio arquivo. No POSIX, `:` é legal em nome, então negar
  `trackfw.yaml:x` ao subagente é falso positivo aceito.
- **Nome curto 8dot3 (emenda da Wave 2):** nega todo componente na forma de nome curto com extensão `.YAM`
  (`<1 a 6 caracteres>~<dígitos>.YAM`, EqualFold). Isso cobre `TRACKF~1.YAM` e também a forma com hash que o Windows
  gera depois de várias colisões no mesmo diretório (ex.: `TR1A2B~1.YAM`). Um nome curto só aponta para arquivo que já
  existe; sem a regra, ele reescreveria um yaml aninhado existente. Falso positivo aceito: o subagente não grava nenhum
  arquivo com nome nessa forma.
- **Rota legítima:** `trackfw init` num subdiretório é coisa da sessão principal. Teste Go que precisa de um
  `trackfw.yaml` o cria em `t.TempDir()` pelo próprio código do teste.

**D2: a lista de congelados é a união das listas de todos os ancestrais (monotônica).**
- **Cálculo:** a raiz continua sendo a do alvo, e o contrato do worktree no ADR-2026-10-23 não muda. Para julgar, o
  guard sobe do alvo até a raiz do sistema de arquivos e junta a lista completa de cada `trackfw.yaml` encontrado: os
  congelados fixos de subagente mais o `write_scope` do yaml. Cada entrada é resolvida contra a própria raiz.
- **Efeito:** plantar um yaml só pode acrescentar regra, nunca tirar.
- **Limite:** um yaml acima do projeto também entra na união. Isso só restringe, e um yaml inválido nega, como já
  acontece com o yaml da raiz (decisão 6 do ML-4C).

**D3: só "não existe" conta como ausente.**
- **Leitura:** todo `trackfw.yaml` lido pelos guards passa por `fileutil.ReadRegularFile`. Ele segue symlink para
  arquivo regular e não trava em FIFO.
- **Ausente:** só `os.IsNotExist` é ausente.
- **Nega:** `ErrNotRegularFile` (diretório, FIFO) e qualquer outro erro negam.
- **Detecção de raiz (emenda da Wave 2, MÉDIO-1 da revisão):** a regra vale também para achar o projeto. Um
  `trackfw.yaml` que existe mas não é arquivo regular, ou não é legível, marca a raiz e nega; nunca é pulado. Isso
  inclui o wrapper de shell do guard de credencial, que testava `-f` e saía com 0 diante de um diretório: ele passa a
  parar em qualquer entrada existente com esse nome e deixa o binário decidir.

**D4: o modo do guard de credencial é o mais estrito da cadeia.**
- **Cálculo:** o guard sobe do cwd até a raiz do sistema de arquivos e lê o `credential_guard.mode` de cada
  `trackfw.yaml` no caminho. O modo efetivo é o mais estrito entre o padrão do escopo e todos os lidos.
- **Padrões:** `warn` no escopo de projeto e `block` no global.
- **Escopo de projeto:** o projeto é detectado pelo ancestral mais próximo com yaml, então o cwd num subdiretório não
  desliga mais o guard.
- **Implementação:** o piso é o padrão de cada chamador, nunca um `"block"` fixo dentro da função compartilhada
  (`credWalkStrictestMode`). Com o padrão `block`, o escopo global não lê mais o yaml.

**D5 (emenda da Wave 2, F-LEASE-MONO do red team): leases seguem a mesma monotonia do D2.**
- **Cálculo:** além da raiz do alvo e da raiz do cwd (ADR-2026-10-23, revisões da Wave 4), o guard consulta o lease em
  todo ancestral do alvo que tem `trackfw.yaml`. A regra existente não muda: todo lease encontrado precisa autorizar o
  alvo, e lease inválido em qualquer raiz nega.
- **Por quê:** sem isso, um projeto aninhado legítimo sem lease deixa o subagente escrever em qualquer caminho dele,
  mesmo com um lease restrito na raiz de fora, quando cwd e alvo estão no aninhado.

**D6 (emenda da Wave 2): a lista de congelados compara também a grafia normalizada.**
- **Regra:** no Step 10, o caminho alvo casa com um congelado se o caminho cru casar ou se o caminho com cada
  componente normalizado pela regra do D1 (corte no `:`, sem ponto e espaço finais) casar. Vale em todos os sistemas.
- **Por quê:** é a mesma causa do R-8b. No Windows, `.claude/settings.json.` e `.claude/settings.json::$DATA` gravam
  `.claude/settings.json`; a comparação só pelo caminho cru deixava passar quando o arquivo ainda não existe (o
  `os.SameFile` só pega arquivo existente).
- **Falso positivo aceito:** no POSIX, o subagente não grava `.claude/settings.json.` nem `settings.json:x`, nem
  escreve abaixo de um diretório cujo nome normalizado coincide com o de um congelado (ex.: `.claude:x/settings.json`).
- **Medição:** no macOS, os vetores de fluxo NTFS e ponto final provam o casamento de strings (rc 0→2), não o sistema
  de arquivos; o efeito real é só no Windows e não foi medido em Windows nesta REQ.

**Mudança de comportamento:** um `credential_guard: mode: warn` no projeto deixa de rebaixar o hook global, que continua
`block`. O `init` não gera esse campo, então só quem o escreveu à mão perde o efeito. Confirmado pelo KG em 2026-11-24.

## Consequences

- **Positivo:**
  - pelas ferramentas de escrita, o subagente não muda mais a raiz nem afrouxa uma regra;
  - no guard de credencial, nem a escrita pelo shell afrouxa, porque esse guard é o próprio hook do shell;
  - o contrato do worktree fica como estava.
- **Negativo:**
  - subagente não cria projeto aninhado;
  - um yaml quebrado num diretório acima do projeto nega toda escrita de subagente abaixo dele;
  - o `mode: warn` do projeto não vale mais para o hook global.
- **Residual mantido:**
  - **Shell no write-scope (ADR-2026-10-23):** escrita pelo shell continua escapando do write-scope. Os 12 agentes do
    catálogo têm Bash. Esta REQ fecha a porta das ferramentas de escrita, não a do shell.
  - **Fora de projeto:** escrita em `~/.claude/settings.json` não tem raiz, e o write-scope é de projeto
    (ML-FA, 2026-11-17).
  - ~~**OpenCode:** o write-scope não é instalado no OpenCode (T13, ROADMAP-2026-11-17), então o nome de ferramenta em
    minúsculas não chega a ele.~~ **Fechado pela Emenda 1 (E3, E5).**
  - ~~**`MultiEdit`:** fica fora do matcher.~~ **Fechado pela Emenda 1 (E1, E2).** A premissa caiu na issue #707: a
    ferramenta segue ativa no Claude Code 2.1.319.

  Os dois últimos são outra causa (cobertura de ferramenta, não resolução de raiz) e seguem na
  REQ-2026-11-24 (`docs/req/REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md`),
  por decisão do KG.

## Alternatives Considered

- **Raiz no `trackfw.yaml` mais externo:** quebra monorepo com projeto aninhado legítimo. Rejeitada.
- **Raiz no cwd da sessão:** reverte o contrato do worktree do ADR-2026-10-23. Rejeitada.
- **Contar só a raiz commitada ou anterior à sessão:** exige `git` dentro do guard, mais um processo externo no caminho
  de cada escrita. Rejeitada.
- **Só congelar `.claude/trackfw.yaml`:** deixa diretório, caixa e outros subdiretórios. Rejeitada.
- **Só `IsRegular()` em `findProjectRoot`:** não pega a caixa e quebra yaml por symlink. Rejeitada.

## Emenda 1 (2026-11-27) — cobertura de ferramenta: `MultiEdit`, `NotebookEdit` e OpenCode (REQ-2026-11-24, #707)

Fonte: `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md` (ML-0A e ML-0B).

Esta emenda fecha os residuais R-5 e R-6 da seção Consequences e substitui o item **`MultiEdit`**, cuja premissa caiu
na issue #707: a ferramenta continua ativa na camada de permissão do Claude Code 2.1.319.

**E1 — `MultiEdit` em todo matcher de escrita do Claude Code.**
- O write-scope passa a usar o matcher `Write|Edit|MultiEdit|NotebookEdit`.
- O mapa `writeScopeWriteTools` recebe `MultiEdit`, que usa o campo `file_path`.
- A lista continua exata. `Edit.*` e qualquer outra regex seguem proibidas (§Z).

**E2 — o guard de credencial ganha `MultiEdit` e `NotebookEdit` (Q1).**
- O matcher `Write|Edit` (Pre e PostToolUse) passa a `Write|Edit|MultiEdit|NotebookEdit`. A causa é a mesma da E1, e a
  Regra Dura manda tratar as duas na mesma REQ.
- O `trackfw update` migra as entradas com matcher antigo, seguindo o precedente do `migrateGuardHookMatcher` no #528
  (`Bash` → `Bash|PowerShell`):
  - credencial: `Write|Edit` → novo;
  - write-scope: `Write|Edit|NotebookEdit` → novo.
- Depois da migração sobra exatamente uma entrada por guard. Não fica entrada duplicada (Cenário D).
- O validador e o gerador mudam na mesma entrega. Mudar só o gerador gera falso positivo em toda instalação, e isso
  foi medido (Cenário C).

**E3 — `patch`/`apply_patch` no OpenCode: verificação por alvo (Q3, opção A).**
- O plugin chama `write-scope` uma vez para cada alvo que `extractPatchTargets` devolver:
  - `Add`, `Update`, `Delete` e `Move to`;
  - `+++`/`---` e `diff --git`;
  - `rename from/to` e `copy from/to`.
- O primeiro `deny` encerra com recusa. Nenhum alvo deixa de ser verificado.
- Contra o `git apply -pN` (N5), cada alvo de cabeçalho unificado ou git também é verificado com 1 a k componentes
  iniciais removidos, re-enraizado em `projectDir`.
  - Uma varredura de menções no texto livre foi **rejeitada** para o write-scope. Falso positivo medido: só o
    `docs/cli-parity.md` cita `.claude/settings.json` 27 vezes.
  - O re-enraizamento só nega quando um sufixo cai num caminho congelado. Para subagente, isso já é desejado pela D1
    (`trackfw.yaml` aninhado).
  - Também vale para a sessão principal nos caminhos congelados em todas as sessões (ex.: arquivo com
    `trackfw:frozen`). `+++ sub/<caminho congelado>` é negado porque o `git apply` padrão (`-p1`) remove qualquer
    primeiro componente, não só `a/`/`b/`. O deny é o comportamento pretendido, não falso positivo (ML-2A, F4).
- Patch sem alvo extraível continua sendo recusado (F5 do `selfProtect`).
- Parsing em Go (opção B) foi rejeitado: não tem precedente em `internal/guard/` e seria superfície nova. Cobertura
  parcial (opção C) foi rejeitada: contradiz o AC2 da REQ e deixa um defeito conhecido aberto.

**E4 — mensagem do `write_scope_not_wired` (Q4).** Quando existe um hook do write-scope com matcher antigo, a mensagem
diz "matcher desatualizado" e manda rodar `trackfw update`. Não diz "ausente". A severidade não muda.

**E5 — predicado de subagente no OpenCode (Q2).**
- **V2 (`setup`):**
  - o hook `execute.before` passa a async; o ML-0B mediu que uma promise rejeitada bloqueia como o throw síncrono;
  - é subagente quando `ctx.session.get(event.sessionID)` tem `parentID != null && fork == null`. O fork também grava
    `parentID`, por isso o `mode` do agente foi rejeitado como critério;
  - quando é subagente, o payload leva `agent_id = event.sessionID` e `agent_type = event.agent`;
  - se a consulta da sessão falhar ou devolver vazio, a chamada é tratada como subagente (fail-closed).
- **V1 (`server`, OpenCode 1.x, ainda suportado):**
  - se o `PluginInput` do V1 expõe `client.session.get`, o predicado é `parentID != null`. O V1 não tem `fork`, então
    um fork de sessão principal é tratado como subagente. É o residual Rd-8, que falha fechado;
  - se o V1 não expõe esse método, o payload V1 vai sem `agent_id`. É o residual Rd-8b, que cobre só os caminhos
    congelados para toda sessão;
  - o ML-1B confirma qual dos dois casos vale, pela fonte v1.19.5.

