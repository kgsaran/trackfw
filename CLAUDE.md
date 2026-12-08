# trackfw — Instruções de Projeto (Claude Code)

> Regras globais de workflow estão em `~/.claude/CLAUDE.md` e se aplicam aqui.

## Visão geral

**trackfw** é um CLI de governança de entrega de software open-source.
Cadeia: `ADR → REQ → ROADMAP → backlog/wip/blocked/done/abandoned`

Leia `docs/visao-projeto/VISION.md` antes de qualquer tarefa.
Leia as 10 entradas mais recentes de `docs/agents-working-context/` para o estado atual de trabalho.

## Stack

- **Linguagem:** Go
- **CLI framework:** cobra (`github.com/spf13/cobra`)
- **Wizard:** huh (`github.com/charmbracelet/huh`)
- **Module:** `github.com/kgsaran/trackfw`

## Estrutura

```
cmd/trackfw/        → entry point
internal/commands/  → comandos CLI
internal/generators/→ geradores de artefatos por stack
internal/validator/ → validate + status
docs/               → visão, contexto de trabalho
scripts/            → install.sh
```

## Comandos

```bash
make build          # compila o binário em bin/trackfw
make test           # go test ./...
make lint           # go vet ./...
make quality        # Go + Node.js + Python + contratos de paridade
make install        # instala em /usr/local/bin
```

## Regra Dura — o Go é a implementação única (INVIOLÁVEL)

A partir da v8.0.0, o trackfw tem **uma implementação em Go** entregue por três canais
(`npm`, `PyPI`, `GitHub/Homebrew`). Não existem mais implementações separadas em Node.js e Python.

**Histórico e por quê isso importa:** o trackfw **nasceu em Go**. Os CLIs de Node.js e Python foram
criados **depois, por convenção**, para atender empresas com **restrição de segurança para baixar
executáveis** — elas já têm `npm` e `pip` liberados e um binário solto, não. Os dois existiam para
**entregar o mesmo produto por outro canal**, não para propor comportamento próprio. A v8 faz isso de
forma direta: o binário Go chega pelo canal que a política da empresa já autoriza. Não existem mais
dois artefatos adicionais para manter em paridade.

### 🔴 O Go é a expressão da verdade — por construção

**Na v8, divergência entre runtimes é impossível por construção** — existe uma única implementação.
Mas a regra continua vigente na sua forma original para qualquer código fora de `internal/`:
scripts, templates, documentação de contrato.

**Consequências práticas:**

- Toda mudança de comportamento do CLI vai em `internal/` (Go). Não há outro lugar.
- Scripts e templates em `scripts/` continuam sendo o segundo sítio de acerto — se o script diverge
  do que o binário faz, o binário é a referência.
- O contrato de comportamento continua documentado em `docs/cli-parity.md` — agora como contrato de
  canal (o que cada canal entrega) e contrato de comportamento (o que o binário faz).
- 🔴 **Nunca remova capacidade do Go para simplificar um canal.** O canal existe para entregar o
  produto; não é o produto que se adapta ao canal.

**Exemplo medido que levou à v8 (2026-09-12, issue #310):** os três `trackfw init` geravam
`scripts/trackfw-validate.sh` diferentes — Go/Node com mensagens ao usuário, Python silencioso e com
`set -euo pipefail`. O `set` do Python era objetivamente mais estrito. Convergiu para o Go mesmo
assim. A variante estrita, se for desejada, é mudança no Go primeiro. **Este é o último exemplo de
"divergência entre runtimes" — na v8 não há mais o que divergir.**

## Regra Dura de Reconciliação — todo teste novo declara o que afirma (INVIOLÁVEL)

**Todo ML que entregue teste novo declara, no relatório, qual conclusão do próprio ML aquele teste
afirma — em uma frase.** E a auditoria do arquiteto **verifica esse cruzamento**, não só se o teste
passa.

### Por que esta regra existe

Em 2026-09-05 um ML mediu, escreveu no relatório e registrou no vault que **`ENOTDIR` é
indistinguível de "ausente" no Windows** (`ENOTDIR = ERROR_PATH_NOT_FOUND`). **Na mesma entrega**, ele
criou um teste afirmando o contrário. O teste reprovou no CI de Windows, o ML foi marcado ✅, e o
arquiteto mergeou.

**Quem pegou foi uma auditoria externa**, um dia depois.

Não faltou medição — a medição estava certa e escrita. **Faltou reconciliar o artefato entregue com a
conclusão do próprio relatório.** O mesmo padrão apareceu em outros dois achados da mesma auditoria:

| | medimos | e mesmo assim declaramos |
|---|---|---|
| A1 | `ENOTDIR` indistinguível no Windows | teste afirmando que é distinguível |
| A2 | 7 grafias de vazio | "o vínculo está resolvido" |
| A3 | — | um discriminante que nunca testamos |

### Como aplicar

**No handoff**, o arquiteto inclui a exigência. **No relatório**, o agente escreve a frase, por teste
novo. **Na auditoria**, o arquiteto confronta cada frase com a seção de medição do mesmo relatório.

🔴 **Se não for possível escrever a frase para um teste, o teste não deveria existir.** Um teste que
não sustenta nenhuma conclusão do ML ou é decorativo, ou está afirmando outra coisa — e as duas
possibilidades são problema.

### O que esta regra NÃO cobre

Ela pega **contradição interna** — artefato contra conclusão do mesmo relatório. **Não pega premissa
errada compartilhada** pelos dois: se a medição estiver errada, o teste que a afirma passa na
reconciliação. Para isso serve a barreira independente (`hades-tf`), que reimplementa a partir da
leitura em vez de conferir o diff.

## Regra Dura de Causa Raiz — mesma causa, mesma REQ (INVIOLÁVEL)

**Achado de mesma causa de erro é tratado na MESMA REQ. Nunca vira REQ nova.**

Quando um microlote descobre que o defeito que ele corrige existe também em outros sítios — mesma
causa, mesmo mecanismo, mesma ADR governando —, esses sítios entram como **novo ML na REQ vigente**,
não como REQ nova.

### Por que esta regra existe

Medido em 2026-09-06: **59 ocorrências de "REQ própria" espalhadas por 30 roadmaps.** Cada uma é um
defeito **medido, localizado e não corrigido**, empurrado para uma REQ que entra numa fila de 36
abertas — onde espera priorização e **se perde**.

O efeito composto é o que o usuário nomeou:

> *"por isso temos essa enxurrada de REQs abertas, e pior: o erro permanece até priorizarmos a nova
> REQ gerada, e se perde na vastidão de REQs abertas."*

Duas consequências, e a segunda é pior:

1. **O backlog cresce por construção** — cada correção gera de uma a três REQs novas.
2. 🔴 **O defeito continua vivo em produção**, agora com a aparência tranquilizadora de estar
   "registrado". Registro não é correção.

### O que NÃO justifica abrir REQ nova

- **"Atribuição de causa"** — não misturar mudanças para saber qual produziu qual efeito. Isso
  justifica **ML separado** (ou commit separado), **não REQ separada**. Confundir os dois foi o erro
  que originou esta regra.
- **"Está fora do escopo declarado"** — se a causa é a mesma, o escopo estava **estreito demais**.
  Corrija o escopo da REQ vigente; não abra outra.
- **"É superfície diferente"** — parser vs. renderizador vs. escrita são superfícies diferentes do
  **mesmo** defeito. Mesma causa, mesma REQ.

### Mesmo SINTOMA também fica no mesmo roadmap — até a medição dizer o contrário

Acrescentado por decisão do usuário em 2026-09-06:

> *"Descobertas novas, se forem do mesmo sintoma ou mesma causa, devem ser fechadas dentro do mesmo
> roadmap."*

**Mesma causa → obrigatoriamente o mesmo roadmap.** Sem exceção.

**Mesmo sintoma → investiga no mesmo roadmap.** Se a medição mostrar que a causa é outra, pode
separar — 🔴 **mas só com a medição escrita**, nunca por presunção.

**Por que a distinção importa:** agrupar por sintoma foi o que produziu o erro mais caro desta
campanha. O grupo do `IsAbs` foi estimado em **14 falhas** e entregou **2**, porque falhas cuja causa
real era escape de aspas foram atribuídas a ele pelo sintoma parecido ("teste de guard falha com
caminho").

Então: o sintoma **inicia** a investigação junto; a **causa medida** é o que autoriza separar. O ônus
é de quem quer dividir, não de quem quer manter junto.

### Quando é legítimo abrir REQ nova

Somente quando a **causa é outra**. O teste é o mesmo da triagem por mecanismo:

> *"Se eu corrigir esta causa, exatamente estas falhas fecham — e nenhuma outra."*

Se o sítio novo **não fecha** com a correção da REQ vigente, é outra causa. Aí sim, REQ própria — e a
diferença de mecanismo fica **escrita**.

### Interação com as ADRs

🔴 **Uma ADR com decisão de "ponto único por runtime" não está satisfeita enquanto sobrar sítio.**
Fechar o roadmap com sítios conhecidos e não corrigidos marca como concluído algo cujo critério não
foi atendido — e é o achado A1 da auditoria externa de 2026-09-05, que este projeto já pagou uma vez.

### E o mesmo PR

**Mesma causa → mesma REQ → mesmo PR.**

A correção dos sítios descobertos entra **no PR que já está aberto** para aquela causa. Não se abre
PR novo, e não se mergeia o PR "parcial" prometendo o resto depois.

Motivo: um PR mergeado com a correção pela metade **fecha a janela de atenção**. O revisor viu, o
gate passou, a issue foi marcada — e os sítios restantes herdam a mesma fila onde as REQs órfãs se
perdem. O PR aberto é o que mantém a causa raiz visível até estar inteira.

Consequência prática: **um PR pode ficar aberto mais tempo, e isso é aceitável.** O custo de esperar
é menor que o de um defeito que sobrevive porque o PR que o fechava já foi mergeado.

### Como aplicar

Ao encontrar sítio de mesma causa: **acrescente um ML à REQ vigente**, mova o roadmap de volta para
`wip` se já tiver sido fechado, **mantenha o PR aberto** até todos os sítios entrarem, e registre no
roadmap **por que** o escopo original não os previa.

## Regras específicas

- **Nunca commitar na `main` sem PR** (mesmo sendo projeto novo)
- **Build obrigatório** após qualquer alteração: `go build ./...`
- **Escreva um arquivo em `docs/agents-working-context/<AAAAMMDDTHHMMSSZ>-<agente>-<assunto>.md`** ao iniciar e encerrar cada ciclo

## Instalação de skills de terceiro (`trackfw <skills|agents> third-party`)

Instala skills externas (via URL) em duas fases obrigatórias, com um ponto de revisão humana entre
elas — **nunca instale sem revisar o conteúdo em quarentena antes de aprovar**:

1. `trackfw <skills|agents> third-party fetch <url>` — baixa o conteúdo e grava um registro de quarentena em
   `.trackfw/thirdparty-quarantine/<checksum>.json`. Nada é instalado ainda.
2. **Revisão humana obrigatória** do conteúdo em quarentena, seguida da aprovação (que grava
   `.trackfw/thirdparty-provenance.json` — nenhum comando do CLI escreve essa aprovação sozinho).
3. `trackfw <skills|agents> third-party install --checksum <sha256> --targets <...>` — só instala se houver
   aprovação de provenance correspondente ao checksum.

O checker de markers usado em `fetch` é uma tripwire para o caso óbvio, não uma defesa contra um
adversário competente (não cobre paráfrase, indireção, fragmentação, homoglifos ou conteúdo
auto-modificável depois de aprovado). Detalhes completos, os 3 schemas JSON e as garantias/limites
da regra `trackfw validate` `thirdparty_artifact_has_provenance` estão em
`docs/cli-parity.md` (seção `trackfw <skills|agents> third-party`).

## Sinalização de Atenção para o Board (`trackfw serve`)

Quando um agente precisar de confirmação ou ação do usuário durante uma implementação,
**escreva o arquivo `.trackfw-attention.json`** na raiz do diretório de roadmaps
(ex: `docs/roadmaps/.trackfw-attention.json`).

O `trackfw serve` monitora esse arquivo a cada 8 s e exibe um banner de alerta no board.

### Formato obrigatório

```json
{
  "roadmap": "nome-exato-do-arquivo.md",
  "ml": "ML-2A — Título do microlote",
  "message": "Descreva objetivamente o que você precisa do usuário.",
  "level": "action_required",
  "timestamp": "2026-06-18T10:30:00Z"
}
```

| Campo | Obrigatório | Valores | Descrição |
|---|---|---|---|
| `message` | ✅ | string | Pergunta ou informação clara para o usuário |
| `level` | ✅ | `"action_required"` \| `"info"` | `action_required` = banner âmbar; `info` = banner azul |
| `timestamp` | ✅ | ISO 8601 UTC | Usado para deduplicar dismissals no browser |
| `roadmap` | recomendado | basename do `.md` | Marca o card correspondente no board |
| `ml` | opcional | string | Microlote em andamento |

### Quando usar

- Agente encontrou ambiguidade bloqueante que não pode resolver com o contexto disponível.
- Agente precisa escolher entre duas abordagens e o impacto é significativo.
- Agente gerou artefato que requer revisão antes de continuar.

### Quando NÃO usar

- Dúvidas que podem ser resolvidas lendo o roadmap, CLAUDE.md ou o código existente.
- Decisões de baixo risco (nomenclatura, formatação, ordem de campos).

### Limpeza após resolução

**Apague o arquivo** assim que a atenção não for mais necessária — o banner desaparece automaticamente.

```bash
rm docs/roadmaps/.trackfw-attention.json
```

---

## Protocolo de Release (tag)

Ao gerar uma nova tag, o fluxo obrigatório é:

1. **Determinar a próxima versão** com base no SemVer e nos commits desde a última tag:
   - `git tag --sort=-version:refname | head -1` — última tag
   - `git log <última-tag>..HEAD --oneline --no-merges` — commits incluídos

2. **Gerar o changelog** a partir dos commits desde a última tag, agrupando por tipo:
   - `feat` → What's New / `### Added`
   - `fix` → Fixes / `### Fixed`
   - `refactor/perf` → `### Changed`
   - `docs/chore/test/style/build/ci` → omitir ou agrupar em "Internal"
   - Indicar Breaking Changes explicitamente (ou "Nenhum" se retrocompatível)

3. **Atualizar `CHANGELOG.md`** (raiz do projeto, formato [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)):
   inserir uma nova seção `## [x.y.z] - YYYY-MM-DD` **no topo** do arquivo,
   com o mesmo agrupamento do passo 2. Este é o mesmo PR do bump de versão
   (`chore(release): bump version files to x.y.z`) — nunca um commit separado.
   `CHANGELOG.md` é arquivo único na raiz; não duplicar em `npm/` ou `pypi/`.

3.5. **Verificar concordância entre required checks, declaração e workflows** (pré-condição obrigatória da tag):
   ```bash
   make check-required-full
   ```
   Executa a verificação completa D/R/W (declared vs required_status_checks da API vs workflow checks).
   Requer credencial de mantenedor (`gh auth login` com scope `repo`). Falha fatal se R não for legível.
   Por que aqui: a tag afirma que o estado do repositório está íntegro. R (o que bloqueia merge) vive
   fora do repositório e muda episodicamente; o momento certo para verificar é imediatamente antes de
   selar o estado com a tag — o mantenedor tem a credencial por definição, e o custo é uma chamada de API.
   CI verifica apenas D\\W (sem token, via `check-required-checks`); D\\R e R\\W são responsabilidade deste passo.

4. **Criar a tag anotada** com o changelog no corpo da mensagem:
   ```bash
   git tag -a v<x.y.z> -m "<changelog>"
   git push origin v<x.y.z>
   ```

5. **Nunca criar tag diretamente na main sem PRs merged** — a tag representa o estado pós-merge.

> Critério de versão: feat breaking → major; feat não-breaking → minor; fix/patch → patch.

<!-- trackfw:rules:start -->
## trackfw — Governance Rules

This project uses **trackfw** for AI-native delivery governance.
Chain: `ADR → REQ → ROADMAP` · States: `backlog / analyzing / wip / blocked / done / abandoned`

### Agent Protocol
> **New repository bootstrap (first run only):** if the repo has no commits yet — immediately after
> `trackfw init` — publish the default branch before creating any feature branch.
> List each path explicitly; whole-tree staging is denied by the guard:
>
>     git status --short
>     git add <each path listed by git status --short>
>     trackfw commit -m "chore(scaffold): initial"
>     trackfw push
>
> Once the default branch is on the remote, follow the normal protocol below.
1. **Before any implementation (mandatory):** create governance artifacts FIRST, then branch:
   `trackfw req new "title"` → `trackfw roadmap move <name> wip` → `trackfw branch new <type>/<slug>`
   ❌ Never create a branch before REQ + ROADMAP are in wip/
   ❌ Never defer REQ/ROADMAP creation to a future task — they are prerequisites, not deliverables
   ✓ `trackfw validate` enforces this via `branch_has_wip_roadmap` rule (v2.7.0+)
2. **Before starting:** run `trackfw context` · read the 10 most recent entries in `docs/agents-working-context/`
3. **After finishing:** the orchestrating session (`trackfw_architect`) writes a new file in `docs/agents-working-context/<YYYYMMDDTHHMMSSZ>-<your-slug>-<topic>.md` with what changed. Subagents never write there; they state what started, what changed and what is pending in their final report.
4. **Before PR:** `trackfw validate` must pass
5. **ML lifecycle — mandatory:**
   - Starting a ML: edit roadmap `**Status:** ⬜ Pending` → `**Status:** 🔄 In progress` + commit.
   - Completing a ML: edit roadmap → `**Status:** ✅ Done` + include in ML commit.
   - Analyzing a roadmap: move from `backlog/` to `analyzing/`; to `wip/` only when coding starts.
6. **Mandatory: Inspect and respect all global ADRs in the directories listed in adr_dirs (including ~/... paths) before proposing architectural changes.**

### Attention Signal (when you need user input during a task)
Write `docs/roadmaps/.trackfw-attention.json`:
```json
{"roadmap":"file.md","ml":"ML-1A","message":"what you need","level":"action_required","timestamp":"ISO8601Z"}
```
Delete the file when resolved. Visible as a live banner in `trackfw serve`.

> **Windsurf users:** before asking the user a question or requesting approval, write
> `<roadmap_dir>/.trackfw-attention.json` manually — there is no automatic hook for this.
> Delete the file after the user responds.

### Architecture Directives (mandatory)
- **3-layer separation:** frontend / backend / database — never mix concerns
- **No in-memory data:** always database + ORM (never arrays/globals for persistence)
- **Auth from day 1:** never defer — refactoring auth later is very costly
- **Docker + .env from day 1:** containerize early; all config via env vars
- **2-layer validation:** frontend (UX) + backend (security) — never only one
- **API-first:** define OpenAPI contract before coding frontend/backend integration
- **Threat model waves:** every feature roadmap opens with a Wave 0 threat model (before implementation) and closes with a red-team review wave (before release)
- **Test coverage:** TDD for critical logic; min 60% (prototype) / 80% (production)
- Use `/trackfw:architect` to define stack before the first REQ

### Key Commands
- `trackfw context` — current governance state (always run first)
- `trackfw status` — all artifacts and states
- `trackfw validate` — governance consistency check
- `trackfw roadmap move <name> <state>` — transition roadmap state
- `trackfw serve` — live Kanban board at http://localhost:4080
<!-- trackfw:rules:end -->
