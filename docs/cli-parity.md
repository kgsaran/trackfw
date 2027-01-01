# CLI command contract and distribution channels

From v8.0.0, trackfw is a **single Go binary** delivered through three channels.
There are no separate Node.js or Python implementations.

**Why Go, and why one implementation:** trackfw was born in Go. The npm and PyPI
channels were added later, by convention, to serve organisations whose security policy
forbids downloading standalone executables — they already allow `npm` and `pip`. Those
two channels existed to **ship the same product through another channel**, never to
originate behaviour. From v8.0.0, this is literal: the binary arrives through the
channel rather than being reimplemented in a different runtime.

When Go has a bug, fix Go. There are no other implementations to align to.
Never remove capability from Go to simplify a channel — the channel adapts to the
product, not the other way around.

**Every contract in this document names the gate that proves it.** That principle
survives the v8 migration intact. See each `## section` for the annotated gate.

## Distribution channels
<!-- trackfw-contract: none reason=distribution channel descriptions document packaging, not CLI behaviour — there is no behavioural assertion to gate here -->

All three channels deliver the same binary. No behavioural difference exists between
channels — only packaging differs.

| Channel | Install | What ships |
|---|---|---|
| **GitHub / Homebrew** | release archive / `brew install kgsaran/trackfw/trackfw` | Go binary, prebuilt per platform |
| **npm** | `npm install -g trackfw` | ~80-line JS shim (`trackfw` package) + Go binary (`@trackfw-bin/<platform>`) resolved via `optionalDependencies` |
| **PyPI** | `pip install trackfw` | Binary wheel, `gh-bin` format — zero Python files, Go binary placed in `.data/scripts/` |
| **PowerShell installer** | `irm https://github.com/kgsaran/trackfw/releases/latest/download/install.ps1 \| iex` (or: download, read, run) | Go binary placed in `~/bin` or a user-specified directory; sets `PATH` in the user registry. Published as a release asset starting with the next release after v11.1.0; the URL returns 404 against v11.1.0. |

**Platforms (v11.1.0):** `linux-amd64`, `linux-arm64`, `darwin-amd64`, `darwin-arm64`,
`windows-amd64`, `windows-arm64`.

**Validation coverage (v11.1.0):**

| Platform / channel | CI (windows-latest x64) | VM Windows 11 ARM64 |
|---|---|---|
| Go binary (GitHub / Homebrew) | not verified | measured (`docs/portabilidade/2026-10-04-trackfw-no-path-dos-shells-do-windows-por-canal.md`) |
| npm | not verified | measured |
| pip | not verified | measured |
| `install.sh` | not applicable (Linux/macOS only) | not applicable |
| `install.ps1` | measured under PowerShell 5.1 and 7 (`windows-install-ps1` CI job) | not verified |

macOS arm64 and linux x64/arm64: smoke-tested via CI only (no real-machine record beyond that).

**Who is affected by the v8 change:**
- Security policy allows `npm`/`pip` but blocks direct executable downloads: you
  remain served — the binary arrives through the channel your policy already
  authorises.
- Security policy forbids compiled binaries in any form regardless of channel: all
  three channels are now affected. This migration does not resolve that case.

**PyPI on uncovered platforms:** `pip install trackfw` fails at resolution with
"no matching distribution found" on platforms not in the list above. Before v8 it
fell back to an sdist that installed the Python implementation. The failure is now
clean and explicit instead of silently installing the wrong thing.

## Gate do shim: classificação de diff (ADR-2026-11-06)

<!-- trackfw-contract: gate=scripts/check-shim-diff-applies.sh -->

O job `shim-byte-identity` (matriz ubuntu-latest e macos-latest) verifica byte-identidade
entre o binário Go e o shim npm. Para PRs que não tocam código do shim, rodar a matriz
no macOS era fonte de vermelho sem relação com o conteúdo (fila de runner; ADR-2026-11-06 D1).

### Conjunto inerte

<!-- trackfw-contract: gate=scripts/check-shim-diff-applies.sh partial=--self-test cobre is_inert, o git diff com --no-renames e o --classify completo num repositorio temporario; o diff real de um PR so e medido no CI -->

Um diff de PR é classificado como inerte quando todos os seus arquivos pertencem ao conjunto:

| Prefixo | Critério |
|---|---|
| `docs/*` | prefixo ancorado na raiz — `internal/x/docs/y.md` não entra |
| `vault/*` | notas de knowledge vault |
| `.claude/agent-memory/*` | memória de agentes |
| `*.md` sem `/` | Markdown na raiz do repositório |

O critério de inclusão no conjunto é "não altera o que `shim-byte-identity` compara"
(ADR D1). O shim repassa descritores de arquivo sem interpretar bytes (`spawnSync` com
`stdio: "inherit"`), então arquivos lidos por `validate --json` em tempo de execução
alimentam identicamente os dois lados e não produzem divergência nativo-vs-shim.

### Regra de dispensa

<!-- trackfw-contract: gate=scripts/check-shim-diff-applies.sh partial=a regra de dispensa e exercitada pelo job classify no quality.yml; a primeira ativacao real so ocorre num PR de docs-only mergeado apos esta REQ (ver ML-2A) -->

A dispensa dos braços macOS e ubuntu ocorre somente quando:

1. O evento é `pull_request` contra a branch padrão.
2. Todos os arquivos do diff estão no conjunto inerte acima.
3. A classificação foi feita pela versão do script na BASE do PR, não no HEAD
   (ADR-2026-09-17: a severidade não pode vir da fonte verificada).

Em qualquer outro caso (push para main, tag, evento diferente, diff misto, classificador
indisponível na BASE), evidência positiva de byte-identidade continua obrigatória (D2).

### Fail-closed

<!-- trackfw-contract: gate=scripts/check-shim-diff-applies.sh partial=casos de fail-closed cobertos pelo --self-test (diff vazio, SHA inexistente, evento!=pull_request, base!=default) -->

Diff vazio, SHA de base indisponível, clone raso, evento diferente de `pull_request`,
ou base diferente da branch padrão resultam em `diff_is_inert=false` (aplicável). O gate
exige `success` dos braços nesse caso. O erro perigoso é dispensar quando deveria exigir (falso negativo do gate, na nomenclatura
do threat model da Wave 0); exigir quando poderia dispensar é benigno.

O job `classify` roda sem `if:` condicional em todo evento. Um `--self-test` vermelho do
classificador torna o `classify` vermelho, o que torna o `shim-byte-identity-gate` vermelho,
bloqueando o merge.

## Command contract
<!-- trackfw-contract: gap reason=command table is a contract surface; configure/discover/metrics/sync and others have no ## section below naming a gate — table completeness is not mechanically gated -->

All commands below are implemented once, in the Go binary. The contract column
describes the expected behaviour; each `##` section below names the gate that proves it.

| Command | Contract |
|---|---|
| `init` | Creates governance structure and `trackfw.yaml`; `--identity-preset` selects an agent identity preset |
| `adr` | `new`, `list` |
| `req` | `new`, `list`, `move` |
| `roadmap` | `new`, `move`, `list`, `show` |
| `validate` | Text and `--json`; nonzero on violations |
| `status` | Governance summary |
| `context` | Markdown/JSON context |
| `log` | Append/read transition log |
| `baseline` | Persist accepted findings |
| `help` | Single explicit help surface: `trackfw help` lists commands and config keys; `trackfw help <command>` shows that command's help; `trackfw help <key>` shows config key documentation; unknown topic exits non-zero with a suggestion when a close match exists. Native `--help` on root/subcommands is preserved by cobra |
| `configure` | Generate configuration |
| `discover` | Inspect existing repository |
| `update` | Refresh managed artifacts |
| `metrics` | Delivery metrics |
| `sync` | Jira/Linear synchronization |
| `serve` | Local dashboard |
| `attention` | `signal`, `cleanup` — native informational board hooks; bounded JSON stdin, contained writes and runtime errors returning zero (see Native board attention below) |
| `agents` | `list`, `install`, `uninstall`, `update` across supported AI CLIs |
| `skills` | `list`, `install`, `uninstall`, `update` across supported AI CLIs |
| `note` | `new <title>` — creates `vault/notes/<slug>-YYYY-MM-DD.md` and links in `index.md`; idempotent (fails on duplicate) |
| `ship` | Governed `git commit + push + open PR/MR` for `feat`/`fix`/`refactor`/`chore`/`docs` branches; hard governance gate for `feat`/`fix`/`refactor` only — `chore`/`docs` skip it (see below) |
| `push` | Governed `git push` for already-committed work — never commits, never opens a PR/MR; same branch vocabulary and governance gate as `ship` (see below) |
| `branch` | `new <type>/<slug>` — for `feat`/`fix`/`refactor`, gates `git checkout -b` on the same `branch_has_wip_roadmap` matching logic `trackfw validate` already applies, moving the check before branch creation instead of after; `chore`/`docs` create the branch without that gate, mirroring the housekeeping exemption `trackfw ship`/`trackfw commit` already grant those types (see below). `prune [--remote] [--apply]` — reports (and, with `--apply`, deletes) local branches already integrated into `origin/<default-branch>` via the touched-files heuristic (see below); `--remote` also evaluates and deletes remote branches in `origin` whose `merged_pr` is confirmed by the forge; `--dry-run` behavior is the default, `--apply` is opt-in |
| `version` / `--version` | Both print the same single line: `trackfw <semver>`, no `v` prefix — see "Version output" below |
| `changelog` | Reads `CHANGELOG.md` at project root; no flags prints the first `## [...]` section (`Unreleased` or latest version); `--version <x.y.z>` prints a specific section (accepts an optional leading `v`); `--all` prints the entire file. Error messages byte-identical: `CHANGELOG.md not found — nothing to show`, `version "<x>" not found in CHANGELOG.md` |
| `release` | `tag <version>` — governed release publication; reads version and changelog from the commit record anchored by the tag; see `### \`trackfw release tag <version>\`` below |
| `barrier` | Deterministic wave-release gate: `wave_headings`, `mls_complete`, `acceptance_evidence`, `gates`, `validate`, `ml_scope` — see `## trackfw barrier` below |
| `commit` | Governed `git commit` for staged changes; same governance gate as `ship` for `feat`/`fix`/`refactor` branches; `chore`/`docs` skip the gate |
| `doctor` | Detect artifacts on disk missing from or inconsistent with the managed manifest; `--remote` variant audits remote branch protection |
| `audit-surface` | Report the executable surface of a git ref (hook wiring, instruction files) without checking it out |
| `guard` | Pre-tool-use hook guards: `write-scope` (block writes outside declared scope) and others; see `## trackfw guard write-scope` below |
| `completion` | Generate shell autocompletion script (bash/zsh/fish/powershell); cobra auto-registered, Go binary only |

## Version output

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Both surfaces — the `version` subcommand and the `--version` flag — print **the same single line** to
stdout:

```
trackfw 5.0.0
```

Pinned literally:

| Element | Rule |
|---|---|
| Program name | Literal `trackfw`, then a single space |
| Version | SemVer `<major>.<minor>.<patch>[-<prerelease>]`, **no `v` prefix**. Pre-release identifier is optional (stable releases have no suffix); when present it follows semver §9 (e.g. `rc1`, `alpha.1`). |
| Line | Exactly one, terminated by `\n`, on **stdout** |
| `version` ≡ `--version` | Byte-identical to each other (single implementation) |

**No `v` prefix.** The `v` is a Git *tag* convention, not a version-string convention — SemVer states
that `v1.2.3` is not a semantic version. Before v8.0.0, `npm/package.json` and `pypi/pyproject.toml`
could not carry the `v` prefix (npm rejects it), and those manifests were the source of the string in
two of the three runtimes (pré-v8) — printing with `v` would have forced Node.js and Python to
concatenate a prefix, creating two representations of the same version inside one runtime. In v8, the only source is
`internal/version/version.go`; no prefix handling is needed.

**The Git tag stays `v<x.y.z>`.** That is where the prefix belongs and it does not change.
`scripts/install.sh` already strips it (`VERSION_BARE="${VERSION#v}"`) and is unaffected.

### Source of the string per runtime

<!-- trackfw-contract: gate=scripts/check-release-tag-parity.sh partial=cobre os 4 arquivos-fonte de versão (inclusive o fallback duplo de pypi/trackfw/__init__.py) só como pré-condição de `release tag`, indiretamente; não testa a leitura em si (internal/version/version.go, npm/package.json, importlib.metadata) fora desse fluxo -->

| Source | Notes |
|---|---|
| `internal/version/version.go` | Stored **without** the `v`; consumed by both `version` subcommand and `--version` flag |

Both surfaces consume `version.Version` — `internal/commands/version.go` for the subcommand and
the cobra `Version` field in `internal/commands/root.go` for the flag — so the stored value governs
both.

Before v8.0.0, the three runtimes had separate sources: Go used `internal/version/version.go`,
Node.js used `npm/package.json`, and Python used `importlib.metadata` (with a fallback in
`pypi/trackfw/__init__.py`).

### Gate assertion — pinned, and why the old one was vacuous

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Before v8.0.0, the parity gate had to apply **the same assertion to all three runtimes**:

```
^trackfw [0-9]+\.[0-9]+\.[0-9]+$
```

and had to additionally compare the **bytes** of both surfaces across runtimes. The regex alone was not
sufficient evidence.

Before v8.0.0, this was pinned because the previous gate hid the divergence instead of catching it.
`scripts/check-cli-parity.sh` asserted `^trackfw .+` for Go and Python — loose enough to accept
`trackfw v5.0.0` and `trackfw 5.0.0` equally, which is precisely why the `v` prefix survived every
audit — and used a **different regex for Node.js**
(`^([0-9]+\.){2}[0-9]+|^0\.0\.0-dev$`), which encoded that runtime's divergence as expected behaviour.
A per-runtime exemption in a parity gate makes the difference permanent and invisible.

### `-v` is reserved for verbose — never bound to `--version`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`-v` is **not** a shorthand for `--version`. The binary rejects it with a **non-zero exit**.
Resolved by `REQ-2026-07-30-reservar-v-para-verbose-e-remover-atalho-de-versao-no-go`; previously it was
accepted **only by Go**, and nobody had decided that — cobra's `InitDefaultVersionFlag` registers
`--version` with the shorthand `v` whenever the `Version` field is set and the shorthand is free. The
flag was exposed by framework default, not by design.

**`-v` and `--verbose` are reserved for a future verbose mode. They must not be bound to any other
semantics.** In much of the ecosystem — `docker`, `kubectl`, `ansible`, `ssh`, `curl` — `-v` means
*verbose*, not *version*; and the binary has no `--verbose` today. Keeping `-v` bound to
version would burn the shorthand permanently, and freeing it later would be another breaking change.
`--version` and the `version` subcommand already cover the use case.

**The reservation is contractual, not a surface.** The binary does not accept `-v` as a no-op. A flag that is
accepted but does nothing is worse than `unknown option`: the caller passes it, expects verbose output,
gets silence with no error, and cannot tell "reserved" from "broken".

Implementing the verbose semantics is **not** part of this reservation — deciding what becomes verbose
per command, and in what format, needs a concrete use case. It gets its own REQ when one exists.

#### What is *not* unified — measured, and deliberately left alone

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Before v8.0.0, the three runtimes emitted **different messages and exit codes** after rejection, because those were produced by the
frameworks. Baseline measured with an arbitrary unknown flag (`--zzz`):

| Runtime | Message | Exit |
|---|---|---|
| Go (cobra) | `Error: unknown flag: --zzz` | 1 |
| Node.js (commander) | `error: unknown option '--zzz'` | 1 |
| Python (argparse) | `trackfw: error: unrecognized arguments: --zzz` | **2** |

This divergence is **pre-existing and applies to every unknown flag**, not just `-v`. Argparse's exit 2
is the POSIX convention for a usage error.

The contract therefore requires only that `-v` **is not bound** and **exits non-zero**. The binary
does **not** require a byte-identical message or an identical exit code: forcing that would mean
overriding the error handling of cobra, commander and argparse globally — a far larger change affecting
every command and every flag, which needs its own REQ if ever desired.

This boundary is written down on purpose. Without it, an implementer would chase byte-identity here,
fail, and most likely reach for a hack in one framework's error path.

## Vault de conhecimento

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw init` cria `vault/notes/` e gera `vault/notes/index.md`.

O comando `note new "<título>"` cria `vault/notes/<slug>-YYYY-MM-DD.md` com frontmatter
(`title`, `tags`, `date`, `related`) e seções `## Problem`, `## Root cause`, `## Solution`.
Após criar o arquivo, acrescenta automaticamente uma linha de link no `index.md`.

Regra de validação `note_orphan` — notas em `vault/notes/` não referenciadas no `index.md`:

| Aspecto | Valor |
|---|---|
| Severidade default | `warning` (não bloqueia `trackfw validate`) |
| Para elevar a error | `rules: { note_orphan: error }` no `trackfw.yaml` |
| Projeto sem `vault/` | nenhum warning gerado |
| `index.md` | não conta como nota órfã |
| Detecção de link | aceita `[texto](arquivo.md)` e `[[nome-da-nota]]` |

## `.gitattributes` — `merge=union` para o `.trackfw-log`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> REQ-2026-09-02-reconciliacao-pos-merge-dos-prs-238-e-240-e-o-trackfw-log-que-conflita-em-toda-branch-paralela.md (AC6/AC7)
> ML-1A (ADR-2026-10-22): novas entradas vão para `.trackfw-log-entries/` — conflito de merge é estruturalmente impossível.

### Situação atual (pós-ML-1A)
<!-- trackfw-contract: gate=internal/generators/transition_log_entry_test.go,internal/translog/translog_test.go partial=TestTransitionLog_ParallelBranchesMergeWithoutConflict pina a não-colisão de nomes em branches paralelas (AC7); TestReadAll_LegacyAndDirTogether pina que o leitor unificado lê o legado e o .d/ juntos; o rationale da extensão .entry (não .log para evitar .gitignore) é narrativo sem gate -->

A partir da versão que introduziu ML-1A, cada transição cria um arquivo separado em
`<dir>/.trackfw-log-entries/<YYYYMMDDTHHMMSSZ>-<h8>.entry`, onde `<h8>` são os primeiros 8 dígitos hex
do SHA-256 da linha (sem `\n` final). Dois branches paralelos que registram transições diferentes
criam arquivos com nomes diferentes — o `git merge` do diretório `.d/` **nunca conflita**, sem
necessidade de nenhum atributo.

A extensão `.entry` (e não `.log`) é deliberada: padrões `*.log` comuns no `.gitignore` de projetos
não silenciam as entradas.

O arquivo legado `<dir>/.trackfw-log` (append-only, uma linha por entrada) ainda é **lido** pelo
leitor unificado (`internal/translog.ReadAll`) para compatibilidade retroativa, mas **nunca mais é
escrito** por este binário. Binários antigos continuam escrevendo nele.

### Por que `merge=union` permanece no bloco gerado
<!-- trackfw-contract: gate=internal/generators/gitattributes_test.go partial=TestGitAttributesBlock_IgualAoArquivoVersionadoNaRaiz pina que o bloco gerado é subconjunto do .gitattributes versionado (motivo 2); o motivo 1 (compatibilidade com binários antigos ainda escrevendo no legado) é factual sem gate próprio; a nota sobre forjas ignorando merge=union é contexto histórico documentado -->

`trackfw init` emite `.gitattributes` com o mesmo bloco que este repositório versiona na raiz:

```
# trackfw: .trackfw-log is append-only — every write lands on the last line, so
# two parallel branches conflict on every merge. merge=union keeps the lines
# from both sides (chronological order is not guaranteed). The pattern has no
# slash, so it matches the file in any directory — roadmap_dir and req_dir both
# carry one, and both are configurable per project.
.trackfw-log merge=union
```

O atributo permanece por dois motivos:
1. **Compatibilidade retroativa**: binários antigos ainda escrevem no arquivo legado. A regra protege
   projetos com mix de versões durante a janela de transição.
2. **Teste de regressão**: `TestGitAttributesBlock_IgualAoArquivoVersionadoNaRaiz` (em
   `internal/generators/`) verifica que o bloco gerado é subconjunto do `.gitattributes` versionado.
   Alterar o const sem atualizar o arquivo versionado quebraria o teste.

**Nota sobre forjas (GitHub, GitLab).** Medido em PR #595 e #597 deste repositório: forjas ignoram
`merge=union` definido em `.gitattributes` de repositório — o atributo só é respeitado em merges
**locais** via `git merge`. Isso foi a causa raiz da REQ-2026-09-02 e motivou a migração para `.d/`.
Documentado em `ADR-2026-10-22-logs-append-only-compartilhados-viram-um-arquivo-por-entrada-*`.

### Sobre o conteúdo legado do `.trackfw-log`
<!-- trackfw-contract: gate=internal/translog/translog_test.go,internal/generators/gitattributes_test.go partial=TestReadAll_LegacyAndDirTogether pina que o leitor trata a linha duplicada normalmente; TestGenerateGitAttributes_CriaQuandoAusenteEIdempotente pina os 3 braços da tabela de idempotência de .gitattributes; o contexto histórico da linha duplicada deste repositório é narrativo -->

A linha duplicada `2026-09-02 10:46 … gate-do-barrier` presente no `.trackfw-log` deste repositório
foi produzida por resolução manual de conflito antes de ML-1A; `merge=union` não a teria duplicado em
merge local, mas não teria ajudado em merge pela forge. O leitor unificado lê essa linha normalmente.

**Idempotência — geração do `.gitattributes`.**

| Estado do projeto | Comportamento |
|---|---|
| Sem `.gitattributes` | Cria com o bloco acima |
| Com `.gitattributes` **sem** a regra | **Append** do bloco — o arquivo do projeto nunca é sobrescrito. Se o arquivo existente não termina em `\n`, um `\n` é inserido antes do bloco |
| Com `.gitattributes` **com** a regra | No-op |

O predicado de "a regra já existe" é pinado: **alguma linha não-comentário cujo primeiro campo
delimitado por espaço seja exatamente `.trackfw-log`** — não a string literal da linha inteira.
Assim `.trackfw-log  merge=union` (dois espaços) ou uma regra manual com outro atributo contam como
"existe" e não são sobrescritas, e uma linha comentada (`# .trackfw-log merge=union`) **não** conta.

**Fora do contrato (não coberto):** `trackfw update` **não** emite este arquivo — só projetos
inicializados depois desta versão recebem a regra; projeto já existente precisa acrescentá-la à mão
(ou rodar `init` de novo, que faz o append idempotente).

## i18n locale keys — no orphan keys (ML-2A)

<!-- trackfw-contract: gap reason=a seção fixa fato falsificável (errors.notFound ausente e sem consumidor no binário) mas nenhum gate compara chaves de locale do binário; ver REQ-2026-08-16-conformidade-estrutural-e-comportamental-de-i18n-entre-os-tres-clis -->

> ROADMAP-2026-08-16-higiene-sete-debitos-acumulados-da-entrega-de-plugins-e-da-release-7-0-0.md

`errors.notFound` existed in the Node.js and Python locale files
(`npm/src/i18n/locales/*.json`, `pypi/trackfw/i18n/locales/*.json`) but never in Go's
(`internal/i18n/locales/*.json`), and had **no consumer in the binary** — orphan in
all three, not just missing in one. Removed from Node.js and Python rather than added to Go: a key
nobody reads is dead weight, and adding it to Go would have created a third copy of unused
content.

The removal is scoped to this one key. Auditing all three locale trees (pré-v8) during this ML surfaced 31
further keys that diverge between stacks (present/absent, or textually different) — those are
**not** touched here; they are tracked by
`docs/req/REQ-2026-08-16-conformidade-estrutural-e-comportamental-de-i18n-entre-os-tres-clis.md`,
a REQ of its own. `docs/cli-parity.md` does not otherwise document i18n locale-key parity as a
contract; this section exists only to record that `errors.notFound` specifically is gone from all
three, not to claim the broader 31-key set is resolved.

## Site documentation drift (ML-2B) — out of this document's contract, registered anyway

<!-- trackfw-contract: none reason=a própria seção declara que docs/cli-parity.md não contrata prosa de documentação (site/guide), só comportamento de CLI; registrada apenas como paper trail de uma limpeza -->

`site/guide/commands.md` (English, root) and `site/pt/guide/commands.md` (pt-BR) are the two
locale mirrors of the same command reference; `docs/cli-parity.md` does not contract them,
because this document pins **CLI behavior**, not documentation prose. ML-2B (same roadmap as the
other items in this section) removed `trackfw plugins` (no longer exists, ADR-2026-08-15) and
added `changelog` and `commit` (existed but were undocumented) to both files, verified against
the real `trackfw --help` output rather than `README.md`. Registered here only so the cleanup
has a paper trail; it is not a new clause of the parity contract.

### `trackfw init` flag behaviour (D1 and D2, ADR-2026-11-22)

<!-- trackfw-contract: gate=internal/commands/init_flags_both_paths_test.go -->

Every flag that `trackfw init` accepts has the same effect with and without a TTY (D1):

- `--brownfield`: read on the **non-TTY path** (D1 fix). Sets `governance_mode: lenient` and
  `lenient_until: <today+30d>` in `trackfw.yaml` when no `trackfw.yaml` exists yet.
- `--ai-tools`: when explicitly passed on the **TTY path** (`--Changed`), the AI-tools wizard
  group is hidden and the flag value is used directly (D1 fix).
- `--identity-preset`, `--forge`, `--scope`: honoured on both paths (pre-existing).

D2 — `--brownfield` only writes governance keys when `trackfw.yaml` does not yet exist. With
an existing `trackfw.yaml`, the command proceeds normally (merges non-governance keys, installs
agents) but prints `"⚠ governance keys not modified — edit trackfw.yaml directly to enable
lenient mode"` to stdout and exits with rc=0 without writing `governance_mode` or
`lenient_until`.

## Canonical governance references

<!-- trackfw-contract: gap reason=a regra de match literal sem fallback por basename (extractRefPath) é comportamento falsificável do validador mas nenhum gate testa a rejeição de uma referência por basename ou por diretório de estado errado no binário Go; antes da v8 a lacuna abrangia os 3 runtimes -->

REQ frontmatter fields `adr:` and `roadmap:` use a canonical reference format:
a complete path from the project root, including the `.md` suffix.

Examples:

```yaml
adr: docs/adr/ADR-2026-07-26-principios-de-design-de-gates-verificaveis.md
roadmap: docs/roadmaps/done/ROADMAP-2026-07-27-integridade-das-referencias-e-ciclo-de-vida-da-req.md
```

The validator checks the referenced path literally after normal path expansion
such as `~/`. It does not fall back to recursive basename matching. A basename
like `ROADMAP-001.md`, or a path that points to the wrong state directory such
as `docs/roadmaps/wip/X.md` when the file is in `done/`, is invalid even when a
file with the same basename exists elsewhere under `docs/roadmaps/`.

### `roadmap move` synchronizes the paired REQ reference

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Because the reference is checked literally against the state directory, moving a roadmap invalidates
every REQ that points at it. `trackfw roadmap move` therefore rewrites those references as part of the
move. Without this, the command that exists to satisfy governance produces a state the validator
rejects — observed four times across two consecutive sessions, once per transition.

**Direction and timing.** Synchronization is **unidirectional**: the move knows the roadmap's new path
and fixes whoever points at it. It runs **after** a successful rename, at the same point in the flow
where the roadmap's own `status:` is already rewritten — never before, so a failed rename leaves no
dangling edit.

**Discovery source.** Scan `req_dir` for REQs whose `roadmap:` **basename** equals the moved roadmap's
basename. Discovery is **not reimplemented here**: it calls the single REQ read point
(`ResolveREQFiles` / `resolveReqFiles` / `resolve_req_files`), which returns the union of the four
supported layouts — see *REQ layout — union on read, single path on write* below.

Do **not** use the roadmap's own `req:` field for discovery. `trackfw roadmap new` writes `req: ""`, and
existing roadmaps carry a bare slug there with no path and no `.md`. Discovery must run in the inverse
direction.

**Which field is normative.** The **frontmatter** `roadmap:` is what the validator reads. `extractRefPath`
returns the first `Roadmap`-keyed value ending in `.md` and trims only quotes, not backticks — so the
body form `` Roadmap: `docs/roadmaps/wip/X.md` `` ends in a backtick, never matches, and is invisible to
the validator. The body line is updated anyway, **preserving its existing formatting including
backticks**, because a body that disagrees with the frontmatter misleads the human reader. An
implementation that updates only the body fixes nothing.

**Cardinality — every case pinned:**

| REQs pointing at the moved roadmap | Behaviour |
|---|---|
| Zero | No-op, **no output**, exit 0. A roadmap without a REQ is legitimate. |
| One | Rewrite both fields; one output line. |
| Several | Rewrite **all**; one output line each, sorted **lexicographically by REQ basename**. |
| Points at a **different** roadmap | Not touched. |
| Reference already correct | **No write at all** — byte-level idempotent. Moving twice changes nothing. |

**Order is pinned, not delegated to the filesystem.** Sort by REQ basename before emitting. An earlier
draft of this contract said "in `req_dir` scan order", which is not an order at all: Go's
`filepath.Glob` returns sorted results, while Node.js `fs.readdirSync` and Python `glob` guarantee
nothing across filesystems. Two runtimes would agree on macOS and diverge elsewhere — a divergence no
test on a single machine would catch. Reported by the ML-2B implementer rather than silently absorbed.

**Output, pinned literally.** One line per REQ actually rewritten, on **stdout**, after the existing
`✓ moved ...` line:

```
✓ synced <req-basename> → <new-roadmap-path>
```

**On failure.** A REQ that cannot be rewritten does **not** roll back the move — the roadmap has already
been renamed and reverting would create a worse inconsistency. Emit a diagnostic on **stderr** naming
the REQ, and exit non-zero:

```
trackfw roadmap move: failed to sync <req-basename>: <cause>
```

Remaining REQs are still attempted; the command reports the first failure's cause and exits non-zero
after processing all of them, so one unwritable file does not hide the rest.

### `roadmap new` writes the REQ backlink at creation time

<!-- trackfw-contract: gate=internal/generators/roadmap_backlink_ml1b_test.go partial=o gate cobre o backlink e o bloco consolidado nos caminhos --from-req e --req de internal/generators; NÃO cobre o wizard interativo (TTY) nem o sentido inverso roadmap→REQ quando a REQ é MOVIDA depois (`req move` em layout por-estado/by_agent deixa o `req:` do roadmap defasado — ML novo proposto na REQ-2026-09-09) -->

`trackfw roadmap new` writes **both sides of the link in one operation**. The roadmap declares the REQ
in its own frontmatter (`req: "docs/req/REQ-….md"`), and the REQ receives the pointer back
(`roadmap: "docs/roadmaps/backlog/ROADMAP-….md"`). Before this contract existed, the link was
one-way: the REQ stayed at `roadmap: ""` and `trackfw validate` reported `req_has_roadmap` against a
user who had followed the documented path exactly — *"a warning that fires on the correct path teaches
people to ignore the warning"* (REQ-2026-09-09, Medição 3).

Applies to every creation path that knows the REQ: `--from-req`, `--req`, and the wizard selection.
The write happens after `✓ created`, from the single point where the roadmap's final path is known.

**Which value is written.** The roadmap path **relative to the project root**, with `/` separators —
the same form `roadmap move` writes, and the form the validator can resolve
(`ref_targets_exist`). The **frontmatter** `roadmap:` is the normative field; the body `Roadmap:`
marker is updated too, because a body that disagrees with the frontmatter misleads the human reader.

**Which existing values may be overwritten — asymmetric on purpose:**

| Field | Overwritten when the current value is | Rationale |
|---|---|---|
| frontmatter `roadmap:` | anything that is **not** a `.md` reference (`""`, `none`, `-`, `<!-- … -->`) | machine-written field: the REQ generator always emits `roadmap: ""` |
| body `Roadmap:` | **only** empty, a dash, or an HTML-comment placeholder | human prose: `Roadmap: to be decided after the ADR` must not be erased |

**The other three link rules read the link the same way (ML-1E, 2026-09-26).** `req_has_adr`,
`wip_has_req` and `blocked_has_req` moved to the **same** predicate as `req_has_roadmap`
(`contentHasStructuredRefValue` → `extractRefPath`), so the four link rules now share one notion of
"linked": a value that is a `.md` reference, matched **case-insensitively** on the key, **frontmatter
first** and body as fallback. Two consequences, both measured on this repository's 231 REQs on
2026-09-26:

| Direction | Count | What it was |
|---|---|---|
| Accusations **removed** | **7** | REQs whose `adr:` frontmatter carried a real, on-disk `docs/adr/….md` path. The rule matched `ADR:` by case-sensitive prefix and never saw the lowercase frontmatter field. One of the 7 is REQ-2026-09-09 itself. |
| Accusations **added** | **24** | REQs that satisfied the rule with a *prose* placeholder in the body — `ADR: N/A — …`, `ADR: (a decidir …`, an HTML comment closing on a later line. None of them has an ADR. |

Net on the corpus: `has no linked ADR` went **128 → 145**. The block **grows**, and that is the
expected sign — `req_has_roadmap` produced the same signal in ML-1D (12 → 13). `wip_has_req` and
`blocked_has_req` were measured **separately**, not assumed: 0 violations before and 0 after, in
`wip/` and in `blocked/` — for those two the change is mechanism, not count.

🔴 **Narrowing to ratify, stated explicitly: a bare artifact ID is no longer a link.** `REQ:
REQ-2026-07-29-fixture` (no directory, no `.md`) satisfied `wip_has_req`/`blocked_has_req` before and
does not any more, because `extractRefPath` requires an artifact path. Zero instances in this
repository's governed artifacts, but the form was in real use in **fixtures**: it broke 6 barrier
tests, 1 `ship` test and 12 sites of `scripts/check-barrier.sh`, all corrected in the same change by
pointing at a real path and materialising the target. This is inherited from the ML-1D predicate, not
invented here — the same constraint already applied to `roadmap:`. It also means a project that
configures a non-path marker (e.g. `link_fields.req: [REQ:, req_id]`, the shape exercised by
`internal/config/config_evolution_test.go`) cannot satisfy the rule through that marker, since the
value would have to end in `.md`.

### `req new` — the wizard's ADR link is deliberately NOT written

<!-- trackfw-contract: gate=internal/generators/req_wizard_adr_link_ml1e_test.go partial=o gate pina a FORMA que o wizard produz (NewADRDraft + DependsOnADRs + NewREQ) e o veredito de req_has_adr sobre ela; NÃO exercita o formulário interativo (TTY, huh) nem a escolha de escopo local/global -->

The interactive `trackfw req new` creates one **Draft** ADR per answered probe
(`generators.NewADRDraft`), lists them under `## Blocked by ADRs`, and leaves `adr: ""` in the
frontmatter and `ADR:` empty in the body. So a REQ born from that path is reported by `req_has_adr`
even though a real ADR file was created in the same command.

**This is declared, not fixed (ML-1E, 2026-09-26).** The ADR is in `Draft` and the section that names
it means the opposite of "linked" — the wizard itself prints *"Resolve these ADRs (set Status:
Accepted) before creating a roadmap"*. Writing `adr:` with a Draft would make `req_has_adr` call
"linked" a REQ whose decision does not exist yet: a false negative traded for a false positive, which
is what the ML-1E counter-arm forbids. Filling the link only when the ADR leaves `Draft` is a change
to the wizard's own surface and is not in this change. The instance is **constructed** and pinned by
the gate above, so this paragraph cannot silently go stale.

**The validator reads the link with the same notion of "real" (ML-1D, 2026-09-26).** `req_has_roadmap`
resolves the link through `extractRefPath` — the extractor shared by `ref_targets_exist` and
`req_roadmap_sync`, whose frontmatter side moved to the same predicate in the same change — so a value that is not a `.md` reference (`none`, `TBD`, `-`, `<!-- … -->`, prose)
does **not** satisfy the rule, in the frontmatter or in the body. Before this, the rule accepted any
non-empty frontmatter value, which made the two halves of this contract disagree: the generator
classified `roadmap: none` as *fillable placeholder* while the validator classified the same REQ as
*linked*. Measured on the 231 REQs of this repository: 12 REQs flagged before, 13 after — the single
new one declared, in its own body, `Roadmap: (a criar quando esta REQ sair do backlog…)`. The
frontmatter still wins over the body, by position: `extractRefPath` scans top-down and the frontmatter
block comes first.

**Cardinality — every case pinned:**

| State of the named REQ | Behaviour |
|---|---|
| Placeholder link | Both fields written; one line on **stdout** (below). |
| Already links **this** roadmap | **No write at all** — byte-level idempotent. Running `--from-req` twice changes nothing. |
| Already links a **different** roadmap | **Not touched.** Diagnostic on stderr, exit **0**. Re-pointing a REQ is a governance decision, not a side effect of `roadmap new`. |
| REQ missing / unreadable / refused by the containment guard | Roadmap is **kept**, backlink abandoned, diagnostic on stderr, exit **0**. |

**Output, pinned literally.** One line, on **stdout**, after the existing `✓ created …` line, only when
the REQ was actually rewritten:

```
✓ linked <req-basename> → <roadmap-path>
```

**Why no failure path is fatal.** The roadmap already exists and `✓ created` has already been printed
when the backlink runs; a non-zero exit would report failure for the part that succeeded, and `--req`
accepts a path the user types freely. The silence that caused the original defect does not return: every
abandonment writes to stderr. Containment refusals keep coming from the single emission point
(`pathguard.RejectAndReport`); only the exit code is non-fatal.

**Consolidated acceptance criteria on the `--from-req` path.** When the REQ has acceptance criteria, the
roadmap's `## Acceptance Criteria` block is filled with them instead of the two empty `- [ ]` items.
When the REQ has **none**, the placeholder is emitted unchanged and no ML is derived — the generator
never invents criteria. 🔴 This narrows ADR-2026-07-31 (decision 3, *"placeholder to fill, not automatic
aggregation"*) **on the `--from-req` path only**; the plain template of `roadmap new` still emits the
placeholder. The amendment to that ADR is pending (REQ-2026-09-09, AC7).

### `roadmap new` is idempotent when a roadmap already exists (AC8, REQ-2026-09-09)

<!-- trackfw-contract: gate=internal/generators/roadmap_idempotent_ac8_test.go partial=o gate cobre os 5 braços da tabela same-namespace (skip-backlog, criação normal, skip-wip, force-sobrescreve, force-recusa-wip) e os 3 braços cross-namespace (1 namespace diferente, 1 namespace diferente --force, múltiplos namespaces); NÃO cobre o caminho do wizard interativo (TTY) nem `roadmap new --from-req` com TTY -->

Before `roadmap new` writes, it searches all state directories for a roadmap with the same
basename (`ROADMAP-<date>-<slug>.md`). If one is found:

| Existing file location | `--force` | Behaviour |
|---|---|---|
| Same path (`backlog/`) | false | Skip creation; repair the REQ backlink if missing; print diagnostic to **stderr**; exit **0** |
| Same path (`backlog/`) | true | Overwrite (O_TRUNC) |
| Different state (`wip/`, `done/`, etc.) | false | Skip creation; repair the REQ backlink using the existing path; print diagnostic to **stderr**; exit **0** |
| Different state | true | **Error** — `--force` never creates a duplicate across states |
| Not found anywhere | false | Create with `O_CREATE\|O_EXCL\|O_WRONLY`; if `O_EXCL` fails (TOCTOU), take the skip path |

In `roadmap_namespacing: by_agent` mode, the search additionally covers **all other agent namespaces** and flat state dirs under `roadmap_dir` (A1/ML-6E, REQ-2026-09-09):

| Cross-namespace situation | `--force` | Behaviour |
|---|---|---|
| 1 hit in a different agent namespace | false | Skip; repair REQ backlink via the existing path; print diagnostic to **stderr** naming path and owning agent; exit **0** |
| 1 hit in a different agent namespace | true | **Error** — `--force` never creates a duplicate across namespaces |
| Hits in 2+ different namespaces (ambiguous) | any | Skip (no write, no repair); print diagnostic listing all paths; exit **0** |

**Why idempotent (not error).** `req new` already creates the linked roadmap as of AC7. Agents
following the old protocol (`req new T` → `roadmap new T`) would get an error on every first run
if `roadmap new` refused outright — silent data loss is worse than a noisy skip. The skip path is
the correct "protocol-proof" behavior.

**stderr diagnostic, pinned:**

```
roadmap <basename> já existe em <path> (criada por `trackfw req new`?) — nada sobrescrito; use --force para recriar
```
(different state variant: `... — nada sobrescrito; use --force para recriar (apenas no mesmo estado)`)

Cross-namespace variants (A1/ML-6E, by_agent only):
```
roadmap <basename> já existe em <path> (agente <agent>) — nada criado em namespace <resolved-agent>; mova o existente ou use o agente correto
```
(multiple namespaces variant: `roadmap <basename> encontrada em múltiplos namespaces — nada criado: <path1> (agente <a1>); <path2> (agente <a2>)`)

**`--force` flag.** Available on `roadmap new`, `roadmap new --req`, and `roadmap new --from-req`.
Silently absent from `req new` (which never calls `roadmap new` directly).

### `req_has_roadmap` — date cutoff, and the grandfathering is visible

<!-- trackfw-contract: gate=internal/validator/validator_req_roadmap_cutoff.go,internal/validator/validator_req_roadmap_cutoff_ml4b_test.go partial=nenhum gate de shell exercita o corte pela superfície do CLI; a falsificação dos dois braços é feita em Go, sabotando reqIsGrandfathered -->

**The rule is split in two arms by the creation date of the REQ (ML-4B, 2026-09-26).** A REQ created
**on or after** the cutoff `2026-09-03` without a linked Roadmap is reported at the rule's normal
severity — `error` by default, since `req_has_roadmap` is absent from `ruleDefaults`. A REQ created
**before** the cutoff is reported as a **warning, never a violation**, with the suffix
`— exempt as pre-cutoff (2026-09-03)`. The cutoff is a declared constant with the reasoning written
next to it (`reqRoadmapCutoff`, `internal/validator/validator_req_roadmap_cutoff.go`), not a value
buried in logic.

**Why a cutoff at all, and why that date.** Inverting the severity without one makes `validate` fail
on the whole historical liability at once, and the predictable answer is
`governance_mode: lenient` — which loses the rule **and** the warning. The date is measured, not
chosen: on the 231 REQs of this repository (2026-09-26) 13 have no linked Roadmap, all dated between
`2026-08-16` and `2026-09-02`, and the exempt/enforced curve **saturates at `2026-09-03`** (every
candidate ≥ 09-03 yields 13 exempt / 0 enforced). The curve constrains the choice to `>= 09-03` but
does not pick inside it; the tiebreaker is direction of strictness — the cutoff grants *amnesty*, and a
later date would silently amnesty orphan REQs dated after 09-03, which are errors today. Minimum
amnesty wins.

**One line in the report carries the count and the cutoff**, because *an exemption that is not seen
becomes permanent*:

```
⚠  req_has_roadmap grandfathering: 13 REQ(s) without a linked Roadmap exempt as created before the
   cutoff 2026-09-03, 0 enforced as created on/after it, 231 REQ(s) scanned (cutoff declared in
   internal/validator/validator_req_roadmap_cutoff.go)
```

The message always carries the **denominator** (`N REQ(s) scanned`) alongside both counts, so `0
exempt` can never be confused with *not measured*. It is emitted only when the rule found at least one
orphan REQ: with zero orphans there is no exemption to make visible, and emitting unconditionally would
add a warning to every clean project (the `TestValidate_Clean` contract: empty structure, zero noise).
`rules: {req_has_roadmap: off}` silences both arms **and** the notice — whoever turns the rule off does
not get its notice. The notice is a warning, so it survives `governance_mode: lenient`, which only
downgrades violations.

**Date ruler: `date:` in the frontmatter first, the `REQ-YYYY-MM-DD-` prefix of the filename as
fallback** — the same frontmatter-first precedence ML-1A/ML-1D fixed for the link itself. Measured on
the corpus: the two rulers disagree on 13 files (3 with both present and different, 3 with a filename
date only, 7 with a frontmatter date only) and **none** of those 13 is one of the 13 orphan REQs, so
the choice of ruler changes no verdict today. When **neither** ruler is readable the REQ is treated as
post-cutoff (**fail closed**): accepting "no date" as amnesty would open the bypass of deleting `date:`
and renaming the file. Zero REQs of the corpus fall in that branch today.

**Residuals, declared and not fixed here.** `date:` is user-editable, so backdating bypasses the
amnesty — neither ruler is tamper-resistant; git is, and it is out of this change's scope. And a
`.trackfw-baseline.json` entry can tolerate the notice like any warning; the embedded counts mitigate
it, since the message text changes whenever the liability changes and a stale baseline entry stops
matching.

### `roadmap move` / `req move` — name resolution refuses instead of guessing

<!-- trackfw-contract: gate=internal/generators/artifact_select_ml1c_test.go partial=o gate cobre findRoadmap (flat e by_agent), findREQ e ShowRoadmap; NÃO cobre outros resolvedores por nome fora de internal/generators — o vínculo branch↔roadmap de validator.MatchRoadmapsForBranchSlug é contrato próprio, entregue pelo ML-3A da REQ-2026-09-09 e pinado na seção "Vínculo branch↔roadmap" abaixo -->

`roadmap move <name> <state>` and `req move <name> <status>` resolve `<name>` against the artifact
basenames through one shared decision point. The resolution is pinned as follows
(ML-1C, REQ-2026-09-09):

1. **Empty or whitespace-only `<name>` is refused**, naming the problem, and **no file is touched**.
   Before ML-1C the match was `strings.Contains(basename, name)`, and `Contains(x, "")` is always
   true — so an empty name (measured cause: an empty shell variable, 2026-09-12) resolved to the
   **first** file of the **first** state directory and `roadmap move` moved it. `req move` was worse:
   it also **rewrote** the status inside that file. There is no legitimate consumer of `move ""`.
2. **An exact basename match wins**, with or without the `.md` suffix, over any substring candidate.
   Without this precedence a stem that is a prefix of a longer sibling
   (`ROADMAP-x` vs `ROADMAP-x-ML-1B.md`) would have no way to be named at all.
3. **A partial name that identifies exactly one artifact still resolves** — partial is not forbidden,
   ambiguous is.
4. **More than one candidate is refused, and the error names every candidate path.** Before ML-1C the
   first one in scan order was picked silently.

For these two commands the candidate list travels inside the returned error, not on stdout, so it
lands on the command's error path.

**`roadmap move <x> done` and unterminated fences (REQ #476, ML-2B):** before checking pending
MLs or Wave 0, `roadmap move` runs `FenceMaskCheck`; an unterminated fence causes the transition
to be refused with the canonical message embedded in the blockers list. The file is not moved.
`req move` is not affected — the fence check is only in the `done`-state path of `roadmap move`.

**`roadmap show <name>` shares only rule 1** (the empty-name refusal). It keeps its own
`*<name>*.md` glob: it has **no** exact-basename precedence — measured, `roadmap show
ROADMAP-2026-07-19-global-adrs-governance` refuses as ambiguous against the 3 files of that stem
while `roadmap move` with the same name resolves to the exact one — and it prints its candidate list
to **stdout** before returning `ambiguous match for %q`. It is a read-only command, which is why
ML-1C closed only the arm that could act on an arbitrary artifact.

`trackfw barrier <roadmap>` is unaffected: it resolves by exact filename (`<base>.md`) under
`wip/`/`done/` and never matched by substring.

#### `roadmap show <name> --json` — o mesmo resolvedor, outra saída

<!-- trackfw-contract: gate=internal/generators/roadmap_show_json_test.go partial=o gate cobre a normalizacao do vocabulario de status (as 8 grafias medidas na #407 nas 3 categorias), a cerca de codigo ignorada, a wave malformada exposta, o status ausente distinguivel, o heading cru, e o campo gates por wave (cabecalho EN e PT, wave sem cabecalho, cabecalho duplicado D3); NAO cobre a divergencia de stdout na ambiguidade (o teste exercita buildRoadmapShowDoc, que e a montagem pura, e nao o caminho de resolucao de nome); a checagem de cerca aberta (REQ #476, ML-2B/ML-2C) está em internal/commands/roadmap_show_fence_test.go -->

**Unterminated fence (REQ #476, ML-2B/ML-2C):** `roadmap show` and `show --json` both return
exit 2 when the roadmap contains an unterminated code fence, before any output is written.
The message on stderr is:

```
trackfw roadmap: <basename>: unterminated code fence starting at line <n>
```

With `--json` stdout is empty (no partial document). A well-formed roadmap is unaffected. The
fence check is performed in `generators` and surfaced as a `UsageError`; `commands/roadmap.go`
intercepts that type and calls `os.Exit(2)` directly, bypassing cobra's exit-1 error path.

`--json` emite as waves e, por wave, os MLs com `id`, `heading` cru, `line`, `status_marker` cru,
`status_found` e `status` normalizado (`complete` | `pending` | `terminated`, as três categorias de
`roadmapdoc.StatusCategory` — nem uma a mais), mais `acceptance` (`met`, `unmet`, `has_block`). Waves
com heading malformado aparecem em `malformed_waves` com linha e token, em vez de sumirem.

**Campo `gates` por wave (ML-2D, REQ-2026-11-02):** cada wave inclui um sub-documento `gates`:

```json
"gates": {
  "commands": ["echo foo", "make test"],
  "error": "..."
}
```

- `commands` — array de textos de comando, na ordem de declaração. Sempre não-nulo: wave sem
  cabeçalho de gate algum emite `[]`. Nunca `null`.
- `error` — string não-vazia quando `ParseGatesLines` retorna erro (cabeçalho duplicado D3,
  máscara não fechada D8, E3 após ML-2F). Omitido do JSON quando vazio (`omitempty`). Quando
  presente, `commands` é `[]`.
- **Ordering constraint:** `gates` aparece entre `line` e `mls` no JSON emitido. O script
  `check-marker-corpus-parity.sh` detecta binários antigos (sem o campo) por `grep '"gates": {'`
  no output do base e, quando ausente, faz strip com sed antes de comparar — a adição do campo
  não dispara falso-positivo na comparação.

**Uma divergência deliberada com a saída de texto, e é a única:** com `--json` a lista de candidatos
de um casamento ambíguo **não** vai para o stdout — ela viaja dentro do erro, como em `roadmap move`.
Com `--json` o stdout é o documento ou nada; imprimir texto humano ali quebraria todo consumidor.
A resolução do nome é a mesma função nas duas saídas (`resolveRoadmapMatches`), então a recusa de
nome vazio, o glob e a contagem de casamentos não podem divergir.

🔴 **Não existe campo `title`.** Separar o título do id exigiria adivinhar o separador (`—`, `-`,
`:`, nenhum); `heading` carrega a linha como ela é, sem o `### `. Inventar essa régua seria criar um
dialeto para descrever um dialeto, que é o defeito que esta saída existe para eliminar.

**`acceptance.lapsed` — critérios caducados (D3, ADR-2026-10-04, REQ #514 ML-1B):** o campo
`lapsed` expõe a contagem de itens `- [ ]` com uma linha de continuação `Caducou:` ou `Lapsed:`
válida (D3, D1). Estes itens **não** são `unmet` — eles foram explicitamente reconhecidos como
permanentemente inverificáveis com justificativa. As formas do marcador são:

```markdown
- [ ] critério que nunca poderá ser verificado
  Caducou: <justificativa obrigatória — linha seguinte, ≥ 2 espaços, sem linha em branco entre elas>
```

```markdown
- [ ] criterion that can never be verified
  Lapsed: <mandatory justification — next line, ≥ 2 spaces, no blank line between them>
```

Regras do parser (`AcceptanceEvaluateFull`, `internal/roadmapdoc`):
- A linha de continuação (`Caducou:` ou `Lapsed:`) deve estar imediatamente após o `- [ ]`, sem
  linha em branco intercalada.
- A linha de continuação deve ter ≥ 2 espaços de indentação (não pode estar na coluna 0; tab não é aceito).
- `Caducou:` / `Lapsed:` sem texto após os dois-pontos não é aceito — a justificativa é obrigatória (D2).
- A justificativa deve conter ao menos um rune de categoria `\p{L}`, `\p{N}` ou `\p{P}` que NÃO
  esteja em `unicode.Other_Default_Ignorable_Code_Point` (N-1, D8, ADR-2026-11-08, ML-2G): os
  quatro Hangul Fillers (U+3164, U+115F, U+1160, U+FFA0) têm categoria Lo (Letter, Other) mas
  não carregam glifo visível — uma continuação com apenas esses caracteres é tratada como Unmet.
- A linha de continuação dentro de cerca de código (```` ``` ````) é ignorada pelo fence-mask.
- O conjunto aceito é exatamente `{"Caducou:", "Lapsed:"}` — outras grafias não são aceitas (ADR D1,
  ADR-2026-11-08).
- O campo `unmet` do JSON agora é estrito: só conta `- [ ]` sem continuação válida.
  Consumidores que dependiam do comportamento anterior (`unmet = unmet + lapsed`) devem somar
  `unmet + lapsed` para recuperar a semântica antiga.
- O campo `lapsed_details` no JSON do `barrier` (ML-1D, REQ #514) expõe, para cada critério
  caducado, um objeto `{"line": N, "text": "<justificativa>"}` onde `line` é o número de linha
  (1-based) da continuação e `text` é o texto trimado após os dois-pontos, truncado
  a 120 caracteres Unicode com `…`; o campo é omitido quando não há critérios caducados
  (`omitempty`). Na saída textual, cada justificativa aparece como `      line N: Caducou: <text>`.

<!-- trackfw-contract: gate=internal/roadmapdoc/acceptance_lapsed_test.go,internal/generators/roadmap_show_json_test.go partial=o gate de show --json cobre o campo lapsed na saída JSON (presença e valor); o acceptance_lapsed_test.go cobre as regras do parser (adjacência, indentação, justificativa obrigatória, fence-mask) -->

### `req_done_open_criteria` — REQ Done com critério aberto (D4, ADR-2026-10-04, REQ #514 ML-1B; upstream decomposition REQ-2026-10-08 ML-1A)

<!-- trackfw-contract: gate=internal/validator/validator_req_done_criteria_test.go partial=nenhum gate de shell exercita a regra pela superfície do CLI; ML-1B/1C falsifica via ValidateUnfiltered (sítio A); ML-1A (herança upstream) falsifica via ValidateTagged (sítio B — caminho do CLI) com fixtures git reais -->

**Severity: warning** (registered in `ruleDefaults`, `internal/validator/validator.go`).

A REQ with `Status: Done` that contains at least one acceptance-criteria checkbox `- [ ]` **without**
a valid `Caducou:` continuation fires this rule. The check reads only the `## Acceptance Criteria`
(or `## Critérios de aceite`) section of the REQ — checkboxes elsewhere in the document are not
counted.

**Cutoff: 2026-10-04** (the date this rule was introduced). REQs created strictly before this date
are exempt (forward cutoff — charging retroactively is prohibited). This is the **opposite** direction
from `req_has_roadmap`: that rule existed before and the cutoff grants amnesty to the old backlog; this
rule is new and the cutoff is the entry date.

**Aggregated notice** — plain repository (no `upstream` remote, or `upstream == origin`):

```
⚠  req_done_open_criteria: 126 Done REQ(s) with open criteria exempt as created before cutoff
   2026-10-04, 0 enforced, 211 Done REQ(s) scanned (cutoff declared in
   internal/validator/validator_req_done_criteria.go)
```

**Aggregated notice** — fork with `upstream` configured pointing at a different repository:

```
⚠  req_done_open_criteria: 22 Done REQ(s) with open criteria exempt as created before cutoff
   2026-10-04 (22 inherited from upstream/main), 0 enforced, 84 Done REQ(s) scanned (cutoff
   declared in internal/validator/validator_req_done_criteria.go)
```

The parenthetical `(K inherited from upstream/<branch>)` is inserted after the cutoff date when:
1. `remote.upstream.url` exists in the local git config, **and**
2. `remote.upstream.url != remote.origin.url` (T1 guard: prevents 251/252 REQs appearing as
   inherited when the repository is its own upstream), **and**
3. At least one of `refs/remotes/upstream/main`, `refs/remotes/upstream/master` resolves locally
   (or `refs/remotes/upstream/HEAD` as last fallback).

If none of the refs resolve: `(upstream tried main, master: ref unresolvable)`.

**K counts only exempt REQs** (pre-cutoff with open criteria). Post-cutoff inherited REQs remain in
`enforced` and are not decomposed (issue #542 scope negative — §5.5 Wave 0 threat model).

**Upstream matching uses basenames** (not full paths). Forks with a different `req_dir` (e.g.
`docs/requisições/` vs `docs/req/`) are correctly handled: the upstream's `req_dir` is read from
`git show <ref>:trackfw.yaml` (fallback `docs/req`), and only basenames are intersected.

**JSON output** (`trackfw validate --json`): the `warnings[].message` field carries the full
parenthetical text. `warnings[].file` remains `""` (no double-quotes in the parenthetical — the
`extractFile` parser in `result.go` requires quoted tokens). No new fields are added to `ValidateResult`.

**Baseline stability** (§5.4 design constraint): `K` is computed from local git refs
(`refs/remotes/upstream/*`), not from committed content. The same commit produces different
parentheticals in CI (no upstream → no parenthetical) and dev (with upstream). `filterBaselineTagged`
uses exact-text matching, so the notice fluctuates between "in baseline" and "net-new" after each
`git fetch upstream`. Exit code remains 0 in both cases. Baselines are effectively per-environment
when `upstream` is configured.

Measured on corpus (2026-10-04): 126 Done REQs with open boxes, all dated before 2026-10-04 →
0 individual warnings, 1 aggregated notice.

Date ruler: `date:` frontmatter first, `REQ-YYYY-MM-DD-` filename prefix as fallback — same
precedence as `req_has_roadmap`. Unreadable date → fail-closed (treated as post-cutoff, charged).
`rules: {req_done_open_criteria: off}` silences all arms including the aggregated notice.

### `--json` stream contract (post-document)

<!-- trackfw-contract: gate=internal/commands/json_exit_test.go partial=cobre validate --json, update --json e update harness --json na classe de falha de I/O em targets não-catálogo (AC1/AC1-bis/AC7); diagnósticos em-run (pathguard refusals, harnessWarnMsg) permanecem no stderr por design (D-1 opção a, Wave 0 §3.10–3.11); erros antes do documento (marshal failure, config error) não são cobertos -->

After the result document has been written to stdout, the process exits with
the numeric code that reflects the result (e.g. 1 for violations or failed
targets). The `root.go` error printer writes nothing to stderr — the outcome
is communicated through the exit code only, not through a message from `root.go`.

In-run diagnostics emitted **while computing the result** (pathguard refusals,
`agent_models` warnings from `update harness`) may still appear on stderr.
They are described in the individual command sections and documented in
`docs/seguranca/2026-10-30-wave0-json-stderr-saida-silenciosa.md` (§1.2).

This contract applies to: `validate --json`, `update --json`,
`update harness --json`.

Errors that occur **before** the document is written (marshal failure, config
parse error) are not covered — they may still print to stderr, because there
is no document to deliver silently.

### `req list` / `req move` — discovery layouts and conditional physical move

<!-- trackfw-contract: gap reason=nenhum gate exercita req list/req move — nem a descoberta por layout (flat/by_agent) nem a discriminação in-place-vs-physical-move são cobertas por gate -->

`req_dir` reuses the roadmap's own `roadmap_namespacing` field — there is no separate `req_namespacing`
key (see ADR-2026-08-04). `req list` and `req move <name> <status>` do **not** implement their own
discovery: they call the single REQ read point described in *REQ layout — union on read, single path on
write* below, which scans the four fixed, non-recursive layouts as a union.

A REQ nested deeper than those four fixed patterns is invisible to both commands.

**`req move` mode is discriminated by where the file currently lives**, not by a flag:

- REQ found directly under `req_dir/` (flat) → **in-place**: only the `status:` frontmatter field (and
  the first `| Status: ... |` marker in the body, if present) is rewritten; the file is not moved and no
  folder is created. `<status>` is written verbatim — it accepts any string, including the free-form
  values (`Open`, `Done`, ...) existing flat REQs already carry. Existing flat REQs are never migrated to
  a state-subfolder layout automatically.
- REQ found under `req_dir/<state>/` or `req_dir/<agent>/<state>/` (a recognized state subfolder) →
  **physical move**: the file is relocated to `req_dir/<state-or-agent>/<new-status>/`, target directory
  created if missing, mirroring `trackfw roadmap move`. In this mode `<status>` **must** be one of the
  six governance state names (`backlog`, `analyzing`, `wip`, `blocked`, `done`, `abandoned`); any other
  value is rejected with `invalid state` — the free-form vocabulary from the flat mode does not apply
  here.
- Any other layout under `req_dir/` (unrecognized) → falls back to the in-place behavior above.

The transition is written to `<req_dir>/.trackfw-log-entries/` (ML-1A: one file per entry) — a directory
separate from `<roadmap_dir>/.trackfw-log-entries/`; `trackfw log` reads only the roadmap log, so REQ
transitions do not appear in `trackfw log` output. The legacy `<req_dir>/.trackfw-log` (if present)
continues to be read by `internal/translog.ReadAll` for backward compatibility.

### REQ layout — union on read, single path on write

<!-- trackfw-contract: gap reason=nenhum gate exercita a descoberta de REQ por layout nem o ciclo new-then-validate; a cobertura hoje é por teste unitário no binário (internal/validator/validator_req_layout_test.go) -->

Governs ADR-2026-09-03. **A REQ has no state dimension** (invariant D1): `backlog`/`analyzing`/`wip`/
`blocked`/`done`/`abandoned` are a *roadmap* concept; a REQ carries `status:` in its frontmatter. The
per-state folders below are tolerated **legacy** trees, never a target for new REQs.

**One single point decides the path, and both sides consume it** (D4). Per runtime there is exactly one
read function and one write function:

| | Go (`internal/validator`) | Node.js (`npm/src/validator`) | Python (`trackfw/validator.py`) |
|---|---|---|---|
| read | `ResolveREQFiles(cfg)` | `resolveReqFiles(cfg)` | `resolve_req_files(cfg)` |
| write | `REQWriteDir(cfg)` | `reqWriteDir(cfg)` | `req_write_dir(cfg)` |

**Who delegates, enumerated — not "everything".** The set is not uniform across runtimes, so it is
stated per runtime; a universal claim here would be false, and asserting coverage a document does not
have is the exact defect this section was written to close.

| Consumer | Go | Node.js | Python |
|---|---|---|---|
| `validate` rules | ✓ | ✓ | ✓ |
| `trackfw context` | ✓ | ✓ | ✓ |
| REQ generator (`req new` / `req list`) | ✓ | ✓ | ✓ |
| `roadmap new` REQ picker | ✓ | ✓ | ✓ |
| `trackfw status` inventory | ✓ | ✓ | **partial** — the REQ-by-status count does not (residual below) |
| `traceid` indexer | ✓ | **no** (residual below) | ✓ |
| `trackfw serve` (`/api/chain`) | **no** (residual below) | **no** | **no** |
| `trackfw sync` | **no** (residual below) | **no** | **no** |

Everything marked **no** or **partial** is enumerated under *Declared residuals*, with the measurement
that shows whether it is a benign superset or a vacuous read.

**Read is a union of the four layouts** (D3) — never an exclusive choice between them:

1. `req_dir/*.md` — flat legacy.
2. `req_dir/<state>/*.md` for each of the six governance states — per-state legacy, no agent segment.
3. `req_dir/<agent>/*.md` — **canonical in `by_agent`**.
4. `req_dir/<agent>/<state>/*.md` — legacy.

Cases 3 and 4 apply **only** when `roadmap_namespacing: by_agent`; outside it there is no agent
namespace and an arbitrary subdirectory must not be read as one. Agents come from the canonical
namespace resolver (`agents:` ∪ first-level subdirectories of `req_dir`).

**Write is single** (D2): `by_agent` → `req_dir/<agent>/` where `<agent>` is the **first non-empty** entry
of `agents:`, or `default` when the list is empty or holds only empty strings; flat → `req_dir/`. *First
non-empty*, not *index 0*: an empty string is not an agent name, it is an absent entry — which is already
how the **read** side treats it (the namespace resolver discards `""`), so the writer/reader pair keeps a
single notion of agent (D4). Measured in the binary, `agents: ["", "zeus"]` → `req_dir/zeus/`;
`agents: [""]` → `req_dir/default/`; `agents: ["zeus"]` → `req_dir/zeus/`. `roadmap new` still tests index
0 and is listed as a residual above. The write
directory is contained in the read union **by construction** — that containment is the contract, and the
unit test that asserts it (`REQ created at the write dir is found by the resolver`) exists in the binary.

**Canonical does not mean exclusive.** Choosing a canonical write layout never rejects the others: no
project's `req_dir` is migrated, and a REQ sitting in `req_dir/*.md` inside a `by_agent` project stays
visible.

**Deduplication is part of the contract, not hygiene.** Because the namespace resolver unions `agents:`
with what is on disk, a real `req_dir/backlog/` directory is also reported as an agent — so case 3 emits
exactly the same paths as case 2. Implementations deduplicate by normalized path; without it every REQ in
a per-state tree would be counted twice and each violation would be emitted twice. Do **not** deduplicate
by filtering state names out of the agent list: an agent legitimately named `done` exists and would
disappear.

🔴 **String deduplication is not enough on a case-insensitive filesystem, and the obvious fix is worse
than the bug.** On APFS/NTFS, `req_dir/Backlog` and `req_dir/backlog` are the *same* directory but
*different* strings: `Backlog` enters the agent list from disk and emits `req_dir/Backlog/*.md`, while the
state loop emits the hardcoded-lowercase `req_dir/backlog/*.md`. Measured on APFS with **one** real file:
`REQs (2)` and 4 violations (pré-v8: in all three CLIs) — green on Linux CI, red on the developer's machine.
**The mechanism is a verbatim-existence filter, not case folding and not inode identity:** a subdirectory
candidate is only enumerated if its name appears **verbatim** in the parent's directory listing. The disk
spelling is the authority — the disk is *measured* instead of the filesystem's case behaviour being
*assumed*. Why the alternatives were rejected:

- **Lowercase folding would trade double counting for suppression.** On a case-*sensitive* filesystem
  `Backlog` and `backlog` are two real, distinct directories; folding collapses them and a real file
  disappears. Suppression is strictly worse than double counting. Verified by execution on a
  case-sensitive APFS volume: two distinguishable files under the two spellings, both still enumerated,
  each violation once (pré-v8: in all three CLIs; in the binary: same behavior).
- **Inode identity was rejected on portability, not taste.** Go has no portable hashable `(dev,ino)` key
  (`syscall.Stat_t` is absent on Windows; `os.SameFile` is pairwise → O(n²)), and an inode that repeats or
  reads as `0` on some Windows/network filesystems collapses distinct files — suppression again. The
  Python primitive in particular has no measured NTFS contract.
- **Verbatim matching also covers the NFC/NFD axis**, which case folding does not: an `agents:` entry in a
  different Unicode form is filtered rather than duplicated.
- **The fallback is a blind join, never an empty list.** If the parent cannot be read, nothing is filtered
  and the previous behaviour (benign double counting) returns. Returning `[]` there would be suppression.
- **Entry *type* is not filtered.** A `<state>` that is a symlink is still enumerated exactly as before;
  closing that door is a separate decision.

**Order is pinned:** the resolved list is sorted by full path. Scan order is agent-major and would not be
stable across runtimes (`fs.readdirSync` guarantees no order).

**Declared residuals.** They are of **two different species, and the distinction is the point**: a
*superset* reads more than the four layouts (never vacuous, benign) while a *vacuous* read returns **zero
REQs in the canonical layout** — it silently sees nothing. Both are listed; the species is named for each.

- 🔴 **`serve` (`/api/chain`) does not go through the resolver — and is VACUOUS in the
  canonical layout.** The Go binary (`internal/serve/api_chain.go:81`, `filepath.WalkDir`) is a
  recursive **superset**. Measured on the canonical `by_agent` fixture
  (`docs/req/apolo/REQ-2026-09-03-fixture.md`), `GET /api/chain`, nodes of `type: "req"`:

  ```
  go -> 1 node
  ```

  So in a `by_agent` project the board's `ADR → REQ → ROADMAP` chain view shows **zero** REQs in the
  binary (pre-existing, not a regression of the layout union — `serve` was untouched, and the branch
  it does take never matched the old write layout either). Tracked as its own REQ.
  (Pré-v8: `api_chain.js` and `api_chain.py` branched `flat` vs `req_dir/<agent>/<state>/` and
  produced zero nodes on the canonical fixture; Go already returned 1 node.)
- 🔴 **`status` inventory counts REQs outside the single point — VACUOUS in `by_agent`.**
  This was a Python-only pre-v8 issue. The binary (`internal/validator/validator.go:877`,
  `inventoryBlock`) delegates to the resolver. Tracked as its own REQ.
- **`traceid` in the Node.js CLI (pré-v8) did not go through the resolver — SUPERSET, never vacuous.**
  `npm/src/validator/traceid.js` indexed REQs with a **recursive** walk of `req_dir`, making it a
  strict *superset* of the four layouts. It indexed REQs nested deeper than the four patterns
  (`req_dir/a/b/c/REQ.md`). In v8 the Go binary's unified resolver is the sole source.
  Measured: with the canonical case removed from all three resolvers, Go and Python drop to 5 rules
  seeing no REQ artifact while Node drops to 4 — the difference *is* this residual. Converging it
  **narrows** Node to the contract and requires the existing traceid tests to declare
  `roadmap_namespacing`, which is why it is declared here instead of done in passing.
- **`trackfw sync` hardcodes `docs/req`** in the binary and ignores `req_dir` entirely — a defect
  of its own, unrelated to the layout union.
- **`roadmap new` picks the first `agents:` entry without filtering empty strings** in the binary
  (`internal/generators/roadmap.go:108`), so `agents: ["", "zeus"]` sends a **roadmap** to a degenerate
  path while `req new` now correctly resolves `zeus` (see *Write is single* below). Pre-existing on `main`
  and a shared-guard change — its own REQ.
- **`req move` still relocates REQs into `req_dir/<agent>/<state>/`**, which contradicts invariant D1.
  Read tolerates it; changing the move is explicitly out of this decision's scope.

**Consequence for `flat` projects, not just `by_agent`.** Layout 2 is scanned unconditionally, so a
`flat` project holding a legacy `req_dir/<state>/` tree also stops being invisible: REQs there were
never read by the rules before and their violations now surface. Nothing is moved — they were always
reachable by `req list`, only the validator ignored them.

**Why this is a contract and not an implementation note.** The writer wrote flat, the reader looked in
`<agent>/<state>/`, and the field used `<agent>/` — none of them agreed (pré-v8: across all three CLIs), so in every
`by_agent` project the rules that consume REQ passed **without reading anything**: same REQ, same broken
reference, `flat` → 2 violations, `by_agent` → 0 (issue #216). Measurable form of the fix: in a `by_agent`
project, the number of rules seeing zero REQs must be **zero** — `ref_targets_exist`, `req_has_adr`,
`req_has_roadmap`, `blocked_by_draft_adr`, `adr_accepted_when_req_done` and the `traceid_*` family. A rule
that receives a *directory* instead of the resolved list (as `traceid` did) stays vacuous even after the
resolver is fixed.

### `ref_targets_exist` — escopo de estados (ML-1B, REQ-2026-09-28)

<!-- trackfw-contract: gate=internal/validator/validator_test.go partial=os testes de ML-1B (TestRefTargetsExist_BacklogScanned, TestRefTargetsExist_AnalyzingScanned) cobrem backlog e analyzing; nenhum gate de shell exercita done/abandoned para confirmar ausência de violação nessas pastas -->

`ref_targets_exist` varre os roadmaps nos estados **`wip`**, **`blocked`**, **`backlog`** e
**`analyzing`** em busca de referências quebradas (campo `REQ:`). Os estados **`done`** e
**`abandoned`** estão **declarados fora do escopo**, por razão medida:

Medição realizada em 2026-09-28 nos 206 roadmaps de `done`/`abandoned` deste repositório:

| categoria | n |
|---|---|
| caminho literal resolve | 149 |
| resolveria por basename (viraria *stale* na ML-1A) | 20 |
| não existe em lugar nenhum | **14** |
| sem campo `req:` | 23 |

As **14** entradas `NOWHERE` são referências legadas pré-padronização de caminho — 3 com
`req: "~"` (valor inválido) e 11 sem prefixo de diretório (ex.: `REQ-2026-07-29-barrier-aceita-wave-com-sufixo-bis`
em vez de `docs/req/REQ-2026-07-29-...`), de antes de `req_dir` ser obrigatório. Nenhum
operador corrige um roadmap `done` para atualizar um campo legado; emiti-los seria ruído
permanente no CI que dilui o sinal das violações reais.

`backlog` e `analyzing` foram adicionados na ML-1B porque é nesses estados que o defeito do
#452 se manifesta (trabalho futuro com referência ainda apontando para o caminho pré-move).

## JSON Schema artifacts

<!-- trackfw-contract: gap reason=nenhum gate verifica os 3 arquivos docs/schema/*.json publicados por init no binário Go; check-artifact-parity.sh (removido na v8.0.0) tinha uma lista fixa de KINDS que não incluía os schemas — antes da v8 a mesma lacuna abrangia os 3 runtimes -->

`trackfw init` publishes `docs/schema/adr.schema.json`,
`docs/schema/req.schema.json`, and `docs/schema/roadmap.schema.json` as
helper artifacts for external agents and automation. They describe
the expected frontmatter object after a caller has extracted it from Markdown.

`trackfw validate` does not load or execute those JSON Schemas automatically.
It remains governed by the internal validation rules documented in this contract,
including frontmatter presence, folder/status coherence, reference integrity, and
traceability checks.

## Validator `stale_wip` and inspection errors

<!-- trackfw-contract: gap reason=o contrato de stale_wip (fonte .trackfw-log, fallback mtime, thresholds, severidade) e os diagnósticos de inspeção (ENOTDIR, arquivo ilegível) não têm gate de shell externo; cobertura hoje é por suíte de testes interna do binário -->

The binary `stale_wip` contract:

- A roadmap's WIP age is measured from its latest transition into `wip/` in the
  transition log, read via the unified reader (`internal/translog.ReadAll`), which
  combines `<roadmap_dir>/.trackfw-log` (legacy, if present) and all `.entry` files
  in `<roadmap_dir>/.trackfw-log-entries/` (ML-1A).
- Valid WIP-entry transitions include any log line for the current roadmap whose
  destination state is `wip`, such as `backlog → wip`, `analyzing → wip`, or
  `blocked → wip`.
- In `roadmap_namespacing: by_agent`, the roadmap identity includes the agent
  prefix exactly as written in the log, for example
  `zeus/ROADMAP-YYYY-MM-DD-<slug>.md`.
- If neither `.trackfw-log` nor `.trackfw-log-entries/` exists, or if the current
  roadmap has no parseable entry into `wip`, the backward-compatible fallback is
  the file `mtime`.
- Git commit time is not part of the WIP age contract. It describes file edit
  history, not time spent in the WIP state.
- The default stale threshold remains 7 days and the default rule severity
  remains `warning` unless `rules.stale_wip` overrides it.
- Projects may override the threshold with `stale_wip_days` in `trackfw.yaml`.
  Values less than or equal to zero are ignored and fall back to the default.

```yaml
stale_wip_days: 14
rules:
  stale_wip: warning
```

Inspection failures must not degrade silently:

| Condition | Contract |
|---|---|
| Missing optional state directory such as `wip/`, `blocked/`, or `done/` | No finding; missing state directories are treated as empty states. |
| Permission denied, `ENOTDIR`, or walk/list failure for an existing configured directory | Emit a diagnostic for the owning rule, including the path and cause. Severity follows that rule's configured severity. |
| Expected file exists but cannot be `stat`ed or read | Emit a diagnostic for the owning rule and continue inspecting the remaining files. |
| Invalid support file or invalid transition-log line | Emit a diagnostic and use the documented fallback for the affected artifact when available. |

The implemented coverage tests the unified reader (`translog.ReadAll`) as source
of truth — reading from `.trackfw-log-entries/` entries (ML-1A) and the legacy
`.trackfw-log` (backward compatibility) — as well as configurable boundary behavior,
`mtime` fallback, and `ENOTDIR`/walk-error diagnostics for `wip/`.

## AI integration lifecycle

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

The binary exposes the public lifecycle:

```bash
trackfw agents list|install|uninstall|update
trackfw skills list|install|uninstall|update
```

The common flags are `--targets`, `--items`, `--scope`, `--surface`, `--json`,
and, for mutations that may replace or remove content, `--force`. Mutations
without `--targets` open a TTY selector; in non-interactive execution the flag
is required. Supported targets are Claude Code, Codex, Gemini CLI, Antigravity,
Cursor, GitHub Copilot, Windsurf, Amazon Q, OpenCode, and Kiro.

### OpenCode agent representation (`opencode-agent`)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

OpenCode (opencode.ai) is the tenth catalog target
(`REQ-2026-08-04-compatibilidade-com-opencode-opencode-ai-para-uso-de-modelos-open-source`).
Skills need no special handling — the OpenCode `SKILL.md` schema (`name`/`description`, optional
`license`/`compatibility`/`metadata`) is already identical to the shared `skill` representation.
Agents, however, use a dedicated `Render()` case, `"opencode-agent"`, that **reconstructs the
frontmatter from scratch** instead of reusing the default `subagent` case — the same pattern
already used for Antigravity's `agent-directory`. Confirmed experimentally against the real
OpenCode binary (1.18.13):

- **Frontmatter is rebuilt, not reused, because the source frontmatter hard-fails OpenCode's
  loader.** The canonical asset frontmatter carries `tools:` as a flat list of tool names
  (`tools: Agent, Read, Edit, Write, Bash, ...`). In OpenCode's agent schema `tools:` is a
  **reserved key** expecting a per-tool override object (e.g. `tools: { bash: false }`), not a
  list/string. Feeding the list verbatim does not just skip that one field — it makes OpenCode
  **refuse to load the entire project configuration** (`Configuration is invalid at
  .../agents/<file>.md`), reproduced against opencode 1.18.13. Reusing the existing `subagent`
  render path would therefore break every OpenCode project that installs a trackfw agent, not
  degrade gracefully.
- **`mode: subagent` is always fixed.** Without an explicit `mode:`, OpenCode defaults an agent to
  `mode: "all"` — selectable both as a subagent and as the primary/interactive persona in chat.
  trackfw agents must never be selectable as the primary persona (parity with their behavior in
  Claude Code, Cursor, and Gemini CLI), so `mode: subagent` is emitted unconditionally; it is never
  derived from the source asset.
- **`model:`, `tools:`, and `memory:` are omitted deliberately**, not mapped:
  - `tools:` — omitted because of the hard-fail above; there is no safe list-based value to emit.
  - `model:` — OpenCode expects `provider/model-id` (e.g. `anthropic/claude-sonnet-4-5`), while the
    catalog's `model:` field carries Claude Code aliases (`opus`, `sonnet`). Passing an alias
    through unmapped is accepted at load time but resolves to an invalid reference
    (`{"providerID": "opus", "modelID": ""}`) that fails at request time — a silent, worse
    fallback than omitting the field. Omitting `model:` lets OpenCode fall back to the model the
    user already configured (globally or per-agent) in `opencode.json`, which also matches this
    REQ's business motivation: routing trackfw agents to whatever open-source/local model
    (Ollama, LM Studio) the user already runs, instead of pinning every agent to Anthropic.
  - `memory:` — not part of OpenCode's schema; unknown non-reserved keys are silently absorbed
    into `options` rather than rejected, but it carries no meaning there, so it is left out.
  - Verified against the real `GET /agent` endpoint of a running `opencode serve`: the resolved
    JSON for an installed trackfw agent has `mode: "subagent"` and no `model` key at all (not
    `null` — absent), confirming the omission is honored end to end, not just at template level.

This representation is implemented in `internal/integrations/render.go` and covered
by `TestRenderOpenCodeAgent`. (Pré-v8: also present in `npm/src/integrations/render.js` and
`pypi/trackfw/integrations/renderers.py`.)

The "Declared harness targets — pinned list" table further down this document already lists
`opencode` between `amazonq` and `kiro` (added in Wave 3 of the same REQ, alongside the
`harnessCatalogTargetOrder` / `_CATALOG_TARGET_ORDER` fix) — that entry is not duplicated here;
this section only documents the agent-representation decision that entry depends on.

Lifecycle state is one of `not-installed`, `current`, `outdated`, `modified`, or `analyzing`
(a transient state set while the manager reads and hashes an artifact — not user-visible in
normal operation but testable; present in `scaffold.go`, `claudemd.go`, `codex.go`,
`api_board.go` and the validator).
Ownership and SHA-256 are stored per project or global scope. Update and
uninstall preserve modified files unless `--force` is explicit; uninstall never
removes an unmanaged file or a shared artifact that still has another claim.
Legacy surfaces are inspected by `list` and selected explicitly for mutations,
for example `--surface antigravity=legacy-cli`. Known legacy templates can be
adopted safely; unknown content is never adopted by `update`, even with force.

The catalog ships **12 agents** (architect, backend, code-quality, data, dba, frontend, iac,
infra, qa, security, tooling, ux) and **17 skills** (5 process: governance, implement, plan,
release, review; 12 technical: backend-skill, code-quality-skill, data-skill, dba-skill,
frontend-skill, iac-skill, infra-skill, qa-skill, security-skill, tooling-skill, ux-skill, and
vault-skill once added).

**Why technical skills carry a `-skill` suffix:** `internal/integrations/catalog.go` validates
that `id` is unique *across* agents and skills in a single namespace. Because agent ids like
`backend` already exist, a skill with the same id would collide. The `-skill` suffix
(e.g. `backend-skill`) is the chosen disambiguation strategy — do not "fix" it without
understanding this constraint; removing the suffix without renaming or removing the matching
agent would cause a catalog load error at startup.

The standalone `gemini`, `cursor`, `copilot`, `windsurf`, and `amazonq` names
exist only in the Go distribution for historical compatibility. They are not
part of the public contract; use `agents` and `skills` in new automation.

## Install scope (`--scope`)

<!-- trackfw-contract: gap reason=nenhum gate exercita a tabela de resolução de --scope sem flag/sem TTY (D5/D6/D8: default global em install/update, erro obrigatório em uninstall) no binário Go; os gates de integração existentes sempre passam --scope explícito — antes da v8 a lacuna abrangia os 3 runtimes -->

`agents|skills install|update|uninstall`, and `trackfw init`'s AI-tools step,
share one scope-resolution contract
(ADR-2026-07-25-escopo-de-instalacao-selecionavel-para-agents-e-skills):

| Situation | Resolved scope | Notes |
|---|---|---|
| `--scope project` / `--scope global` passed | exactly that value | Detected by *flag-set*, never by comparing the resolved value against `"project"` — `cmd.Flags().Changed("scope")` (Go), `options.scope !== undefined` (Node), `args.scope is not None` (Python). Never prompts. |
| No `--scope`, no TTY, operation is `install` or `update` | `global` (`~/.claude/...`) | Breaking change vs. the pre-ADR default of `project`. |
| No `--scope`, no TTY, operation is `uninstall` | **error** | `"uninstall requires --scope in non-interactive mode"` (D8) — see below. |
| No `--scope`, TTY | interactive select, **`global` pre-selected** | Same wording/options in the binary; fires even when `--targets` was already supplied — it is a gate independent of target/item selection. |
| `list` (any TTY state) | `global` if no `--scope` | Read-only command: never prompts (D6), but keeps the same default so it reports the destinations `install` actually wrote to. |

**D8 — `uninstall` does not inherit the `global` default in non-interactive
mode.** Defaulting a destructive operation to a location the caller never
chose would let a CI script that today cleans up `.claude/agents/` in the
repo start deleting files from the user's home directory instead. In TTY,
`uninstall` prompts exactly like `install`/`update` — the user sees the choice
before anything is destroyed.

**Destination transparency (D5):** before writing anything, in every mutating
command and in `init`'s AI-tools step, the binary prints the resolved
destination paths (skipped only for `--json`, which is the deterministic
channel scripts consume instead).

### Global scope does not write project rules or hooks (ADR-2026-11-21)

<!-- trackfw-contract: gate=internal/commands/integrations_scope_project_writes_test.go -->

`agents install` and `skills install` write auxiliary rules files
(`CLAUDE.md`, `AGENTS.md`, `.windsurfrules`, etc.) and guard-hook files
(`.claude/settings.json`, `.codex/hooks.json`, `.windsurf/hooks.json`, etc.)
only when **`--scope project`** is resolved.

**D1 — Global scope writes nothing under `manager.ProjectRoot`.**
Running `agents install --scope global` (or without `--scope` in non-TTY,
which resolves to `global`) only installs catalog artifacts into the user's
home directory. Rules and hook files under the project root are not written.
This is true for both `agents install` and `skills install` (the guard is
based on `opts.scope`, not on the command kind).

**D2 — After a global install, one hint line is printed to stderr.**
The hint names the two remedies (`trackfw <kind> install --scope project` and
`trackfw update`) without citing the cwd path. With `--json`, the hint goes
to stderr so stdout remains valid JSON.

**D3 — `--scope project` is unchanged.** Rules, guard hooks, and the D8
Antigravity warning are written exactly as before.

**D4 — The D8 Antigravity warning follows the scope.** The warning asserts
that Antigravity was just installed *in the project*; with global scope that
claim is false, so it only fires for `--scope project`.

**`--json` choice:** the D2 hint is always sent to `cmd.ErrOrStderr()`.
With `--json`, stdout carries the machine-readable lifecycle payload unchanged.

**Contract wiring:** `integrations_flags.go`, function
`executeIntegrationMutation`, block at the
`if operation == "install" && opts.scope == "project"` gate. The guard is
evaluated after the `resolveScope()` call so it reads the fully-resolved
scope, not the unset default `""` (threat model T1/T2 avoidance).

### Internal codex-sync paths fixed to `scope: "project"`

<!-- trackfw-contract: gap reason=nenhum gate verifica que a escrita do Codex (install e o re-sync de update) cai em scope=project no binário Go; a seção mesma nota que não é alcançável pela flag pública --scope, então precisaria de fixture dedicada que hoje não existe — antes da v8 a lacuna abrangia os 3 runtimes -->

Two call sites bypass the scope gate entirely and hardcode `project`, in all
the binary:

- The Codex generator itself — `internal/generators/codex.go:InstallCodex`,
  `npm/src/generators/codex.js:installCodex`,
  `pypi/trackfw/generators/codex.py:install_codex` — writes `AGENTS.md`,
  `.codex/agents/`, and `.codex/config.toml` directly into the repository. It
  never goes through the shared plan/scope machinery in Go or Python
  (Node's `installCodex` happens to reuse `execute()` internally, but always
  with `scope: 'project'` fixed); the `.codex/` directory is inherently
  repo-scoped by Codex's own design, not a user choice.
- `trackfw update`'s "re-sync detected Codex integration" step —
  `internal/generators/update.go:updateDetectedCodexIntegrations`,
  `npm/src/commands/update.js` (the `AGENTS.md`/`.codex` branch), and
  `pypi/trackfw/commands/update.py` — re-applies whatever Codex agent/skill
  artifacts are already installed in the current project. The binary
  fix this to `scope: "project"` for the same reason: it operates on files
  that already live in the repo, not a fresh install a user is choosing a
  destination for.

Neither is a parity gap: the binary handles both consistently, and neither is reachable
through the public `--scope` flag.

## `update` refusing unmanaged content — message names the remedy (item 8, ML-2C)

<!-- trackfw-contract: gap reason=a própria seção se autodeclara "Parity gap, not yet closed by a gate" — a paridade da mensagem foi verificada lendo o código-fonte; antes da v8 o texto descrevia verificação nos 3 runtimes; desde a v8 existe só o binário Go, e a lacuna continua: nenhum gate roda o binário e diffa stdout/stderr contra um valor esperado -->

> ROADMAP-2026-08-16-higiene-sete-debitos-acumulados-da-entrega-de-plugins-e-da-release-7-0-0.md

**Behavior is unchanged and intentional, not a bug.** `update`'s preflight refuses to touch bytes
trackfw did not write, deliberately **ignoring `--force`** — overwriting a file the user created
or hand-edited outside of trackfw would be destructive. This applies even when the destination
path matches a claimed artifact but the on-disk bytes match no known trackfw template. Only
`install --force` may adopt/overwrite unmanaged content; `update --force` never does, by design.

The defect fixed here was diagnosability, not the refusal itself: the error named no remedy, and
`--force`'s own `--help` text promised "replace or remove modified managed artifacts" — leading a
user straight into trying the operation that had just failed.

**Message:**

```
unmanaged artifact "<destination>" does not match a trackfw template — trackfw did not write these bytes.
Adopt it with: trackfw <kind> install --force --items <item> --targets <target> --scope <scope>
```

`<kind>`, `<item>`, `<target>`, `<scope>` are filled in from the plan's own `Claim` for that
artifact — never a generic placeholder. Canonical source:
`internal/integrations/manager.go:unmanagedArtifactError` (Go); mirrored in
`npm/src/integrations/manager.js:189` and `pypi/trackfw/integrations/manager.py:305-310`.

**`--force` help text**, corrected to stop over-promising what `update --force` does:

```
Replace a modified managed artifact; never adopts unmanaged bytes — use 'install --force' for that
```

**Non-regression:** `update --force` still refuses unmanaged bytes — never silently adopts them.
Covered per-stack by `TestManagerUpdateForceNeverAdoptsUnknownUnmanagedContent` (Go), `"install
force replaces unknown unmanaged content while update force never does"` (Node.js), and
`test_update_force_never_claims_unknown_unmanaged_file` (Python), plus an end-to-end scenario in
`check-gates-falsify.sh` that runs the real repro and asserts `exit != 0`.

**Root cause investigated, fix deferred.** The artifacts end up unmanaged-on-disk because
`Manager.mutate()` writes every batch's bytes to disk **before** persisting the manifest — an
interruption between the two loops leaves correctly-written files with no manifest entry. This is
a pattern, not an isolated incident. Fixing it needs detection (a `validate`/`doctor` rule) and/or
reordering persistence — out of scope for this ML; see
`vault/notes/integrations-manifest-write-precedes-persist-janela-de-registro-parcial-2026-08-16.md`.

**Coverage gap, not yet closed by a gate.** The byte-identity claim above was verified by reading
the source, **not** by a gate that runs the binary and diffs
their real stdout/stderr for this message. (Pré-v8: the three per-stack tests asserted the
message within each runtime but not equality across runtimes. Since v8, there is only one binary.)

A related divergence found during the same investigation but **not** fixed here: the
error-wrapper prefix in `internal/integrations` (pré-v8: Go used `Error:`, Python used
`trackfw agents update:`, and Node.js printed the raw source line of the `throw` — a
stack-trace leak on an expected error path). The `ship` stream/prefix divergence was fixed
by this roadmap; this one remains open for a future ML.

## Non-interactive `--targets` error message (pre-existing, not part of the

<!-- trackfw-contract: gap reason=pré-v8: as duas strings divergentes (Go/Node vs Python) eram pinadas literalmente e testadas cada uma dentro do próprio runtime sem gate cross-CLI; na v8 existe apenas o binário Go -->
install-scope contract)

`install|update|uninstall` without `--targets` and without a TTY fail with:

`"{operation} requires --targets in non-interactive mode"`

Asserted by `internal/commands/agents_skills_test.go`.
(Pré-v8: the message diverged between Go/Node and Python — Python used
`"--targets is required for non-interactive {action}"`. Left as-is by ML-2A.)
Tracked here so a future REQ can pick it up deliberately.

## Non-zero exit codes for integration lifecycle errors

<!-- trackfw-contract: gap reason=pré-v8: a divergência de exit code (1 em Go/Node, 2 em Python) era documentada como aceita e pré-existente; na v8 existe apenas o binário Go que usa exit 1 -->

The binary exits `1` on integration errors (invalid `--scope`, missing `--targets`,
`uninstall` without `--scope`, etc.).
(Pré-v8: Python's `agents`/`skills` handler caught `IntegrationError | OSError | ValueError`
and exited `2` — a pre-existing Python-CLI convention.)

## Agent identity

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Agent identity is a stable binary contract. The binary reads the configuration
file and produces consistent artifact bytes for the same input.

### Shared configuration

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

```
~/.trackfw/identity.json
```

```json
{
  "schema_version": 1,
  "user_nickname": "Kleber",
  "agents": {
    "architect": { "display_name": "Zeus", "slug": "zeus" }
  }
}
```

The file is global — it is **not** mirrored per scope. Identity is a user
preference, not project state, so the same file applies to both `global` and
`project` scopes and to every repository on the machine. `schema_version` must
be `1`; any other value is an error. A missing file, an
empty `agents` map, or a missing entry for a given agent `id` produces the
current default output **byte for byte** — the feature is opt-in and cannot
regress an existing installation.

Identity is materialized at install time by the render pipeline and written
into the artifact. The agent never reads the configuration at runtime.

The canonical agent `id` (`architect`, `backend`, …) and the installation path
(`trackfw-{{id}}`) are unaffected by identity. Only the `name` and
`description` frontmatter fields and the first line of the body change. The
`name` always carries the fixed `-tf` suffix (`zeus` → `zeus-tf`), which
prevents silent shadowing of a personal agent that happens to use the same
name.

### Slug contract

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

1. **Preset slugs are hardcoded.** Every themed preset ships an explicit
   `display_name`/`slug` pair. Slugs are never derived at runtime, so Unicode
   normalization differences cannot affect them (`Ártemis` → `artemis` is a
   table entry, not a computation).
2. **Dynamic slugification is used only in `custom` mode**, where the user
   types the ten names freely. The algorithm: NFD decomposition + diacritic
   removal (ASCII-fold), lowercase,
   `[ _]` → `-`, discard of every character outside `[a-z0-9-]`, collapse of
   repeated `-`, trim of leading and trailing `-`.
3. **Invalid input is rejected with an error, never silently corrected.** A
   value that normalizes to the empty string, or that exceeds 40 characters,
   fails. Two agents resolving to the same slug also fail.

### Shared test fixture

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

The slug vectors live in `internal/identity/testdata/slug_vectors.json`.
It covers accents, uppercase, spaces, repeated separators, emoji, the empty
string, and the over-length case.
(Pré-v8: the fixture was replicated byte-identically across three packages —
Go, Node.js, and Python — and adding a vector in one runtime without propagating
it was a contract break.)

### Parity gate

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh -->

`scripts/check-identity-parity.sh` (removed in v8.0.0) was the cross-CLI gate for this contract. It
verified that the three `slug_vectors.json` copies are byte-identical and that
the binary renders the same artifact for the same `identity.json`.
Target/surface coverage is derived from the canonical integration catalog
(`internal/integrations/assets/catalog.json`): every surface whose `agents`
support level is not `unsupported` is exercised, using the default target name
for the default surface and `target=surface` for additional surfaces. This means
a new agent-capable catalog surface enters the gate without editing a manual
target list.
In v8.0.0 (uma implementação em Go, três canais), coberto por
`internal/identity/slug_test.go` e `internal/commands/identity_wiring_test.go`.

`scripts/check-gates-falsify.sh` incluía o cenário P4
`identity-parity/catalog-target-missing`, que mutava uma cópia temporária do
catálogo e exigia que `check-identity-parity.sh` reprovasse — cenário removido
junto com o gate na v8.0.0.

### The wizard's UX is also part of the contract

<!-- trackfw-contract: gap reason=a própria seção declara que a UX do wizard não tem gate automatizado e depende só de revisão manual -->

Identity is not only configured by `init` — `trackfw agents install` offers
the same interactive wizard, and the two entry points must feel identical.
Specifically:

- **Order of steps** — targets → agents → surface → preset or custom → names
  (custom only) → nickname → confirmation → install. Verified directly in
  `runIdentityWizard` (`internal/commands/identity_wizard.go`): the nickname prompt
  runs after the preset/custom-names step and before validation and confirmation.
- **Trigger rule** — the wizard appears in `agents install` only when
  `kind == agents` **and** stdin is a TTY **and** (`identity.json` is absent
  **or** `--identity` was passed). `skills install` never triggers it, and a
  non-interactive run never blocks on a prompt.
- **Confirmation screen content** — before any write, the ten
  `specialty → name` pairs plus the nickname, for preset and custom alike;
  declining returns to preset selection without persisting anything.
- **Custom-mode labels** — each field shows `Item.Name` + `Item.Description`
  from the catalog (e.g. `Architect — Architecture, ADRs and governed
  coordination`), never the raw `id`.

This UX contract has **no automated gate** yet — `check-identity-parity.sh`
(removed in v8.0.0) validated the generated artifacts, not the wizard's interactive
flow. Parity here is maintained by review: a change to the wizard's steps,
labels, trigger rule, or confirmation layout must be verified against both entry
points in the same change.

## `trackfw ship`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw ship` runs a seven-step governed delivery sequence:

```
1. Validates branch name — must match feat|fix|refactor|chore|docs/<slug>
2. Validates governance — REQ + roadmap in wip/, blocked/, or done/ (if moved by this branch) must
   exist for feat/fix/refactor branches (hard gate: not affected by lenient mode or per-rule severity;
   unresolvable base → degraded with `Governance: degraded: <warning>`, execution continues);
   chore/docs branches skip this check entirely, mirroring `trackfw commit`
3. Detects pending squash-merges in other branches (advisory only)
4. Reviews what is staged (git status --short + git diff --cached --stat)
5. Commits with Conventional Commits format (-m is required)
6. Pushes to origin (adds -u if no upstream is configured yet)
7. Opens PR/MR via the resolved forge CLI, or prints a browser fallback URL if the CLI is absent
```

### Flags

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

| Flag | Type | Description |
|---|---|---|
| `-m` / `--message` | string | Commit message (Conventional Commits format required) |
| `--dry-run` | bool | Print what would be done without executing write commands; in step 7, also reports forge CLI availability and prints the fallback URL when CLI is absent |
| `--no-pr` | bool | Skip PR/MR creation after push (steps 1–6 still run) |
| `--forge` | string | Override forge detection (`github`, `gitlab`, `bitbucket`, `azure`) |

### Forge resolution and `forge:` field

<!-- trackfw-contract: gap reason=nenhum gate testa a precedência de resolução do forge (flag > trackfw.yaml > remote URL > CI file > manual) nem a mensagem impressa com a origem resolvida -->

The resolved forge is printed before step 7:

```
Forge:     github (source: flag)
```

Precedence (highest to lowest):

1. `--forge` flag (source: `flag`)
2. `forge:` key in `trackfw.yaml` (source: `config`)
3. Remote URL pattern (source: `remote`) — `github.com`, `gitlab.com`, `bitbucket.org`, `dev.azure.com`
4. CI file detection (source: `ci`) — `.gitlab-ci.yml` → gitlab; `.github/workflows/` → github
5. Manual (source: `none`) — no forge detected; prints `Open your Pull Request manually at: <remote-url>`

`trackfw discover` and `trackfw init --forge` both write `forge: <value>` to `trackfw.yaml`, enabling
source `config` on subsequent `ship` calls.

### Adapter table

<!-- trackfw-contract: gap reason=nenhum gate testa os padrões de URL de fallback ou o CLI/substantivo por forge (gh/glab/az/bitbucket) da tabela de adaptadores -->

| Forge | CLI | Noun | Fallback URL pattern |
|---|---|---|---|
| `github` | `gh` | Pull Request | `{base}/compare/{branch}?expand=1` |
| `gitlab` | `glab` | Merge Request | `{base}/-/merge_requests/new?merge_request[source_branch]={branch}` |
| `bitbucket` | _(none)_ | Pull Request | `{base}/pull-requests/new?source={branch}` |
| `azure` | `az` | Pull Request | `{base}/pullrequestcreate?sourceRef={branch}` |

`{base}` is the HTTPS URL derived from `git remote get-url origin`, normalised from any
SSH/git@ format. Self-hosted instances are supported: the base URL is extracted from the
remote URL regardless of the host.

### Graceful degradation

<!-- trackfw-contract: gap reason=nenhum gate testa o passo 7 com o CLI de forge ausente (fallback de URL impresso, exit 0) nem o texto de --dry-run correspondente no binário Go; check-ship-parity.sh (removido na v8.0.0) desabilitava comandos externos mas rodava majoritariamente com --no-pr, sem chegar ao passo 7 — antes da v8 a lacuna abrangia os 3 runtimes -->

When the forge CLI is not available in `$PATH` (or `TRACKFW_DISABLE_EXTERNAL_COMMANDS=1`
is set), step 7 prints the fallback browser URL and exits 0 — it does not fail the
delivery sequence. This behaviour is implemented once in the Go binary.

`--dry-run` queries CLI availability at step 7 and prints the same fallback URL when the
CLI is absent, making graceful degradation verifiable without executing a real push:

```
# CLI present
[dry-run] would open Pull Request via github CLI

# CLI absent
[dry-run] Pull Request CLI (gh) not available — would open in browser:
  https://github.com/org/repo/compare/feat/my-feature?expand=1
```

This is the text emitted by the binary.

### Behavioural divergence from `trackfw validate`

<!-- trackfw-contract: gap reason=nenhum gate fixa governance_mode: lenient em trackfw.yaml e confirma que ship ainda aborta — a diferença central desta seção (ship ignora lenient mode; validate não) nunca é exercitada; check-ship-parity.sh (removido na v8.0.0) só provava o bloqueio com config default -->

`trackfw validate` respects `governance_mode: lenient` (configured in `trackfw.yaml`)
and per-rule severity overrides — in lenient mode, governance violations become warnings
and exit code is 0.

`trackfw ship` does **not** respect lenient mode or per-rule severity, for `feat`/`fix`/`refactor`
branches. The governance check in step 2 (`CheckShipGovernance`) is always a hard gate for those
three types: a branch without a linked REQ and a roadmap in `wip/` or `done/` **always** aborts
ship with exit code 1, regardless of `governance_mode` or `rules:` configuration. `chore`/`docs`
branches skip step 2 entirely, by branch type — see "Two independent exemption axes" under
`trackfw branch new` below for how this differs from the staged-content doc-only exemption.

**Why:** `ship` is a delivery gate, not an audit tool. Lenient mode exists for teams
still ramping up governance — it does not mean "ship without governance artifacts".

**Impact on users:** a team running `governance_mode: lenient` may see `trackfw validate`
pass (exit 0) but `trackfw ship` abort. This is intentional. The error message from step
2 explicitly mentions lenient mode to prevent confusion.

### Step 2 governance check — shared implementation, byte-identical output (ML-1B)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> ROADMAP-2026-08-16-higiene-sete-debitos-acumulados-da-entrega-de-plugins-e-da-release-7-0-0.md

`ship`'s step 2 (`CheckShipGovernance`) does not contain its own copy of the
`branch_has_wip_roadmap` matching logic. It delegates to the exact same validator functions
`trackfw validate` and `trackfw branch new` already use — `validator.validateBranchHasWIPRoadmap`
/ `validator.validateWIPHasREQ`. (Pré-v8: Node.js and Python reimplemented the rule from scratch,
with their own wording and without ever scanning `done/` — a branch with a matching roadmap only in
`done/` would pass in Go and incorrectly fail in Node.js/Python.)

**Error stream and prefix.** The message is emitted on **stderr**, prefixed with `Error: `.
`internal/commands/root.go`'s `Execute()` wrapper prints `Error: <msg>` to stderr for any `RunE`
that does not opt out via `cmd.SilenceErrors` (unlike `branch.go`/`commit.go`, which deliberately
silence it to print without the prefix), and `ship.go` never sets `SilenceErrors`.

Coberto por `scripts/check-ship-parity.sh` (removed in v8.0.0; cenários
`feat-still-gated-non-regression` e `invalid-branch-vocabulary`). Em v8.0.0 (uma
implementação em Go), coberto por `internal/commands/ship_test.go`.

### Usage silencing

<!-- trackfw-contract: gate=scripts/check-usage-silencing.sh -->

Runtime errors (branch pattern, governance gate, nothing staged, missing `-m`, artifact
not found) never print the usage block; parse-time errors (unknown flag, wrong argument
count) always do.

The rule holds for every command from one site: the root command's `PersistentPreRunE`
sets `SilenceUsage = true`. Cobra runs `ParseFlags` and `ValidateArgs` *before* the
`Persistent*` hooks and `RunE` *after*, so by the time the hook runs the command line has
already been accepted — anything that fails from there on is execution, not usage. A
command that wants the usage block for an error of its own can set `SilenceUsage = false`
inside its own `RunE`, which runs later.

Before that, each handler set the flag for itself, and coverage was partial: `validate`
silenced usage only in its `--json` branch, and `discover --bootstrap-log` printed the
usage block while refusing a write.

### `ship --force-with-lease` — governed force-push (ML-1B)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> ROADMAP-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md,
> ADR-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md

`--force-with-lease` pushes with `git push --force-with-lease` instead of a plain push — for the
post-rebase case, where a plain push is rejected as non-fast-forward. Raw `--force` is **never**
exposed as a flag. (Pré-v8: Python additionally set `allow_abbrev=False` on the `ship` subparser,
so `argparse` could not silently resolve a bare `--force` to `--force-with-lease` by prefix
matching — the only other `--f...` flag on the parser.)

The flag only runs step 6's push once a new gate (step 2.5, before any write) has confirmed the
branch already has an **open** PR/MR via the resolved forge CLI (`gh`, `glab`, or `az`) — the safe
path is always to open the PR first. This produces three distinct refusal classes, never
conflated:

```
no forge CLI available   → refuses, names gh/glab/az, never degrades to a permissive push
forge CLI available,
  zero open PR/MR         → refuses, names the branch, points at opening the PR/MR first
forge CLI available,
  query itself fails      → refuses, "could not verify ...", surfaces the CLI's own stderr text
forge CLI available,
  PR/MR confirmed open    → pushes with --force-with-lease, skips PR/MR creation in step 7
```

"Cannot verify" (the forge CLI errored, e.g. an auth failure) is a **separate** refusal from
"no open PR/MR" (the query succeeded and returned zero results) — conflating them would make a
`gh` authentication failure look like "no PR exists yet", nudging the caller to open a PR that
already exists.

When nothing is staged (the common post-rebase-with-conflicts-resolved case, where the index is
already clean), `--force-with-lease` pushes the existing local commits without requiring `-m` —
this exception does not apply without the flag; a plain `ship` with nothing staged still aborts
exactly as before.

**Stderr-text fix (ML-1B).** Building this gate found a real divergence (pré-v8): Go's
`exec.Command().Output()` error alone formats as the generic `"exit status N"`, discarding the
forge CLI's actual diagnostic text — while Node's `spawnSync` and Python's `subprocess.run`
already surfaced the real stderr. `defaultCheckPROpen` and `defaultGitExec`
(`internal/commands/ship.go`) now capture `cmd.Stderr` explicitly and use its trimmed text in the
refusal/error message. This affects both the "cannot verify" force-with-lease refusal and every
`git commit`/`git push` failure message `ship` ever prints, not only the force-with-lease path.

**Gate: `scripts/check-ship-force-parity.sh`** (removed in v8.0.0; was registered in the `parity` Make target; covered in v8 by `internal/commands/ship_test.go`). Real bare
git remotes only — never a mocked `git`, per the project's standing gate-fixture convention (see
`check-branch-prune-parity.sh`). Before v8.0.0, five scenarios, each diffed byte-for-byte across the 3 runtimes
on stdout, stderr, and exit code:

- `no-forge-cli`, `forge-zero-pr`, `forge-unverifiable`, `forge-pr-open-pushes` — the four paths
  above; the success path is proved by the remote SHA actually changing
  (`git --git-dir=<bare> rev-parse <branch>` before/after), never by the printed message alone.
- `remote-advanced-lease-mismatch` — the semantic discriminant, stronger than inspecting the push
  argv string: a second clone pushes a legitimate commit to the branch after our clone last
  recorded its state (our clone's remote-tracking ref is pinned stale on purpose — fetch refspec
  restricted to `main`). The correct `--force-with-lease` refuses (real git safety semantics: the
  remote moved past what we last knew) and the other clone's commit survives untouched. A raw
  `--force` would push through unconditionally and destroy it — this is exactly what
  `scripts/check-gates-falsify.sh`'s P4 scenario (Cenário 73) sabotages via a single-literal
  change to `ship.go`'s push-arg construction on an isolated Go copy, and what this scenario
  catches: the sabotaged binary's push exits 0 and the other party's commit disappears from the
  remote.

### `trackfw release tag <version>` — governed release publication (ML-2A/ML-2B)

<!-- trackfw-contract: gate=scripts/check-release-tag-parity.sh -->

> ROADMAP-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md,
> ADR-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md

`release tag` exists because `trackfw ship` only pushes branches — tagging a release is not a
branch operation, and `ship`'s governance gate ("REQ + roadmap in wip/") does not apply here. It
is a separate `release` command group (`trackfw release tag <version>`), not a `ship` flag.

**Nine refusal paths, all checked before any write, every one naming what to fix — this command
never guesses:**

1. **Dirty working tree** — refuses, lists the files via `git status --porcelain`, and names
   `trackfw commit` as the fix. **Never recommends `git stash`** — the git-branch-guard has
   blocked `stash` since ML-3A of this same roadmap, and the product would otherwise be
   recommending a command it refuses itself (the ML-2B coherence fix this gate's Scenario 1
   pins).
2. **Local default branch stale against `origin`** — the tag always targets
   `origin/<default>` (`main`/`master`, resolved the same way `ship` resolves it), never the
   branch currently checked out. If a local branch with that same name exists and diverges from
   `origin/<default>`, refuses naming `git pull`; if no such local branch exists, the check is
   skipped — this is what lets `release tag` run from any checked-out branch as long as the
   working tree is clean. **This local resolution is a cross-check candidate only — see the
   "commit-target ancoring" note below for what actually decides the published commit.**
3. **The 4 version files disagree with `<version>`** — `internal/version/version.go`,
   `npm/package.json`, `npm/package-lock.json` (checked twice: the root `"version"` field and
   `packages[""].version` — two independent checks from one file), and `pypi/pyproject.toml`
   — **5 checks in total** (AC1, REQ-2026-08-30). Note: `pypi/trackfw/__init__.py` is no
   longer read by `release tag` (removed in ML-1A, REQ-2026-08-30; Wave 3 deletes the file).
   Refuses naming exactly which file/occurrence diverges and both values. The two lockfile
   checks are independent: a v1 lockfile (no `packages[""]` entry) or a corrupted lockfile
   causes the `packages[""].version` check to fail closed (error, not silent pass).
4. **`CHANGELOG.md` missing the version's section** — refuses unless a `## [<version>] -
   YYYY-MM-DD` heading exists; the matched section becomes the tag message
   (`changelog.FormatSection`/`format_section`/`formatSection` — the module `ship`-adjacent
   tooling already reuses, not duplicated).
5. **Tag already exists locally.**
6. **Tag already exists on `origin`.**
7. **No forge CLI available** — `release tag` currently only supports GitHub; refuses naming
   `gh` and the manual fallback (`git tag -a ... && git push origin ...`), which does not
   actually work if attempted — see the note on the guard below.
8. **Forge resolves to something other than GitHub** — refuses naming the resolved forge, the
   commit to tag, and points at the forge's web UI or an issue requesting support; deliberately
   does **not** suggest `git push origin <tag>`, since the `git-branch-guard`'s `case push)`
   blocks that push form unconditionally regardless of the reason it's being run for.
9. **Git identity missing** — refuses unless both `git config user.name` and `user.email` are
   set, naming both commands to fix it. The tag is always annotated, and an annotated tag
   requires a tagger identity.

**Commit-target ancoring — the forge decides the branch NAME unconditionally, a local ref only
cross-checks the SHA (ADR Emenda 1, 2026-08-19).** The barrier review (`docs/seguranca/2026-08-19-
revisao-do-push-forcado-e-do-release-tag.md`) found that resolving the tag's commit purely from
local refs — `git symbolic-ref refs/remotes/origin/HEAD` for the default branch name,
`git rev-parse origin/<base>` for its commit — is **not** an adequate anchor: both are gravable
inside the clone (`git symbolic-ref`, `git update-ref`), and the command's own internal
`git fetch origin --prune` does not reliably protect them — a `remote.origin.fetch` narrowed to
exclude the target branch leaves a forged or stale `origin/<base>` untouched by that fetch. The
fix: **the commit target comes from the forge**, via two GitHub GET calls (reusing the same `gh`
credential already used for the two POST calls below):

```
GET repos/{owner}/{repo}                      (gh api repos/{owner}/{repo})
  -> .default_branch                          — AUTHORITATIVE for the branch name, unconditionally.
                                                  No comparison against the local symref-derived
                                                  base exists: a fresh/shallow clone legitimately
                                                  has no origin/HEAD symref at all (the local
                                                  resolver tries ls-remote --symref origin HEAD
                                                  and, if that also fails, falls back to "main"),
                                                  so refusing
                                                  on a name disagreement would be a false refusal
                                                  against a legitimate repo, not a security check.

GET repos/{owner}/{repo}/commits/{branch}     (gh api repos/{owner}/{repo}/commits/<forge's
                                                  default_branch>)
  -> .sha                                     — this is the `object` field in the POST git/tags
                                                  payload below. Cross-checked against a FRESH
                                                  local read of origin/<forge's default_branch>
                                                  (never against origin/<local symref-derived
                                                  base>, which may name a different branch) — that
                                                  local read is best-effort/non-fatal (absence must
                                                  not block reaching the forge), but when it DOES
                                                  resolve, disagreement with the forge is always a
                                                  refusal, never resolved by picking either side
```

The local symref-derived base is used ONLY for the pre-existing "local default branch stale
against origin" check (precondition 2 above, comparing two local refs unrelated to the forge) and
as an informational hint in the two forge-unreachable refusal paths (no forge CLI / unsupported
forge) — it plays no role in deciding what gets tagged. A repointed `origin/HEAD` symref is
therefore **neutralized, not refused**: the command silently uses the forge's real branch and
publishes against its sha, ignoring the repoint (Scenario 11 below).

The sha-divergence refusal message names both sides (`releaseTagCommitDivergesFmt`, same
convention as every other refusal in this command).

`defaultBaseBranch`/`_default_base_branch` (shared with `ship`'s PR-body commit range) was also
fixed to strip the literal `refs/remotes/origin/` prefix instead of cutting at the last `/` —
the old logic broke a default branch name that itself contains a slash (e.g. `release/7.2`
resolved to `7.2`). Two consumers share this fix in each CLI: `release tag`'s own resolution and
`ship`'s PR body (`gitCommitsSince`/`buildPRBody`).

**Publication contract — two GitHub API calls, in order, second only on first's success (the
`object` field below is the forge-resolved sha from the GET call above, never a local one):**

```
POST git/tags   (gh api repos/{owner}/{repo}/git/tags   --input -)
  body: {tag, message, object: <forge-resolved commit sha>, type: "commit", tagger: {name, email, date}}
  -> returns the sha of the TAG OBJECT (not visible via any ref yet)

POST git/refs   (gh api repos/{owner}/{repo}/git/refs   --input -)
  body: {ref: "refs/tags/<tag>", sha: <the git/tags response's sha — NOT the commit sha>}
```

Both calls are required, and in this order: the first creates the tag object (carrying the
message/tagger) but nothing points at it yet; the second creates the ref pointing at that
object. **The second call alone — or a ref payload wired to the commit sha instead of the tag
object's sha — creates a *lightweight* tag**: the ref exists, `git describe`/`git tag -l` find
it, and the loss (no message, no tagger) is invisible until someone inspects the tag object
itself. This is exactly the regression the ADR names as the risk `release tag` exists to avoid,
since a plain `git push origin <tag>` from a lightweight local tag has the same failure mode and
the guard blocks that push form anyway. The second call is never issued if the first fails.

`{owner}`/`{repo}` are the literal placeholders `gh api` itself expands from the current
repository context — the remote URL is never hand-parsed for this.

**Content anchorage — version files and `CHANGELOG.md` read from the forge commit object, not
the working tree (ADR-2026-08-21, ML-2A).** The barrier review
(`docs/seguranca/2026-08-21-revisao-da-ancoragem-de-versao-e-mensagem.md`) found that reading
version and CHANGELOG from the local working tree allowed an attacker to publish a tag whose
message was written locally and never appeared in any auditable commit. The fix extends the same
sha-based authority already used for the commit target: version files (the 5 checks in P3 above)
and `CHANGELOG.md` (P4) are now read via `git show <objectSHA>:<path>`, where `objectSHA` is the
forge-resolved commit sha. Git objects are content-addressed — given a sha, the content is
cryptographically determined. The read is local (no extra API call), but the authority is the sha,
which comes from the forge. `readFile` was **removed** from the `releaseDeps` struct entirely (not
left unused): any future attempt to re-introduce a working-tree read fails to compile, making
silent fallback structurally impossible rather than merely guarded. If the requested object is
absent locally, the command refuses naming both the path and the sha — never falls back to the
working tree. **This resolves the PR-bump false-positive without exception**: since `objectSHA` is
the tip of the default branch *after* the PR merge, the bumped version files and the new CHANGELOG
section are already in it, so there is no divergence to tolerate. The gate name for this anchorage
is `check-release-tag-parity.sh` (Scenarios 15 and 16 added in ML-2B; Scenario 17 added in ML-4A).

**Gate: `scripts/check-release-tag-parity.sh`** (registered in the `parity` Make target). A real
bare git remote, local and offline, `$HOME`/`GIT_CONFIG_GLOBAL`/`GIT_CONFIG_SYSTEM` isolated at
both fixture-construction time and invocation time (the identity precondition means a developer
machine's real global `git config user.name` must never leak in). Publication always goes
through a local `gh` stub — no scenario, including success, ever reaches a real GitHub API. The
stub answers all four `gh api` calls the command makes (the two GET commit-target calls and the
two POST publish calls); only the two POST calls are recorded to the scenario's call log, so the
"refusal must never publish" assertions stay meaningful on every scenario that reaches
precondition 6 (forge resolution), where both GET calls happen before the identity check.
Seventeen scenarios (21 RT_LABELs — scenario 3 splits into 3a–3e), each verified on stdout,
stderr, and exit code (pré-v8: byte-diffed across 3 runtimes; in v8: single binary):

- Scenarios 1–9 exercise the nine refusal paths above (3 split into 3a–3e, one isolated
  mismatch per version-file check).
- Scenario 10 ("success") is the load-bearing one: it asserts the **SHA linkage** between the
  two `gh api` POST calls — the `git/refs` payload's `sha` must equal the `git/tags` response's
  returned sha (a fixed stub value, deliberately different from the commit sha), never the
  commit sha directly. This is what `scripts/check-gates-falsify.sh`'s Cenário 75 sabotages
  (single-literal change on `internal/commands/release.go`'s `refPayload` construction —
  `SHA: tagObj.SHA` reverted to `SHA: objectSHA` — in an isolated Go copy) and what this
  scenario's linkage assertion catches: the sabotaged binary still exits 0 and still prints a
  "Tag published" success message, but the ref it created points at the commit, not the tag
  object.
- **Scenarios 11–13 (ML-4B, ADR Emenda 1) exercise adversarial selection of the commit target**
  via the two different local refs the forge-anchoring code touches. 12 and 13 prove the sha
  cross-check refuses on divergence; 11 proves the opposite property on purpose — the branch NAME
  has no local-vs-forge comparison at all, so a repointed symref is neutralized, not refused:
  - **11 — repointed `origin/HEAD` symref**, locked against git's own auto-resync via
    `remote.origin.followRemoteHEAD never` (git ≥2.48 otherwise silently restores a repointed
    symref during the command's own internal `git fetch origin --prune`, making the scenario
    vacuous without this — see `vault/notes/git-fetch-self-heals-forged-origin-head-and-
    tracking-refs-2026-08-19.md`). The forge's `default_branch` (`main`, via the stub) disagrees
    with the repointed local base name (`chore/other`) — asserts **success** (exit 0), that
    stderr never mentions `chore/other`, and that stdout echoes the forge's real `main` commit
    sha, proving the repoint was silently ignored and both publish calls still fired.
  - **12 — `origin/main` forged via `git update-ref`, under a `remote.origin.fetch` refspec
    narrowed to exclude `main`** (without narrowing, the command's own fetch overwrites the
    forgery before it is ever read — same vault note). `refs/heads/main` is reset to the same
    forged sha via `git reset --hard` so the pre-existing local-branch-staleness check (a
    different, unrelated precondition) cannot discriminate this corruption instead of the new
    forge-comparison code. The forge's real tip (via the stub) disagrees — refused.
  - **13 — `remote.origin.fetch` narrowed with no active forgery**: a second, independent clone
    legitimately pushes one more commit to `main` on the bare remote; the fixture's narrowed
    refspec means its own internal fetch never learns about it, so `origin/main` stays naturally
    stale. The forge (via the stub) reports the advanced tip — refused. Mirrors
    `check-ship-force-parity.sh`'s "remote-advanced-lease-mismatch" narrowing technique.

  All three assert non-publication (no `git/tags`/`git/refs` request files) on top of the
  refusal. Scenario 12/13's underlying divergence check is what `scripts/check-gates-falsify.sh`'s
  Cenário 76 sabotages (single-literal `false &&` prefix neutering
  `if localSHA != "" && localSHA != commitObj.SHA {` in an isolated Go copy) — the sabotaged
  binary still resolves and prints the forge's sha correctly, but the refusal is gone.
- **Scenario 14 (ML-2A) — `refs/remotes/origin/main` absent**: proves that an absent local
  tracking ref (as opposed to an absent git object) must not block publishing. Uses the same
  pin+delete technique as Scenarios 12/13: `remote.origin.fetch` pinned to a decoy branch,
  `refs/remotes/origin/main` deleted. The forge stub returns the decoy commit's sha — distinct
  from `main`'s sha (self-discriminant: if the refspec ever stops isolating and `git fetch`
  repopulates `origin/main`, the cross-check refuses, flipping the "expected exit 0" assertion
  loudly red). Decoy commit carries the same tree as `main`, so P3/P4 (`git show <sha>:path`)
  succeed on valid objects.
- **Scenario 15 (ML-2B) — git object absent**: proves that when the forge returns a sha whose
  git objects do not exist locally, the binary refuses naming both the path and the sha. Uses the
  same pin+delete technique (forgeLocalSHA = "" → cross-check skipped → reaches P3 → `git show
  FAKE_ABSENT_SHA:<path>` fails). FAKE_ABSENT_SHA (40 × 'a') is proven absent by a vacuity
  guard (`git cat-file -e`). No-publish guard: no `git/tags` POST may be reached.
- **Scenario 16 (ML-2B) — content-from-commit provenance**: proves BOTH that the legitimate
  PR-bump flow succeeds (case 2) and that the tag message content comes from the forge commit,
  not the working tree (case 3). Two-axis fixture: HEAD (local main) carries version 9.9.7 and
  CHANGELOG with `- head-only`; forge commit (decoy) carries version 9.9.9 and CHANGELOG with
  `- forge-only`. Both CHANGELOG carry a `## [9.9.9]` section so exit code alone cannot
  discriminate the two sources — only the section body can. Real binary reads from objectSHA →
  version 9.9.9 passes, message = "forge-only". Provenance proven by asserting the `message`
  field in the captured `git/tags` POST payload contains "forge-only" and not "head-only". The
  two-axis design makes each anchored read independently falsifiable: bypassing the version read
  (objectSHA → "HEAD") makes P3 see 9.9.7 ≠ 9.9.9 → exit non-zero; bypassing the CHANGELOG
  read (objectSHA → "HEAD") keeps exit 0 but payload message = "head-only" → provenance
  assertion fires. This second bypass is exactly what `scripts/check-gates-falsify.sh`'s Cenário
  87 sabotages (`deps.readCommittedFile(objectSHA, "CHANGELOG.md")` →
  `deps.readCommittedFile("HEAD", "CHANGELOG.md")` in an isolated Go copy).
- **Scenario 17 (ML-4A) — `refs/replace/` object-identity bypass**: proves that
  `--no-replace-objects` (first argument after `git`) blocks the attack where an
  adversary writes `.git/refs/replace/<forge-sha>` = `<attacker-sha>` as a raw file (no git
  command; bypasses any branch guard). Without the flag, `git show <forge-sha>:CHANGELOG.md`
  follows the redirect and returns the attacker's content. Three-axis fixture: HEAD at 9.9.7
  with `- head-only`; forge commit (s17-decoy, pushed) at 9.9.9 with `- forge-only`; attacker
  commit (s17-attacker, LOCAL ONLY, never pushed) at 9.9.9 with `- refs-replace-forged`. Replace
  ref written as a raw file: `printf '%s\n' <attacker-sha> > .git/refs/replace/<forge-sha>`.
  Three vacuity guards: V1 (origin/main tracking ref gone — cross-check skipped, same as S14–16);
  V2 (attack genuine — raw `git show` without flag returns "refs-replace-forged"); V3 (fix works —
  `git --no-replace-objects show` returns "forge-only"). Post-run guard: replace ref still present
  and still active after the binary invocation, proving the fix suppresses a live redirect.
  Provenance assertion: message contains "forge-only" AND does NOT contain
  "refs-replace-forged". (Pré-v8: `assert_three_way` caught single-stack revert across the three
  runtimes.) `scripts/check-gates-falsify.sh`'s Cenário 158 sabotages
  (`"--no-replace-objects", "show"` → `"show"` in an isolated Go copy) and proves this provenance
  assertion catches the false negative.

## `trackfw push`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw push` pushes already-created commits without committing and without opening a PR/MR. It
runs the same branch-name validation and governance gate as `trackfw ship`, but stops after the
push — it never runs `git commit` and never opens a pull request.

```
1. Validates branch name — must match feat|fix|refactor|chore|docs/<slug>
2. Validates governance — REQ + roadmap in wip/ must exist for feat/fix/refactor branches
   (hard gate: not affected by lenient mode or per-rule severity); chore/docs branches skip
   this check, mirroring 'trackfw commit' and 'trackfw ship'
3. Detects pending squash-merges in other branches (advisory only)
4. Pushes to origin (adds -u if no upstream is configured yet)
```

**push never commits and never opens a PR/MR.** It does not accept `-m`. If you have not
committed yet, run `trackfw commit -m "..."` first.

Compositional vocabulary:
```
trackfw commit -m "..."   commits
trackfw push              pushes
trackfw ship -m "..."     commit + push + PR (composition)
```

| Flag | Notes |
|------|-------|
| `--dry-run` | Print what would be done without executing write commands |
| `--force-with-lease` | Governed force-push; requires an open PR/MR on the branch (verified via forge CLI) |

**Boundary with `ship` and `commit`:** `push` is not a partial `ship` with fewer steps — it is a
standalone command for the common case where `trackfw commit` was already run and only the push
step remains. `ship` always also commits (requires `-m`); `push` never commits. `commit` never
pushes; `push` never commits.

### `push` — bootstrap push (D3, ADR-2026-11-26)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

When the current branch is `main` or `master`, `trackfw push` runs a **self-contained early return**
(D3) that publishes the default branch exactly once — before any governance or PR checks. D3 fires
only when **all** of the following hold:

1. All push URLs for `origin` are empty (checked via `git remote get-url --push --all origin`
   followed by `git ls-remote --heads <url>` for each URL).
2. The local branch has **exactly one commit** (the commit that D2 sancionou via
   `trackfw commit`).
3. `--force-with-lease` was **not** passed by the user (it is never valid here).

D3 is **fail-closed**: if the remote state cannot be verified (unreachable URL, no push URLs
configured, unrecognized `ls-remote` output) the push is refused with an explicit error.

The push itself uses a `--force-with-lease=refs/heads/<branch>:` absence lease (the colon form
with no expected SHA), which causes the server to reject the push if any other client created the
branch in the window between the check and the push (TOCTOU guard, measured M-TOCTOU
ADR-2026-11-26 §2.4). The `-u` flag is included so the branch registers its upstream.

**D3 refuses `--force-with-lease` on main/master** with a specific message — the flag is not
valid for a bootstrap push.

**D3 refuses a second push on main/master** (remote already has the branch) with a message
directing the user to a feature branch.

Bootstrap sequence:
```
1. Create the repository on your forge (e.g. gh repo create --source . without --push)
2. git remote add origin <url>
3. git status --short
4. git add <each path listed by git status --short>
5. trackfw commit -m "chore(scaffold): initial"
6. trackfw push   (from main or master — triggers D3)
```

After D3 returns, the default branch is on the remote. All subsequent pushes on `main`/`master`
are refused; use `trackfw branch new feat/<slug>` to start normal feature work.

### `push` — feature branch blocked on empty remote (D4, ADR-2026-11-26)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

When the current branch is a **feature branch** (not `main`/`master`), `trackfw push` checks
whether the remote has **any** branches (D4). If the remote is empty, the push is blocked with a
message describing the bootstrap sequence above.

D4 is **fail-open**: if the remote state cannot be verified (network error, no push URLs) the
feature push proceeds. This is the inverse of D3's fail-closed policy — a governance gap is
preferable to silently blocking all feature work in isolated environments.

D4 also applies to `trackfw ship` (which does not call `runPush` internally).

### `push --force-with-lease` — governed force-push (ML-4B)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`push --force-with-lease` runs `git push --force-with-lease` instead of a plain push — for the
post-rebase case where a plain push is rejected. It only runs when the branch already has an open
PR/MR, verified via the resolved forge CLI (ConfigForge from `trackfw.yaml` `forge:` key, then
RemoteURL, then CI files — push has no `--forge` flag). Three distinct refusal classes:

| Refusal class | Condition | Message fragment |
|---|---|---|
| No forge CLI | gh/glab/az absent from PATH | `requires a forge CLI (gh, glab, or az)` |
| No open PR | PR list returns empty | `has no open pull/merge request. Open the PR/MR first` |
| Unverifiable | forge CLI exits non-zero | `could not verify whether branch` |

**Gate: `scripts/check-push-force-parity.sh`** (removed in v8.0.0; was registered in the `parity` Make target; covered in v8 by `internal/commands/push_test.go`). Real bare
origin per (scenario, runtime) — 5 scenarios total: no-forge-cli, forge-zero-pr,
forge-unverifiable, forge-pr-open-pushes (remote SHA changes, proved with `Pushed: ` marker),
remote-advanced-lease-mismatch (other clone advances remote, --force-with-lease refuses). Byte
comparison across Go, Node.js, Python via `assert_three_way`. `TRACKFW_DISABLE_EXTERNAL_COMMANDS`
is unset in this gate (push's forge lookup must never be suppressed). Cenário 163 in
`scripts/check-gates-falsify.sh` sabotages an isolated Go copy by inserting `open = true` right
before `if !open {` — `if false {` would leave `open` declared and unused, which does not compile —
and proves the gate detects the P4-push regression.

## `trackfw branch new`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw branch new <type>/<slug>` moves the `branch_has_wip_roadmap` governance gate — already
enforced by `trackfw validate` and `trackfw ship` (see "Regra `branch_has_wip_roadmap`" below) —
to **before** branch creation instead of after, for the `feat`/`fix`/`refactor` types. It reuses
the exact same matching logic those two commands already apply; the command never implements a
second version of the rule.

`chore` and `docs` are housekeeping types — already treated as roadmap-exempt, by **branch type**,
by `trackfw ship` and `trackfw commit` (see "Behavioural divergence from `trackfw validate`" above
and `trackfw commit`'s own governed-prefix exemption) — so `trackfw branch new` creates
`chore/<slug>` and `docs/<slug>` branches directly, without consulting `wip/`/`done/` at all. This
is what unblocks branches like `chore/release-x.y.z`, which by definition have no REQ/roadmap of
their own.

**Two independent exemption axes — do not conflate them.** `trackfw ship` grants roadmap
exemption along two separate axes that happen to overlap in practice but are checked differently:
(1) **staged-content doc-only** — every staged file is under `docs/`, `vault/`, or has a `.md`
extension (`allDocOnly`), regardless of branch name; prints `Governance: skipped (doc-only
change)`. (2) **branch-type housekeeping** — the branch itself is `chore/<slug>` or `docs/<slug>`,
regardless of what is staged (a `chore/` branch may stage code); prints `Governance: skipped
(chore/docs branch)`. `trackfw branch new`'s exemption for `chore`/`docs` types is the branch-type
axis (2) — it has no equivalent of axis (1), since there is nothing staged yet at branch-creation
time.

### Command surface

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

| Element | Value |
|---|---|
| Invocation | `trackfw branch new <type>/<slug>` |
| `<type>` | One of `feat`, `fix`, `refactor`, `chore`, `docs` |
| `<slug>` | Non-empty; for `feat`/`fix`/`refactor`, matched against roadmaps in `wip/` and `done/` the same way `branch_has_wip_roadmap` does. For `chore`/`docs`, no matching is performed. |
| `--dry-run` | Reports whether the branch would be created or blocked, without executing `git`. Governance (roadmap match) is evaluated first. If governance passes but the base cannot be resolved (e.g. no origin), prints "would create … (base não resolvida: …)" and exits 0. The "would create" token is always emitted when governance passes, regardless of base state. |
| `--from <ref>` | Override the start point. `--from HEAD` reproduces the pre-v10.0.0 behaviour (creates the branch from the current HEAD, no fetch). Any other ref is resolved to a canonical SHA before checkout (B-1 flag-injection guard). Omitting `--from` fetches `origin` and uses `origin/<default-branch>` as the start point. |
| Exit 0 | `feat`/`fix`/`refactor` with a match, or any `chore`/`docs` spec — branch created (or `--dry-run` reports "would create … from <base>") |
| Exit non-zero, usage error | Malformed spec (missing `/`, empty slug, invalid `<type>` — error message lists the full vocabulary: `feat, fix, refactor, chore, docs`) |
| Exit non-zero, blocked | `feat`/`fix`/`refactor` only: no matching roadmap in `wip/` nor `done/` — `git checkout --no-track -b` is **never** executed |
| Exit non-zero, no origin | Repo has no `remote` named `origin` and `--from` was not supplied — prints an actionable hint to use `--from HEAD` or add an origin remote |
| Exit = Git's own code | Match found (or `chore`/`docs`), `git checkout --no-track -b` ran and failed (e.g. branch already exists → Git's `128`) |

### Decision flow

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

```
1. Parse "<type>/<slug>" — <type> must be feat|fix|refactor|chore|docs, <slug> non-empty.
2. For feat|fix|refactor only (CREATION consumer — D1 of ADR-2026-10-01): normalize the slug and
   check whether it matches any roadmap filename in wip/ ONLY — done/ roadmaps are not accepted
   here; they need `trackfw roadmap move <name> wip` first. Uses validator.MatchRoadmapsForBranchSlug
   (via BranchSlugMatchesRoadmap). Not a reimplementation — the same function, imported. The relation
   is substring OR token overlap (see "Vínculo branch↔roadmap" below). chore|docs skip this step
   entirely — matchSlug is never called.
3. No match in wip/ (feat|fix|refactor only): print governance orientation via
   BranchGovernanceOrientationForCreation (names any done/ roadmaps as hint for `roadmap move`),
   exit non-zero, never invoke git.
4. Resolve start point (B-1 flag-injection guard: values starting with `-` are rejected before any
   git call; non-HEAD explicit refs are resolved to a canonical SHA via
   `git rev-parse --verify --quiet --end-of-options <ref>^{commit}` and the SHA is passed to
   checkout, never the user's raw text):
   - If --from HEAD: start point is empty (git creates from current HEAD, no fetch).
   - If --from <ref> (non-HEAD): reject if starts with `-`. Resolve to SHA; error if not found.
   - Otherwise: check origin exists first; if absent, print actionable Portuguese message (hint:
     use --from HEAD or add an origin remote), exit non-zero. Then: best-effort
     `git fetch origin` (warns on failure, never aborts; R-1: fetch runs even in --dry-run so
     both paths see the same default branch). Call resolveDefaultBranch (forge → symref →
     `ls-remote --symref origin HEAD` → "main") to obtain remoteRef (e.g. "origin/main").
     Resolve remoteRef to SHA.
5. --dry-run with a match (or chore|docs): governance passed → always print "would create".
   - If base resolved: "[dry-run] would create branch "<type>/<slug>" from <base>", exit 0.
   - If base failed (e.g. no origin): "[dry-run] would create branch "<type>/<slug>" (base não
     resolvida: …; a execução real requer --from HEAD ou um remote 'origin')", exit 0.
   Rationale: the gate `check-roadmap-slug-matching.sh` and any caller that reads "would create"/
   "would block" to determine governance state must get a stable verdict regardless of whether a
   remote is configured in the test fixture. The real execution (step 6) still fails without origin.
6. Match (or chore|docs), no --dry-run: run `git checkout --no-track -b <type>/<slug> <base>`
   with inherited stdio. --no-track is MANDATORY: without it, git sets @{u}=origin/<default>
   which causes `trackfw push` to omit -u and the branch never registers [gone] after merge.
   Dirty-tree conflict: git exits non-zero with "would be overwritten"; the command adds a
   hint to commit/stash first or use --from HEAD.
7. For feat|fix|refactor only, AFTER git created the branch: record the branch↔roadmap link in
   <roadmap_dir>/.trackfw-branch-links.json, when the inference identified exactly ONE roadmap.
   A failure to record is printed and does not fail the command — the link is an accelerator,
   never a gate.
```

### Guard: `git worktree add` implicit-branch form (R-2/R-3, REQ-2026-09-12)

<!-- trackfw-contract: gate=internal/guard/gitbranch_test.go partial=TestMatchSubcommand_WorktreeAddImplicit_Blocked proves the single-positional form is blocked (worktree-add-implicit); TestMatchSubcommand_WorktreeAddImplicit_AllowedExplicitBranch proves two-positional form passes; TestMatchSubcommand_WorktreeAddImplicit_AllowedDetach proves --detach/-d passes; TestMatchSubcommand_WorktreeAddOrphanBlocked (R-3) proves --orphan without -b is blocked as worktree-add-implicit on all git versions; TestMatchSubcommand_WorktreeAddReasonConsumed (R-2) proves --reason consumes the next token, so --lock --reason x ../foo counts as one positional and is blocked; check-gates-falsify.sh Cenário 63b proves the -b/-B loop literal is preserved (corruption baseline) -->

`git worktree add <path>` with exactly one positional and no branch-selection flag creates a new
branch whose name is derived from `<path>`, bypassing governance. The guard blocks this form.

**Allowed forms:**
- `git worktree add <path> <branch-or-commit>` — two positionals → explicit (checkout existing)
- `git worktree add --detach <path>` / `git worktree add -d <path>` — detached HEAD, no new branch

**Blocked forms:**
- `git worktree add <path>` — one positional, no branch flag → implicit branch creation (blocked)
- `git worktree add --orphan <path>` — **version variation:** on git ≥ 2.54.0, `--orphan` without
  `-b` creates an implicit orphan branch whose name is derived from `<path>`. The guard treats this
  as a blocked form. On git < 2.54.0 the flag is not recognized by git; the guard still blocks it.
  Callers that need `--orphan` should also supply `-b <name>` explicitly — that form is allowed.

**`--reason` consuming rule (R-2):** `git worktree add --lock --reason <msg> <path>` — the token
immediately after `--reason` is its argument (a message string), not a path positional. The guard
models this correctly: `--reason` consumes the next token and it is not counted as a positional.
Without this rule, `git worktree add --lock --reason x ../foo` would count `x` as a positional,
raising the count to 2 and classifying the command as allowed (false negative).

### Shared matching logic — never duplicated

<!-- trackfw-contract: gap reason=nenhum gate compara a mensagem de `trackfw validate` com a de `trackfw branch new` no mesmo fixture para provar que são byte-idênticas entre si — cada comando é validado isoladamente; antes da v8 a lacuna abrangia os 3 runtimes, cada um testado de forma independente, não um contra o outro -->

The slug-matching rule is implemented once per runtime and called from both places:

| Runtime | Shared function | Called by `trackfw validate` | Called by `trackfw branch new` |
|---|---|---|---|
| Go | `validator.MatchRoadmapsForBranchSlug` (via `BranchSlugMatchesRoadmap`) | `validateBranchHasWIPRoadmap` (`internal/validator/validator.go`) | `runBranchNew` (`internal/commands/branch.go`) |
| Node.js | `validator.branchSlugMatchesRoadmap` | `npm/src/validator.js` | `runBranchNew` (`npm/src/branch/runner.js`) |
| Python | `_validator.branch_slug_matches_roadmap` | `pypi/trackfw/validator.py` | `run_branch_new` (`pypi/trackfw/commands/branch.py`) |

Because both call sites share the same function, the "no match" message is byte-identical in
both places — a project running `trackfw validate` and `trackfw branch new` never sees two
different explanations for the same governance gap. The governance-orientation and
no-matching-roadmap message builders (`BranchGovernanceOrientation` /
`BranchNoMatchingRoadmapMessage` in Go, and their Node.js/Python equivalents) are shared the
same way.

### Git output and exit code are propagated literally

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw branch new` never reformats, wraps, or replaces `git checkout -b`'s own stdout, stderr,
or exit code. Before v8.0.0, this was **not** true by default in two of the three runtimes and required an
explicit fix — see
`vault/notes/branch-new-exit-code-leak-vs-propagation-2026-08-04.md` for the full incident:

- **Go** originally leaked an extra stderr line, `exit status 128`, that Git itself never
  produces — an artifact of `exec.ExitError.Error()` being printed a second time by
  `root.go`'s `Execute()` (which prints any error returned from `RunE`, regardless of
  `SilenceErrors`). Fixed: `defaultGitCheckout` now calls `os.Exit(exitErr.ExitCode())` directly
  when the failure is a `*exec.ExitError`, so nothing propagates back through cobra to be
  printed a second time.
- **Node.js** originally translated any `git checkout -b` failure into a hardcoded exit code
  `1`, discarding Git's actual code (`128` for "branch already exists", but not always).
  Fixed: `defaultGitCheckout` (`npm/src/branch/runner.js`) now returns the real numeric exit
  code from `spawnSync`, and `runBranchNew` returns it unchanged.
- **Python** was correct from the first version — `_default_git_checkout`
  (`pypi/trackfw/commands/branch.py`) returns `subprocess.run(...).returncode` directly.

The net effect, confirmed empirically against real `git` subprocesses (not fakes): for the
"branch already exists" scenario, stdout, stderr, and exit code (`128`) are propagated verbatim.
No extra diagnostic line is printed, and the binary does not substitute a fixed exit code for
Git's own. (Pré-v8: verified byte-for-byte across Go, Node.js, and Python.)

This matters because dependency-injected unit tests (Go unit tests inject a fake
`execGitCheckout`/`exec_git_checkout` for testability) never exercise the production wrapper —
the only way to verify "propagate literally" is to run a real `git` subprocess and compare, which
is exactly what `scripts/check-branch-new-parity.sh` (removed in v8.0.0) did.

### Parity gate

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh -->

`scripts/check-branch-new-parity.sh` (removed in v8.0.0) cobria três cenários, afirmando que
stdout, stderr e exit code eram byte-idênticos entre os três runtimes (pré-v8):

1. **No match** — blocks, `git checkout -b` never runs.
2. **Match + `--dry-run`** — reports "would create", exit 0, never touches `git`.
3. **Match, real `git`, target branch already exists** — the only scenario that exercises the
   production `defaultGitCheckout` wrapper end-to-end rather than an injected fake; asserts
   Git's own diagnostic and exit code (`128`) are propagated unmodified by the binary,
   and that the binary does not leak a Go-style `exit status N` artifact.

Era registrado no alvo `parity` de `make quality`. Em v8.0.0 (uma implementação em Go), os
cenários 1 e 2 são cobertos por `internal/commands/branch_test.go`; o cenário 3 (real `git`,
exit 128 propagado verbatim) não tem equivalente exato — o teste unitário usa fake injetado
(`TestRunBranchNew_BranchAlreadyExists_PropagatesGitError` em `branch_test.go`). `scripts/check-gates-falsify.sh`
incluía P4 correspondente (mensagem `blocked:` reformatada); removido junto com o gate na v8.0.0.

## `trackfw branch prune`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw branch prune [--apply]` automates the "one active branch at a time" check documented in
`CLAUDE.md` §1 ("Uma branch ativa por vez")
(`docs/req/REQ-2026-08-18-trackfw-branch-prune-apaga-branch-local-ja-integrada-com-deteccao-correta-de-squash-merge.md`).
It decides whether each local branch is safe to delete relative to `origin/<default-branch>`, where
the default branch is resolved in three steps by `resolveDefaultBranchWithSource` (`branch_prune_forge.go`):
(1) forge API (`gh api repos/<owner>/<repo>` → `default_branch`) via `forgeDefaultBranch`,
(2) local tracking symref `git symbolic-ref --short refs/remotes/origin/HEAD`,
(3) remote symref via `git ls-remote --symref origin HEAD` (only when source 2 returns an error
— i.e. the symref is absent; git < 2.48 without followRemoteHEAD, fresh/shallow clone, or
`followRemoteHEAD=never`; ADR-2026-10-30),
(4) literal `main`. The forge name is authoritative and is never cross-checked against the symref
(vault note `forge-anchoring-branch-name-must-be-unconditional-not-cross-checked-2026-08-19`). The
report header prints `origin/<nome real>` — not necessarily `origin/main` (A7, ADR-2026-10-12).
When `gh` is available and the origin remote points to GitHub, a **single** `gh pr list --state all`
query provides the primary signal (ADR-2026-10-03, D1 order: open PR → keep; MERGED PR containing
tip → delete; MERGED PR with commits after → keep; MERGED PR diverged → keep; closed PR → review;
no upstream → keep, even when a PR merged into a non-default base exists; no PR with upstream →
content heuristic). On degradation (no `gh`, non-GitHub remote, error, or truncated response) the
content heuristic below applies and `branch prune` prints one line naming the cause. The
pending-work warning of `push`/`ship` uses the same evaluation but degrades silently, so that a push
without `gh` does not gain an extra line. The command reports the decision for **every** local branch, always,
with a reason. It does not remove human judgment from every case: a branch whose only remaining
divergence is doc/config files is flagged for manual review, never deleted automatically (see
"The review_doc_config category" below).

<!-- trackfw-contract: gap reason=forge-pr-signal-not-tested-by-a-script-gate; covered by go-test internal/commands/ D1-cases (branch_prune_forge_test.go); ADR-2026-10-03 D1-D5 -->
<!-- trackfw-contract: gap reason=branch-prune-deletable-decisions-merged_pr+no_own_work+content_identical; tested in branch_prune_forge_test.go TestD1_Case1 and existing TestRunBranchPrune_Apply -->

**`--dry-run` is the default.** Without `--apply`, nothing is ever deleted, even a branch decided
as clearly integrated — the command only reports. `--apply` is the explicit opt-in required to
actually run `git branch -d`/`-D` (see "Deletion: `-d` before `-D`" below).

### `git fetch origin --prune` — best-effort, non-blocking, always warned on failure

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Per `CLAUDE.md` §1 step 1, the command runs `git fetch origin --prune` before evaluating anything.
Unlike `trackfw ship`'s squash-merge check (`ship.go`), which **skips its check entirely** when
fetch fails, `branch prune` **keeps evaluating** against whatever `origin/<default-branch>` ref is already
resolvable locally — offline is a legitimate use case, and skipping evaluation entirely would
regress AC6 (offline must still report, just never delete). Failure prints a warning naming the
fetch failure and only that; it never aborts the command.

A stale `origin/<default-branch>` ref only ever makes the result **more conservative** — never less: it can *miss*
a branch that was in fact integrated since the last fetch (reporting it `keep` when a fresh fetch
would show it `delete`-worthy), but it can never report a branch as deletable that a fresh fetch
would show as pending. This holds because staleness only means `diverg` is computed against an
*older* (but still valid) snapshot of `origin/<default-branch>`'s content — a merge landing later can only
ever remove divergence that a stale ref still sees, never introduce divergence that a fresh ref
would not have shown. Proven with a real-git fixture (`TestRunBranchPrune_RealGitRepo_StaleOriginMain_IsConservativeNotWrong`):
a branch genuinely merged upstream by someone else is reported `pending_work` (kept) while the
local clone's `origin/<default-branch>` is stale after a broken remote URL, and becomes
`content_identical` (deletable) the moment a real fetch succeeds — same branch, same local commits,
only the freshness of `origin/<default-branch>` changed.

### Why not `git branch -d`, and why not a naive `git diff`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`git branch -d` refuses by **ancestry** — with squash-merge as the project's merge strategy,
ancestry never exists, so `-d` refuses *every* integrated branch, teaching users to reach for
`-D`, which deletes without checking anything. A naive bidirectional
`git diff origin/main <branch> --stat` is only correct when `<branch>` is up to date with `main`;
on a **stale** branch it reflects how far `main` has moved, not whether the branch's own work
landed — the exact false positive `detectPendingSquashMerges` (`trackfw ship`, `ship.go:564`)
had before this REQ, which acknowledged a merged PR (#181) as having "unmerged changes" only
because a later PR (#182) had since advanced `main`. As of ML-2A, `detectPendingSquashMerges`
itself calls `evaluateBranchIntegration` (see below) instead of that naive diff — the false
positive is closed.

### The touched-files heuristic — the single shared decision function

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


```
mb      = git merge-base origin/<default-branch> <branch>
touched = git diff --name-only -z mb <branch>                               (what the branch touched)
diverg  = git diff --name-only -z origin/<default-branch> <branch> -- touched  (what still differs there)
```

| `touched` | `diverg` | Decision | Deletable |
|---|---|---|---|
| empty | — | `no_own_work` | yes — the `git branch -d` ancestry false negative |
| non-empty | empty | `content_identical` | yes — the naive-diff stale-but-integrated false positive |
| non-empty | proper subset of `touched`, all doc/config | `review_doc_config` | **no** — flagged for manual review (see below) |
| non-empty | equal to `touched` (all doc/config), or any non-doc/config file anywhere | `pending_work` | no — named in the report |
| (merge-base fails) | — | `no_merge_base` | no — refuses, unrelated history or bad ref |

### The `review_doc_config` category — flagged, never auto-deleted, requires a PROPER subset

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`CLAUDE.md` §1's own manual procedure treats a divergence limited to doc/config files (its
worked example: only `CLAUDE.md` diverges) as "housekeeping, apagar" — but that step assumes a
**human already reading the diff** before acting. A destructive command has no human in the loop
by construction, so this command deliberately narrows that step: a branch whose `diverg` is
**every file doc/config** (never mixed with even one non-doc/config file) is classified
`review_doc_config`, reported with action `review` (not `delete`, not `keep`'s plain wording), and
is **never** offered for deletion by `--apply` — regardless of how confident the classification is.

**`review_doc_config` additionally requires `diverg` to be a PROPER subset of `touched`**
(`len(diverg) < len(touched)`) — not merely "all doc/config". `diverg` is always a subset of
`touched` by construction (the second `git diff` is scoped `-- touched`), so a proper subset means
at least one file the branch touched *did* land in `main` — genuine partial integration, with
doc/config residue left over. When `diverg == touched`, **nothing** from the branch reached `main`
at all; that is `pending_work`, regardless of file type. This was corrected in ML-1C after an
audit found the original rule (any diverging file set that happened to be all doc/config)
misclassified a branch with brand-new, never-merged documentation as `review_doc_config` —
"probable housekeeping, confirm and delete manually" is materially wrong advice about real,
unmerged work, even though the branch itself was never at risk of being auto-deleted (the
failure-closed guarantee held; the *advice* was wrong).

"Doc/config" is decided by `isDocOrConfigPath` in the binary: the existing doc-path check (`docs/`, `vault/`, or a `.md`
extension) plus a conservative, best-effort list of non-runtime config extensions
(`.yaml`, `.yml`, `.json`, `.toml`, `.ini`, `.cfg`) and filenames (`.gitignore`,
`.gitattributes`, `.editorconfig`, `trackfw.yaml`, `LICENSE`). Misclassification here can never
cause a deletion — a file wrongly counted as doc/config only changes whether a *kept* branch is
reported as `review_doc_config` or `pending_work`; a single non-doc/config file anywhere in
`diverg`, or `diverg` equal to `touched`, keeps the branch in `pending_work`.

The report groups these branches into a summary line separate from the `--apply`/dry-run delete
summary: `N branch(es) need manual review (never auto-deleted): <names>`. Review decisions include:
`review_doc_config` (content heuristic — only doc/config diverges), `closed_pr` (PR closed without
merge), and `merged_head_absent` (merged PR head commit not available locally).

Both `diff` calls use `-z` (NUL-separated, unquoted paths) — without it, a filename with a space
or non-ASCII byte would be mis-split by the pathspec on the second call, silently narrowing
`diverg` to nothing and deleting a branch with real pending work in that file.

This decision function — `evaluateBranchIntegration` (Go) — is the **single shared implementation**.
`trackfw ship` and `trackfw push`'s `detectPendingSquashMerges` (`ship.go`) routes through
`evaluateBranchWithForge` (ADR-2026-10-03 D4/A6, `branch_prune_forge.go`) for each remote candidate
returned by `git branch -r --no-merged origin/<default-branch>`. It warns when the decision is:
- `pending_work` (content heuristic — no forge signal, or degraded)
- `commits_after_merged_pr` (D1 case 2: commits added after the merged PR head)
- `diverged_from_merged_pr` (D1 case 2b: rebased or amended after merge)

It is **silent** for `merged_pr` (case 1 — already integrated, no warning needed) and `open_pr`
(case 0 — normal unmerged branch). All other decisions (`no_own_work`, `content_identical`,
`review_doc_config`, `no_merge_base`, `eval_error`) stay silent, same as before. This is
advisory-only (never blocks the commit/push), unlike `branch prune`, which is destructive; the
two commands share the evaluation function but not its consequences.

<!-- trackfw-contract: gap reason=detectPendingSquashMerges-forge-signal-not-tested-by-script; covered by go-test TestAC6_DetectPendingSquashMerges_SilencesForMergedPR (ship_test.go); ADR-2026-10-03 D4/A6 -->

### Always-kept branches — never evaluated for deletion, never candidates

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


- **The default branch** (resolved name — `main` when forge/symref is unavailable) — evaluating it
  against `origin/<default-branch>` would trivially report `no_own_work` (its own merge-base
  against itself is its own tip) and offer to delete the branch the user is meant to keep. Excluded
  by the resolved `defaultLocalName` (`resolveDefaultBranchWithSource`, `branch_prune_forge.go`)
  before the heuristic ever runs — the highest-severity failure mode this command guards against.
- **The current branch** — via `git symbolic-ref --quiet --short HEAD` (empty on detached HEAD).
- **Any branch checked out in another worktree** — via `git worktree list --porcelain`, parsing
  the `branch refs/heads/<name>` line (not the human-readable format).

With `--apply`, current-branch and worktree status are **re-checked immediately before each
delete**, not just during the report phase — belt-and-suspenders against the branch changing
state mid-run.

### Deletion: `-d` before `-D`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`defaultDeleteBranch` (Go), `defaultDeleteBranch` (Node.js), `_default_delete_branch` (Python) try
`git branch -d <name>` first. When the branch also happens to have fast-forward ancestry with
`main` (a plain merge, not a squash), `-d` succeeds on its own — confirming the integration via
git's own independent ancestry check too, at no extra cost. It falls back to `git branch -D
<name>` only when `-d` refuses, the **expected** outcome for squash-merged branches (no ancestry
by construction, per the "Why not `git branch -d`" section above). All safety already lives in
`evaluateBranchIntegration` and the current-branch/worktree re-check immediately before this call
— which flag ultimately performs the deletion carries no additional safety meaning. Both codepaths
are proven with a real-git fixture (pré-v8: in all three CLIs; in v8: the binary only): a plain-merge branch deleted via `-d` alone;
a squash-merged branch where `-d` is first confirmed to fail, then `_default_delete_branch` falls
back to `-D` and succeeds).

### Offline / no remote — fails closed

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


The only ref this command consults is `origin/<default-branch>` (the ref resolved by
`resolveDefaultBranchWithSource`), checked once via `git rev-parse --verify -q <defaultRemoteRef>`
**after** the best-effort fetch above (`runBranchPrune`, `branch_prune.go`). If it cannot be
resolved at all (no remote configured, or `origin/<default-branch>` was never fetched even before
this run), the **whole command** refuses and deletes nothing — no fallback to a local `main`. The
human-readable reason goes to stdout; a bare `branch prune: origin/<default-branch> not resolvable`
goes to stderr (mirroring `trackfw branch new`'s stdout/stderr split), exit 1.

### Command surface

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


| Element | Value |
|---|---|
| Invocation | `trackfw branch prune [--remote] [--apply]` |
| `--apply` | Actually delete branches decided as integrated. Default: report only, delete nothing (equivalent to an implicit `--dry-run`) |
| `--remote` | Also evaluate and, with `--apply`, delete remote branches from `origin` whose `merged_pr` decision is confirmed against the forge (see `--remote` subsection below). Without `--apply`, reports only |
| Exit 0 | Ran to completion — includes the case where `--apply` deleted zero branches |
| Exit 1 | `origin/<default-branch>` unresolvable (offline with no prior fetch, no remote, never fetched), or local branch listing failed |
| Deletion (local) | `git branch -d`, falling back to `-D` only when `-d` refuses (see above); only for branches decided `no_own_work` or `content_identical`, and never the current/worktree/default branch, and never `review_doc_config` |
| Deletion (remote) | `git push --force-with-lease=refs/heads/<b>:<sha> origin :refs/heads/<b>`; only for branches decided `merged_pr` against the remote tip; see `--remote` subsection |

### `--remote` — remoção de branches integradas no origin (ML-1B, REQ-2026-10-10, ADR-2026-10-12)

<!-- trackfw-contract: gap reason=branch-prune-remote-nao-testado-por-gate-de-script; coberto por go-test internal/commands/ (branch_prune_remote_test.go); ADR-2026-10-12 D1-D6/A1-A9 -->

`--remote` é opt-in explícito (`runRemotePrune`, `branch_prune_remote.go`). Sem `--remote`, nenhuma
chamada escreve no remoto — comportamento idêntico ao atual. Com `--remote` e sem `--apply`, o
comando **apenas relata** o veredito de cada branch remota. O padrão continua sendo dry-run (D1).

**População** — `git for-each-ref --format=%(refname) refs/remotes/origin/` (D2, A8), excluindo:
- `refs/remotes/origin/HEAD` pelo refname completo (A8 — `%(refname:short)` de HEAD seria `origin`,
  não casaria um filtro em `origin/HEAD`);
- a branch padrão resolvida por `resolveDefaultBranchWithSource` (`defaultLocalName`).

Somente `origin` é avaliado; outros remotos degradam com mensagem.

**Único sinal que autoriza remoção remota** — `decision == merged_pr` aplicado ao tip remoto (D3/A6).
A função `deletable()` **nunca** é usada no caminho remoto — ela também aceita `no_own_work` e
`content_identical` (heurística de conteúdo), que o ADR proíbe para o remoto. O caminho remoto
chama `evaluateBranchWithForge(sha, b, "origin/"+b, ...)` passando o SHA recém-lido como ref
(D5), de modo que a avaliação ancora no tip remoto, não no local.

**Exclusões individuais** (a branch é mantida com motivo impresso):
- Branch protegida: `queryProtectedBranches` (`branch_prune_remote.go`) via
  `gh api repos/<owner>/<repo>/branches?protected=true&per_page=100 --paginate` (D6/A4).
- Base de PR aberto: `snapshot.prs[i].BaseRefName` para todos os PRs com `State == "OPEN"` (A3).
- PR aberto de mesmo head: decisão `open_pr` no `evaluateBranchWithForge`.

**Pré-condições que bloqueiam TODA remoção remota na execução** (D4/A5). Se qualquer uma falhar,
nenhuma branch remota é tocada e o relatório imprime a linha
`remote deletion blocked: <causa>` para cada causa (`runRemotePrune`, `branch_prune_remote.go`):

| Pré-condição | Mensagem impressa |
|---|---|
| P1: `git fetch` estourou o prazo | `remote deletion blocked: git fetch timed out (TRACKFW_NETWORK_TIMEOUT)` |
| P1: `git fetch` falhou (outros erros) | `remote deletion blocked: git fetch failed` |
| P2: snapshot do forge indisponível (degradado ou truncado) | `remote deletion blocked: forge PR snapshot unavailable (forge degraded or truncated)` |
| P3: branch padrão não veio do forge (`defaultFromForge == false`) | `remote deletion blocked: default branch could not be read from forge API` |
| A5: URL de fetch ≠ URL de push do `origin` | `remote deletion blocked: fetch URL and push URL for origin differ — remote deletion disabled (A5)` |
| A4: consulta de branches protegidas falhou | `remote deletion blocked: could not read protected branches: <err>` |

**Comando de remoção** (D5, `deleteRemoteBranch`, `branch_prune_remote.go`):

```
git push --force-with-lease=refs/heads/<b>:<sha avaliado> origin :refs/heads/<b>
```

O lease é `refs/heads/<b>` (ref server-side), **não** `refs/remotes/origin/<b>` (tracking local).
Usar o tracking local faria o servidor checar uma ref que não tem, satisfazendo o lease
vaciamente (Wave 0, Seção 5, Direção 1). O SHA é lido uma vez durante a avaliação (D5) e
reutilizado na remoção — sem segunda leitura que abriria janela TOCTOU.

**Skip quando o push é recusado** — se `deleteRemoteBranch` retorna erro:
- Estouro de prazo (`errors.Is(err, netdeadline.ErrTimeout)`):
  `skip <b>: network timeout — remote state uncertain (TRACKFW_PUSH_TIMEOUT)`
- Qualquer outro erro (incluindo `! [rejected] (stale info)` do lease):
  `skip <b>: <err>`

A branch é preservada; o comando continua com as demais.

**Resíduos declarados** (ADR-2026-10-12):
- Somente o remoto `origin` é elegível; outros remotos ficam fora.
- Somente o GitHub é suportado; outros forges degradam na consulta de PRs e bloqueiam em P2 ou P3.
- Ref recriada no remoto entre o fetch e o lease com o **mesmo SHA**: o lease aceita porque o SHA
  coincide — o resultado é o mesmo commit apagado; nenhum trabalho é perdido.
- `git -c alias.p=push p ...` não é reconhecido pelo guard (resíduo do ADR-2026-08-12).
- Configuração `remote.origin.push`/`remote.origin.mirror` com refspec de deleção: não coberta.

### Parity gate

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`scripts/check-branch-prune-parity.sh` (removed in v8.0.0) built a **real** local bare repository as `origin` (no
mock of `git` — see `vault/notes/` precedent, Cenário 50 in `check-gates-falsify.sh`) and asserted
byte-identical stdout/stderr/exit code for:

1. **Dry-run (default)** — reports two integrated branches (one squash-merged same-session, one
   stale-but-integrated after `main` advanced further — the AC2 discriminant) as deletable and a
   genuinely pending branch as kept, but deletes **nothing**; branch count unchanged.
2. **`--apply`** — deletes exactly the two integrated branches, keeps the pending branch and
   `main`.
3. **`--apply` with the integrated branch checked out as current** — never deletes it, reports
   the current-branch reason instead.
4. **Offline** (fresh repo, no remote) — refuses everything, exit 1, deletes nothing.
5. **Review, doc/config-only** — a branch whose only divergence is `README.md` is reported action
   `review` (never `delete`), the manual-review summary line is present, and dry-run deletes
   nothing.
6. **Stale `origin/main`, conservative** — a broken remote URL makes `git fetch origin --prune`
   fail inside the command; a branch genuinely merged upstream by an independent clone (invisible
   to the stale local `origin/main`) is reported `keep`, never `delete`; the fetch-failure warning
   is present.

Era registrado no alvo `parity` de `make quality`. Em v8.0.0, coberto por testes em
`internal/commands/` (`branch_prune_*_test.go`).

## `trackfw barrier`

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


`trackfw barrier <roadmap> --wave <n>` is the deterministic core of the wave-release barrier.
It is **stack-agnostic**: it never assumes a build tool, a test runner or a parity rule. Every
executable check comes from the roadmap itself. The agent-orchestration layer (specialist
inspections for code quality and security) lives in the `/trackfw:barrier` slash command, never
in the binary.

### Command surface

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


| Element | Value |
|---|---|
| Invocation | `trackfw barrier <roadmap> --wave <n>` |
| `<roadmap>` | Basename with or without `.md`, resolved against `wip/` then `done/` under `roadmap_dir` (both `flat` and `by_agent` layouts) |
| `--wave` | Wave **label**, required. Grammar `<integer>[-<suffix>]` — see "Wave label grammar" below. `0`, `2`, `2-bis`, `2-hotfix` are valid; the integer part must be ≥ 0. |
| `--json` | Emit the result document instead of the text report |
| `--trust-local-gates` | Trust the local roadmap content for gate execution without comparing to `origin/main`. Used by the `/trackfw:barrier` slash command. See "Trust and `--trust-local-gates`" below. |
| Exit 0 | `status: "passed"` |
| Exit 1 | `status: "blocked"` — at least one check failed or untrusted (`not_evaluated`) |
| Exit 2 | Usage/resolution error (roadmap not found, wave not found, malformed `--wave`) |

Exit code 2 is **not** `blocked`: a barrier that could not be evaluated is distinct from a
barrier that evaluated to a failure. The binary enforces this distinction.

**Exit-2 messages must be specific.** The message on `stderr` must name the unresolved entity —
the roadmap basename that could not be found, or the wave number that does not exist in the
roadmap. A generic parser error ("invalid choice", "unknown command") does not satisfy the
contract: it is indistinguishable from the CLI not implementing `barrier` at all, which makes any
exit-2 assertion vacuously true before implementation. This is the exact false positive found
while characterizing the contract in ML-1A; see
`vault/notes/barrier-contract-xfail-false-positive-2026-07-29.md`.

All exit-2 messages are **pinned literally** (Go-only in v8, which has a single implementation).
`<roadmap-arg>` is the argument exactly as the user typed it, with no `.md` normalization;
`<roadmap-file>` is the resolved basename including `.md`:

```
trackfw barrier: roadmap "<roadmap-arg>" not found in wip/ nor done/ under <roadmap_dir>
trackfw barrier: wave <label> not found in roadmap "<roadmap-file>"
trackfw barrier: malformed wave heading at line <n>: "<token>" is not a valid wave label
trackfw barrier: invalid --wave "<value>" — not a valid wave label
trackfw barrier: unterminated code fence starting at line <n>
```

The fifth message — an unterminated code fence anywhere in the roadmap — was added in REQ #476
(ML-2A). The check runs **before** wave resolution: a fence that opens before the requested
wave heading would otherwise hide the heading, producing `wave not found`, which is the wrong
message. `<n>` is 1-based, matching the `FenceMaskCheck` contract in `roadmapdoc`. With `--json`
the command still exits 2 without emitting a document.

Pinning the text matters because these messages are the only observable difference between "the
CLI does not implement barrier" and "barrier ran and could not resolve its input". A runtime that
paraphrases them would satisfy its own tests while producing a different observable result.

The third message was added when the wave label grammar was introduced. Before that it was
Before v8.0.0, **the label was unpinned and all three runtimes diverged**: Go said `%q is not a valid wave number`, Python said
`number {token!r} is not parseable`, and Node.js dumped the whole line without naming the cause at all.
`<token>` is the captured label, **never** the whole line — a caller must be able to tell which token was rejected. `<n>` is 1-based. After ML-1D (REQ #392) this message is a **warning** emitted
to `stderr` (cascade isolation — no longer triggers exit 2). After ML-1E (REQ #392) the same
information also appears in the `wave_headings` check failures in the `--json` output, and the
overall verdict is `"blocked"` (exit 1) rather than `"passed"`. The message format is unchanged.

The fourth message — an invalid `--wave` **argument**, as opposed to a malformed heading in the file —
was pinned for the same reason, one round later. Leaving it unpinned produced three texts again:
`invalid --wave "X" — not a valid wave label` (Go), `invalid --wave value: "X" (must be a valid wave
label, e.g. 1, 2-bis)` (Node.js), `malformed --wave value: "X" is not a valid wave label` (Python).
The pinned text is Go's. Both other runtimes align to it. `<value>` is the argument exactly as the
user typed it.

**JSON whitespace is normalized by the gate, key order is not.** `scripts/check-barrier.sh` strips
formatting differences before diffing (Go emits compact JSON, Node.js and Python emit spaced), so
`"wave":"1"` and `"wave": "1"` are equivalent for parity purposes. It deliberately does **not**
`sort_keys` — declaration order is part of the contract. Do not "fix" the spacing.

### Reentrance detection (ML-1A, #485)

<!-- trackfw-contract: gap reason=contenção de reentrada; comportamento Go-only nesta versão (v8 tem implementação única em Go) -->

`trackfw barrier` propagates a **reentrance stack** to the child processes that execute gates.
This prevents a gate that calls `trackfw barrier` on the same `(roadmap, wave)` pair from
recursing without limit.

#### Environment variable: `TRACKFW_BARRIER_STACK`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida; comportamento coberto por TestBarrierReentry_T* em internal/commands/barrier_reentry_test.go -->

The stack is carried via the environment variable `TRACKFW_BARRIER_STACK`, whose value is a JSON
array of objects:

```
[{"roadmap":"<abs-path>","wave":"<label>"},...]
```

- **`roadmap`** — absolute path, normalised by `filepath.EvalSymlinks` so that symlinks to the
  same file produce the same key.
- **`wave`** — normalised label `"<integer><suffix>"` (no hyphen), so `"1b"` and `"1-b"` are the
  same key, matching `SplitWaveLabel`'s normalisation.

The current barrier process does **not** call `os.Setenv`. The variable is only injected into the
child processes that run gates (`runGateCommand` passes an explicit env slice built by
`buildChildEnv`).

#### Checks and messages

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida; mensagens pintadas em barrier_reentry_test.go T5 e T6 -->

All three checks happen after the wave is found (wave-not-found error takes precedence) and
before any other evaluation:

1. **Malformed stack** — `TRACKFW_BARRIER_STACK` is present but not valid JSON:

```
trackfw barrier: TRACKFW_BARRIER_STACK is malformed: <json-error>
```

2. **Reentrant call** — the current `(roadmap, wave)` key is already in the stack:

```
trackfw barrier: reentrant call — <roadmap-basename> wave <label> is already being evaluated by an enclosing barrier
```

3. **Depth limit exceeded** — `len(stack) >= 4` (the backstop for reentrance via indirection):

```
trackfw barrier: evaluation depth limit exceeded (<n> nested barriers) — possible reentrant call via indirection
```

All three messages use **exit 2** (usage/resolution error, same as wave-not-found). The three
runtimes must emit the text byte-for-byte on `stderr`. `<n>` is the current stack length at the
time the limit fires.

#### Backstop depth (N=`barrierMaxDepth`=4)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida; coberto por TestBarrierReentry_T5_DepthLimitBackstop -->

The limit is defined as `const barrierMaxDepth = 4` in `internal/commands/barrier.go`.
N=4 was calibrated from the acervo (Wave-0 threat model, ML-0A). The deepest observed
legitimate chain is length 2 (outer barrier → gate `make quality` → `check-barrier.sh` →
inner barrier over a fixture). At depth 2 the stack length before push is 1. The backstop fires
at `len(stack) >= barrierMaxDepth`, giving 3 levels of headroom above the observed maximum.

If a legitimate flow needs a stack depth ≥ `barrierMaxDepth`, the constant must be revised
in `barrier.go` and this document updated consistently.

#### Residual — env-clearing and direct variable override (declared, no containment)

<!-- trackfw-contract: none reason=resíduo declarado sem contenção (Wave-0 threat model, ML-0A); não há gate — contramedida seria mais custosa que o defeito no cenário delimitado -->

`env -i`, `sudo -i`, `docker run` without `-e`, and `ssh` discard `TRACKFW_BARRIER_STACK`.
Since **both** the per-key check and the depth backstop depend on this variable, neither defence
functions under env-clearing. Recursion becomes unlimited again.

Direct variable override achieves the same effect: `TRACKFW_BARRIER_STACK=` (empty string),
`TRACKFW_BARRIER_STACK=null`, or `TRACKFW_BARRIER_STACK=[] cmd` all produce an empty or
nil stack and bypass both checks. The variable name is visible in `--help` output and in this
document; an author who sets it is bypassing the protection intentionally.

Alternative backstops were evaluated (PPID chain inspection, lock files) and rejected for
portability cost or adverse side-effects. This residual is **declared and unmitigated**.
A benign author does not write `env -i trackfw barrier <same-roadmap>` as a gate; an author who
does so is bypassing the protection intentionally.

### Wave label grammar

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


A wave label is `<integer>[[-]<suffix>]`:

| Element | Rule |
|---|---|
| Integer part | One or more digits, value ≥ 0. Required. |
| Suffix | Optional. An optional `-` followed by `[a-zA-Z0-9]+` — case-insensitive. |

Valid: `0`, `1`, `2`, `2-bis`, `2-hotfix`, `10-a2`, `1b`, `3-Py`. `0` is the Wave 0 threat-model
convention (ROADMAP-2026-08-22-wave-0-de-modelo-de-ameaca-no-harness-e-o-asset-do-arquiteto-ensina-trackfw-push,
ML-1A). Invalid: `X` (no integer part), `abc` (no integer part), `-bis` (no integer), `2-` (empty
suffix), `2-bis-ter` (two suffixes). Negative integers (`-1`) are already excluded by the regex,
which has no sign — the `>= 0` bound only rejects a malformed grammar match, it never has a
negative integer to reject in practice.

**The hyphen before the suffix is optional** (ML-1D, REQ #392): `1b` and `1-b` are both valid and
compare as equal. `SplitWaveLabel` strips the leading hyphen from the remainder if present, so
`SplitWaveLabel("1b") == SplitWaveLabel("1-b") == (1, "b")` and `CompareWaveLabels("1b", "1-b") == 0`.
This means `--wave 1-b` resolves `## Wave 1b` (and vice-versa) in the roadmap.

Regex, pinned: `^## Wave (\d+(?:-?[a-zA-Z0-9]+)?) ` — the trailing space is part of rule 1 and is
preserved. The strict validator applied to the captured token: `^\d+(?:-?[a-zA-Z0-9]+)?$`.

**Labels are distinct identities.** `--wave 2` matches `## Wave 2 ` and **never** `## Wave 2-bis `.
There is no prefix or fuzzy matching: a label either matches exactly or it does not.

**Ordering** — used only where waves must be listed or compared, never to infer that one wave gates
another:

1. Compare the integer parts numerically.
2. On a tie, a label with no suffix precedes a label with a suffix.
3. On a tie between two suffixes, compare the suffixes lexicographically.

So `2` < `2-bis` < `2-hotfix` < `3`.

**Why the suffix exists.** A corrective wave appended *after* an earlier wave was already executed and
committed needs a label that signals the correction without renumbering the following waves, which are
already cited in commit messages. Observed in the roadmap
`install-pula-artefato-desatualizado-em-vez-de-abortar` (PR #86): the cross-audit of Wave 2 required a
convergence wave, and the barrier rejected **all four waves** with `malformed wave heading`.

**A heading outside this grammar is isolated, not aborting (ML-1D/ML-1E, REQ #392).** ADR-2026-07-29
decision 16 previously required aborting the entire document (exit 2). That decision was emended by
ADR-2026-09-18 decision 12: `ParseWaves` now collects each malformed heading as a `MalformedWave`
entry and continues parsing. The barrier: (a) prints each malformed-wave warning to `stderr`; (b)
records each malformed heading as a failure in the `wave_headings` check; (c) evaluates the valid
waves normally. The `wave_headings` check is blocked whenever malformed headings exist, so the
overall result is never `"passed"` — exit 1, not exit 2.

MLs inside malformed waves are **fail-safe closed** at two levels: (1) the `wave_headings` check
is `blocked` whenever any `MalformedWave` exists, preventing a `status: "passed"` verdict; and
(2) `HasUnfinishedMLs` counts any `MalformedWave` as unfinished work — belt-and-suspenders.
`--wave X` still exits 2 — that is the invalid `--wave` **argument** rejection at
flag-validation time, not a parse event. See ADR-2026-07-29 decision 16 emenda ML-1E and
ADR-2026-09-18 decision 12.

#### Detection is a full pre-pass — pinned

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


Two regexes are required, and **the order of operations matters more than the regexes**:

| Regex | Role |
|---|---|
| `^## Wave (\S+) ` | **Broad detector.** Decides "this line is a wave heading". |
| `^\d+(?:-?[a-zA-Z0-9]+)?$` | **Strict validator**, applied to the token the broad detector captured. |

A line that matches the broad detector but fails the strict validator is a **malformed wave heading**.
It is recorded as a `MalformedWave` and a warning is emitted to `stderr`; parsing continues (cascade
isolation, ML-1D). Without the broad detector, a strict-only regex would simply not match
`## Wave X — ...`, the line would be treated as "not a wave heading at all", and the malformed
heading would silently disappear — taking the regression test with it, since the heading would
never be seen.

**The scan must visit every heading in the document before resolving the requested label, and must
not break early on a match.** This sentence is the contract, not an implementation hint. The
early-break bug class (stopping parse at the target wave) causes malformed headings **after** the
target to be missed entirely — their stderr warning would be absent. The vacuity guard in
`check-barrier.sh` Scenario 9 detects this by asserting `stderr` is non-empty. Measured before ML-1D:

| Malformed heading position | Expected (after ML-1D) | Go |
|---|---|---|
| Before the target wave | exit 0/1 (wave evaluated) + stderr warning | exit 0/1 |
| **After** the target wave | exit 0/1 (wave evaluated) + stderr warning | exit 0/1 |

Any test of this behavior must cover **both positions**. A test at the "before" position alone is
vacuous with respect to the early-break bug (a parser with early-break would still produce the
before-position warning, so the test would pass while the bug survives).

#### Ordering has no call site — helper is optional

<!-- trackfw-contract: gap reason=a seção fixa fato falsificável (Go tem compareWaveLabels coberto por teste unitário) e uma exigência positiva ("não fixe esta assimetria em nenhuma direção"), mas nenhum gate prova isso; antes da v8 o texto citava que Node.js e Python declinaram implementar compareWaveLabels — desde a v8 existe só o binário Go; a lacuna persiste: nenhum gate verifica o comportamento de ordenação de waves no binário -->


No runtime currently lists or compares waves; `--wave` resolution is exact-match only. The ordering
rule above stays **normative** — it applies the moment a listing surface appears — but implementing a
comparator is **optional** until then. Go has `compareWaveLabels` covered by unit tests, which proves
the rule is implementable; Node.js and Python correctly declined to add one rather than ship dead
code. Do not "fix" this asymmetry in either direction: adding dead comparators to two runtimes is not
parity, and deleting Go's loses the tested proof.

### States

<!-- trackfw-contract: gate=scripts/check-barrier.sh partial=os estados pending e running só aparecem mid-run ou em documento abortado; os cenários do gate comparam apenas o documento JSON final (passed/blocked), nunca um snapshot mid-run; not_evaluated cobre o caso do gate não confiável e os cenários 14-17 do check-barrier.sh verificam esses casos -->


| State | Meaning |
|---|---|
| `pending` | Check declared but not yet evaluated (only ever appears mid-run, and in `--json` when a preceding check aborted the run) |
| `running` | Check currently executing (text output only; never present in a final JSON document) |
| `passed` | Check evaluated and green |
| `blocked` | Check evaluated and red |
| `not_evaluated` | Check skipped because the roadmap is not trusted for gate execution (see "Trust and `--trust-local-gates`" below). Never `passed`. |

The wave-level `status` is `passed` only when **every** check is `passed`; otherwise `blocked`.
`not_evaluated` is not `passed` — a wave with an untrusted `gates` check reports `status: "blocked"`
and exits 1, so the architecture does not allow an unevaluated gate to release a wave silently.

### Trust and `--trust-local-gates`

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->

`trackfw barrier` determines whether a roadmap's gates can be trusted before executing them. This
is the defense against the PR-vector: a contributor who opens a PR containing a hostile roadmap
can cause the maintainer to execute arbitrary shell commands by running `trackfw barrier` during
review. Decision: ADR-2026-08-23.

#### Discriminant (AC4, AC11)

<!-- trackfw-contract: gap reason=o discriminante origin/main é documentação de decisão de desenho (ML-2A); nenhum gate de shell exercita especificamente o discriminante — isso é responsabilidade dos testes unitários Go (TestRoadmapTrustForGates_*) -->

The discriminant is **git**: a roadmap whose content **differs from `origin/main`**, or that **does
not exist in `origin/main`**, is untrusted for gate execution. The comparison is byte-for-byte.

`HEAD` is NOT the discriminant. A roadmap added by a PR contributor is already committed on the
PR branch; a HEAD-comparison would mark it as trusted, closing usability without closing the
PR-vector.

#### `--trust-local-gates` flag (AC12, AC15)

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->

The flag `--trust-local-gates` bypasses the trust check and executes gates from local content.
It is injected by the `/trackfw:barrier` slash command and is intended for the dominant flow:
the project architect evaluating a wave in their own repository during implementation, where the
roadmap is legitimately modified locally and not yet committed to `origin/main`.

The CLI direct (`trackfw barrier <roadmap> --wave <n>`) does NOT include the flag by default.
This is intentional: the PR-review flow — a maintainer running the barrier on a contributor's
roadmap — uses the direct CLI and gets protection without having to remember to ask for it.

**Rationale for this separation (AC5):** a flag required on every invocation becomes habit. A
guard that requires conscious opt-in for the dangerous case stays effective. The dominant
(safe) flow is frictionless; the rare (risky) flow requires one more word.

#### not_evaluated cases (fail-closed posture)

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->
<!-- trackfw-contract: gap reason=não há gate de shell que simule ausência de remote ou falha de git invocation — seriam testes de integração dependentes de ambiente -->

The trust check is **fail-closed**: gates execute **only** when the roadmap content is proven
byte-for-byte identical to `origin/main`. Every other condition — including errors — yields
`status: "not_evaluated"`. There are no fail-open cases.

| Case | `not_evaluated` reason string |
|---|---|
| `git` binary not found in PATH (spawn failure) | `git not found in PATH` |
| Not a git repository (git ran but exited non-zero) | `not a git repository` |
| `git rev-parse --show-toplevel` fails | `cannot resolve git repository root` |
| Cannot compute relative path to roadmap | `cannot compute relative path to roadmap` |
| `refs/remotes/origin/main` ref not available (no remote, not fetched) | `origin/main ref not available` |
| Roadmap path not present in `origin/main` | `roadmap is not committed in origin/main` |
| `git show` of the roadmap from `origin/main` fails | `cannot read roadmap from origin/main` |
| Local content differs from `origin/main` content | `roadmap content differs from origin/main` |

The only exit from `not_evaluated` into gate execution is proof of byte-identical content — one
code path, one `trusted: true` return. Use `--trust-local-gates` to bypass for WIP roadmaps.

#### Pinned failure strings for `not_evaluated` (AC3, AC6, AC7)

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->

When the trust check refuses gate execution, the `gates` check gets `status: "not_evaluated"` and
exactly one entry in `failures`. The `commands` array is still populated from `parseGates` so the
operator can see what would have been executed. All eight pinned strings:

```
gates not evaluated: git not found in PATH — install git to evaluate local gates
gates not evaluated: not a git repository — pass --trust-local-gates to evaluate local gates
gates not evaluated: cannot resolve git repository root — pass --trust-local-gates to evaluate local gates
gates not evaluated: cannot compute relative path to roadmap — pass --trust-local-gates to evaluate local gates
gates not evaluated: origin/main ref not available — pass --trust-local-gates to evaluate local gates
gates not evaluated: roadmap is not committed in origin/main — pass --trust-local-gates to evaluate local gates
gates not evaluated: cannot read roadmap from origin/main — pass --trust-local-gates to evaluate local gates
gates not evaluated: roadmap content differs from origin/main — pass --trust-local-gates to evaluate local gates
```

Note: "cannot read local roadmap file" was removed (F1 — the trust function now receives the
already-read buffer as a parameter; re-reading is no longer needed, so this path is unreachable).
"git not found in PATH" was added (F5 — spawn failure is now separated from git exit-nonzero).

The binary emits these byte-for-byte. The text report symbol for `not_evaluated` is
`✗` (same as `blocked`) — only one symbol, the status string carries the distinction.

#### AC13 — The slash command lives in the repository (declared residual)

<!-- trackfw-contract: gap reason=AC13 é um residual declarado de segurança (ML-2A, ADR-2026-08-23 §4.1 e §4.2); não existe gate que valide essa mitigação — a proteção é code review do diff, não um script -->

The `/trackfw:barrier` slash command (`.claude/commands/trackfw/barrier.md`) is version-controlled
in the same repository. A hostile PR contributor can **edit the slash command** to include
`--trust-local-gates` and recover gate execution via the slash command interface.

This is a **declared and accepted residual**. The CLI cannot verify the provenance of the
`--trust-local-gates` flag: a flag from a hostile slash command, a hostile `Makefile`, a hostile
CI step, and the maintainer's own conscious invocation are all indistinguishable in `argv`.
Checking `.claude/commands/trackfw/barrier.md` against `origin/main` doesn't help — the CLI never
reads that file; the agent reads and executes it.

**Sibling surfaces in the same residual class** (named by the ML-4A barrier review, 2026-08-23):
version-controlled Claude hook scripts wired from the project's `.claude/settings.json`, project
`Makefile` targets, and any CI step. All of them run maintainer-side from a PR checkout without
passing through the CLI, and none is verifiable by the CLI for the same reason as the slash command.
The hook surface is **broader** than the gate one: it does not require running `trackfw barrier` at
all.

**The protection against this residual is the same as the protection against a hostile
`Makefile` or CI workflow in a PR: the maintainer reads the diff.** Editing the slash command
in a PR is an observable change in the diff, under the same code-review boundary that governs
all other infrastructure files. This residual is already named in ADR-2026-08-23 §4.1 and §4.2.

**Consequence for the `/trackfw:barrier` slash command:** the command includes a warning that
`--trust-local-gates` must NOT be passed when reviewing a third-party PR's roadmap. The
maintainer who wants to consciously evaluate a PR's gates can pass the flag explicitly to the
CLI, knowing what they accept.

### Roadmap parsing rules (string-level — no heuristics)

<!-- trackfw-contract: gate=scripts/check-barrier.sh partial=regras 3, 4 e 5 são exercitadas pelos cenários isolated-check do gate; a regra 6 (fence não-terminado) tem cenários Go: internal/commands/barrier_fence_test.go · internal/commands/roadmap_show_fence_test.go · internal/generators/roadmap_fence_test.go · internal/serve/api_board_test.go · internal/validator/validator_unterminated_fence_ml3b_test.go · internal/roadmapdoc/fencecheck_test.go; "ML cujo corpo não pode ser delimitado" é letra morta: ParseMLs nunca falha -->


These are literal parsing rules. The binary implements them.

1. **Wave heading.** A wave starts at a line matching `^## Wave <label> ` (H2, the literal word
   `Wave`, the **label**, then a space). The wave ends at the next `^## ` line or EOF. See
   "Wave label grammar" below — the label is not necessarily an integer. **Fence-aware
   (#470):** both readings consult the same mask as rule 2 — a `^## Wave <label> ` line inside
   a fenced code block does not open a wave, and a `^## ` line inside one does not end the
   preceding wave. Until #470 this rule was the only one outside the fence mask, and the
   asymmetry was load-bearing in the wrong direction: the wave is the OUTER block, so a `## `
   inside a fence closed it before rule 2's fence awareness could apply to the MLs inside.
2. **ML heading.** Inside a wave, an ML starts at a line matching `^### ML-` (H3). The ML ends
   at the next `^### ` or `^## ` line or EOF. **Fence-aware (ADR-2026-08-29, decision 7):** a
   line matching this pattern **inside** a fenced code block is not a real ML heading — see
   "Contrato gerador↔`barrier`: dialeto e vocabulário" below for the fence rule.
2-bis. **CRLF normalization boundary (ML-3C, REQ-2026-08-28).** Roadmap content is split into
   lines once, and a trailing `\r` is stripped at that boundary (`splitRoadmapLines`) — never
   per-regex. All markers below therefore see LF-terminated lines regardless of the file's
   line endings.
   (Pré-v8: the boundary was `splitRoadmapLines` in Go/Node, `_split_roadmap_lines` in Python.
   The normalization was only *load-bearing* in Node — JavaScript's `.` excludes `\r`, so the
   regex failed to match CRLF lines. Go's RE2 `.` includes `\r`; comparisons go through
   `strings.TrimSpace`. In v8 the Go implementation applies the same stripping.)

3. **ML completion.** An ML is complete when its body contains a line, **at column 0,
   outside any fenced code block, and outside any HTML comment block (`<!-- … -->`)**,
   matching `^\*\*Status:\*\*`, and the **first whitespace-delimited token** of the remainder
   — after Unicode NFD normalization and combining-mark stripping (diacritics folded) and
   case-folding — is one of the closed vocabulary `✅` / `done` / `concluído` (ADR-2026-08-29,
   decision 3). This replaced substring matching (`contains(marker, "✅")`) precisely because
   substring accepted `**Status:** ⬜ Pendente ✅` as complete — see "Contrato gerador↔`barrier`"
   below for the full rule and its history. Any other first token (`⬜`, `🔄`, `❌`, or any word
   outside the closed vocabulary) is incomplete. Absence of a `**Status:**` line at column 0
   outside a fence and outside an HTML comment is incomplete. A `**Status:**` forged inside
   `<!-- … -->` is invisible to this rule — it cannot satisfy `mls_complete` or initiate a wave
   for `ml_scope` (AC9, ADR-2026-10-31).
4. **Acceptance evidence.** Inside an ML, the acceptance block starts at a line, **at column 0,
   outside any fenced code block, and outside any HTML comment block (`<!-- … -->`)**, matching
   `^\*\*(?:Acceptance criteria|Crit[eé]rios de aceite):\*\*` — both the English and the
   Portuguese header are accepted (ADR-2026-08-29, decisions 1–2; English is canonical,
   Portuguese has no removal date) — and ends at the next `^\*\*` line or at the ML boundary.
   Every line in that block matching `^- \[ \]` is unmet evidence. The ML has evidence only
   when the block exists, is non-empty, and contains zero `- [ ]` lines outside fences and
   outside HTML comments. **An ML with no acceptance block at all is `blocked`, not vacuously
   passed.** A `- [x]` criterion forged inside `<!-- … -->` is not counted as Met (AC9,
   ADR-2026-10-31; closes the T4 residual from REQ-2026-08-29).
5. **Wave gates.** Gates are declared per wave by a `**Gates da wave:**` or `**Wave gates:**`
   line followed by a fenced ```` ```bash ```` block. Each non-empty, non-comment line in that
   block is one gate command, executed from the repository root, in declaration order.
   Both forms are accepted by the parser (bilingual contract, ADR D1, ADR-2026-11-08); the
   accepted set is exactly `{"**Gates da wave:**", "**Wave gates:**"}` — both are case-sensitive,
   no other spellings are accepted.
   **A wave must have at most one gate header outside fences and comments.** If a wave contains
   two or more valid gate headers (in any combination of PT/EN) outside fenced code blocks and
   HTML comments, the barrier fails with an error naming both line numbers (D3,
   ADR-2026-11-08):
   `duplicate gates header: lines N and M both declare a gates block outside fences and comments — use exactly one gates header per wave (ADR D3)`
   **The gate header marker must not be inside a fenced code block** (F1, REQ #491)
   or **inside an HTML comment block** (`<!-- … -->`) (AC11, ML-3C, REQ-2026-10-31). A marker
   whose column 0 is inside a multi-line HTML comment is silently skipped — the scan continues
   so that a real marker later in the same wave is still found. A marker block
   entirely inside `<!-- … -->` produces zero gates, not a malformed-block error.
   **Prose is allowed between the marker and the fence** (#460): blank lines, blockquotes and
   paragraphs are skipped. 🔴 The search stops at the **next heading** (`## ` or `### `) — without
   that bound it would adopt a ```` ```bash ```` fence belonging to another section, such as an
   example inside an ML body, and the product would run a command nobody declared as a gate.
   A marker with no fence before the next heading is a malformed block, and the message says so
   instead of blaming the gate's content.
   A wave with no gate header outside a fence or HTML comment declares zero gates
   — that is legal and yields a `gates` check with `status: "passed"` and an empty `commands`
   array. The barrier **never** invents a gate.
   **D8 — fail-closed on anomalous masks (ADR-2026-11-08):** if an unclosed code fence or an
   unclosed HTML comment spans any part of the wave boundary, `ParseGatesLines` returns a
   non-nil error instead of silently returning zero gates. This is the "gate never disappears in
   silence" guarantee. Concretely, before scanning for the gate header, the parser runs two
   checks using the full-document fence map produced by `scanFences(lines)`:
   - **Fence check:** `openFenceLine` from `scanFences` is non-zero (fence never closed in the
     full document) and `openFenceLine-1 < waveEnd` — the unclosed fence starts before the wave
     boundary. This catches the unclosed-fence scenario (an unclosed ```` ``` ```` swallows the
     gate header).
   - **HTML comment check:** `HTMLCommentMaskCheck(lines, fenced, waveEnd)` returns a non-zero
     open line — an `<!--` opened within `[0, waveEnd)` never closes. This catches red-team
     scenario D1 (unclosed `<!-- … -->` masks the gate header entirely).
   Note: A1 is a j-loop fix (`fenced[j] || htmlMask[j]` guard in `boundGateFence`), independent
   of D8. It prevents a masked ```` ```bash ```` from being mistaken for the gate fence opener.
   A2 (outer fence skips to later ```bash) was reachable before ML-2L; after ML-2L mecanismo B,
   `boundGateFence` stops at the FIRST fence opener regardless of tag, so a document with an
   outer example fence before the gate fence now produces a fence-tag error rather than adopting
   the later bash fence. The legal layout is: ```bash gate block first, outer example fence after.
   Per-surface consequences:
   - `barrier` with unclosed `<!--` (measured): `ParseGatesLines` returns error → `usageExit` →
     **exit 2, stderr message, no JSON output** (even with `--json`).
   - `barrier` with unclosed fence: D8's fence-check branch is **unreachable** from `barrier`'s
     `runBarrier` — the document-level `FenceMaskCheck` call in that function fires first (before
     `ParseGatesLines`) and exits with the same exit-2 message.
   - `validate` with a wip roadmap whose Wave 0 triggers D8: `roadmap_gate_coverage` violation,
     message `"Wave 0 gate block is malformed: <error>"`. `Wave0GateDiagnosisDetail` only inspects
     Wave 0; D8 errors in Wave 1+ are not surfaced by validate.
   - `serve` (live board): does not call `ParseGatesLines`; D8 errors are not surfaced here.
   - `show --json`: D8 errors (e.g., unclosed `<!--` spanning the wave boundary) are captured in
     the per-wave `gates.error` field — the JSON document is still emitted normally (exit 0).
     Unlike `barrier`, `show --json` never exits 2 for a per-wave gate error; the document-level
     `FenceMaskCheck` in `ShowRoadmapJSON` aborts with exit 2 before `ParseGatesLines` is reached
     when the roadmap itself has an unclosed fence, so D8's fence-check branch is unreachable from
     `show --json` as well.
   **E3 — closed fence masking the gate header (ADR-2026-11-08, ML-2F):** a 3-tick fence that
   opens, masks the gate header, and closes — all within the wave — was previously a declared
   residual: `scanFences` returned `openFenceLine=0` (fence IS closed), so D8's fence check could
   not fire and the scenario silently produced zero gates. ML-2F implements the fix: when the
   per-wave scan finds the gate header masked by a closed fence it returns a non-nil error
   (captured in `gates.error` for `show --json`, causes exit 2 for `barrier`). The E3 residual
   is closed. The rule applies only when the wave has **no** unmasked gate header, and covers a
   header inside a closed HTML comment as well; a masked example next to a real header is allowed.
   **Near-miss gates header (D8, ADR-2026-11-08, ML-2G, ML-2I, ML-2I-bis, ML-2J, ML-2J corretivo, ML-2L):** an
   unmasked line that does not match `GatesHeaderRe` but whose skeleton matches a target is a
   parse error naming the line, **provided** a fence opener is bound to it (`boundGateFence`
   finds the first unmasked fence opener — any info-string — before the next section heading,
   valid `GatesHeaderRe` line, or wave end). The search stops at the first unmasked
   `GatesHeaderRe` line because a fence belongs to the nearest header above it; without this
   stop, prose like `Wave gates: see below` before a valid `**Wave gates:**` would traverse
   past the valid header, claim its fence, and produce a false near-miss error (ML-2J
   corretivo, R3-H). Lines without a bound fence are not flagged, eliminating prose false-positives.
   **Fence binding (ML-2L mecanismo B, ADR-2026-11-08 rodada 4):** `boundGateFence` now stops
   at the FIRST fence opener regardless of info-string (using `DetectFenceMarker` tolerance).
   The caller is responsible for the tag check:
   - **Near-miss path:** any fence opener bound to the near-miss line triggers the near-miss
     error (the info-string is irrelevant — the near-miss error always fires when a fence is bound).
   - **Valid-header path:** after the fence is found, `ParseGatesLines` verifies that the
     trimmed fence line equals exactly `\`\`\`bash` (three backticks immediately followed by
     `bash`, no leading or trailing space on the trimmed string). If the tag differs, the error is:
     `"gates fence at line N must open with exactly '```bash' (found %q) — the barrier never skips to a later fence (D8, ADR-2026-11-08)"`.
     The barrier **never** skips to a later fence to find one with the correct tag.
   The skeleton is computed by `gatesNearMissSkeleton` (eight-step pipeline, step 4 added ML-2L):
   (0) `html.UnescapeString` + HTML-tag removal (`<[^>]*>`), so `<strong>Wave gates:</strong>`
   reduces to `Wave gates:`.
   (1a) Remove every rune in `unicode.Mn` (covers VS1–VS14 `U+FE00–U+FE0E` and other
   non-spacing marks), `unicode.Cf`, `unicode.Other_Default_Ignorable_Code_Point`, and
   `U+2800` (Braille Blank, category So — renders as a space but is none of the above).
   (1b) NFKC normalization (maps full-width letters and Unicode math bold/italic/fraktur to
   ASCII base forms).
   (1c) `strings.ToLower` **before** the homoglyph table — capital confusables (Ԝ `U+051C`,
   Α `U+0391`, Ε `U+0395`) fold to their lowercase forms (ԝ, α, ε) which are already in the
   map; applying the map first would miss them.
   (1d) Apply homoglyph table (`nearMissHomoglyphs` in `roadmapdoc.go`; Cyrillic/Greek/Latin
   confusables → ASCII — only lowercase keys are reached after step 1c).
   (1e) Replace `∶` (`U+2236`, Sm) and `꞉` (`U+A789`, Lm) with ASCII `:` — NFKC does not
   map these.
   (2) Repeatedly strip leading whitespace, blockquote `>`, and list markers (`-`, `*`, `+`
   followed by a space, or `\d+[.)]` followed by whitespace).
   (3) Remove all runes in `{*, _, #, |, >, -, +, ~}` and all `unicode.IsSpace` runes.
   With a colon: process only up to and including the first `:`; leave the tail verbatim.
   (4) _(ML-2L mecanismo A, ADR-2026-11-08 rodada 4)_ Remove ASCII digit sequences and
   substrings enclosed in matching `(`…`)` or `[`…`]` (non-nested) from the **prefix only**
   (up to the first `:`, or the whole string when no colon is present). This allows numeric
   wave labels (`**Wave 1 gates:**`, `**Gates da wave 0:**`) and parenthetical qualifiers
   (`**Wave gates (blocking):**`, `**Wave gates** (run by Zeus)`) to match the same targets as
   the canonical forms. Declared behaviours: an unbalanced `(` consumes to the end of the
   prefix; a colon inside parentheses (e.g. `(note: x)`) is part of the removed group;
   digits and groups after the first `:` are preserved.
   The skeleton is compared with `HasPrefix` against `nearMissGatesTargets`
   (`wavegates:`, `wavegate:`, `gatesdawave:`, `gatedawave:`).
   Without a colon: process the entire string and compare with **exact equality** against
   `nearMissGatesTargetsNoColon` (`wavegates`, `wavegate`, `gatesdawave`, `gatedawave`) —
   catches forms like `**Wave gates**` and `### Wave gates`.
   Backtick (`` ` ``) is intentionally **not** in the strip set, so a header quoted in
   backticks in prose does not fire.
   The check runs for every unmasked non-matching line in `[waveStart, waveEnd)`, **even
   when a valid header is also present**; it runs before D3 so a near-miss error is always
   reported first. Note: a `## Wave gates:` heading (ATX H2) closes the preceding wave at
   that line index, placing the near-miss line at exactly `waveEnd` (exclusive), so
   ParseGatesLines never scans it; `###` and deeper headings stay inside the wave and do fire.
   **Declared residual:** homoglyph confusables outside the Latin/Cyrillic/Greek scripts
   covered by `nearMissHomoglyphs`, and deliberate obfuscation that survives the full pipeline
   (e.g. mixed-script homoglyphs, paraphrased wording). These are accepted residuals: a
   document author who goes to that length to disguise a gate header could equally delete the
   header — the net result is the same (no gate runs) and both are already within the author's
   legitimate control.
   **`Lapsed:`/`Caducou:` invisible-filler guard (D8, ADR-2026-11-08, ML-2G):** the
   `lapsedLineHasContent` function rejects a continuation line whose post-colon content
   consists entirely of `Other_Default_Ignorable_Code_Point` characters (which includes the
   four Hangul Fillers U+3164, U+115F, U+1160, U+FFA0). These have Unicode category Lo
   (Letter, Other) so `unicode.IsLetter` returns true, but they carry no visible glyph. A
   continuation whose only characters are ODIP runes is treated as Unmet, not Lapsed. The
   guard is an additional `!unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)` check
   applied after the existing `IsLetter || IsNumber || IsPunct` test.
   **Consequence of per-line execution:** each gate command runs in its own `sh -c` process.
   There is no shared state between lines: `export`, `cd`, and variable assignments do not
   survive to the next line. Multi-line constructs — unbalanced quotes, `$(`, heredoc openers,
   trailing `\` — do not produce a meaningful gate result.
   Every line must be a **complete, independent command**.
   **What the barrier checks before running any gate** (trusted roadmaps only, #491): each line
   goes through `sh -n` (syntax only, nothing executes), and a line ending in an **odd** number
   of `\` is a continuation. Any hit fails the `gates` check with
   `line <n>: incomplete command — each line of the gates block runs as a separate sh -c (rule 5): <cmd>`
   and **no** gate of the block runs.
   **Transport:** both the fragment check (`sh -n`) and the gate execution (`sh`) receive the gate
   text via **stdin**, not via argv. On Windows, Go's `EscapeArg` + MSYS reparse converts an
   unquoted `"` in an argument without spaces (e.g. `esperado="scaffold.go`) to a `\`, producing a
   valid assignment that exits 0 — a fragment silently approved. Stdin is opaque to `EscapeArg` and
   arrives byte-identical on every OS. Parity with the former `sh -c <argv>` form was measured on
   macOS over 12 vectors (all exit codes identical); the stdin form was chosen over
   `sh -c 'eval "$TRACKFW_GATE_CMD"'` because that form produces exit 1 instead of exit 2 for
   fragments (5 vectors diverge). See
   `vault/notes/windows-argv-troca-aspa-por-contrabarra-sem-espaco-2026-10-01.md`.
   **Declared residue** (0 occurrences in this repository's roadmaps, 2026-10-01):
   - a **heredoc opener** (`cat <<EOF`) passes `sh -n` and runs with an empty body — a false green;
   - a line whose trailing `\` sits **inside a comment** (`cmd # note \`) is flagged although `sh`
     ignores it — a false positive; move the `\` or drop it;
   - a **bashism** the local `sh` rejects (e.g. `<(…)` under `dash`) is reported as "incomplete
     command", which names the wrong cause — gates are POSIX `sh` (ADR-2026-09-01).
   Wrong (two lines; `$n` is empty on line 2):
   ```
   n=$(git rev-list --count HEAD)
   test "$n" -gt 0 || { echo "no commits" >&2; exit 1; }
   ```
   Right (one line, joined with `;`):
   ```
   n=$(git rev-list --count HEAD); test "$n" -gt 0 || { echo "no commits" >&2; exit 1; }
   ```
   For gates with substantial logic, put the logic in a script under `scripts/` and call the
   script from the gate line. See
   `vault/notes/gates-da-wave-sao-um-comando-por-linha-2026-08-29.md`.
6. **Malformed input.** A wave heading whose number is not parseable is a usage error (exit 2)
   per rule 3 above. Clause 2 ("ML whose body cannot be delimited") is **dead letter** in the
   current parser: `ParseMLs` never fails. An **unterminated code fence** is handled per surface:

   | Surface | Behavior |
   |---|---|
   | `trackfw barrier` | exit 2, `trackfw barrier: unterminated code fence starting at line <n>`; check precedes wave resolution — a fence before the requested wave heading would wrongly produce `wave not found` otherwise |
   | `trackfw roadmap show` / `show --json` | exit 2, `trackfw roadmap: <file>: unterminated code fence starting at line <n>`, stdout empty |
   | `trackfw roadmap move <x> done` | transition refused with the canonical message embedded in the blockers list; file does not move |
   | `trackfw serve` | **never** exits 2 — the `/api/board` item gains `unterminated_fence_line` (the 1-based line number), the server logs and continues; the card shows the "roadmap malformado" badge, a `done/?` count and a striped progress bar |
   | `trackfw validate` | rule `roadmap_unterminated_fence`, covering all states; in `governance_mode: lenient` it becomes a warning, like every violation |

   **CLI vs `validate` leniency:** CLI surfaces (`barrier`, `roadmap show/move`) treat an
   unterminated fence as a usage error — no leniency applies. `trackfw validate` treats it as a
   governance violation, subject to `governance_mode` and per-rule severity configuration.

   🔴 **A fence reported as "open" near the end of the file often has its root cause much earlier:**
   a block that transcribes another fence needs more backticks than the fence it contains
   (CommonMark rule: the inner backtick run closes the outer block). See
   `vault/notes/cerca-aberta-acusada-longe-da-causa-bloco-externo-sem-crase-extra-2026-10-01.md`.

### Wave gates are a portable POSIX-shell contract, not an OS script (ADR-2026-09-01)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

The `**Gates da wave:**` block (rule 5 above) is a **contract written in POSIX shell**, not a
script interpreted by `sh`, resolved through `$PATH`, on every operating system. The binary
delivers the gate text via **stdin** (`exec.Command("sh"); c.Stdin = strings.NewReader(command)`)
rather than argv (`exec.Command("sh", "-c", command)`) to avoid Windows argv mangling (see rule 5
transport note above).
(Pré-v8: Node and Python used `spawnSync(cmd, { shell: true })` / `subprocess.run(cmd, shell=True)`,
which ran through the host shell — `cmd.exe` on Windows.)

**The evidence that decided this, not a preference.** A scan of every `**Gates da wave:**` block
across the project's roadmaps found **83 commands**: 35 `grep`/`sed`/`awk`, 14 `test`/`[`, 8
negations with `!`, 3 `&&`/`||`, 3 `$( )` substitutions, 2 pipes. **None of these idioms exist in
`cmd.exe`.** `test -f x` is not a `cmd.exe` command; `! grep -q` is not its syntax; `$(...)` is
not its substitution form. So on Windows, Node and Python did not evaluate the gate
*differently* from Go — they **failed to evaluate it at all**. Go was the only CLI executing what
the roadmaps actually contain; see
[`ADR-2026-09-01-gate-de-wave-e-contrato-portavel-em-shell-posix-nao-script-do-sistema-operacional.md`](adr/ADR-2026-09-01-gate-de-wave-e-contrato-portavel-em-shell-posix-nao-script-do-sistema-operacional.md).

**Consequence: `sh` becomes a prerequisite on Windows.** It already was, de facto, for anyone
using the Go CLI; this decision makes explicit what the project already depended on. When `sh`
cannot be spawned at all — the process never starts, e.g. `ENOENT`/`LookPath` failure, **not** a
command that ran and exited non-zero — the `gates` check reports `status: "not_evaluated"`,
**distinct from `passed` and `blocked`** (same third state already used by
`roadmapTrustForGates`, see "Pinned failure strings for `not_evaluated`" above), and the wave
still reports `status: "blocked"` overall — **"could not measure" is fail-closed, never silently
treated as "passed."** The binary emits, byte-for-byte:

```
gates not evaluated: sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL) to evaluate gates
```

**Do not confuse this with exit 127.** `sh -c 'nosuchtool'` returns exit 127 — the shell started
and ran, then reported that *its* child command doesn't exist. That is a normal gate failure
(`status: "blocked"`, the command's own failure line in `failures`), never the `not_evaluated`
signal. The `not_evaluated` signal is a **spawn-level** failure of `sh` itself (Go: a non-
`*exec.ExitError` from `cmd.Run()`; Node: `result.error` set, i.e. the child process never
started; Python: `OSError` raised by `subprocess.run`) — measured, not assumed, because
conflating "the tool inside `sh` is missing" with "`sh` itself is missing" would make AC4
(distinguishing "gate failed" from "gate could not be measured") silently wrong for the one case
it exists to catch.

**Existing gates need no edits.** They were already POSIX — that is the point of the measurement
above. A gate that depends on `cmd.exe` syntax stops working; none exists today (measured).
Restricting gate syntax to the intersection of `sh` and `cmd.exe`, or detecting the OS and
translating syntax, were both rejected: the intersection is close to empty (excludes `test`,
`grep`, negation, and substitution — it would invalidate 83 of 83 existing commands), and OS
detection would make the `barrier` reinterpret artifact content instead of treating it as a fixed
contract.

**Consequence not to describe as a no-op, even in POSIX (declared residual, ML-0A).** (Pré-v8:
moving Node/Python from `spawnSync(cmd, { shell: true })` / `subprocess.run(cmd, shell=True)` to
an explicit `spawnSync('sh', ['-c', command])` / `subprocess.run(["sh", "-c", cmd])` was not
functionally inert on macOS/Linux, even though the *syntax accepted* did not change there.
Node's `shell: true` and Python's `shell=True` were **pinned to the fixed path `/bin/sh`**; the
explicit `sh` invocation is **resolved through `$PATH`** — the same resolution Go's `exec.LookPath`
has always done. In v8 only the Go binary exists and `exec.LookPath` resolution applies unconditionally.)
This resolution is **required** for Windows (Git for Windows' `sh.exe` is never at `/bin/sh`, only
reachable via `$PATH`), so it cannot be avoided while still meeting the ADR's goal. Declared, not treated as a non-event;
composes with the already-open REQ for `roadmapTrustForGates` fail-open cases (see "Fail-open
cases" above) — an environment where both fail-open trust *and* a `$PATH`-adulterated `sh` align
has no accidental syntax mitigation left in the middle. Full measurement and argument:
`docs/seguranca/2026-09-01-modelo-de-ameaca-do-shell-de-gate.md`.

**Regression gate.** `scripts/check-shell-posix-portability.sh` (removed in v8.0.0) fixava a
assinatura da chamada `sh -c`, o status `not_evaluated` em ambas as ramificações, e a mensagem
de falha fixada em `npm/src/commands/barrier.js` e `pypi/trackfw/commands/barrier.py` — ambos os
arquivos removidos na v8.0.0 junto com os runtimes Node.js e Python. Sem objeto em v8: o Go usa
`exec.LookPath` + `exec.Command` (sem equivalente a `shell: true`). A salvaguarda passa a ser
construtiva: não existe como reintroduzir `shell: true` em Go sem uma mudança explícita de API.
Ver "Abertura de browser — segurança de processo" under `trackfw serve` for the current contract.

### Contrato gerador↔`barrier`: dialeto e vocabulário (ADR-2026-08-29)

<!-- trackfw-contract: gate=scripts/check-roadmap-barrier-contract.sh -->

Um roadmap gerado por `trackfw roadmap new` e preenchido **exatamente como o próprio template
instrui** tem que ser reconhecido pelo `barrier` sem edição manual (AC1, AC12). Isto é um
contrato entre duas superfícies que já tinham paridade **cada uma consigo mesma** nos 3
runtimes — os 3 geradores escreviam o mesmo texto entre si, os 3 barriers procuravam o mesmo
texto entre si — mas divergiam **entre gerador e verificador**
(`REQ-2026-08-28-barrier-so-reconhece-cabecalho-de-aceite-em-portugues-mas-os-3-geradores-de-
roadmap-escrevem-em-ingles.md`). Nenhum gate de paridade detectava isso, porque paridade
mede se as implementações concordam entre si, não se o contrato gerador↔verificador está correto.

**1. Cabeçalho de aceite — duas formas aceitas, inglês é canônico.** `**Acceptance criteria:**`
e `**Critérios de aceite:**` são ambas reconhecidas (regra 4 acima). O inglês é a forma
**canônica** — é o que o gerador escreve, e o que o resto do template já usa
(`**Status:**`, `**Files affected:**`, `**Actions:**`). A forma portuguesa **continua aceita
sem prazo de remoção**: 99 dos 143 roadmaps do corpus histórico a usam, inclusive em `done/`, e
migrar artefato concluído é reescrita de registro (ADR-2026-08-29, decisões 1–2, Alternatives
Considered).

**2. Vocabulário de status — conjunto fechado, casado por PRIMEIRO TOKEN, nunca substring
(ADR-2026-08-29, decisão 3).** O restante da linha `**Status:**` é tokenizado por espaço em
branco Unicode (NBSP conta como separador; caractere zero-width não conta — fica grudado no
token, causando rejeição, não aceitação: falso-negativo de usabilidade, nunca falso-positivo de
segurança); o ML é concluído quando o **primeiro** token, após dobra de maiúsculas/minúsculas e
remoção de acentos (NFD + remoção de marcas combinantes), é `✅`, `done` ou `concluido`.
`feito`, `ok`, `finalizado` ficam de fora — vocabulário fechado e explícito, não heurística de
linguagem natural (ADR, Alternatives Considered rejeita "aceitar qualquer status não vazio").

Por que **primeiro token**, e não substring: o mecanismo anterior
(`strings.Contains(marker, "✅")`) classifica `**Status:** ⬜ Pendente ✅` como concluído — um
falso-positivo **já em produção** no binário 7.3.0, não hipotético (ADR decisão 8). É a mesma
classe de defeito registrada em
`vault/notes/adr-status-substring-livre-falso-positivo-2026-08-01.md`: substring livre em campo
de status, ao ser ampliado para aceitar palavras além de um único emoji, teria classificado
`**Status:** não done` e `**Status:** pending (era done)` como concluídos. Primeiro token é o
discriminante: `⬜`, `não` e `pending` não são marcadores, não importa o que vier depois na
linha.

**3. Consciência de cerca de código e de comentário HTML — as quatro leituras (ADR-2026-08-29,
decisão 7; estendida pela #470; HTML comment masking adicionado por AC9, ADR-2026-10-31).**
`waveHeadingRe` (com a varredura de fim de bloco), `mlHeadingRe`, `statusLineRe` e
`criteriaHeaderRe`/`unmetCriterionRe` ignoram qualquer linha dentro de um bloco cercado ao
procurar, respectivamente, o heading real de uma wave, o heading real de um ML, a linha real
de `**Status:**`, e o bloco real de aceite. Adicionalmente, `statusLineRe` e
`unmetCriterionRe` também ignoram linhas cujo **coluna 0 está dentro de um bloco de comentário
HTML** (`<!-- … -->`): uma linha que abre o comentário (contém `<!--`) NÃO é mascarada, mas
todas as linhas seguintes são, enquanto o estado permanecer aberto. O estado por linha é
determinado por uma **máquina de estado** que percorre a linha alternando entre busca de `-->`
(se dentro) e `<!--` (se fora), com o mesmo offset +4 de `StripInlineHTMLComments` — garantindo
que `"<!-- a --> <!-- b"` (span fechado seguido de abridor sem fechamento) e `"a --> b <!-- c"`
(fecha e reabre dentro de um comentário) terminem corretamente no estado aberto (ML-3C ação 4,
REQ-2026-10-31). Quando **fora** de comentário, a busca por `<!--` ignora trechos dentro de um
*code span* CommonMark (corrida de N crases aberidoras, texto, corrida de fechamento de N crases
do mesmo comprimento): um `` `<!--` `` entre crases é texto, não abridor de comentário — por
precedência de código inline sobre HTML conforme CommonMark (ML-3C ação 5, REQ-2026-10-31). A
mesma precedência aplica-se a `StripInlineHTMLComments`. **Code spans de múltiplas linhas** são
tratados por `htmlCommentMask` via dois auxiliares (ML-3C ação 5-bis, REQ-2026-10-31):
`lookAheadCodeSpanClose` verifica se uma corrida de crases sem fechamento na linha atual fecha em
alguma linha posterior, sem cruzar um limite de interrupção de parágrafo (linha em branco, linha
cercada, cabeçalho ATX, item de lista, bloco de citação, abertura de bloco HTML — qualquer linha
cujo primeiro caractere não-espaço seja `-`, `*`, `+`, `>`, `#`, `<`, `=`, `_`, `|`, `~`, `` ` ``
ou um item de lista ordenado). Se o fechamento existe, `htmlCommentMask` entra em estado
`inCodeSpanN` e pula as linhas interiores sem mascará-las; se não existe, a corrida é literal e o
`<!--` que porventura se siga abre comentário normalmente. **Residual declarado:** `StripInlineHTMLComments`
permanece com semântica de linha única — corridas não fechadas são tratadas como literais, e um
`<!--` dentro de um span de múltiplas linhas ainda é visto como abridor por essa função. Isso é
aceitável porque o único chamador que poderia ser afetado, `parseMLScopeFilesAffected`, opera
exclusivamente na seção *Files affected*, onde corpus verificado (` docs/roadmaps/done/`) não
contém spans de múltiplas linhas com `` `<!--` ``. Isso impede que um `**Status:** 🔄` ou `- [x]`
dentro de `<!-- … -->` forje o status ou o aceite de um ML real (AC9, AC11, ADR-2026-10-31).

🔴 **A leitura de wave entrou depois, e por medição.** A decisão 7 original cobria três
leituras; o comentário de `HasWave0` no Go declarava por escrito que deixar a wave de fora era
aceitável porque o caso seria "theoretical". A #470 o mediu num roadmap real: o ML colava a
saída de `trackfw context`, que emite `## ADRs (N)` e `## Warnings (N)`, e o `barrier` acusou
`no acceptance block` num ML que **tem** o bloco — o pior modo de falha, porque acusa a
ausência de algo que existe e manda o autor procurar no lugar errado. Duas consequências que a
redação antiga não previa: (a) o defeito não precisa de `## Wave` cercado para disparar,
qualquer `## ` serve; (b) `DuplicateWaveOrMLLabels` **já** pulava heading cercado, então dois
leitores do mesmo literal, no mesmo arquivo, discordavam. Regra CommonMark, não "conta até 3": um fence abre
com uma corrida de **3 ou mais** caracteres idênticos (` ``` ` ou `~~~`) no início da linha
(após trim de espaço) e fecha com uma corrida do **mesmo caractere** de comprimento **maior ou
igual** à de abertura — cobre os três casos falsificados pelo gate: 3 crases, til, e 4+ crases
aninhando um bloco de 3. Antes desta regra (ML-1B), a máscara só reconhecia exatamente 3 crases:
`~~~` nunca era mascarado, e um bloco de 4+ crases tinha o interior desmascarado por
aninhamento — ambos escapavam da proteção.

Sem esta consciência de cerca, a mudança de mecanismo do item 2 (substring → primeiro token)
introduziria uma regressão nova: um ML cujo corpo **cite** `**Status:** done` ou
`**Critérios de aceite:**`/`- [x]` dentro de um bloco de exemplo (documentação, ilustração, ou
— como esta própria REQ, este ADR e este roadmap fazem — citação do próprio literal para
descrever o bug) passaria a **liberar** a wave indevidamente, quando hoje (substring, sem
consciência de cerca) o mesmo caso **bloqueia** indevidamente. A direção de falha se inverteria
de "conservador demais" para "permissivo demais" — a classe de regressão que este ADR existe
para evitar.

**4. Marcadores exigem coluna 0.** `**Status:**`, `**Acceptance criteria:**` /
`**Critérios de aceite:**` e `### ML-` só contam ancorados no início da linha (`^`). Um
marcador indentado (por exemplo, uma citação em bloco ou uma lista aninhada que reproduza o
literal) não é reconhecido como o status/aceite/heading real do ML — descoberto como divergência
entre runtimes no ML-1B (Node aceitava marcador indentado; Go e Python já exigiam coluna 0),
corrigido para exigir coluna 0 nos 3.

**5. O template ensina o vocabulário (ADR-2026-08-29, decisão 5; AC11).** Os 3 geradores
escrevem a forma canônica de status (`**Status:** ⬜ Pendente`) e incluem, uma única vez, antes
da primeira wave, a legenda dos quatro estados: `⬜ Pendente · 🔄 Em andamento · ✅ Concluído ·
❌ Bloqueado`. Sem isto, corrigir só o parser deixaria quem preenche o roadmap adivinhando qual
palavra ou glifo o `barrier` exige — o defeito original desta REQ não era só de idioma, era de o
template não ensinar o marcador de conclusão nenhum.

**6. Residual declarado — o `barrier` é verificador sintático, não semântico (`gap
reason=`).** Esconder um `- [ ]` (critério não atendido) dentro de um bloco cercado faz
`unmet == 0` para aquele bloco — o critério "desaparece" da contagem. Isto **não amplia poder de
ataque**: quem escreve o roadmap já pode simplesmente marcar `- [x]` sem cercar nada; o
`barrier` nunca verificou se o trabalho descrito foi de fato feito, só se o arquivo declara que
foi. Este residual vale desde antes desta REQ, para qualquer forma de cerca, e é o mesmo limite
de confiança que `docs/cli-parity.md` § "Trust and `--trust-local-gates`" já declara para o
próprio mecanismo de gates: o `barrier` lê o que o arquivo diz, não o que o repositório prova.
Um bloco de aceite **vazio** (zero critérios, cercados ou não) continua rejeitado nos 3
runtimes — a regra 4 acima exige o bloco não-vazio, não só presente.

### Built-in checks

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


Evaluated in this fixed order; the run continues through all checks so the report is complete.

| `name` | Passes when |
|---|---|
| `wave_headings` | Every `## Wave` heading in the document has a valid label (no malformed headings) |
| `mls_complete` | Wave contains ≥ 1 ML and every ML satisfies rule 3 |
| `acceptance_evidence` | Every ML in the wave satisfies rule 4 |
| `gates` | Every command from rule 5 exits 0 |
| `validate` | `trackfw validate --json` reports `violations: 0` |
| `ml_scope` | Every file touched since `merge-base(origin/main, HEAD)` (diff + status) is covered by a `**Files affected:**` declaration in waves 0..N or in any started wave above N (ADR-2026-10-31 D1; started = K match-positive predicate), or by the orchestration set; `skipped` when outside a git repo, when the roadmap date predates 2026-07-18, or when the roadmap has not been committed yet; `blocked` when any file is undeclared or when `origin/main` is unavailable (the diff cannot be computed — fail-closed per Wave 0 contract) |

`trackfw validate` is invoked in-process, not by shelling out to a `trackfw` binary that may
not be on `PATH`.

**Breaking change — ML-4B/ML-4C (REQ #392, 2026-09-18):** `roadmap_wave0_required` was promoted
to `error` severity. A roadmap in `wip/` without `## Wave 0` now causes `validate` to report ≥ 1
violation, which makes the `validate` check `blocked` and the overall `barrier` exit 1 — even if
all other checks (`wave_headings`, `mls_complete`, `acceptance_evidence`, `gates`) pass. Remedy:
add `## Wave 0 — Threat Model` with a real gate (not `exit 1` placeholder) before any
implementation wave. The `roadmap new` template already emits `## Wave 0` with an `exit 1`
placeholder gate (fails-closed until replaced). See ADR-2026-09-18 breaking-change section.

**Date cutoff for Wave 0 requirement (D5, ADR-2026-10-04, REQ #514 ML-1B):** roadmaps created
**strictly before** `2026-09-18` (the ADR date) are exempt from `roadmap_wave0_required` in both
callers: the validator rule and the `move → done` gate. The exemption is visible — a single
aggregated warning line counts the exempt roadmaps:

```
⚠  roadmap_wave0_required: 4 roadmap(s) in wip/ exempt from Wave 0 requirement as dated before
   2026-09-18 (ADR-2026-09-18 decision 8; cutoff declared in
   internal/validator/validator_req_roadmap_cutoff.go)
```

Date ruler (D6/T7): `date:` frontmatter first, then the **first** `YYYY-MM-DD` in the file's
basename (covering both `ROADMAP-YYYY-MM-DD-slug.md` and `slug-YYYY-MM-DD.md`). Unreadable date →
fail-closed (not exempt — same semantics as `req_has_roadmap`). Roadmaps dated exactly on
`2026-09-18` are **not** exempt (strict `<`, not `≤`).

Measured on corpus (2026-10-04): 4 roadmaps outside `done/` have no `## Wave 0` heading, all dated
between `2026-09-08` and `2026-09-12` — all exempt. The `move → done` gate prints
`Wave 0 not required: roadmap dated YYYY-MM-DD, before 2026-09-18 (ADR-2026-09-18 decision 8)`
and skips the Wave 0 blocker for those files.

<!-- trackfw-contract: gate=internal/validator/validator_roadmap_wave0_cutoff_test.go,internal/generators/roadmap_move_test.go partial=o validator_roadmap_wave0_cutoff_test.go cobre o corte nos dois braços (pré, on-cutoff, pós, fail-closed, frontmatter-first); o gate de generators cobre o move→done; nenhum gate de shell exerce o corte pela superfície do CLI -->

### `ml_scope` check (D2, ADR-2026-10-23)

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go -->

The `ml_scope` check verifies that every file touched by the current branch is covered by a
`**Files affected:**` declaration or belongs to the fixed orchestration set.

#### Inputs

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go,scripts/check-barrier.sh -->

- **Roadmap from HEAD, not disk.** `git show HEAD:<roadmap>` is used to read the `**Files affected:**` lines. An uncommitted disk edit cannot expand scope. A roadmap not yet committed results in `skipped`.
- **Touched files.** `git diff --name-only -z $(git merge-base origin/main HEAD) HEAD --no-renames` (committed changes, both sides of renames listed separately) plus `git status --porcelain=v1 -z --untracked-files=all --no-renames` (modified, staged, untracked), excluding gitignored files.
- **Wave N scope.** The union of `**Files affected:**` from every ML in waves 0..N of the target roadmap, plus every ML in any started wave above N of the target roadmap (ADR-2026-10-31 D1; wave ⬜ is never included regardless of position), plus the union contribution from every roadmap member (see Union below). `**Files affected:**` is required only for waves 0..N; a missing declaration in a started wave above N does not block the barrier of wave N. **"Above N" is determined by `CompareWaveLabels` (see "Wave label grammar" below), not by the integer part alone.** This means fractional labels are ordered correctly: `1 < 1b < 2`, so wave `1b` ⬜ is above N=1 and is excluded from scope; wave `1b` 🔄 is above N=1 but started and is included. With `--wave 1b`, wave `1` is ≤ N and requires declarations (AC8).
- **Orchestration set (always permitted).** The roadmap file itself; the REQ from frontmatter `req:`; the ADR from the REQ's frontmatter `adr:`; `docs/agents-working-context/`; `vault/notes/`; `.claude/agent-memory/`; `<roadmap_dir>/.trackfw-log`; `<roadmap_dir>/.trackfw-log-entries/`; `<req_dir>/.trackfw-log`; `<req_dir>/.trackfw-log-entries/`. The roadmap counts as orchestration in every state directory of `roadmap_dir` with the same basename (`backlog/`, `analyzing/`, `wip/`, `blocked/`, `done/`, `abandoned/`), so a roadmap moved between states in the branch (e.g. `done/` → `wip/` on reopen) does not produce a spurious out-of-scope failure for the deleted old-state path.

#### `**Files affected:**` grammar

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go,scripts/check-barrier.sh -->

Each backtick-quoted token on the `**Files affected:**` label line and on any subsequent list item or continuation line is a path pattern. The declaration collects tokens until one of the following stop conditions is met:

- **Blank line** — ends the declaration.
- **Standalone bold field** — a line whose trimmed form starts with `**` (e.g. `**Acceptance criteria:**`). A list item that begins with `- **` is still a list item and does not stop the parser.
- **Heading** — a line starting with `#`.
- **Code fence** — a line starting with `` ` `` `` ` `` ` `` ` `` (three or more backticks).
- **Checkmark item** — any line matching `^- \[.\]` (a single character between the brackets) stops before acceptance-criteria items leak into scope. This covers `- [ ]`, `- [x]`, `- [X]`, `- [~]`, `- [-]`, and any other single-character marker. Generic Markdown links whose text is longer than one character (`- [text](url)`) are not stop conditions; a link with exactly one character in its text (`- [a](url)`) matches the pattern and does stop — this is the accepted cost of using the shared `CriterionLineRe` regex.
- **HTML comment line** — a line whose **column 0 is inside an HTML comment block** (`<!-- … -->`) ends the declaration, treated identically to a code-fence line — "como cerca" (AC11, ML-3C, REQ-2026-10-31). The opening line itself (the one that contains `<!--`) is NOT masked; only lines that follow it, until `-->` is seen, are masked. A `**Files affected:**` label line whose column 0 is inside a comment is silently skipped (the scan continues — a real label after the comment is found).
- **Inline HTML comment stripping** — before extracting backtick tokens from a line (label line or continuation), all complete `<!-- … -->` spans on that line are removed (replaced with a space so adjacent tokens don't merge). If `<!--` appears without a closing `-->` on the same line, the rest of the line from `<!--` onward is discarded and continuation collection stops immediately (`endsOpen=true`) — belt-and-suspenders for the label-line case; the underlying `htmlCommentMask` state machine (ML-3C ação 4, REQ-2026-10-31) now also correctly handles a second unclosed `<!--` that follows a closed span on the same line (AC11b, ML-3C ação 3, REQ-2026-10-31). The stop conditions (blank line, bold field, heading, criterion marker) are evaluated on the raw line before stripping, so HTML comment content cannot masquerade as a structure marker.

List items (`- ` or `* ` prefix) contribute all their backtick tokens (Rule B — the same extraction primitive as the label line). This supports the **hybrid form**: tokens on the label line and tokens in list items below are all collected.

```markdown
**Files affected:** `inline.go`       ← tokens on the label line
- `list-a.go` and `list-b.go`         ← all backtick tokens per item
- `list-c.go`: updated                ← annotation text outside backticks is ignored
```

Non-list continuation lines (wrap lines with no `- `/`* ` prefix) also contribute their backtick tokens.

| Form | Example | Matches |
|---|---|---|
| Exact path | `` `internal/commands/barrier.go` `` | Only that file |
| Directory prefix (ends in `/`) | `` `internal/commands/` `` | Any file under the directory |
| Glob (contains `*`, `?`, or `[`) | `` `scripts/*.sh` `` | `path.Match`-style; `**` spans multiple segments |
| Double-star glob | `` `internal/**/*.go` `` | Any `.go` under `internal/` at any depth |

Text outside backticks (including `"a definir"`) is ignored. A label line with no backticks declares zero files (valid declaration; no files are permitted beyond the orchestration set).

#### Broad-pattern rejection

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go -->

A pattern whose stripped form (after removing `*`, `?`, `[`, `]`, `/`) is empty is rejected because it matches every file or no file without meaningful restriction. Examples: `**`, `**/*`, `*/**`, `**/**`, `*`, `**/`, `/`. Prefixed patterns such as `site/**` or `**/*.go` are accepted.

When a broad pattern is found, the check is `blocked` with a failure entry:

```
<roadmap-path> <ML-id>: rejected: pattern "<tok>" without literal path segments matches every or no file without restriction
```

This applies to patterns from the target roadmap and from union members.

#### Union of roadmap members

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go -->

Every `.md` file under `roadmap_dir` that (a) appears in the branch diff, (b) exists in HEAD, (c) is in a known state directory, and (d) is **not** the target roadmap is a **union member**. Each member contributes its orchestration set (roadmap path, REQ, ADR, well-known dirs) to the allowed set unconditionally.

**Contribution by member state:**

| Member state | Condition | Scope contribution |
|---|---|---|
| `abandoned/` or `backlog/` | — | Orchestration only |
| `done/` | Existed at merge-base | Orchestration only |
| `date:` before 2026-07-18 | — | Orchestration only |
| All other cases | — | Orchestration + patterns from started waves (ADR-2026-10-31 D2) |

**Started wave** (for both the target and members): a wave with at least one ML satisfying the K match-positive predicate: `StatusIsComplete` (✅), `StatusTerminated` (❌ Cancelado / ❌ canceled / ❌ cancelled, 🚫 Abandonado, `abandonado` / `abandoned`), or `StatusPending` with first emoji `🔄` or `❌` (🔄 Em andamento, ❌ Bloqueado). `❌ Blocked` is StatusPending (not Terminated); only the exact tokens `{cancelado, canceled, cancelled}` resolve `❌` as Terminated (ADR D1, ADR-2026-11-08). VS16 (U+FE0F) appended to the emoji is normalised before comparison. A wave ⬜ is never started. All-`⬜` members contribute only orchestration. A missing `date:` field is treated as post-cutoff.

**Note:** the target roadmap and members use the same started-wave predicate. For members, K (the highest started wave number) is still computed to detect the all-`⬜` case early; the wave loop then contributes only started waves, not the contiguous range 0..K (ADR-2026-10-31 D2).

Union members never produce "undeclared ML" failures — a missing declaration in member B does not block the barrier of target A. Broad-pattern rejections do fire for members (a `**` in member B would grant all files to target A).

#### Orchestration: `req:` and `adr:` validation

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go -->

The `req:` frontmatter value is cleaned with `path.Clean` (handles `./` prefix and `..` traversal) then accepted only if: (1) not an absolute path, (2) does not start with `..`, and (3) starts with `path.Clean(req_dir) + "/"`. The ADR path from the REQ's frontmatter `adr:` is validated the same way against each directory in `adr_dirs`. Paths that fail validation are silently discarded; no error is reported.

#### Date cutoff

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go,scripts/check-barrier.sh -->

Roadmaps with a `date:` frontmatter value strictly before `2026-07-18` exit `skipped` with the reason in `evidence`. Roadmaps in `wip` with a post-cutoff date that have an ML in wave N without a `**Files affected:**` line → `blocked`, naming the ML.

#### Status values

<!-- trackfw-contract: gate=internal/commands/barrier_ml_scope_test.go,scripts/check-barrier.sh -->

| Status | Condition |
|---|---|
| `passed` | Every touched file is in scope |
| `blocked` | At least one file is out of scope; an ML has no `**Files affected:**` declaration; a broad pattern (e.g. `**`) is found; or `origin/main` is unavailable — fail-closed (never pass in silence) |
| `skipped` | Not a git repo; roadmap not in HEAD; date before 2026-07-18 |

`skipped` is **non-blocking** — the overall barrier status is not `blocked` by a `skipped` `ml_scope`.

### JSON document

<!-- trackfw-contract: gate=scripts/check-barrier.sh partial=o cenário 6 desde a v8 roda só o binário Go (loop "for runtime in go; do # ML-3A (v8): node py removidos"); escreve go.norm.json mas o arquivo não é lido de volta — afirma exit 0 e JSON parseable (pipefail), sem comparação cross-runtime nem pin do conteúdo; o cenário 14 afirma um failures[] não-vazio (mensagem "not committed in origin/main"), mas os textos de evidence ("<ML-id>: <n> criteria met", "<command>: exit 0") continuam sem asserção correspondente -->


```json
{
  "roadmap": "ROADMAP-2026-07-29-example.md",
  "wave": "2",
  "status": "blocked",
  "started_at": "2026-07-29T10:30:00Z",
  "finished_at": "2026-07-29T10:30:04Z",
  "checks": [
    {
      "name": "wave_headings",
      "status": "passed",
      "evidence": [],
      "failures": []
    },
    {
      "name": "mls_complete",
      "status": "passed",
      "evidence": ["ML-2A: ✅", "ML-2B: ✅", "ML-2C: ✅"],
      "failures": []
    },
    {
      "name": "acceptance_evidence",
      "status": "blocked",
      "evidence": [],
      "failures": ["ML-2C: 2 unmet acceptance criteria"]
    },
    {
      "name": "gates",
      "status": "passed",
      "commands": ["make quality"],
      "evidence": ["make quality: exit 0"],
      "failures": []
    },
    {
      "name": "validate",
      "status": "passed",
      "evidence": ["0 violations, 0 warnings"],
      "failures": []
    },
    {
      "name": "ml_scope",
      "status": "passed",
      "evidence": ["scope: 3 file(s) checked, 0 out of scope"],
      "failures": []
    }
  ],
  "failures": ["acceptance_evidence: ML-2C: 2 unmet acceptance criteria"]
}
```

Evidence and failure string formats are **pinned** — the binary emits these literally,
so that a diff of two channels' JSON output for the same fixture is empty:

| Check | `evidence` entry | `failures` entry |
|---|---|---|
| `wave_headings` | _(none — passed means empty)_ | `line <n>: "<token>" is not a valid wave label` |
| `mls_complete` | `<ML-id>: ✅` | `<ML-id>: not complete (status: <marker or "missing">)` |
| `acceptance_evidence` | `<ML-id>: <n> criteria met` | `<ML-id>: <n> unmet acceptance criteria` or `<ML-id>: no acceptance block` |
| `gates` | `<command>: exit 0` | `<command>: exit <code>` · `line <n>: incomplete command — each line of the gates block runs as a separate sh -c (rule 5): <cmd>` (fragment detected by `sh -n` or odd-`\` rule before any gate executes; see rule 5) |
| `validate` | `<v> violations, <w> warnings` | `<v> violations, <w> warnings` |
| `ml_scope` | `all <n> touched file(s) are within scope` (passed, when files touched) · `in scope: <path>` (each in-scope file on passed or blocked) · `no files touched since merge-base` (passed, when no files touched) · `skipped: <reason>` (when skipped) | `out of scope: <path>` (for each undeclared file) · `<ML-id>: no **Files affected:** declaration (post-cutoff roadmap requires declaration for all MLs in the wave)` (for each ML without a declaration in a post-cutoff wip roadmap) · `<roadmap-path> <ML-id>: rejected: pattern "<tok>" without literal path segments matches every or no file without restriction` (broad-pattern rejection) · `origin/main not available — cannot compute scope diff (configure a remote or run with a fetched origin/main)` (when origin/main is unavailable) |

Determinism contract:

- Key order is fixed as shown; `checks` is always in the built-in evaluation order.
- `evidence` and `failures` are always arrays, never `null`, never omitted.
- `commands` is present only on the `gates` check.
- Timestamps are RFC 3339 UTC with second precision.
- The top-level `failures` array is the concatenation of every check's `failures`, each prefixed
  with `<check-name>: `.

### Edge cases not reached by the eight mandated scenarios

<!-- trackfw-contract: gap reason=os quatro casos de borda (bloco de aceite vazio, wave sem MLs, wave sem título, processo morto por sinal) só têm cobertura em testes unitários Go (barrier_test.go); nenhum cenário de check-barrier.sh os exercita -->


These were surfaced during the multi-runtime era (before v8.0.0). They are pinned here because each is a point
where a new implementation would otherwise handle them differently — the contract test is the
only thing that would catch drift, and only much later.

| Case | Resolution |
|---|---|
| Acceptance block header present but body empty | Same as absent: check `blocked`, failure `<ML-id>: no acceptance block`. Rule 4 requires the block to be non-empty to count as evidence, so an empty block provides none. |
| Wave contains zero MLs | `mls_complete` is `blocked` with failure exactly `wave <n>: no ML found`. A wave with nothing in it must never release. |
| Wave heading with no title (`## Wave 1` with no trailing text) | Valid. Rule 6 makes only an *unparseable number* a usage error; the title is cosmetic. |
| Gate process terminated by a signal (no numeric exit code) | Recorded as `<command>: exit 1`. The format is defined only for numeric codes, and a signal kill is a failure. |

### `trackfw barrier` vs `/trackfw:barrier`

<!-- trackfw-contract: gate=scripts/check-barrier.sh -->


| | `trackfw barrier` (CLI) | `/trackfw:barrier` (slash command) |
|---|---|---|
| Nature | Deterministic, reproducible, exit-code driven | Orchestration checklist for `trackfw_architect` |
| Runs gates | Yes, only those declared in the roadmap | Delegates to the CLI |
| Invokes agents | **Never** | Yes — `code-quality` and `security` when applicable |
| Audits the diff | No | Yes, human/agent judgement |
| Git operations | **Never** | Only `trackfw_architect`, after a green barrier |

A green CLI barrier is **necessary but not sufficient** to release a wave. The specialist
inspections and diff audit are conditions the binary cannot evaluate.

## `trackfw update` vs `trackfw update harness`

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


Update is split by **scope**. The split exists because `trackfw update` today mutates global state
(`~/.claude` skill, global Codex deployments) as a side effect of being run inside a project — so a
user visiting twenty repositories re-runs the same global write twenty times, and a project-local
command silently reaches outside the repository.

| | `trackfw update` | `trackfw update harness` |
|---|---|---|
| Scope | The current repository only | The user's global harness (`~/.claude` and equivalents) |
| Requires `trackfw.yaml` / project cwd | Yes | **No** — runs from anywhere |
| Touches global state | **Never** | Yes, that is its only job |
| Typical frequency | Once per repository | Once per machine, per upgrade |

`trackfw update` covers: the trackfw rules block in agent config files, `scripts/trackfw-validate.sh`,
the CI workflow, project-level slash commands, and Git hooks. Any global mutation is removed from
its contract.

**One read-only exception, added for global-ADR discovery:** `trackfw update` inspects (never
writes) `~/.trackfw/adr` — if that directory exists and contains at least one `ADR-*.md`, `update`
surgically appends `~/.trackfw/adr` to the project's own `adr_dirs` in `trackfw.yaml`, idempotently,
preserving every other line/comment in the file byte-for-byte. If the global ADR dir doesn't exist,
is empty, or the entry is already present, `trackfw.yaml` is left untouched — this never fires "in
the dark" against an empty/missing global directory, and it never touches anything outside the
current project's own `trackfw.yaml`.

`trackfw update harness` covers: rules, agents and skills **already installed** in the user's home
directory.

### `trackfw.yaml` fields consumed by `update` and `sync` — single loader, `Update`/`Sync` namespaces

<!-- trackfw-contract: gap reason=nenhum gate exercita o efeito dos 12 campos Update/Sync (hooks, ci, backend, frontend, pkg_manager, agent_conventions, linear_*, jira_*) na saída gerada do binário Go; há só testes unitários e a prova de falsificação do carregador unificado em check-gates-falsify.sh, que garante que o loader é chamado — antes da v8 a lacuna abrangia os 3 runtimes; desde a v8 existe só o binário Go, e a lacuna persiste -->


Since `REQ-2026-08-02-unificar-a-leitura-do-trackfw-yaml-em-um-unico-carregador-nos-tres-clis`, all
twelve fields below are read exclusively by the shared config loader (Go `config.Load`, Node.js
`loadConfig`, Python `load_config`) into two typed namespaces — `Update` (6 fields) and `Sync` (6
fields). No module outside the loader opens, reads, or parses `trackfw.yaml` in any of the three
runtimes; the five hand-rolled scanners that used to exist (`ReadUpdateConfig` in Go, the Node.js
`readUpdateConfig`/`readConfigField`, and Python's `_read_config_field`) were removed. The keys stay
**flat at the YAML root**, unchanged from before this refactor — only the internal representation
gained a namespace.

| Field (YAML key) | Namespace | Default (absent) | Consumed by |
|---|---|---|---|
| `hooks` | `Update` | `""` | `trackfw update` — selects which Git hook flavor (`husky`, `lefthook`, native) is (re)generated |
| `ci` | `Update` | `""` | `trackfw update` — selects which CI workflow template is (re)generated |
| `backend` | `Update` | `""` | `trackfw update` — backend stack used when regenerating `CLAUDE.md`/agent-config stack sections and stack-specific hook commands |
| `frontend` | `Update` | `""` | `trackfw update` — frontend stack used the same way as `backend` |
| `pkg_manager` | `Update` | `""` | `trackfw update` — package manager (`npm`, `yarn`, `pnpm`, …) used to compose the build/test commands written into generated hooks and `CLAUDE.md` |
| `agent_conventions` | `Update` | `""` | Free-text, team-declared project conventions (test framework, architecture pattern, API style, linter, etc.) — never inferred automatically. When non-empty, `trackfwRulesBlock()`'s injection into every AI agent file (CLAUDE.md, AGENTS.md, GEMINI.md, etc.) gains a "### Project Conventions" section with this text verbatim; absent/empty produces byte-identical output to before this field existed. `trackfw discover` may print a best-effort test-framework suggestion for the user to add here manually — it never writes this key itself |
| `linear_api_key` | `Sync` | `""` | `trackfw sync` (Linear) — read first, environment variable is the fallback (AC5 precedence, unchanged) |
| `linear_team_id` | `Sync` | `""` | `trackfw sync` (Linear) — same precedence as `linear_api_key` |
| `jira_base_url` | `Sync` | `""` | `trackfw sync` (Jira) — same precedence |
| `jira_email` | `Sync` | `""` | `trackfw sync` (Jira) — same precedence |
| `jira_token` | `Sync` | `""` | `trackfw sync` (Jira) — same precedence |
| `jira_project` | `Sync` | `""` | `trackfw sync` (Jira) — same precedence |

**Python's `update` did not read these five `Update` fields at all — closed, not a registered
exception.** Before this REQ, `trackfw update` in Go and Node.js decided which hooks/CI to generate
based on `hooks`/`ci`/`backend`/`frontend`/`pkg_manager`; the Python runtime had no reader for them
(`grep -rn pkg_manager pypi/trackfw` returned nothing) and silently produced a different observable
result. This was a functional gap, not a documented exception — it is closed as of this REQ: Python's
`update` now reads all five fields through the same loader and acts on them like Go and Node.js.

**Intentional exception — generated shell hooks keep their own `grep`/`sed` read.** The Git hooks
emitted by `scaffold.go:704,731` (Go), `hooks.js:77,104` (Node.js), and `init_gen.py:790,818`
(Python) extract `roadmap_dir` from `trackfw.yaml` with `grep '^roadmap_dir:' … | sed …` — a sixth,
deliberately separate parsing path. This is not the same defect class as the five scanners removed
above: those ran **inside the CLI binary itself**, where the shared loader was already available and
simply wasn't used. The generated shell runs as a Git hook **without the `trackfw` binary present in
the user's environment** (it fires on the user's `git commit`/`pre-push`, potentially before the CLI
is installed or on a machine that never installs it) — routing it through the loader would mean
shelling out to `trackfw` from inside a hook, which is not guaranteed to exist. It reads only
`roadmap_dir`, is intentionally minimal, and is not part of the `Update`/`Sync` namespaces above.

### `ci_trigger` — `trackfw.yaml` field controlling how the gate CI workflow fires

<!-- trackfw-contract: gate=internal/config/config_ci_trigger_test.go partial=TestLoad_CITrigger_* tests parsing of all accepted and rejected ci_trigger values; gate=internal/generators/ci_trigger_test.go partial=TestCITrigger_* tests golden file equality and doctor cross-combination; gate=internal/validator/validator_ci_trigger_test.go partial=TestValidateCITrigger_* tests ci_trigger_invalid and ci_trigger_manual rules -->

Since `REQ-2026-10-24`, a flat top-level `ci_trigger:` key in `trackfw.yaml` controls whether the
trackfw gate workflow fires automatically on pull requests / merge requests (the default) or only
when triggered manually.

| Key (YAML) | Type | Default (absent) | Accepted values |
|---|---|---|---|
| `ci_trigger` | scalar string | `"pull_request"` | `"pull_request"`, `"manual"` |

```yaml
# Default — gate runs automatically on every pull request / merge request
ci_trigger: pull_request

# Manual — gate runs only when dispatched manually (workflow_dispatch / web pipeline)
ci_trigger: manual
```

**Behaviour by value:**

- `"pull_request"` (or absent): GitHub Actions gate uses `on: pull_request: branches: [main]`;
  GitLab CI gate uses `only: - merge_requests`.
- `"manual"`: GitHub Actions gate uses `on: workflow_dispatch:` (no inputs);
  GitLab CI gate uses `rules: - if: '$CI_PIPELINE_SOURCE == "web"'`.

**Invalid value:** `trackfw validate` emits a `ci_trigger_invalid` violation (default severity:
`"error"`) with the raw value and accepted values. `trackfw update` and `trackfw init` refuse with
rc≠0 and leave any existing workflow file untouched.

**Manual warning:** `trackfw validate` additionally emits a `ci_trigger_manual` warning (default
severity: `"warning"`) when the value is `"manual"` — the gate will not run on pull requests.

**Security (T2):** the value of `ci_trigger` is NEVER interpolated into YAML. The switch over
`"manual"` / `"pull_request"` selects between two pre-written, fixed blocks.

**`trackfw init`:** honours an existing `ci_trigger` key already in `trackfw.yaml` (option c,
§Z). No new flag or wizard question; the template does not emit the key.

**`trackfw discover --init`:** honours `ci_trigger` from `config.Load()` when writing
`.github/workflows/trackfw-validate.yml`.

**`trackfw doctor`:** compares the on-disk workflow byte-exactly against the template of the
*configured* trigger. When `ci_trigger_invalid` is set, the comparison is skipped (no valid
template to compare against). When `config=manual` but disk has the PR variant (or vice-versa),
a `scaffold-divergent` finding is reported. Run `trackfw update` to regenerate.

**Coverage note:** the v8 single-Go-implementation invariant applies — there is one template per
(isProducer, ciTrigger) combination, all in `internal/generators/scaffold.go` and
`internal/generators/scaffold_doctor.go`.

### `config_value_type` — validate rule for wrong YAML type on a trackfw.yaml key (ML-1B/ML-1C, REQ-2026-10-24)

<!-- trackfw-contract: gate=internal/config/config_scalar_type_test.go partial=TestScalarType_* tests that all known scalar keys, list keys, container keys and nested scalars record a ScalarTypeError when given a wrong YAML type; gate=internal/validator/validator_config_scalar_test.go partial=TestConfigValueType_* tests the config_value_type rule in both ValidateUnfiltered and Validate (tagged path) -->

When any key in `trackfw.yaml` receives a YAML value of the wrong type, the parser records a
`ScalarTypeError` in `cfg.ScalarTypeErrors`. The recording layer covers four key categories:

| Category | Examples | Expected type | Wrong types caught |
|---|---|---|---|
| **Scalar keys** | `req_dir`, `roadmap_dir`, `ci`, `forge`, … (24 total) | `scalar string` | `sequence`, `mapping` |
| **List keys** | `adr_dirs`, `agents`, `acceptance_markers` | `sequence` | `scalar`, `mapping` |
| **Container keys** | `rules`, `agent_models`, `link_fields`, `credential_guard`, `write_scope` | `mapping` | `scalar`, `sequence` |
| **Map values** | `rules.<key>`, `agent_models.<key>` | `scalar string` | `sequence`, `mapping` |
| **Nested scalars** | `credential_guard.mode` | `scalar string` | `sequence`, `mapping` |

Since ML-1B, scalar keys go through `stringValRec` (via `scalarKeyTable`). Since ML-1C, list keys
use `stringListRec`, container keys use `recordContainerType`, and nested scalars use
`stringValNested`. `KnownScalarKeys()` derives the scalar list from `scalarKeyTable` by
construction — adding a new scalar key to the table automatically includes it in detection.

**Validate rule:** `config_value_type` (default severity: `"error"`) emits one violation per
affected key with the key name, received type, and expected type.

```
config_value_type: trackfw.yaml: key "agents" received a scalar value; expected a sequence
config_value_type: trackfw.yaml: key "rules.wip_limit" received a sequence value; expected a scalar string
config_value_type: trackfw.yaml: key "credential_guard.mode" received a sequence value; expected a scalar string
```

**Excluded key:** `ci_trigger` is NOT covered by this rule. A non-scalar `ci_trigger` is handled
exclusively by `ci_trigger_invalid` (ML-1A) to avoid a double violation on the same root cause.

**Known scalar keys:** `req_dir`, `roadmap_dir`, `roadmap_namespacing`, `governance_mode`,
`lenient_until`, `wip_limit`, `wip_by_squad`, `stale_wip_days`, `require_req_in_commit`,
`trace_id_field`, `strict_ci_paths`, `forge`, `hooks`, `ci`, `backend`, `frontend`,
`pkg_manager`, `agent_conventions`, `linear_api_key`, `linear_team_id`, `jira_base_url`,
`jira_email`, `jira_token`, `jira_project`. Source of truth: `config.KnownScalarKeys()`.

### `credential_guard.mode` — `trackfw.yaml` field consumed by `scripts/trackfw-credential-guard.sh`

<!-- trackfw-contract: gate=internal/generators/credential_guard_test.go partial=TestCredentialGuardScript_ParityAcrossStacks verifica o script gerado pelo binário Go; pré-v8: comparava byte a byte entre Go, Node e Python; nenhum gate testa o fallback silencioso de um valor mode não reconhecido para "warn" nem a divergência real de comportamento warn vs block -->


Since `ADR-2026-08-05-hook-de-guarda-contra-materializacao-de-credenciais-reais-por-subagentes`, a
nested `credential_guard:` mapping is read from `trackfw.yaml` by the shared config loader in
the Go binary (`ProjectConfig.CredentialGuard.Mode`), the same pattern already used for `link_fields`.
Before v8.0.0, Node.js used `cfg.credentialGuard.mode` and Python used `cfg["credential_guard"]["mode"]`.

| Field (YAML key) | Type | Default (absent) | Consumed by |
|---|---|---|---|
| `credential_guard.mode` | `warn` \| `block` | `warn` | `trackfw guard credential` (and the thin shell shim) — decides whether a detected credential pattern only logs an attention signal (`warn`) or aborts the tool call with exit code 2 (`block`) |

```yaml
credential_guard:
  mode: block   # optional; default is "warn" when the whole key is absent
```

**Unrecognized `mode` value falls back to `warn` silently** — no fatal error, no stderr message,
consistent with how every other unrecognized-shape field in this parser behaves (e.g.
`roadmap_namespacing`, `forge`). This is a deliberate ML-1A design choice: `credential_guard` is a
single low-stakes enum, not worth a dedicated malformed-config error path shared byte-for-byte
across YAML libraries (unlike `MalformedConfigMessage`, which exists specifically because
syntax errors must fail consistently).

**`scripts/trackfw-credential-guard.sh`** (generated by `GenerateCredentialGuardScript` in
`internal/generators/`, proven by
`internal/generators/credential_guard_test.go:TestCredentialGuardScript_ParityAcrossStacks`) reads
`credential_guard.mode` from `trackfw.yaml` itself via a plain `grep`/`sed` extraction — the same
"generated shell keeps its own reader" pattern documented above for `roadmap_dir`, and for the same
reason: the script runs as a CLI hook (`PreToolUse`/`PostToolUse`) potentially without the `trackfw`
binary available in that execution context.

**`warn` mode writes to a dedicated attention file, not the shared one.** When
`credential_guard.mode` is `warn` (the default) and a match is found, the script writes
`$ROADMAP_DIR/.trackfw-credential-guard.json` — a file distinct from
`$ROADMAP_DIR/.trackfw-attention.json`, which is owned exclusively by the pre-existing
`trackfw-attention-signal.sh`/`trackfw-attention-cleanup.sh` pair. Earlier in this ML the
credential-guard warning was written to the shared `.trackfw-attention.json` path; that was corrected
before this ML shipped because `trackfw-attention-cleanup.sh` deletes that path unconditionally
(`rm -f`), and — confirmed against the official Codex CLI hooks documentation
(<https://developers.openai.com/codex/hooks>, retrieved 2026-08-05) — a harness that runs multiple
matching hooks of the same event **concurrently** (Codex CLI does this: "Multiple matching command
hooks for the same event are launched concurrently") can run the cleanup hook (matcher `".*"`) and the
credential-guard hook (matcher `"Bash"`) for the same `PostToolUse[Bash]` invocation at the same time,
letting the cleanup's `rm -f` race the credential-guard's write and delete the warning it just wrote.
Using a dedicated, unshared path removes the race entirely regardless of a given CLI's concurrency
model (sequential or parallel) — no other generated script reads, writes or deletes
`.trackfw-credential-guard.json`. Proven by
`internal/generators/credential_guard_test.go:TestCredentialGuardScript_AttentionCleanupDoesNotDeleteIt`
(and the Node.js/Python equivalents in `npm/tests/credential_guard.test.js` and
`pypi/tests/test_credential_guard.py`), which runs the credential-guard script in `warn` mode followed
by `trackfw-attention-cleanup.sh` and asserts the dedicated file survives. `block` mode never writes
either attention file — it aborts the tool call directly via exit code 2.

As of ML-1A of
`ROADMAP-2026-08-05-hooks-de-guarda-contra-materializacao-de-credenciais-reais-por-subagentes.md`,
the script existed but was not yet wired into any CLI's `hooks.json`/`settings.json`. Wave 2 of the
same roadmap wires it CLI by CLI; ML-2A (Claude Code) and ML-2B (Codex) are done as of this writing —
see below for the Codex wiring specifics. The remaining CLIs (Gemini, Copilot, Cursor, Kiro) are
wired in their own MLs later in Wave 2; the final consolidated support table across all CLIs is
Wave 5 (ML-5A) scope.

#### Codex wiring (ML-2B) — `PreToolUse`/`PostToolUse` matcher `"Bash"`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`InjectCodexHooks` (Go: `internal/generators/agentfiles.go`; Node.js:
`npm/src/generators/hooks.js:injectCodexHooks`; Python:
`pypi/trackfw/generators/hooks.py:inject_codex_hooks`) writes three independent hook events into
`.codex/hooks.json`:

| Event | Matcher | Script | Purpose |
|---|---|---|---|
| `PermissionRequest` | `.*` | `trackfw-attention-signal.sh` | Pre-existing (ML-2A/earlier) — fires only when Codex is about to prompt for approval (shell escalation / managed-network approval); does **not** fire for every command |
| `PreToolUse` | `Bash` | `trackfw-credential-guard.sh` | New — fires for **every** Bash tool call, regardless of whether approval is required |
| `PostToolUse` | `.*` | `trackfw-attention-cleanup.sh` | Pre-existing |
| `PostToolUse` | `Bash` | `trackfw-credential-guard.sh` | New |

Confirmed against the official Codex CLI documentation
(<https://developers.openai.com/codex/hooks>, retrieved 2026-08-05):

- `PreToolUse` intercepts Bash, `apply_patch` file edits, MCP tool calls and other local function
  tools; `matcher` is applied to `tool_name` (canonical value `Bash` for the shell tool). This is
  distinct from `PermissionRequest`, which "runs when Codex is about to ask for approval... It
  doesn't run for commands that don't need approval" — confirming the ADR's premise that
  `PermissionRequest` alone is not a reliable interception point for a guard that must see every
  Bash invocation.
- **Divergence from the ADR's preliminary research**: hooks are **enabled by default** in current
  Codex CLI. The `[features]` key exists to **turn hooks off** (`[features] hooks = false`;
  `codex_hooks` is accepted as a deprecated alias for the same key) — not to opt them in as the ADR's
  preliminary research speculated. No config.toml injection was needed or added for this ML; the
  trackfw-generated `.codex/hooks.json` is picked up automatically by any Codex CLI version with
  hooks enabled (the default).
- `PreToolUse` blocking uses **exit code 2** (reason on `stderr`) or a
  `hookSpecificOutput.permissionDecision: "deny"` JSON response on stdout — the exit-code-2 path
  already matches `trackfw-credential-guard.sh`'s existing `block` mode behavior with no script
  changes required.
- The `hooks.json` top-level schema (`{"hooks": {"<Event>": [{"matcher": "...", "hooks": [{"type":
  "command", "command": "..."}]}]}}`) matches what `InjectCodexHooks`/`injectCodexHooks`/
  `inject_codex_hooks` already produced for `PermissionRequest`/`PostToolUse` before this ML — no
  format migration was needed, only new entries.

Merge/idempotency follows the same pattern established for Claude Code in ML-2A: a pre-existing
third-party entry for the same matcher (e.g. a hand-written `PreToolUse[matcher:"Bash"]` hook) is
merged into (not overwritten or duplicated by) the new `trackfw-credential-guard.sh` command — see
`mergeClaudeHookArray` (Go). (Pré-v8: also Node.js's `mergeClaudeHookArray` and Python's
`_merge_codex_hook_entry` — the Python helper was added to bring Codex's Python injector to
matcher-merge parity with Go/Node.)

#### Gemini CLI wiring (ML-2C) — `BeforeTool`/`AfterTool` matcher `"run_shell_command"`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> **Status de legado (D7, ADR-2026-11-18):** o Gemini CLI é **legado para contas individuais** desde 2026-06-18; o fluxo do Google migrou para o Antigravity. O trackfw continua gerando e auditando os guards do Gemini CLI (quem tem chave de API paga segue usando), mas a regra `gemini_cli_legacy` emite um warning quando o projeto tem guard do Gemini CLI e nenhum guard do Antigravity — ver [Regra `gemini_cli_legacy`](#regra-gemini_cli_legacy--aviso-de-migração-do-gemini-cli-para-o-antigravity-d7-adr-2026-11-18-ml-3c) no final deste documento.


`InjectGeminiHooks` (Go: `internal/generators/agentfiles.go`; Node.js:
`npm/src/generators/hooks.js:injectGeminiHooks`; Python:
`pypi/trackfw/generators/hooks.py:inject_gemini_hooks`) writes four independent hook group entries into
`.gemini/settings.json`:

| Event | Matcher | Script | Purpose |
|---|---|---|---|
| `Notification` | `ToolPermission` | `trackfw-attention-signal.sh` | Pre-existing — fires only when Gemini CLI is about to prompt for permission; does **not** fire for every tool call |
| `BeforeTool` | `run_shell_command` | `trackfw-credential-guard.sh` | New — fires for **every** shell tool call, regardless of whether a permission prompt is needed |
| `AfterTool` | `*` | `trackfw-attention-cleanup.sh` | Pre-existing |
| `AfterTool` | `run_shell_command` | `trackfw-credential-guard.sh` | New |

Confirmed against the official Gemini CLI documentation
(<https://geminicli.com/docs/hooks/reference>, retrieved 2026-08-05 — fetched via `curl` and stripped
of markup; no WebFetch/WebSearch tool was available in this execution):

- `BeforeTool` "Fires before a tool is invoked. Used for argument validation, security checks, and
  parameter rewriting" — a real pre-execution interception point, distinct from `Notification`
  (`ToolPermission`), which the doc's own matcher-name-vs-lifecycle-event distinction implies only
  fires around permission prompts, not for every tool call (same limitation pattern already confirmed
  for Codex's `PermissionRequest` in ML-2B).
- `BeforeTool` supports `decision: "deny"` (alias `"block"`) and "Exit Code 2 (Block Tool): Prevents
  execution. Uses stderr as the reason" — already compatible with
  `trackfw-credential-guard.sh`'s existing `block` mode (exit 2 + stderr), no script change needed.
- The shell tool's canonical name is **`run_shell_command`**: "For `BeforeTool` and `AfterTool` events,
  the matcher field in your settings is compared against the name of the tool being executed. Built-in
  Tools: You can match any built-in tool (for example, `read_file`, `run_shell_command`)." Matcher is a
  regex evaluated against `tool_name` (doc: "Regex Support: Matchers support regular expressions").
- `AfterTool` "Fires after a tool executes. Used for result auditing, context injection, or hiding
  sensitive output from the agent" — confirms the pre-existing `AfterTool["*"]` wiring is indeed the
  post-execution equivalent already assumed by the code.
- The `settings.json` schema (`{"hooks": {"<Event>": [{"matcher": "...", "sequential": bool?, "hooks":
  [{"type": "command", "command": "..."}]}]}}`) matches what `InjectGeminiHooks`/`injectGeminiHooks`/
  `inject_gemini_hooks` already produced for `Notification`/`AfterTool` before this ML — no format
  migration was needed, only new group entries. The optional `sequential` field is not set by trackfw
  (defaults to unspecified/parallel-by-omission per the doc's `hooks` array default).
- Doc lists the tool-hook events as `Stable` (no preview/experimental marker found in the fetched
  reference page), unlike some other Gemini CLI hook categories — no minimum-version caveat is
  documented for `BeforeTool`/`AfterTool` specifically.

**Concurrency across matcher groups (explicitly investigated per this ML's brief):** the doc defines a
`sequential` field, but scoped **within one matcher group only** — "If `true`, hooks in this group run
one after another. If `false`, they run in parallel." It does not document ordering **between two
different matching groups** for the same event and the same `tool_name` (e.g. `AfterTool["*"]` vs.
`AfterTool["run_shell_command"]`, both matching a shell-tool call). No concurrency model is assumed
here for that case — it is left undocumented rather than guessed. This does not create the
Codex-style race found in ML-1A/ML-2B regardless of the real answer: `trackfw-credential-guard.sh`'s
`warn` mode writes only to its own dedicated `$ROADMAP_DIR/.trackfw-credential-guard.json`, a path no
other generated script (including `trackfw-attention-cleanup.sh`) reads, writes or deletes — so even if
Gemini CLI runs `AfterTool["*"]` and `AfterTool["run_shell_command"]` concurrently for the same call,
there is no shared file for them to race over.

Merge/idempotency follows the same `mergeClaudeHookArray`/`_merge_claude_hook_array` pattern as Claude
Code and Codex. The Python injector was rewritten in this ML to use the shared
`_merge_claude_hook_array` helper (already used by `inject_claude_hooks` in the same file) instead of
a bespoke "does any entry anywhere contain this command" check it previously used — the same class of
divergence ML-2A fixed in Go and ML-2B fixed in Python for Codex, which would otherwise append a
second `{"matcher": "run_shell_command", ...}` group instead of merging into an existing third-party
one. Side effect of that rewrite: the `name`/`timeout: 10000` fields the Python injector previously
wrote into Gemini hook entries (fields Go/Node never wrote, pré-v8) were dropped, so the binary
now produces the correct entry shape (`{"matcher", "hooks": [{"type", "command"}]}`) — informational-only
fields were traded for structural correctness ahead of ML-3A's structural gate.

**Known gap, found during this ML — fixed in a dedicated follow-up commit right after ML-2C:**
`GenerateCredentialGuardScript` — the function that actually writes
`scripts/trackfw-credential-guard.sh` to disk — was not called from any real command flow
(`trackfw init`/`discover`/`update`) in any of the stacks (pré-v8); only tests invoked it directly.
Every hook wired so far (Claude Code, Codex, Gemini) pointed at a script that was never generated by
the CLI itself in normal usage. This pre-dated ML-2C (already true for ML-2A/ML-2B). **Fixed** in
commit `6b267c4` (`fix(hooks): conecta geracao do trackfw-credential-guard.sh aos fluxos reais`):
call sites added alongside `GenerateAttentionScripts`/equivalents in `internal/generators/scaffold.go`,
`update.go`, `internal/discover/discover.go` (Go), `npm/src/generators/init.js`,
`npm/src/commands/discover.js`/`update.js` (Node.js), and `pypi/trackfw/generators/hooks.py`
(`inject_hooks_detected`) + `init_gen.py`/`pypi/trackfw/commands/discover.py` (Python), including an
upgrade-scenario test (`trackfw update` backfilling the script for a pre-existing project). Confirmed
end-to-end by the orchestrator: `trackfw init` in a fresh directory generates the executable script
and the `Bash`-matcher wiring together.

#### GitHub Copilot wiring (ML-2D) — `.github/hooks/trackfw-attention.json` format correction + matcher `"bash"`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`InjectCopilotHooks` (Go: `internal/generators/agentfiles.go`; Node.js:
`npm/src/generators/hooks.js:injectCopilotHooks`; Python:
`pypi/trackfw/generators/hooks.py:inject_copilot_hooks`) writes a dedicated (overwritten wholesale, same
pattern as Kiro) `.github/hooks/trackfw-attention.json`.

**Format divergence found and corrected.** Before this ML, Go and Node.js emitted
`{"hooks": [{"event": "preToolUse", "run": "..."}, {"event": "postToolUse", "run": "..."}]}`, while
Python emitted `{"version": 1, "hooks": {"preToolUse": [{"type": "command", "bash": "...", "cwd": ".",
"timeoutSec": 10}], "postToolUse": [...]}}`. Confirmed against the official documentation
(<https://docs.github.com/en/copilot/reference/hooks-reference>, retrieved 2026-08-05 via `curl` of the
page's embedded Next.js `renderedPage` JSON, stripped of markup):

- "Repository-level hook files — `.github/hooks/*.json` in the repository root" — files use "JSON
  format with version 1", schema `{"version": 1, "hooks": {"<event>": [<entry>, ...]}}`.
- The documented Command-hook entry shape is `{"type": "command", "bash": "YOUR_BASH_COMMAND",
  "powershell": "YOUR_POWERSHELL_COMMAND", "cwd": "OPTIONAL/WORKING/DIRECTORY", "env": {"VAR": "VALUE"},
  "timeoutSec": 30}` — this is **exactly** the shape Python already used (`type`/`bash`/`cwd`/
  `timeoutSec`), confirming Python was correct. The `{"hooks": [{"event", "run"}]}` array-of-flat-objects
  shape Go/Node emitted (pré-v8) does not match any format documented by GitHub and was not a
  legacy/deprecated variant found anywhere in the retrieved doc — it appears to have been an
  unverified guess baked in before this REQ. **Go and Node were aligned to Python's pre-existing
  (correct) format in this ML; the binary now uses that format.**

**Matcher — real support confirmed, contrary to the pre-ML assumption that Copilot had none.** The
"Matcher filtering" table lists `preToolUse -> toolName` and `postToolUse -> toolName` — "Optional regex
tested against `toolName`... compiled as `^(?:PATTERN)$`... must match the entire tool name." A worked
example is shown inline on a `postToolUse` command entry: `{"type": "command", "matcher": "bash|edit",
"bash": "./scripts/log-tool.sh"}`. The per-field reference table for command hooks (`bash`/`command`/
`cwd`/`env`/`powershell`/`timeout`/`timeoutSec`/`type`) does not itself list `matcher` as a field, even
though the matcher-filtering section documents and shows it — this is treated as defensive evidence, not
a blocker: per the doc's own malformed-item handling ("If a hook configuration file... contains a
malformed hook item, only that item is dropped and logged"), if some Copilot version silently rejected
`matcher` as an unknown field, the whole entry (not just the field) would be the risk. `matcher: "bash"`
is used on both new `preToolUse`/`postToolUse` credential-guard entries to scope them to the shell tool,
as a hardening layer on top of — not a replacement for — `trackfw-credential-guard.sh`'s own raw-payload
JWT/AWS-key scan (ML-1A), which does not depend on any specific field name and would still work as a
no-op-when-no-match filter even if the matcher were ignored by a given Copilot version.

**Tool name casing depends on event-name casing (camelCase vs PascalCase), not fixed.** The doc: "Two
payload formats are supported, selected by the event name used in the hook configuration: camelCase
format... Fields use camelCase [and] `toolName` [carries] the runtime tool name" vs. "VS Code compatible
format — Configure the event name in PascalCase (for example, `SessionStart`). Fields use snake_case...
Payloads for PascalCase `PreToolUse` report `tool_name` as the Claude tool name (for example, `Bash`, not
`bash`)." The tool-name mapping table lists the shell tool's **runtime** name as `bash` (lowercase). Since
this wiring uses camelCase event keys (`preToolUse`/`postToolUse`, matching the pre-existing
signal/cleanup entries), `matcher: "bash"` (lowercase) is correct — using `"Bash"` (the PascalCase/Claude
name) would silently never match under this event-casing scheme. `trackfw-credential-guard.sh` was
inspected directly to confirm it does not depend on this distinction either way: it greps the *entire*
raw stdin payload for the JWT/AWS-key regex and a redirect-target heuristic, with no field-name lookup at
all — so the payload-shape choice affects only the matcher's scoping precision, never detection
correctness.

**Concurrency (explicitly investigated per this ML's brief) — the most definitive answer found across
all CLIs wired so far.** The doc states plainly: "If multiple hooks of the same type are configured,
they execute in order." Unlike Codex (confirmed concurrent, ML-2B) or Gemini (undocumented cross-group
model, ML-2C), Copilot hooks for the same event run **serially, in configuration order** — no race is
possible between `trackfw-attention-cleanup.sh` (index 0 in `postToolUse`) and
`trackfw-credential-guard.sh` (index 1) here even setting aside the ML-1A dedicated-file fix. Related
exit-code behavior worth flagging for anyone editing the script later: "Command `preToolUse` hooks are
fail-closed on errors — a crash or non-zero exit (including exit 2) denies the tool call, even if the
hook's stdout JSON reports `permissionDecision: "allow"`" — so any future bug causing
`trackfw-credential-guard.sh` to exit non-zero for reasons unrelated to a real "block" decision would
deny the tool call under Copilot, not just genuine `credential_guard.mode: block` detections. Timeouts,
by contrast, are always fail-open per the same section.

Idempotency: the file is regenerated wholesale on every call (same "dedicated file, safe overwrite"
pattern as Kiro's `trackfw-attention.json`) — no merge helper is needed because trackfw is the sole owner
of this filename and always emits the same two events/four entries.

Cross-stack structural parity (Go vs. Node.js vs. Python) is covered by
`internal/generators/copilot_hooks_parity_test.go` (`TestInjectCopilotHooks_StructuralParityAcrossStacks`),
which invokes each stack's real `injectCopilotHooks`/`inject_copilot_hooks` implementation as a
subprocess (Node via `node -e`-equivalent script, Python via `python3 -c`) and compares the resulting
JSON structurally (event keys, entry count, `bash`/`type`/`matcher` fields) rather than byte-for-byte,
since each stack's own JSON serializer is free to choose its own formatting.

#### Cursor wiring (ML-2E) — `.cursor/hooks.json`, `hooks.beforeShellExecution`/`hooks.afterShellExecution`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`InjectCursorHooks` (Go: `internal/generators/agentfiles.go`; Node.js:
`npm/src/generators/hooks.js:injectCursorHooks`; Python:
`pypi/trackfw/generators/hooks.py:inject_cursor_hooks`) merges into `.cursor/hooks.json`, which is
read-modify-write (not a dedicated/overwritten file, same pattern as Claude/Codex/Gemini).

**UPDATE (2026-08-06, follow-up ML — see `ROADMAP-2026-08-06-corrige-divergencia-de-versao-pypi-e-schema-legado-de-hooks-do-cursor.md`, ML-1B):
the "not a real event" finding below was time-bound and has since been superseded — Cursor's own docs
changed underneath it.** The paragraph immediately below (dated 2026-08-05) is kept for the historical
record of what was true at investigation time, but **no longer describes the current behavior**. See
"RESOLUTION" further down for the corrected, current state.

**Pre-existing format was not a real Cursor event, as of 2026-08-05 — historical, superseded below.**
At the time, the pre-existing attention-signal/cleanup wiring wrote to top-level
`preToolUse`/`postToolUse` arrays of `{"command": "..."}` objects. Confirmed against the official
documentation (<https://cursor.com/docs/agent/hooks>, retrieved 2026-08-05 via `curl -L` of the page's
embedded Next.js RSC payload, unescaped and grepped) that this did **not** correspond to any hook event
Cursor exposed at that time: the real config schema is `{"version": 1, "hooks": {"<eventName>": [<entry>,
...]}}`, and the full documented event list at the time was `sessionStart`, `sessionEnd`,
`beforeShellExecution`, `beforeMCPExecution`, `afterShellExecution`, `afterMCPExecution`,
`beforeReadFile`, `afterFileEdit`, `beforeSubmitPrompt`, `preCompact`, `stop`, `beforeTabFileRead`,
`afterTabFileEdit` — no generic `preToolUse`/`postToolUse` event was documented at all. That ML's brief
explicitly scoped fixing this out ("preserve the existing entries, do not migrate them, only add the new
hook in parallel"); it was recorded as a known, unresolved divergence for a future ML.

**RESOLUTION (2026-08-06) — `preToolUse`/`postToolUse`/`postToolUseFailure` are now real, documented
Cursor events; the legacy wiring has been migrated, not removed.** Re-fetching the hooks doc on
2026-08-06 (`https://cursor.com/docs/agent/hooks` now 308-redirects to `https://cursor.com/docs/hooks`;
fetched via plain `curl -sL`, no special headers needed this time, and parsed the same embedded Next.js
RSC JSON payload) shows Cursor added three new generic events since the 2026-08-05 snapshot:
`preToolUse` / `postToolUse` / `postToolUseFailure`, documented as "Generic tool use hooks (fires for all
tools)" — "Called before any tool execution. This is a generic hook that fires for all tool types (Shell,
Read, Write, MCP, Task, etc.). Use matchers to filter by specific tools." `preToolUse`'s documented input
is `{"tool_name": "Shell", "tool_input": {"command": "...", "working_directory": "..."}, "tool_use_id",
"cwd", "model", ...}`; `postToolUse`'s is the same shape plus `tool_output`/`duration`. This is
structurally identical to Claude Code's `PreToolUse`/`PostToolUse` payload (`tool_name`/`tool_input`),
which is exactly the shape `scripts/trackfw-attention-signal.sh` and `trackfw-attention-cleanup.sh`
already parse (`.tool_name`, `.tool_input.question // .tool_input.command`) — **no script changes were
needed**, only re-nesting the existing entries from the top-level array into `hooks.preToolUse` /
`hooks.postToolUse`. `InjectCursorHooks`/`injectCursorHooks`/`inject_cursor_hooks` now write to the
nested location and, for backward compatibility, migrate any known trackfw entry still present in a
pre-migration file's top-level `preToolUse`/`postToolUse` arrays into the new location, deleting the
top-level key once empty — any *unrelated* entry a user added there themselves (those keys were always
inert, since Cursor never actually read them) is left untouched, never deleted on a guess. The `matcher`
field for `preToolUse`/`postToolUse` filters by tool type (e.g. `"Shell|Read|Write"`) and is optional;
intentionally omitted here — the attention signal must fire for every tool use, not a filtered subset,
same reasoning as `beforeShellExecution`'s omitted matcher documented below.

**`beforeShellExecution` confirmed as the real, Bash-specific, pre-execution event.** From the doc's
"Hook Types" reference:

```json
// beforeShellExecution input
{
  "command": "<full terminal command>",
  "cwd": "<current working directory>",
  "sandbox": false
}

// Output
{
  "permission": "allow" | "deny" | "ask",
  "user_message": "<message shown in client>",
  "agent_message": "<message sent to agent>"
}
```

The event's own list entry describes it as "Control shell commands", distinct from
`beforeMCPExecution`/`afterMCPExecution` ("Control MCP tool usage") — this answers the investigation's
first question: yes, `beforeShellExecution` is a real, dedicated, pre-execution shell event, unrelated
to the (non-existent) generic `preToolUse`.

**`afterShellExecution` confirmed as the post-execution shell event — audit-only, no permission
response.** "Fires after a shell command executes; useful for auditing or collecting metrics from
command output." Input adds `output`/`duration` to the same base fields (`command`, `sandbox`); no
`permission`/`allow`/`deny`/`ask` output is documented for it (the command has already run — there is
nothing left to block). Wired here in parallel with `beforeShellExecution`, mirroring the
`PreToolUse`+`PostToolUse` pairing already used for the other CLIs in this wave, so a credential that
only surfaces in captured command *output* (not the command string itself) is still flagged.

**Exit code behavior confirmed to already match `trackfw-credential-guard.sh`'s existing contract — no
script change required.** Per the doc's "Exit code behavior" list: "Exit code `0` - Hook succeeded, use
the JSON output"; "Exit code `2` - Block the action (equivalent to returning `permission: \"deny\"`)";
"Other exit codes - Hook failed, action proceeds (fail-open by default)." A worked minimal example hook
in the same doc exits `0` with **no stdout output at all** (`cat > /dev/null; exit 0`), confirming that
an empty/absent JSON response on exit `0` is valid and does not error — the client defaults to
proceeding. `trackfw-credential-guard.sh` (ML-1A) already exits `2` for `credential_guard.mode: block`
detections (writing the reason to stderr) and exits `0` for everything else (`warn` mode included, which
writes its own warning to the dedicated `.trackfw-credential-guard.json` file, not stdout) — this is
**exactly** Cursor's `deny`/(implicit-)`allow` convention, so the script required zero modification to
be wired under Cursor. Emitting an explicit `{"permission": "allow", "agent_message": "..."}` JSON body
on `warn` (to additionally surface the warning inline to the agent, not just via the polled attention
file) was considered and rejected for this ML: the script is byte-for-byte shared across all six wired
CLIs (`internal/generators/credential_guard_parity_test.go`), and none of the other five parse or expect
JSON on the guard's stdout — adding Cursor-specific stdout output would require either payload-sniffing
logic (fragile, and every other CLI's investigation found the script is intentionally payload-shape
agnostic) or risk polluting stdout for CLIs that do inspect it. Exit-code-only is the simplest option
that is already fully correct per the documented contract.

**Matcher — real, but intentionally omitted here.** A worked example shows `beforeShellExecution`
entries support an optional `"matcher"` field: `{"command": "./scripts/approve-network.sh", "timeout":
30, "matcher": "curl|wget|nc"}`. Unlike the tool-name matchers used for Claude/Codex/Gemini/Copilot,
this `matcher` is a regex evaluated against the **command string itself** — the event is already
shell-specific, so there is no `tool_name` to filter on (this answers the investigation's third
question: no additional tool-type filtering is needed or possible at this level; the event boundary
already does that job). `trackfw-credential-guard.sh` must see every shell command to scan for
JWT/AWS-key patterns, so no `matcher` is set on the entries this ML adds.

**Concurrency — not documented on either retrieved page; not assumed.** Unlike Codex (confirmed
concurrent, ML-2B) or Copilot (confirmed serial-in-order, ML-2D), no statement about the execution
order/model of multiple hooks registered on the same event was found in the Cursor hooks reference
page as retrieved on 2026-08-05 or re-retrieved on 2026-08-06. Not a blocker: every event array this
wiring writes (`hooks.preToolUse`, `hooks.postToolUse`, `hooks.beforeShellExecution`,
`hooks.afterShellExecution`) only ever contains the single trackfw entry for that event, so there is no
same-event multi-hook race to reason about here regardless of Cursor's true concurrency model.

Idempotency and version handling: `version` is set to `1` only if the field is absent from a
pre-existing `.cursor/hooks.json` (a user-provided value, e.g. from a future schema bump, is never
overwritten); all four `hooks.*` arrays are merged via the same flat-array `{command}`-dedup helper
(`mergeSimpleCommandArray`/`hasEntry`/`_has_entry`) — re-running the injector never duplicates entries.
The one-time migration of legacy top-level `preToolUse`/`postToolUse` entries (2026-08-06 ML) is also
idempotent: once a known entry has been migrated out, re-running the injector finds nothing left to
migrate and is a no-op on the top-level keys.

#### Kiro wiring (ML-2F) — `.kiro/hooks/trackfw-attention.json` format correction + `PreToolUse`/`PostToolUse` matcher `"shell"`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`InjectKiroHooks` (Go: `internal/generators/agentfiles.go`; Node.js:
`npm/src/generators/hooks.js:injectKiroHooks`; Python:
`pypi/trackfw/generators/hooks.py:inject_kiro_hooks`) fully overwrites
`.kiro/hooks/trackfw-attention.json` — a dedicated file, owned exclusively by trackfw, with no user
content to preserve (same overwrite pattern documented for Kiro in the Copilot section above as a point
of comparison, and confirmed there as GitHub Copilot's own pattern too).

**Investigation resolved the ADR's open question affirmatively.** Confirmed against the official
documentation — <https://kiro.dev/docs/hooks/>, <https://kiro.dev/docs/hooks/types> and
<https://kiro.dev/docs/hooks/actions/> (all retrieved 2026-08-05, via `curl -L` of each page's embedded
Next.js RSC/HTML payload, since WebFetch/WebSearch were unavailable in this session) — that `PreToolUse`
is a real, distinct trigger, not limited to file/IDE events like `PostFileSave`. The "Available triggers"
table on the hooks overview page lists `PreToolUse`: "Before a tool is about to execute", Can block:
**Yes** — alongside `PostFileSave`/`PostFileCreate`/`PostFileDelete` (Can block: No) and
`PostToolUse`/`SessionStart`/`Stop`/`PostTaskExec` (Can block: No). The dedicated "Pre Tool Use" section
of `hooks/types` confirms: "Triggers when the agent is about to invoke a tool. Can validate and block
tool usage." This is unambiguous: `PreToolUse` intercepts tool invocations — including shell commands —
before execution, resolving the ADR's doubt in favor of implementing the wiring (not re-scoping).

**Pre-existing format was wrong on all three field names — corrected here, same file.** Before this ML (pré-v8),
all three stacks emitted `{"hooks": [{"name", "description", "event": "PreToolUse", "matcher":
{"tool_name": ".*"}, "action": {...}}]}`. None of `"event"` (as a top-level hook field), `matcher` as an
object, or the top-level payload missing `"version"` match the documented schema. The real schema, per
the "Hook file schema" example and the "Field reference" table on the hooks overview page:

```json
{
  "version": "v1",
  "hooks": [
    {
      "name": "example-hook",
      "trigger": "PostFileSave",
      "matcher": "\\.(ts|tsx)$",
      "action": { "type": "command", "command": "npx eslint --fix" }
    }
  ]
}
```

Field reference confirms: `version` (required, currently the string `"v1"`), `hooks[].trigger`
(required, "Event that fires the hook (PascalCase)"), `hooks[].matcher` (optional, "Regex pattern to
filter which events fire this hook. For `PreToolUse`/`PostToolUse`, matches tool name. For file events,
matches file path. Defaults to always-match."). There is no `"event"` field anywhere in this schema, and
`matcher` is always a scalar regex string, never an object. Because this file is fully owned/overwritten
by trackfw (unlike the Claude/Codex/Gemini/Cursor merge targets), this ML corrects **all** entries in the
file — including the pre-existing `trackfw-attention-signal`/`trackfw-attention-cleanup` hooks, which had
never used a valid field shape and (per the schema) would very likely never have fired in a real Kiro
installation — to `trigger`/scalar-`matcher`/`version: "v1"`, rather than leaving a known-invalid legacy
shape sitting next to newly-added, schema-correct entries in the same array. This mirrors the ML-2D
precedent for GitHub Copilot (also a fully-owned file, also realigned wholesale once the real schema was
confirmed), and differs from the ML-2E precedent for Cursor (a merge target with real user content,
where the legacy-but-wrong entries were deliberately left untouched and only documented).

**Matcher vocabulary and the shell tool's identifier.** The "Pre Tool Use" section of `hooks/types`
documents the `matcher` vocabulary for tool hooks precisely: built-in categories `read`/`write`/`shell`/
`web`/`spec` (`shell` = "all built-in shell command-related tools"), `*` for "all tools (built-in and
MCP)", `@mcp`/`@powers`/`@builtin` source prefixes (regex-matched), and canonical tool names with
aliases — explicitly worked example: `"execute_bash"` or `"shell"` — "Match shell command execution".
`.*` (a regex wildcard, previously emitted by all three stacks pré-v8 for the pre-existing signal/cleanup hooks)
does **not** appear anywhere in this vocabulary; `*` (a literal asterisk, "all tools") is the documented
match-everything value and is what this ML uses for the realigned signal/cleanup entries.
`trackfw-credential-guard-pre`/`-post` use `matcher: "shell"` (the broader category alias, matching every
built-in shell tool) rather than the single canonical id `"execute_bash"`, since the guard's purpose is
to see every shell invocation, not one specific tool identifier.

**Blocking contract — stricter than Claude Code/Codex/Gemini, already satisfied without a script
change.** Per `hooks/actions` (CLI tab): "If the command returns an exit code of `0` indicating success,
the stdout output of the command is added to the agent's context. If the command returns any other exit
code, the stderr output of the command is sent to the agent, and the agent is notified that the hook
returned an error. Additionally, in the case of the Pre Tool Use hook, the tool invocation is blocked."
Unlike Claude Code/Codex/Gemini (which key specifically on exit code `2`), Kiro blocks a `PreToolUse`
command hook on **any** non-zero exit code. `trackfw-credential-guard.sh` (ML-1A) was re-audited against
this stricter contract: every normal-operation exit path in the script is an explicit `exit 0`
(no-op/non-match/ephemeral-redirect/`warn` mode after logging) or `exit 2` (`block` mode) — there is no
code path that intentionally returns `exit 1` or any other non-zero value, so `warn` mode never
spuriously blocks a Kiro tool call. The only residual risk is an unguarded environment failure under the
script's `set -euo pipefail` (e.g. `mkdir -p` failing on a read-only filesystem) aborting with a
non-explicit exit code — this is a generic script-authoring risk shared by every trigger/CLI this hook is
wired into, not a hazard specific to Kiro's stricter any-non-zero-blocks semantics.

**STDIN payload.** `PreToolUse`/`PostToolUse` command actions receive JSON on stdin:
`{"hook_event_name", "cwd", "session_id", "tool_name", "tool_input"}` (confirmed by worked examples on
both `hooks/types` and the hooks overview page). `trackfw-credential-guard.sh` scans the raw payload text
for JWT/AWS-key patterns regardless of field names (ML-1A design decision), so it works unmodified under
this shape.

**Wired entries.** `PreToolUse`/`matcher: "shell"` and `PostToolUse`/`matcher: "shell"`, both pointing at
`scripts/trackfw-credential-guard.sh`, added alongside the schema-corrected
`trackfw-attention-signal` (`PreToolUse`/`matcher: "*"`) and `trackfw-attention-cleanup`
(`PostToolUse`/`matcher: "*"`) entries, in the same `hooks` array. Idempotent: the file is always fully
regenerated with the same four entries, so re-running the injector never duplicates or drifts.

#### Antigravity wiring (ML-3B) — `.agents/hooks.json`, grupo `trackfw`, só `PreToolUse`

<!-- trackfw-contract: gate=internal/generators/antigravity_hooks_test.go,internal/validator/validator_guard_hook_concordance_external_test.go partial=TestInjectAntigravityHooks cobre create/idempotente/symlink-rejeição/sem-BOM/sem-PSPOSIX/migração-git-branch; os testes de concordância ML-3C exercem os matchers e a linha CmdExe via ValidateUnfiltered -->

`InjectAntigravityHooks` (`internal/generators/agentfiles.go`) escreve `.agents/hooks.json` com
um único grupo nomeado `"trackfw"`. Terceiros podem ter outros grupos no mesmo arquivo — são preservados
intactos via round-trip JSON (`map[string]interface{}`).

**Arquivo e esquema.** O Antigravity usa o formato `{groupName: {event: [{matcher, hooks:[{type,command}]}]}}` —
o nível raiz é um mapa de nome-de-grupo → mapa de eventos. Dentro do grupo `"trackfw"` há só `"PreToolUse"`:
`PostToolUse` não bloqueia no Antigravity (medido no `agy` 1.5.11, §11 do contrato de hooks). O evento de atenção
(`Notification`) não existe no Antigravity — o hook de atenção do board não tem equivalente e permanece residual.

**Linha de hook e família de shell.** O comando emitido é a forma **cmd.exe** (D1, ADR-2026-11-18):
```
trackfw guard credential || exit 2
trackfw guard git-branch || exit 2
```
Esta forma é válida tanto em `sh -c` (macOS, medido) quanto em `cmd /s /c` (Windows, medido) — os dois
shells que o `agy` 1.5.11 usa ao executar hooks. A forma PSPOSIX não serve: `cmd.exe` não a interpreta.
Se o `trackfw` não estiver no PATH, a linha sai com 127 (`sh`) ou 9009 (`cmd`) e vira `exit 2`: fail-closed.

**Matchers (D5, ADR-2026-11-18).** Quatro entradas em `PreToolUse`:

| Matcher | Guard | Motivo |
|---|---|---|
| `run_command\|manage_task` | `trackfw guard credential` | Shell (`run_command`) e gerenciamento de tarefa (`manage_task`) — camada 1 varre `toolCall` raw; inclui `CommandLine` de `run_command` e `Input` de `manage_task` |
| `write_to_file\|replace_file_content\|multi_replace_file_content` | `trackfw guard credential` | Ferramentas de escrita/substituição de arquivo — equivalente das pernas de escrita do Gemini CLI |
| `view_file` | `trackfw guard credential` | Leitura de arquivo — camada 2 lê `toolCall.args.AbsolutePath` (D5); não é decorativa: o guard inspeciona o conteúdo do arquivo referenciado |
| `run_command` | `trackfw guard git-branch` | Só `run_command` — `manage_task` carrega `Input`, não `CommandLine`; o git-branch guard extrairia string vazia e a entrada seria decorativa |

**Contrato de saída (D2, ADR-2026-11-18).** Exit ≠ 0 bloqueia; exit 0 com stdout vazio libera.
Stdout não-JSON com exit 0 bloqueia — portanto **o guard nunca escreve no stdout ao liberar**.

**Payload (D3, ADR-2026-11-18).** O Antigravity entrega:
- `toolCall.args.CommandLine` — o comando a ser executado (prioridade 5 de `ExtractCommand` e `credExtractCmdAndCwd`; ver [Contrato de payload do script](#contrato-de-payload-do-script-gitbranchguardscript))
- `cwd` — raiz do workspace (o cwd do hook é `.agents/`, não a raiz; o guard sobe o `trackfw.yaml` a partir daí)
- `lastUserInput` — presente em TODOS os payloads; a camada 1 do guard de credencial **não** varre este campo em payloads Antigravity (D4) — só varre os bytes de `toolCall`, prevenindo falso positivo quando o prompt do usuário contém um segredo
- `toolCall.args.AbsolutePath` — extraído pela camada 2 do guard de credencial quando `toolName == "view_file"`

**Detecção de schema Antigravity.** A função `isAntigravityPayload` (`internal/guard/payload.go`) classifica um
payload como Antigravity quando `toolCall` é um objeto JSON **e** `hookEventName` está presente. Ambas as
condições são necessárias (case-sensitive).

**cwd e HOME no Windows.** No Windows, `HOME` chega vazio ao hook; `USERPROFILE` está disponível.
O cwd do processo de hook é `<projeto>/.agents` — a busca de `trackfw.yaml` sobe a árvore e encontra a raiz.

**Dedup e migração.** A versão anterior desta branch (pré-ML-3B-corretivo) registrava o guard de
git-branch no matcher `run_command|manage_task`. A passagem de migração de `InjectAntigravityHooks`
remove qualquer entrada de git-branch do matcher amplo e re-registra no matcher correto `run_command`.

**Guard global (ML-3B2 REQ-2026-11-17).** `antigravity-credential-guard` e `antigravity-git-branch-guard` (alvos de `trackfw update harness`) implementados em ML-3B2. Caminho global: `~/.gemini/config/hooks.json`. Home no Windows: `USERPROFILE` via `os.UserHomeDir()` (medido ML-1B §12 de `docs/portabilidade/2026-11-18-antigravity-contrato-de-hooks.md` — agy lê `USERPROFILE`, não `FOLDERID_Profile`). Formato Antigravity (grupo `trackfw`, só `PreToolUse`). Credential guard: três matchers D5 (run_command|manage_task, write_to_file|..., view_file), comando `"trackfw guard credential --global || exit 2"`. Git-branch guard: matcher `run_command`, mesmo comando de projeto (`"trackfw guard git-branch || exit 2"`). Leg-independence: cada alvo chama só o seu helper (`antigravityInjectCredential` / `antigravityInjectGitBranch`) — rodar só um alvo não perturba o outro. Idempotente, sem BOM, proteção de symlink (`rejectHarnessSymlink`, raiz = `HomeFor(CLIAntigravity)`). `enabled:false` removido com aviso (ML-FA2). Auditado via `globalGuardConfigFiles` / `guardGlobalHookLayout` (schema `hookCmdSchemaAntigravity`) nas 6 funções de validação global.

**Merge e idempotência.** Segue o mesmo padrão dos outros CLIs: terceiros preservados, entradas trackfw
deduplicadas. A proteção de symlink (`pathguard.RejectAndReport`) impede escrita através de `.agents/`
simbólico.

**Correções ML-FA2 (REQ-2026-11-17) — red-team F1/F2/F3/F5:**

- **F5 — write-scope:** `.agents/hooks.json` foi adicionado a `writeScopeSubagentFrozenRelPaths` (`internal/guard/writescope.go`). Um subagente Claude Code (com `agent_id`) não pode sobrescrever esse arquivo; `agent_id` ausente (sessão principal) continua podendo escrever. Outros arquivos em `.agents/` (ex. `.agents/skills/`) não são afetados.

- **F2 — `InjectAntigravityHooks` e `enabled:false`:** quando o grupo `"trackfw"` em `.agents/hooks.json` já existe com `"enabled":false`, o injector remove a chave e emite um aviso em stderr:
  `trackfw: warning: .agents/hooks.json trackfw group had "enabled":false — guard was disabled; re-enabling (ML-FA2 REQ-2026-11-17)`
  Grupos de terceiros com `"enabled":false` não são tocados. Valor não-booleano (incluindo a string `"false"`) é ignorado — a doc §5.3 define o campo como booleano e valores fora do contrato não são tratados.

- **F3 — `validate` detecta `enabled:false`:** `validateCredentialGuardPresenceWarnings` agora verifica se o grupo `"trackfw"` em `.agents/hooks.json` tem `"enabled":false` (booleano). Quando sim, emite um aviso por evento obrigatório (mesma severidade que ausência de entradas) mesmo com as entradas D5 presentes, pois o Antigravity suprime o grupo inteiro. Implementado via `hookschema.AntigravityGroupDisabled` (`internal/hookschema/hookschema.go`) — único ponto de verificação de `enabled` por grupo. `WalkAntigravityEntries` não foi alterado: o auditsurface continua enxergando entradas em grupos desabilitados (hook hostil escondido por `enabled:false` deve ser auditável). String `"false"` não é tratada como desabilitado.

- **F1 — P5 requer schema Antigravity:** `ExtractCommand` (`internal/guard/payload.go`) e `credExtractCmdAndCwd` (`internal/guard/credential.go`) agora verificam `isAntigravityPayload(root)` antes de extrair `toolCall.args.CommandLine` (prioridade 5). Sem `hookEventName` presente, P5 retorna vazio — evita que um payload sem schema Antigravity dispare o guard indevidamente. Payloads com `hookEventName` continuam funcionando normalmente.

#### OpenCode guard (`opencode-guard`) — ML-5E (REQ-2026-11-17)

<!-- trackfw-contract: gate=internal/opencodeplugin/opencodeplugin_jsruntime_test.go,internal/validator/validator_opencode_plugin_test.go,internal/agentconfig/agentconfig_test.go,internal/commands/init_guard_hooks_test.go,scripts/check-update-parity.sh partial=TestOpenCodePlugin_JSRuntime/arm1_shell_secret_throws proves shell tool with secret exits 2 and throws "operation blocked" (not ENOENT); TestOpenCodePlugin_JSRuntime/arm2_innocuous_passes proves innocuous command exits 0 with empty stdout (D2 invariant); TestOpenCodePlugin_JSRuntime/arm3_enoent_throws proves spawnSync with no trackfw in PATH throws ENOENT fail-closed; TestOpenCodePlugin_JSRuntime/arm4_write_self_throws proves write to plugin file fires D4 self-protection before spawnSync; TestOpenCodePlugin_JSRuntime/arm5_read_payload_structure proves read tool payload has hook_source:"opencode" and absolute tool_input.file_path; TestOpenCodePlugin_JSRuntime/arm11_webfetch_secret_throws proves webfetch URL with credential routes to guard and throws; TestOpenCodePlugin_JSRuntime/arm12_websearch_secret_throws proves websearch query with credential routes to guard and throws (ML-5I2); TestOpenCodePlugin_JSRuntime/arm13_symlink_projectdir_throws proves symlinked projectDir does not bypass D4 self-protection for config files (N1 fix); TestOpenCodePlugin_JSRuntime/arm14_symlink_globalconfigdir_throws proves symlinked OPENCODE_CONFIG_DIR does not bypass D4 for global plugins dir (N1 fix); TestOpenCodePlugin_JSRuntime/arm15_patch_ab_prefix_throws proves "+++ b/.opencode/plugins/evil.js" header is blocked after a/b prefix strip (N2 fix); TestOpenCodePlugin_JSRuntime/arm16_patch_ab_prefix_control_ok proves "+++ b/src/main.go" header is not blocked — N2 fix does not over-block safe patches; TestOpenCodePlugin_JSRuntime/arm17_all_pathfields_checked proves {filePath:innocuous, path:protected} both checked — reversed-field bypass closed (F7 fix); TestOpenCodePlugin_JSRuntime/arm18_patch_no_header_throws proves patch/apply_patch with no recognizable headers is fail-closed (F5 fix); TestOpenCodePlugin_JSRuntime/arm19_mixed_patch_rename_to_plugin_throws proves mixed patch (unified section innocent + git rename to plugin) fires D4 self-protection not ENOENT (N4-ML5I4 diff --git + rename); TestOpenCodePlugin_JSRuntime/arm20_rename_only_to_plugin_throws_d4_not_failclosed proves rename-only patch targeting plugin fires D4 self-protection not fail-closed (N4-ML5I4 rename recognized); TestOpenCodePlugin_JSRuntime/arm21_rename_innocent_control_ok proves rename of innocent files does not over-block (N4-ML5I4 control); TestOpenCodePlugin_JSRuntime/arm22_copy_to_plugin_throws proves copy-to patch targeting plugin fires D4 self-protection not fail-closed (N4-ML5I4 copy from/to recognized); TestOpenCodePlugin_JSRuntime/arm23_quoted_octal_header_throws proves C-string-quoted +++ header with \\056 octal decoded to .opencode/plugins/evil.js fires D4 self-protection (N4-ML5I4 unquoteGitPath); TestOpenCodePlugin_JSRuntime/arm24_mention_zpfx_throws proves "+++ z/.opencode/plugins/x.js" header fires D4 self-protection from mention scan before second-layer extraction (N5-ML5I5 git-apply -pN bypass closed); TestOpenCodePlugin_JSRuntime/arm25_mention_mixedcase_throws proves "+++ z/.OpenCode/Plugins/x.js" mixed-case header fires D4 self-protection from mention scan via lowercasing (N5-ML5I5 case bypass closed on all platforms); TestOpenCodePlugin_JSRuntime/arm26_opencode_notes_no_throw proves patch touching src/opencode-notes.md ("opencode" substring, not a protected pattern) does not trigger mention scan and passes (N5-ML5I5 control); TestOpenCodePlugin_JSRuntime/arm27_octal_zprefix_throws proves '+++ "z/\056opencode/plugins/x.js"' (octal-encoded dot, z/ prefix) is denied by either N6-a octal-decode mention or N6-b candidate needle scan — before fix rc=0 bypass (N6-ML5I6); TestOpenCodePlugin_JSRuntime/arm28_octal_in_body_throws proves octal \\056opencode in patch body (innocent header) fires D4 from N6-a mention octal-decode haystack — before fix rc=0 bypass (N6-ML5I6); TestOpenCodePlugin_JSRuntime/arm29_global_dir_mention_throws proves patch body mentioning <OPENCODE_CONFIG_DIR>/plugins/x.js fires D4 from global-dir-qualified needle in mention scan — always passes on ML-5I5+, adds coverage (N6-ML5I6); TestOpenCodePlugin_NoOpenCodeDir_Silent proves no .opencode/ dir is silent (D5); TestOpenCodePlugin_PluginAbsent_Warns proves absent plugin warns with remedy "trackfw update" (not "update harness"); TestOpenCodePlugin_Stale_Warns proves stale plugin warns with "trackfw update"; TestOpenCodePlugin_MissingMarker_Warns proves missing marker warns with "trackfw update"; TestOpenCodePlugin_Canonical_Silent proves up-to-date plugin is silent; TestOpenCodePlugin_GlobalAbsent_Warns proves project-present+global-absent warns with "update harness" remedy (D6); TestOpenCodePlugin_GlobalPresent_Silent proves project+global both present is silent (D6); TestOpenCodePlugin_ProjectAbsent_D6Silent proves D6 is silent when project plugin absent; TestOpenCodePlugin_ValidateForTest_Absent_IsWarning proves D5 is routed via applyRuleWarnOnly (warning not violation); TestOpenCodePlugin_GlobalSiblingJS_Warns proves unexpected .js in global plugins/ triggers warning (N3 fix); TestOpenCodePlugin_GlobalConfigPluginsKey_Warns proves "plugins" key in global opencode.json triggers warning (N3 fix); TestOpenCodePlugin_JSONCBlockComment_Warns proves /* */ block comment in opencode.jsonc is stripped before parse (N4 fix); TestOpenCodePlugin_JSONCTrailingComma_Warns proves trailing comma before } in opencode.jsonc is removed before parse (N4 fix); TestOpenCodeConfigDir_OPENCODE_CONFIG_DIR_Honoured proves OPENCODE_CONFIG_DIR takes precedence (R-1); TestOpenCodeConfigDir_XDG_CONFIG_HOME_Honoured proves XDG_CONFIG_HOME/opencode fallback; TestOpenCodeConfigDir_Default_JoinsHomeDotConfigOpenCode proves default <home>/.config/opencode; TestOpenCodeConfigDir_Windows_UsesUserprofile proves Windows USERPROFILE path; TestOpenCodeConfigDir_RelativeOPENCODE_CONFIG_DIR_ReturnsError proves relative path rejected; TestOpenCodeConfigDir_SpacesOnlyOPENCODE_CONFIG_DIR_FallsThrough proves spaces-only treated as unset; TestOpenCodeConfigDir_OPENCODE_CONFIG_DIR_TakesPrecedenceOverXDG proves OPENCODE_CONFIG_DIR beats XDG; TestOSCLIHomeResolver_WindowsBranch_OpenCode proves Windows resolver uses USERPROFILE for OpenCode; TestInjectHooksForTools_OpenCodeCreatesPlugin proves InjectHooksForTools(["opencode"]) writes plugin with marker; TestInjectHooksForTools_UnknownToolNoFiles proves unknown tool creates no files; check-update-parity.sh 5c-2 proves state=missing without --install-missing and no file written; check-update-parity.sh 5c-3 proves --install-missing writes file with const SCOPE = "global" -->

**Mechanism.** OpenCode loads CommonJS plugins from two locations: project-scoped
`.opencode/plugins/trackfw-guard.js` and global `<openCodeConfigDir>/plugins/trackfw-guard.js`.
Unlike other CLIs, there is no JSON hook file — the guard is a `.js` plugin embedded in the binary
(`internal/opencodeplugin/trackfw-guard.js`, `go:embed`) and written by
`InjectOpenCodePlugin` (project) or the global harness target `opencode-guard`.

**Asset contract.** The embedded asset (`internal/opencodeplugin/trackfw-guard.js`) must have:
- `// trackfw:opencode-guard` on the **first line** — audit sentinel read by both the validator and
  the update harness.
- `const SCOPE = "project"` on **exactly one line** — replaced with `"global"` by `Render("global")`
  for the global variant. `Render` returns `bytes.Clone(assetBytes)` for `"project"` to prevent
  shared-slice mutation.

**Config dir precedence (OpenCode).** `OPENCODE_CONFIG_DIR` → `XDG_CONFIG_HOME/opencode` →
`<home>/.config/opencode`. Implemented in `agentconfig.OpenCodeConfigDirWithSource`. Home on
Windows: `effectiveUserHomeDir()` (same as other CLIs on the same resolver).

**D4 self-protection.** The plugin uses `globalOpenCodeConfigDir()` (env-based precedence, same
as Go) to protect both the project plugin and the global plugin from being overwritten. Using
`dirname(dirname(__filename))` would only be correct for the global variant.

**D4 self-protection — ML-5I3 fixes (N1/N2/F5/F7).**
- **N1 (symlink bypass closed):** `protectedDirs` and `protectedFiles` are now resolved via
  `realpathOrParent` before comparison, so a symlinked `projectDir` or `OPENCODE_CONFIG_DIR`
  (e.g. dotfile managers: `~/.config → /data/config`) no longer creates a bypass.
- **N2 (a/b prefix closed):** `extractPatchTargets` adds both the raw form and the `a/`-`b/`-stripped
  form of `+++`/`---` headers as candidates, closing the `git diff` default-prefix bypass.
- **F7 (reversed-field bypass closed):** `selfProtect` now checks ALL present path fields
  (`filePath`, `path`, `file_path`, `file`) as candidates, not just the first non-null one.
- **F5 (fail-closed):** `patch`/`apply_patch` with no recognizable headers in any string field
  throws fail-closed with an explicit "fail-closed F5" message; previously returned (ALLOW).

**D4 self-protection — ML-5I4 fix (N4-ML5I4): git rename/copy headers and C-string quoting.**
- **`diff --git a/X b/Y` recognized:** both paths (and their `a/`-`b/`-stripped forms) are added as
  candidates. Handles both unquoted and C-string-quoted tokens (see below).
- **`rename from/to` and `copy from/to` recognized:** the literal path in each header is added as a
  candidate; this closes the mixed-patch bypass where a unified-diff section contributes an innocent
  candidate that prevents F5 from firing while the rename/copy target escapes detection.
- **C-string quoting decoded (`unquoteGitPath`):** git quotes paths that contain special bytes using
  C-string escaping (`\"`, `\\`, `\NNN` octal). `unquoteGitPath` is applied to ALL header tokens
  (`+++`/`---`, `diff --git`, rename/copy). A malformed quoted token (unterminated, unknown escape,
  truncated octal) throws fail-closed rather than being skipped — skipping would recreate the
  mixed-patch bypass. Octal `\056` (`.`) in `+++ "b/\056opencode/plugins/evil.js"` decodes to
  `.opencode/plugins/evil.js` and is blocked by D4 (arm23).
- **Helper `parseDiffGitTokens`** parses the `diff --git` line handling both quoted and unquoted
  tokens without splitting on the intermediate space (quoted tokens may contain spaces).

**D4 self-protection — ML-5I5 fix (N5-ML5I5): mention scan for patch/apply_patch.**
- **Mention scan (first layer, before header extraction):** for `patch`/`apply_patch`, ALL
  string-valued args are concatenated (separated by `\n`), backslash-normalized to `/`, and
  lowercased. The resulting text is searched for any of: `.opencode/plugin` (matches both
  `plugin/` and `plugins/`), `opencode.json` (matches `.jsonc` as a prefix), and the global
  config dir in both its raw form and its `realpathSync` form (when different — covers symlinked
  config dirs), each followed by `/plugin` or `/opencode.json`. A match throws immediately with
  a "D4 self-protection" message before any header extraction takes place.
- **Closes `git apply -pN` bypass (arm24):** `+++ z/.opencode/plugins/x.js` feeds
  candidate `<projectDir>/z/.opencode/plugins/x.js` into the second-layer directory check; that
  candidate is NOT under `.opencode/plugins/` after resolution, so the check passes. The mention
  layer catches `.opencode/plugin` in the raw text and denies before extraction runs.
- **Closes mixed-case + prefix bypass on Linux (arm25):** `+++ z/.OpenCode/Plugins/x.js`
  similarly escapes second-layer detection (z/ prefix + case-sensitive comparison on Linux). The
  mention layer lowercases the haystack and matches `.opencode/plugin` on all platforms.
- **Control arm26:** a patch whose headers and body mention `opencode` only as part of a filename
  (`src/opencode-notes.md`) does not trigger the mention scan — the patterns require the full
  `.opencode/plugin` or `opencode.json` substring.
- `extractPatchTargets` + F5 fail-closed remain as the second layer.

**D4 self-protection — ML-5I6 fix (N6-ML5I6): octal-decode second haystack and candidate needle scan.**
- **N6-a — second mention haystack (octal decoded):** the mention scan now checks a second
  haystack (`n5LowOct`) in which `\NNN` octal sequences are decoded (same range as
  `unquoteGitPath`) _before_ the `\` → `/` pass. This catches `+++ "z/\056opencode/plugins/x.js"`
  (octal-encoded `.`): the original pass converts `\056` to `/056` (no match), but `n5LowOct`
  decodes `\056` → `.` first, so `.opencode/plugin` is found and throws D4 (arm27, arm28).
  The original `n5Low` haystack is kept so that Windows paths with literal backslash-digit
  sequences (e.g. `C:\Users\100x`) continue to match the global-dir needle without false
  negative from octal misinterpretation.
- **N6-b — decoded-candidate needle scan:** after `extractPatchTargets` populates `candidates`
  (resolved paths), each candidate string is scanned with the same mention needles (`\` → `/`,
  lowercase). This catches candidates decoded by `unquoteGitPath` whose resolved path contains
  `.opencode/plugin` but whose `z/` prefix defeated the directory-containment check (arm27 is
  caught by both N6-a and N6-b). It also catches dot-segment bypasses such as
  `+++ z/.opencode/./plugins/x.js`: the raw text does not contain `.opencode/plugin` verbatim
  (the mention scan misses it), but `nodePath.resolve` normalises `.` away, so the resolved
  candidate `<projectDir>/z/.opencode/plugins/x.js` does contain it.
- **arm27** (`+++ "z/\056opencode/plugins/x.js"`): denied by _either_ N6-a or N6-b;
  before fix rc=0 (bypass), after fix D4 self-protection.
- **arm28** (octal `\056opencode` in patch body, innocent header): denied by N6-a only
  (body lines are not extracted by `extractPatchTargets`); before fix rc=0, after fix D4.
- **arm29** (`<OPENCODE_CONFIG_DIR>/plugins/x.js` in patch body, innocent header):
  exercises the global-dir-qualified needle (`n5GlobalNorm + "/plugin"`) that was present
  since ML-5I5 but had no dedicated arm; always passes on ML-5I5 or later code.
- **Unexercised remaining contours:** `+++ z/.opencode/./plugins/x.js` (dot-segment) and
  `+++ z/.opencode//plugins/x.js` (double-slash) are caught by N6-b (resolved candidate scan)
  but have no dedicated arms in this ML.

**D7 (N3/N4 fixes, ML-5I3).** `validate`/`doctor` now also inspect the global OpenCode config
directory for sibling plugin files (`plugins/`, `plugin/`) and `plugin`/`plugins` keys in
`opencode.json(c)`. The resolver previously passed to `validateOpenCodePluginWarningsWith` was
discarded; it is now used to resolve `agentconfig.OpenCodeConfigDir`. `stripJSONCLineComments`
was enhanced (N4) to strip `/* */` block comments and trailing commas before `}`/`]`, so
JSONC files using those forms are parsed correctly instead of being silently skipped.

**Project injection.** `InjectOpenCodePlugin(rootDir)` writes `.opencode/plugins/trackfw-guard.js`
with CRLF-normalised idempotency. `cliDetectors["opencode"]` detects `.opencode/` as a directory.

**Global harness target.** `opencode-guard` is added to `buildHarnessTargetIDs` when `tool ==
"opencode"`. The target writes the global plugin (scope `"global"`) under `<openCodeConfigDir>/
plugins/trackfw-guard.js`. Absent/no-marker/stale → `missing`/status update. Target count: 38 → 39.

**Audit (D5/D6).**
- D5 (`validate`): `.opencode/` present → plugin absent/no-marker/stale → `credential_guard_presence_warning` via `applyRuleWarnOnly`. Wired at both emission sites in `validator.go`.
- D6 (`doctor`): project plugin present (with marker) but global plugin absent → `DoctorOpenCodePluginGlobalAbsent` advisory finding. Recommend `trackfw update harness --targets opencode-guard --install-missing`.

**auditsurface.** `"opencode"` added to `canonicalRuntimes` and `runtimeWiringPath`. Non-JSON file uses `extractOpenCodePluginSchema` (synthetic tuple, `RawCommand="trackfw guard"` when marker present, `"marker-absent"` otherwise).

**Payload extraction (D3/D4).** The plugin calls `trackfw guard credential` as a subprocess via `spawnSync` (not `execa`). The guard reads the JSON payload from stdin via `credOpenCodeReadScan`: when `hook_source="opencode"` and `tool_name="read"` or `"grep"`, the guard reads the file at `tool_input.file_path` (with `tool_input.path` as fallback for `grep`) and scans its content. Directory paths are not read. This is the only path where `guard credential` performs a filesystem read on behalf of the plugin (D7 F6, REQ-2026-11-17 ML-5I).

**D8 — Límite da autoproteção por caminho (ML-5I7, ADR D8).** The self-protection layer (D4/D7) compares resolved paths and patch text. It is a defence-in-depth layer, not the primary control. The primary control against a foreign plugin is detection: `validate`/`doctor` warn on any `.js`/`.ts` file in plugin dirs other than `trackfw-guard.js`, and on any `plugin`/`plugins` key in `opencode.json(c)`, in the project and in the global config (N3; N3-cond: runs even without `.opencode/`).

What is **denied** (ML-5I7 fixes, corrigidos após Rodada 3 do red team):
- `patch`/`apply_patch` containing `new file mode 120000` or `new mode 120000` — symlink creation via patch is blocked before header extraction (N7a).
- Write to a dangling symlink whose resolved target is under a protected directory — `realpathOrParent` now follows the symlink via `lstatSync`/`readlinkSync` with a depth cap of 40 (fail-closed N7b).
- Write path whose unicode form (NFD) differs from the stored form (NFC) of a protected directory on macOS APFS — `isUnderDir` and `pathsEqual` apply `.normalize('NFC')` before case-folding on darwin and win32 (N8).
- `patch`/`apply_patch` whose candidate is an ancestor of a protected directory (e.g. `*** Delete File: .opencode`) — the reverse-containment check `isUnderDir(protectedDir, candidate)` is applied alongside the forward check (N9).
- N3-cond: global sibling and config-key checks run unconditionally — even when `.opencode/` is absent in the project — so a global `evil.js` is always detected.

**Declared residual** (from ADR D8):
- Patch that mounts the target path via an intermediate symlink chain or two separate patches is not blocked; the same residual as write via `shell`.
- Write via `shell` (`rm`, etc.) inside the plugin directory is not blocked by selfProtect — only detected by `validate`/`doctor`.
- `grep` over a directory (not a file) is not scanned.

**Accepted false positive** (from ADR D8): a `patch` whose text body mentions `opencode.json` or `.opencode/plugins` (e.g. documentation) is blocked by the mention scan; use `write`/`edit` for those files.

**Tool coverage (V2 native tools — `opencode.ai/docs/tools.md`).** Each tool from the V2 native list is classified as mapped (routed to `trackfw guard credential` and/or `git-branch`) or residual (passes through without a guard call), with the reason (ML-5I2, REQ-2026-11-17).

| Tool | Guard routing | Reason / residual note |
|---|---|---|
| `shell` | `credential` + `git-branch` | Shell execution; command string carries both credential and branch-mutation risk |
| `write` | `credential` | File content written to disk — Layer 1 scans raw payload bytes |
| `edit` | `credential` | Partial file write — same Layer 1 scan |
| `patch` / `apply_patch` | `credential` | Diff may embed secrets; patch headers parsed for D4 self-protection |
| `read` | `credential` | `hook_source="opencode"` enables D7 F6 file-content scan at `tool_input.file_path` |
| `grep` | `credential` | Same D7 F6 scan via `tool_input.path` fallback |
| `webfetch` | `credential` | URL and body may carry secrets (F6) |
| `websearch` | `credential` | Query submitted to remote service — exfiltration risk identical to webfetch URL (ML-5I2) |
| `glob` | — (residual) | Returns only file-name lists; no secret content is transmitted or written; no credential or branch risk |

#### Suporte por CLI — visão consolidada, escopo DE PROJETO (ML-5A, `ROADMAP-2026-08-05-hooks-de-guarda-contra-materializacao-de-credenciais-reais-por-subagentes.md`)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


> Não confundir com a seção "Suporte por CLI — visão consolidada, escopo GLOBAL (ML-5A)" mais abaixo
> neste mesmo documento — mesmo rótulo `ML-5A`, mas de um roadmap diferente e posterior
> (`ROADMAP-2026-08-06-hooks-de-credential-guard-como-escopo-global-cross-project-via-trackfw-update-harness.md`),
> que consolida o escopo GLOBAL (`trackfw update harness`), não o escopo de projeto documentado aqui.

Consolida, numa única tabela, o wiring já detalhado CLI a CLI acima (seções "wiring (ML-2x)") e no
gate estrutural (ML-3A, ver "Agent hooks por CLI ... — paridade estrutural" mais abaixo neste
documento). Nenhum dado novo é introduzido aqui — cada célula linka de volta para a seção que o
documenta com a fonte primária (doc oficial do CLI) e o teste que o comprova.

| CLI | Evento pré-execução | Evento pós-execução | Matcher/filtro | Bloqueio | Sabotagem e2e testada? |
|---|---|---|---|---|---|
| Claude Code | `PreToolUse` | `PostToolUse` | `matcher: "Bash\|PowerShell"` (contra `tool_name`; ML-5A: Claude Code 2.1.292+ usa `PowerShell` no Windows — ver `docs/portabilidade/2026-10-07-matcher-do-hook-vs-ferramenta-de-shell-por-cli.md`) | `exit 2` (`block`) | **Sim** — ML-4A |
| Codex ([ML-2B](#codex-wiring-ml-2b--pretoolusepostotooluse-matcher-bash)) | `PreToolUse` | `PostToolUse` | `matcher: "Bash"` (contra `tool_name`); distinto de `PermissionRequest` (só dispara em prompts de aprovação, não em todo comando) | `exit 2` + stderr, ou `hookSpecificOutput.permissionDecision: "deny"` | Não — doc oficial não expõe um exemplo de payload de stdin em runtime |
| Gemini CLI ([ML-2C](#gemini-cli-wiring-ml-2c--beforetoolaftertool-matcher-run_shell_command)) | `BeforeTool` | `AfterTool` | `matcher` regex `"run_shell_command"` (contra `tool_name`) | `exit 2` (`decision: "deny"`/`"block"`) | Não — doc oficial não expõe um exemplo de payload de stdin em runtime |
| GitHub Copilot ([ML-2D](#github-copilot-wiring-ml-2d--githubhookstrackfw-attentionjson-format-correction--matcher-bash)) | `preToolUse` | `postToolUse` | `matcher: "bash"` (contra `toolName`, regex ancorado `^(?:PATTERN)$`) | qualquer exit ≠ 0 bloqueia (`preToolUse` é fail-closed) | Não — doc confirma só o nome de um campo (`toolName`); payload completo de stdin não confirmado, formato depende do casing do evento (camelCase/PascalCase) |
| Cursor ([ML-2E](#cursor-wiring-ml-2e--cursorhooksjson-hooksbeforeshellexecutionhooksaftershellexecution)) | `beforeShellExecution` | `afterShellExecution` | nenhum — evento já é shell-specific (o guard precisa ver todo comando) | `exit 2` = `deny` (ou JSON `{"permission": "deny", ...}`) | **Sim** — ML-4A |
| Kiro ([ML-2F](#kiro-wiring-ml-2f--kirohookstrackfw-attentionjson-format-correction--pretoolusepostotooluse-matcher-shell)) | `PreToolUse` | `PostToolUse` | `matcher: "shell"` (categoria de tool, alcança todo tool de shell built-in) | qualquer exit ≠ 0 bloqueia `PreToolUse` — mais estrito que os demais CLIs (não só `exit 2`) | **Sim** — ML-4A |
| Windsurf | — | — | — | **Fora de escopo** — sem hook nativo pré-execução no CLI real, confirmado por `REQ-2026-06-20-attention-hooks-agent-clis.md` e pelo comentário já existente em `internal/generators/agentfiles.go` | N/A |
| Antigravity ([ML-3B](#antigravity-wiring-ml-3b--agentshooksjson-grupo-trackfw-só-pretooluse)) | `PreToolUse` | — (sem pós-execução que bloqueia) | `run_command\|manage_task`, `write_to_file\|replace_file_content\|multi_replace_file_content`, `view_file` (cred); `run_command` (git-branch) | exit ≠ 0 bloqueia; stdout não-JSON com exit 0 bloqueia; stdout vazio + exit 0 libera (medido agy 1.5.11, §11) | Não — payload de runtime confirmado em ML-1A, não em sabotagem e2e dedicada |

**Cobertura de sabotagem end-to-end: 3 de 7 CLIs** (Claude Code, Cursor, Kiro). Codex, Gemini CLI e
GitHub Copilot ficaram sem teste de sabotagem — não por omissão, mas porque a documentação oficial
recuperada para cada um deles (citada nas seções "wiring" respectivas) não expõe, com confiança
suficiente, um exemplo completo do payload JSON que chega via **stdin em runtime** ao hook (distinto do
formato do arquivo de configuração `hooks.json`/`settings.json`, esse sim confirmado para os 6). Ver
ML-4A no roadmap para o detalhamento CLI a CLI dessa decisão.
`trackfw-credential-guard.sh` é comprovadamente agnóstico a nomes de campo (varre o payload bruto
inteiro via regex), então a ausência de teste nesse CLI é uma lacuna de **evidência documentada**,
não uma lacuna de cobertura de detecção real.

##### Achados transversais (Waves 2-4)

1. **Race de concorrência do Codex.** A documentação oficial do Codex CLI
   (`developers.openai.com/codex/hooks`) confirma que hooks do mesmo evento com matchers diferentes
   batendo no mesmo `tool_name` rodam **concorrentemente** — no wiring do Codex,
   `PostToolUse[".*"]` (cleanup do attention-signal) e `PostToolUse["Bash"]` (credential-guard) colidem
   numa mesma chamada Bash, permitindo que o `rm -f` do cleanup apagasse o aviso do credential-guard
   escrito na mesma invocação. Corrigido decouplando o modo `warn` do credential-guard para um arquivo
   dedicado, `$ROADMAP_DIR/.trackfw-credential-guard.json`, que nenhum outro script gerado toca —
   elimina a race independentemente do modelo de concorrência de cada CLI (ver seção
   `credential_guard.mode` acima).
2. **Bug crítico: o script nunca era gerado em fluxo real.** `GenerateCredentialGuardScript` — a
   função que de fato escreve `scripts/trackfw-credential-guard.sh` em disco — não era chamada por
   nenhum comando real (`trackfw init`/`discover`/`update`) nos stacks (pré-v8) até a auditoria do
   ML-2C detectar o problema; todo o wiring feito em ML-2A/2B/2C apontava para um script que só
   existia se algo o gerasse manualmente por teste. **Corrigido em commit dedicado** logo após o
   ML-2C (Go: `scaffold.go:Scaffold`, `update.go:Update` + `runProjectTarget("agent-hooks")`,
   `discover.go:InstallGates`) — confirmado end-to-end pelo orquestrador (`trackfw init` num diretório
   novo gera o script executável e o wiring com matcher `Bash`).
3. **Divergências de paridade Go/Node/Python (pré-v8) corrigidas por CLI, durante as Waves 2-3:**
   - **Codex (ML-2B):** o merge do Python (`inject_codex_hooks`) só checava presença do comando em
     qualquer lugar do array, sem mesclar num matcher já existente — corrigido com o novo helper
     `_merge_codex_hook_entry`.
   - **Gemini CLI (ML-2C):** o Python (`inject_gemini_hooks`) usava checagem inline em vez do helper
     compartilhado `_merge_claude_hook_array`; reescrito para paridade real de merge. Efeito colateral:
     os campos `name`/`timeout: 10000`, que só o Python escrevia, foram removidos.
   - **GitHub Copilot (ML-2D):** Go e Node.js emitiam um formato inteiro incorreto
     (`{"hooks": [{"event", "run"}]}`, sem correspondência na doc oficial do GitHub); Python já usava o
     formato correto (`{"version": 1, "hooks": {"<event>": [...]}}`) — Go e Node.js foram realinhados a
     Python.
   - **Kiro (ML-2F):** os 3 stacks emitiam um schema legado incorreto (campo `event` em vez de
     `trigger`, `matcher` como objeto em vez de string, `version` ausente) — corrigido nos 3 stacks
     simultaneamente, já que o arquivo é 100% owned/overwritten pelo trackfw.
   - **ML-3A (gate estrutural):** a primeira execução do gate encontrou uma divergência adicional não
     capturada nos MLs acima — `_merge_codex_hook_entry` (Python) decorava as entradas do Codex com
     `timeout`/`statusMessage`, campos que Go/Node nunca escreveram; removido.
4. **RESOLVIDO em 2026-08-06 (ML-1B do `ROADMAP-2026-08-06-corrige-divergencia-de-versao-pypi-e-schema-legado-de-hooks-do-cursor.md`).**
   O item abaixo descreve o estado como estava nesta REQ (2026-08-05) — mantido para o histórico, mas
   **já corrigido**. Entre a investigação original e o ciclo seguinte, a documentação oficial do Cursor
   passou a documentar `preToolUse`/`postToolUse`/`postToolUseFailure` como eventos genéricos reais
   ("fires for all tool types"). O wiring legado foi migrado do nível raiz para
   `hooks.preToolUse`/`hooks.postToolUse` (schema real), preservando compatibilidade com arquivos
   pré-migração (entradas conhecidas do trackfw são migradas; entradas de usuário não relacionadas no
   nível raiz são preservadas intactas). Ver "Cursor wiring (ML-2E)" acima, seção "RESOLUTION
   (2026-08-06)", para a investigação e evidência completas. Descrição original do achado, para
   contexto histórico: o wiring do attention-signal/cleanup do Cursor usava um schema
   (`{"preToolUse": [...], "postToolUse": [...]}` no nível raiz) que não correspondia a nenhum evento
   documentado do Cursor real na época (a lista completa de eventos documentados em 2026-08-05 não
   incluía `preToolUse`/`postToolUse` genérico algum). Deixado intacto por instrução explícita do ML
   original (preservar, não migrar).
5. **Cobertura de teste de sabotagem end-to-end: 3 de 6 CLIs** (Claude Code, Cursor, Kiro) — ver tabela
   e nota acima; Codex, Gemini CLI e GitHub Copilot ficaram sem teste por falta de confiança suficiente
   no schema do payload de stdin em runtime documentado publicamente para cada um.

### States

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


Both commands report one state per target. These four strings are pinned:

| State | Meaning |
|---|---|
| `updated` | Target existed and was rewritten to the current template |
| `skipped` | Target existed and was already current, or is unmanaged and must not be overwritten |
| `missing` | Target is not installed. **Not an error** — see below |
| `failed` | Target exists but the write failed; carries a message |

**`missing` never installs.** A target that is not present is reported and left alone unless
`--install-missing` is passed explicitly. A `trackfw update harness` run on a machine where nothing
is installed reports every target as `missing` and exits **0** — "nothing to do" is a successful
outcome, not a usage error. Exit is non-zero only when at least one target is `failed`.

### Flags

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


| Flag | Applies to | Behaviour |
|---|---|---|
| `--dry-run` | both | Compute and report states without writing anything |
| `--json` | both | Emit the result document instead of the text report |
| `--targets` | both | Comma-separated subset of target ids; unknown id is a usage error |
| `--install-missing` | both | Allow `missing` targets to be installed instead of merely reported |

### JSON document

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


```json
{
  "scope": "harness",
  "dry_run": false,
  "targets": [
    {"id": "claude-skill", "state": "updated", "path": "~/.claude/skills/trackfw/SKILL.md"},
    {"id": "codex-agents", "state": "missing", "path": "~/.codex/agents"}
  ],
  "summary": {"updated": 1, "skipped": 0, "missing": 1, "failed": 0}
}
```

`scope` is `"project"` or `"harness"`. Key order is fixed as shown; `targets` follows the declared
target order, not filesystem order. `summary` always carries all four counters, including zeros.
`message` is present **only** when `state == "failed"`, positioned after `path`.

### Declared project targets — pinned list

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=desde a v8 o gate pina só o binário Go (cabeçalho: "Node.js and Python CLIs no longer exist"); a comparação estrutural go-vs-node/go-vs-py foi removida; o cenário 3 afirma exit 0 e scope=="project" mas não afirma a contagem/ordem exata dos 5 ids documentados — o binário emitindo uma lista errada ainda passaria -->


`trackfw update` declares this fixed sequence of 5 ids, in this exact order:
`agent-rules`, `agent-hooks`, `codex-project-agents`, `validate-script`, `claude-commands`.

The binary declares all five. A channel that cannot manage a target still declares it and
reports its honest state — silently shortening the list makes the JSON incomparable across runtimes.

#### Declared residual — `codex-project-agents` is structurally outside the hash-comparison guarantee

<!-- trackfw-contract: gap reason=residual declarado (Wave 0 do ROADMAP-2026-08-27, Gap D): codex-project-agents bypassa runFileTarget e sempre reporta updated, logo esta fora do alcance do sandbox de dry-run por inclusao; nao ha gate porque nao ha comportamento a fixar — a secao documenta a AUSENCIA de garantia, e fixa-la exigiria reescrever o target, o que e escopo alheio a esta REQ -->

`codex-project-agents` does not use `runFileTarget` / `_run_file_target`. It calls
`codexProjectAgentsApply` (Go), `codexProjectAgentsTarget` (Node.js) or `_codex_project_agents_target`
(Python) directly. These functions resolve plans from a runtime catalog and return `updated`
unconditionally when any write occurs — they do NOT compute before/after content hashes. As a result:

- `codex-project-agents` reports `updated` even when the catalog content is byte-identical to what
  is already installed (false positive).
- `codex-project-agents` verification is via `manager.Inspect`, not content-hash diffing.
- The target's output paths are determined at runtime from the catalog, not from a static `relPaths`
  declaration, so they cannot be seeded into the dry-run sandbox — the target operates against the
  real project root even in dry-run mode (protected by the `if (!dryRun) manager.update()` guard in
  Node.js and the `opts.InstallMissing` guard in Go/Python, which limit the blast radius but do not
  provide full dry-run isolation).

This is a **declared and accepted residual** (Gap D, Wave 0 threat model,
`docs/seguranca/2026-08-27-modelo-de-ameaca-do-sandbox-por-inclusao.md` §R2). Closing it would
require either (a) a static relPaths declaration for every catalog artifact (impractical — the
catalog is runtime-resolved) or (b) a separate inspection-based dry-run path for this target.
Neither is in scope for the inclusion-sandbox ML (ML-1A of
`ROADMAP-2026-08-27-sandbox-do-update-dry-run-por-lista-de-inclusao-dos-destinos-declarados.md`).

### `--dry-run` sandbox — inclusion-based copy contract

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->

`--dry-run` creates a scratch directory seeded with **only the paths declared in each target's
`relPaths` list** (plus detection-signal seeds, see below). It does **not** walk the whole project
tree. This closes the class of failures where a broken symlink outside the declared set (e.g.
`.venv/bin/python → python3.13` deleted by Homebrew) caused `--dry-run` to abort.

**Invariant:** any file or directory outside the declared `relPaths` union has zero effect on
dry-run state. Broken symlinks outside the set are irrelevant by construction; broken symlinks
**inside** the set are treated as `missing` (hash returns null), not as errors.

**Detection-signal seeds (not counted in hash comparison):**

| Seed | Purpose |
|---|---|
| `trackfw.yaml` | `ReadAgentConventions` reads `agent_conventions` from it; absent → CLAUDE.md hash diverges between dry-run and real run (Gap E) |
| `.github/copilot-instructions.md` | `InjectHooksDetected` checks this to decide whether to write Copilot hooks; absent → hooks silently omitted (Gap C) |
| `.windsurfrules` | detection signal for Windsurf presence |
| `.amazonq/rules.md` | detection signal for Amazon Q presence |

**Gate coverage (Scenarios 9–14 of `check-update-parity.sh`):**

| Scenario | What is proved |
|---|---|
| 9 | Dangling symlink **outside** declared set — dry-run exits 0, state unaffected |
| 10 | Dangling symlink **inside** declared set — dry-run exits 0, target reported as `missing` |
| 11 (Gap E) | `agent_conventions` in `trackfw.yaml` — dry-run and real-run agree on CLAUDE.md state |
| 12 (Gap C) | `.github/copilot-instructions.md` present — Copilot hooks written in both dry-run and real run |
| 13 (Gap A/B) | `.windsurf/hooks.json` and `.amazonq/cli-agents/q_cli_default.json` appear in output paths |
| 14 (R-novo-1) | `.claude/commands/trackfw` already correct — dry-run and real-run both report `skipped` in the binary |

**Falsification (Scenarios 175–176 of `check-gates-falsify.sh`):**

- **Direction A** — `add("trackfw.yaml")` removed from `buildSandboxInclusion` → dry-run reports
  `skipped` where real run reports `updated` (Gap E regression). Detected by Scenario 11 FAIL line
  `sandbox/gap-e/dry-vs-real/go`.
- **Direction B** — `copyProjectTree` body reverted to `filepath.WalkDir + os.ReadFile` →
  dry-run aborts on broken symlink outside declared set (CMDB regression). Detected by Scenario 9
  FAIL line `sandbox/dangling-outside-set/exit-zero/go`.

#### Declared residual — declared path or file within a declared directory is unreadable or a special file

<!-- trackfw-contract: gap reason=o comportamento de abort (em vez de failed-por-target) ao encontrar arquivo ilegivel (chmod 000, socket, fifo) em um caminho declarado ou dentro de um diretório declarado é semanticamente defensável (o arquivo é necessário para o target) e consistente no binário; não há comportamento a fixar, logo não há gate; documentado como R-novo-2 da barreira de 2026-08-27 -->

When a file in the declared `relPaths` set (or within a declared directory, after the R-novo-1 fix
that made `copyPath` recurse) is unreadable (e.g. `chmod 000`) or is a special file (socket, FIFO),
`copyPath` / `_copy_path` propagates the I/O error up through `copyProjectTree`, causing the
entire dry-run to abort rather than reporting `failed` for the individual target:

```
Error: preparing dry-run sandbox: sandbox: copying CLAUDE.md: open /tmp/.../CLAUDE.md: permission denied
```

Before v8.0.0, this behaviour was the same in all three runtimes (Go, Node.js, Python) and was **semantically
correct**; in v8, the Go binary alone implements this. The file is needed by the target, so the sandbox cannot be built without it. Treating it
as `failed` per-target would require the sandbox to proceed with a missing or substitute hash for a
file that may be central to the before/after comparison.

**Declared and accepted residual** (R-novo-2, barrier review 2026-08-27,
`docs/seguranca/2026-08-27-barreira-do-sandbox-por-inclusao.md` §3). The surface widened slightly
after the R-novo-1 fix: before, only a top-level declared path could trigger the abort; now, any
unreadable or special file **inside** a declared directory (e.g. a `chmod 000` file inside
`.claude/commands/trackfw`) also triggers it — matching Node.js behaviour, which was already
recursing and already had this surface.

### `updated` vs `skipped` — the discriminator is content, not action

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


`updated` means the target's content **actually changed**. A target that already matches the current
template is `skipped`, even if the implementation rewrote the bytes. Deciding by "did I call write()"
instead of "did the content change" makes an idempotent re-run report `updated` in one runtime and
`skipped` in another for the same input — measured divergence between Go and Node.js in the first
Wave 6 round.

### `agent_models` advisory — emitted at most once per `update harness` call (AC3, REQ-2026-08-30)

<!-- trackfw-contract: gate=internal/generators/update_test.go partial=TestUpdateHarness_AgentModelsAdvisory_EmittedOnceForMultipleCatalogTargets e TestUpdateHarness_AgentModelsAdvisory_NotEmittedForNonCatalogTargets -->

When `update harness` selects one or more catalog targets (`<tool>-agents`, `<tool>-skills`),
`ResolveAgentModels("global", …)` is called **once** — in a pre-scan before the target loop — and
any advisory message is emitted **once** to `ErrWriter` (command level: `cmd.ErrOrStderr()`), not
once per catalog target. Non-catalog targets (`credential-guard-script`,
`git-branch-guard-script`, per-tool guard wiring) never trigger the resolution.

**Contract (binding):**

- N catalog targets selected, no global `agent_models` configured → advisory appears **exactly once**
  in `ErrWriter`; not 2 or N times.
- Zero catalog targets selected (e.g. `--targets credential-guard-script`) → advisory **does not
  appear** in `ErrWriter`, even if HOME has no global `agent_models`.
- The advisory text is one of the three constants defined in `internal/config/config.go`:
  `GlobalAgentModelsNoneMessage`, `GlobalAgentModelsProjectOnlyMessage`,
  `MalformedGlobalConfigMessage`. The text is never modified by this layer.

### Declared harness targets — pinned list

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=desde a v8 o gate pina só o binário Go; a comparação go-vs-node/go-vs-py foi removida; os cenários 1 e 2 afirmam não-vazio e estados mas não afirmam a contagem/ordem exata dos 35 ids documentados — o binário emitindo uma lista com ids errados ainda passaria -->


The harness target list is **not** derived at runtime; it is this fixed sequence of 35 ids, in this
exact order: `claude-skill`, `git-branch-guard-script` (global script owner —
`~/.trackfw/scripts/trackfw-git-branch-guard.sh` — REQ-2026-09-09 ML-1A; always writes on first
run, no `--install-missing` gate, because `~/.trackfw/scripts/` is 100% trackfw-owned),
`credential-guard-script` (global script owner — `~/.trackfw/scripts/trackfw-credential-guard.sh`
— same ownership model; must precede all wiring targets referencing these scripts),
`claude-credential-guard` (global-scope credential-guard wiring for
Claude Code — `ROADMAP-2026-08-06-hooks-de-credential-guard-como-escopo-global-cross-project-via-trackfw-update-harness.md`,
ML-2A), `claude-git-branch-guard` (global-scope git-branch-guard wiring for Claude Code —
`ROADMAP-2026-08-17-guard-global-cabeado-com-no-op-fora-de-projeto-e-integridade-independente-de-fiacao.md`,
Wave 2/ML-2A — merges into the SAME `~/.claude/settings.json` hooks.PreToolUse/PostToolUse[matcher:
"Bash|PowerShell"] arrays claude-credential-guard already writes into, as a second, distinct command entry),
`claude-agents`, `claude-skills`, `codex-credential-guard` (same wave, ML-2B — global-scope
credential-guard wiring for Codex CLI, `~/.codex/hooks.json`), `codex-git-branch-guard` (same
`~/.codex/hooks.json` file), `codex-agents`, `codex-skills`,
`gemini-credential-guard` (same wave, ML-2C — global-scope credential-guard wiring for Gemini CLI,
`~/.gemini/settings.json`, `BeforeTool`/`AfterTool[matcher:"run_shell_command"]`),
`gemini-git-branch-guard` (same `~/.gemini/settings.json` file), `gemini-agents`,
`gemini-skills`, `antigravity-agents`, `antigravity-skills`, `cursor-credential-guard` (same wave,
ML-2D — global-scope credential-guard wiring for Cursor, `~/.cursor/hooks.json`,
`hooks.beforeShellExecution`/`hooks.afterShellExecution`, each entry a flat `{"command":"..."}`
object — no per-entry matcher, unlike Claude/Codex/Gemini's nested `{matcher,hooks:[{type,command}]}`
shape), `cursor-git-branch-guard` (same `~/.cursor/hooks.json` file), `cursor-agents`, `cursor-skills`,
`copilot-credential-guard` (same wave, ML-2E — global-scope
credential-guard wiring for GitHub Copilot, `~/.copilot/settings.json`,
`hooks.preToolUse`/`hooks.postToolUse[matcher:"bash"]` — see "GitHub Copilot global-scope wiring
(ML-2E)" below), `copilot-git-branch-guard` (same `~/.copilot/settings.json` file), `copilot-agents`,
`copilot-skills`, `windsurf-agents`, `windsurf-skills`,
`amazonq-agents`, `amazonq-skills`, `opencode-agents`, `opencode-skills`, `kiro-credential-guard`
(same wave, ML-2F — global-scope credential-guard wiring for Kiro, a DEDICATED file at
`~/.kiro/hooks/trackfw-credential-guard.json` — see "Kiro global-scope wiring (ML-2F)" below),
`kiro-git-branch-guard` (ROADMAP-2026-08-17 Wave 2/ML-2A — a SECOND, SEPARATE dedicated file,
`~/.kiro/hooks/trackfw-git-branch-guard.json`, never the same file as `kiro-credential-guard`: that
writer rewrites its document wholesale every run, never merges, so two wholesale writers sharing one
file would make both targets flap between each other's desired state forever — see "Kiro global-scope
git-branch-guard wiring (ROADMAP-2026-08-17 Wave 2/ML-2A)" below),
`kiro-agents`, `kiro-skills`. Each `<tool>-credential-guard`/`<tool>-git-branch-guard` id (where it
exists) is always positioned immediately BEFORE that tool's own `<tool>-agents`/`<tool>-skills` pair,
never after, and within a tool credential-guard always precedes git-branch-guard — `kiro-git-branch-
guard` is the last guard target before Windsurf — `windsurf-credential-guard` (ML-1B,
REQ-2026-10-06) is the last guard target of this wave. The premise "Windsurf has no native hook
mechanism" was revised by the ADR-2026-08-05 adendo (ML-1A): Windsurf exposes `pre_run_command` and
`pre_write_code` events; `windsurf-credential-guard` installs to `~/.codeium/windsurf/hooks.json`.

### Kiro global-scope git-branch-guard wiring (ROADMAP-2026-08-17 Wave 2/ML-2A) — `~/.kiro/hooks/trackfw-git-branch-guard.json`, dedicated file

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Same `{"version":"v1","hooks":[...]}` schema as `kiro-credential-guard`'s own
`~/.kiro/hooks/trackfw-credential-guard.json` (see "Kiro global-scope wiring (ML-2F)" below), but a
**separate file**, with hook names `trackfw-git-branch-guard-global-pre`/`-global-post` instead of
`trackfw-credential-guard-global-pre`/`-global-post`. The other five CLIs (`claude`/`codex`/`gemini`/
`cursor`/`copilot`) reuse the exact same merge helpers their own `<tool>-credential-guard` targets
already use, passing `trackfw-git-branch-guard.sh`'s absolute path instead — both guards' entries
coexist as two distinct command entries in the same matcher's inner array (the merge helpers already
dedupe on exact command match and append a second, distinct command otherwise; they never overwrite
the first). Kiro alone splits into two files because `harnessCredentialGuardTargetKiro`/
`credentialGuardTargetKiro`/`_credential_guard_kiro_result` each rewrite their document WHOLESALE
every run — sharing that file with a second wholesale writer for git-branch-guard would make the two
targets flap between each other's desired 2-entry document on every subsequent run, breaking the
"missing never installs; unchanged content never rewrites" idempotency contract.

### GitHub Copilot global-scope wiring (ML-2E) — `~/.copilot/settings.json`, inline `hooks` field

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


**Investigation, confirmed 2026-08-06** against
`https://docs.github.com/en/copilot/reference/hooks-reference` (the `hooks-configuration` URL the ADR
originally cited 301-redirects here — same page used for the project-scope investigation, section
"Hooks locations"): the user/global scope offers two distinct mechanisms —

1. A **dedicated directory** of standalone hook files: "`*.json` files in the user-level hooks
   directory. By default this is `~/.copilot/hooks/` on macOS and Linux... If `COPILOT_HOME` is set,
   it is `$COPILOT_HOME/hooks/`" — structurally the user-scope analog of `.github/hooks/*.json`
   (dedicated, safe to overwrite wholesale, same as Kiro's own dedicated hook file at project scope).
2. An **inline `hooks` field in a general config file**: "Inline hooks block in user-level config —
   the hooks field at the top level of `~/.copilot/settings.json`."

This ML follows the roadmap's explicit instruction and targets option 2, `~/.copilot/settings.json`.
The doc confirms this file is **not** dedicated to hooks — it is Copilot CLI's general user config
file (holds other settings such as model choice), unlike `.github/hooks/trackfw-attention.json`
(project scope). So `copilot-credential-guard` **merges** into `root["hooks"]["preToolUse"/
"postToolUse"]` only, preserving every other top-level key — the same discipline
`claude-credential-guard`/`codex-credential-guard`/`gemini-credential-guard` already apply to their
own general `~/.claude/settings.json`/`~/.codex/hooks.json`/`~/.gemini/settings.json` files (Cursor is
the outlier: its `~/.cursor/hooks.json` is itself a dedicated hooks file, hence the `"version":1`
wrapper `cursor-credential-guard` adds).

**Entry shape — same as project scope, no divergence found.** "Hook configuration files use JSON
format with version 1" is stated without carving out an exception for the inline `hooks` field, and no
example anywhere in the doc shows a different command-entry shape for `settings.json` than for
standalone hook files. `copilot-credential-guard` therefore reuses the exact same command-entry shape
`InjectCopilotHooks` (agentfiles.go, project scope) already emits:
`{"type":"command","matcher":"bash","bash":"<absolute path>","cwd":".","timeoutSec":10}`, written under
`hooks.preToolUse`/`hooks.postToolUse`.

**One deliberate non-divergence from the doc's own dedicated-file examples: no top-level `"version"`
key added.** Every JSON example in the doc that shows `"version":1` at the root is an example of a
*dedicated* hooks file (`.github/hooks/*.json`, policy files) — none of them is an example of
`settings.json` itself. Since this code does not own every key of `settings.json` (it is a shared,
general config file), adding an unconfirmed top-level key would be an assumption beyond what the
source confirms; this mirrors how `claude-credential-guard`/`codex-credential-guard`/
`gemini-credential-guard` never add a `"version"` key to their own general settings files either.

**Codex hooks default-enabled, confirmed 2026-08-06 (ML-2B):** ROADMAP-2026-08-06's ADR flagged an
unresolved contradiction between two sources on whether Codex CLI hooks require
`[features] codex_hooks = true` as an explicit opt-in. Re-fetched directly from
`https://developers.openai.com/codex/hooks` on 2026-08-06: "Hooks are enabled by default. To turn
them off in `config.toml`, set: `[features] hooks = false`. Use `hooks` as the canonical feature key.
`codex_hooks` still works as a deprecated alias." `https://developers.openai.com/codex/config-
advanced` (same fetch date) has no conflicting requirement. This resolves the contradiction with high
confidence: no opt-in flag is needed for either project-scope (`.codex/hooks.json`,
`InjectCodexHooks`) or global-scope (`~/.codex/hooks.json`, `codex-credential-guard`) hook wiring —
`codex_hooks`/`hooks` is only ever used to turn hooks OFF.

### Kiro global-scope wiring (ML-2F) — `~/.kiro/hooks/trackfw-credential-guard.json`, dedicated file

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


**Format, confirmed 2026-08-06** against `https://kiro.dev/changelog/cli/2-13/` (re-fetched via
`curl -L`, same RSC/HTML retrieval method the project-scope `InjectKiroHooks` investigation used):
"Hooks placed in `~/.kiro/hooks/` now fire in every workspace automatically ... Workspace-level hooks
continue to work alongside global ones." This confirms `~/.kiro/hooks/` is a **directory of
one-file-per-hook**, the global-scope analog of the project-scope `.kiro/hooks/*.json` files — not a
single general settings file shared with other CLI config, unlike
`claude-credential-guard`/`codex-credential-guard`/`gemini-credential-guard`/`copilot-credential-guard`
(each of which merges into that tool's own general settings file). `kiro-credential-guard` therefore
writes a **dedicated** file, `~/.kiro/hooks/trackfw-credential-guard.json`, wholesale-overwritten on
every run (never merged) — same discipline as `claude-skill`
(`~/.claude/skills/trackfw/SKILL.md`), not the merge-and-preserve discipline of the settings-file
targets. Entry schema mirrors `InjectKiroHooks` (project scope) exactly: top-level
`{"version":"v1","hooks":[...]}`, each entry
`{"name","description","trigger","matcher","action":{"type":"command","command":<path>}}` — but
`command` here is the **absolute** path of `~/.trackfw/scripts/trackfw-credential-guard.sh` (a global
hook can fire from any project's cwd, unlike the project-scope wiring's relative
`scripts/trackfw-credential-guard.sh`), and the two hook names are
`trackfw-credential-guard-global-pre`/`trackfw-credential-guard-global-post` — deliberately distinct
from the project-scope names (`trackfw-credential-guard-pre`/`-post`), since this writes an entirely
different file and nothing in the changelog documents whether Kiro deduplicates same-named hooks
across scopes/files; the future project-scope dedup (Wave 3, ML-3A) matches on the script path, not
the hook name, same as every other tool's dedup.

**Kiro v3 caveat — no runtime version probe, documented instead.** The same changelog page states
global hooks are "Available in V3 (`kiro-cli --v3`)". Re-fetching that page and
`https://kiro.dev/docs/cli/` (2026-08-06) found `--v3` is a **launch-mode flag on the installed
binary**, not a value any `kiro`/`kiro-cli --version`-style command reports — neither page documents
any `--version` flag or output format at all. There is therefore no persistent, installed-version fact
to probe from a separate process: trackfw never invokes Kiro itself, and whether a given Kiro session
honors this file depends on how the user launches their *next* session (`kiro-cli --v3`), not on
anything on disk right now. `kiro-credential-guard` intentionally does **not** attempt a `kiro`/
`kiro-cli` subprocess version probe. It also does **not** put this caveat in the JSON `message` field:
the pinned contract (`TargetResult.Message`/`message` key, see "message only when present, last"
above and `TestUpdateHarnessCmd_JSONKeyOrderMatchesCliParityContract`) reserves `message` for `failed`
targets only — inventing a message on `updated` would violate that contract. The v3 prerequisite is
documented here and in the Go doc comments above `harnessCredentialGuardTargetKiro`
instead; release notes pointing users at `trackfw update harness` should mention it too.

### Suporte por CLI — visão consolidada, escopo GLOBAL (ML-5A, `ROADMAP-2026-08-06-hooks-de-credential-guard-como-escopo-global-cross-project-via-trackfw-update-harness.md`)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Consolida, numa única tabela, o wiring **global** (`trackfw update harness`) já detalhado CLI a CLI
nas seções acima ("Declared harness targets — pinned list", "GitHub Copilot global-scope wiring
(ML-2E)", "Kiro global-scope wiring (ML-2F)") e no gate estrutural dedicado ("Hooks GLOBAIS de
credential-guard ... — paridade estrutural (ROADMAP-2026-08-06, ML-4A)", mais abaixo neste
documento). Nenhum dado novo é introduzido aqui — cada célula reaproveita o que já foi confirmado com
fonte primária nas seções detalhadas por ML. **Não confundir com** a seção homônima "Suporte por CLI
— visão consolidada (ML-5A)" mais acima neste documento — aquela consolida o wiring **por-projeto**
de um roadmap anterior e não relacionado
(`ROADMAP-2026-08-05-hooks-de-guarda-contra-materializacao-de-credenciais-reais-por-subagentes.md`).

| CLI | Arquivo global | Merge ou overwrite total | Path do comando | Pré-requisito de versão |
|---|---|---|---|---|
| Claude Code | `~/.claude/settings.json` | Merge (`PreToolUse`/`PostToolUse[matcher:"Bash\|PowerShell"]`, `mergeClaudeHookArray`) — ver "Declared harness targets — pinned list" (ML-2A); ML-5A: Claude Code 2.1.292+ usa `PowerShell` no Windows | Absoluto, `~/.trackfw/scripts/trackfw-credential-guard.sh` | Nenhum |
| Codex | `~/.codex/hooks.json` | Merge (`PreToolUse`/`PostToolUse[matcher:"Bash"]`) — ver "Declared harness targets — pinned list" (ML-2B) | Absoluto, mesmo script | Nenhum — investigação `codex_hooks` resolvida (hooks habilitados por padrão) |
| Gemini CLI | `~/.gemini/settings.json` | Merge (`BeforeTool`/`AfterTool[matcher:"run_shell_command"]`) — ver "Declared harness targets — pinned list" (ML-2C) | Absoluto, mesmo script | Nenhum |
| Cursor | `~/.cursor/hooks.json` | Merge (`hooks.beforeShellExecution`/`hooks.afterShellExecution`, entradas planas `{"command":...}`, sem `matcher`) — ver "Declared harness targets — pinned list" (ML-2D) | Absoluto, mesmo script | Nenhum |
| GitHub Copilot | `~/.copilot/settings.json` | Merge — inline `hooks.preToolUse`/`hooks.postToolUse[matcher:"bash"]` num arquivo de config geral compartilhado, **não** dedicado (diverge do escopo de projeto, que usa `.github/hooks/*.json` dedicado) — ver "GitHub Copilot global-scope wiring (ML-2E)" | Absoluto, mesmo script | Nenhum |
| Kiro | `~/.kiro/hooks/trackfw-credential-guard.json` | **Overwrite total** — arquivo dedicado, um-arquivo-por-hook em `~/.kiro/hooks/`, nunca merge — ver "Kiro global-scope wiring (ML-2F)" | Absoluto, mesmo script (hook names `-global-pre`/`-global-post`, distintos dos de projeto) | **v3** (`kiro-cli --v3`) — documentado, sem sonda de subprocesso possível (ver caveat acima) |
| Windsurf | — | — | — | **Fora de escopo** — sem hook nativo pré-execução, mesma razão da REQ original (PR #141) |
| Antigravity | `~/.gemini/config/hooks.json` | USERPROFILE via `os.UserHomeDir()` no Windows (medido ML-1B §12 portabilidade doc 2026-11-18; agy lê USERPROFILE, não FOLDERID_Profile) | `antigravity-credential-guard` (ML-3B2) | `antigravity-git-branch-guard` (ML-3B2) |
| OpenCode | `<openCodeConfigDir>/plugins/trackfw-guard.js` | **Overwrite total** — arquivo dedicado CommonJS (`.js`), sempre idempotente por comparação de conteúdo; `const SCOPE = "global"` para o alvo global — ver "OpenCode guard (`opencode-guard`) — ML-5E" abaixo | `trackfw guard credential` (executado pelo plugin via `spawnSync`) | `opencode-guard` (ML-5E) |

##### Achados transversais (Waves 1-4 deste roadmap)

1. **Modo sempre `warn` em escopo global, sem config adicional.** ML-1A decidiu não introduzir
   `~/.trackfw/config.yaml` para configurar `credential_guard.mode` no escopo global — complexidade
   não demandada; revisável se houver demanda real por `block` global. O script global reusa o
   conteúdo canônico do script de projeto, só muda o destino de escrita.
2. **Erro de autoria do roadmap no ML-2A (só Go listado), corrigido com follow-up de paridade.**
   (Pré-v8: o ML original só listava arquivos Go — violação da regra dura de paridade 3 CLIs do
   `CLAUDE.md`. Corrigido com follow-up dedicado cobrindo Node.js/Python, com `check-update-parity.sh`
   confirmando os 22 ids idênticos nos 3 stacks.)
3. **Investigação do Codex resolvida: hooks habilitados por padrão, não opt-in.** Re-fetch de
   `developers.openai.com/codex/hooks` (2026-08-06) confirma que `[features] hooks = false`
   (`codex_hooks` como alias depreciado) só serve para DESLIGAR hooks — nunca é necessário como
   opt-in, nem para wiring de projeto nem global.
4. **Formato do Copilot em escopo global diverge do formato de projeto.** Escopo de projeto usa
   `.github/hooks/*.json`, um arquivo dedicado (overwrite total). Escopo global usa
   `~/.copilot/settings.json`, o arquivo de config geral do usuário do Copilot CLI (guarda outras
   chaves, ex. `model`) — logo exige merge preservando as demais chaves de topo, em vez de overwrite.
5. **Kiro sem sonda de versão v3 possível — pré-requisito documentado, não sondado.** `--v3` é uma
   flag de modo de lançamento do binário instalado, não um valor que algum comando `--version`
   reporte; não há fato de versão instalada persistente para sondar de um processo externo (trackfw
   nunca invoca o Kiro diretamente). Decisão: documentar o pré-requisito nos doc comments do binário
   e em `docs/cli-parity.md`, sem tentar sondagem de subprocesso e sem usar `TargetResult.Message`
   (reservado a `state: failed`).
6. **D15 (ADR-2026-10-04 adendo 2026-10-24): wiring por-projeto sempre emitido.** Os 7
   `InjectXHooks` de projeto emitem a entrada de credential-guard incondicionalmente — a leitura
   prévia do arquivo global (que existia no ML-3A para pular a entrada de projeto quando o guard
   global já estava instalado) foi removida. Em máquinas com o guard global instalado, o guard
   executa duas vezes por evento (~12 ms para credential, ~11 ms para git-branch): uma via escopo
   global, uma via escopo de projeto. Custo aceito em troca de eliminar a dependência de estado
   externo no gerador de projeto. O validator também foi atualizado: a ausência de wiring
   por-projeto é violação mesmo quando o guard global está instalado (ver `credential_guard_presence_required`
   abaixo). Coberto por `internal/generators/credential_guard_dedup_test.go` (Go) e
   `internal/commands/update_validate_global_guard_test.go` (AC9).
7. **Gate de paridade estrutural novo (ML-4A) cobrindo os 6 arquivos globais.**
   `scripts/check-harness-hooks-parity.sh` — gate dedicado (não extensão de
   `check-agent-hooks-parity.sh`, entry points/fixtures diferentes) — roda `trackfw update harness
   --targets <6 ids>-credential-guard --install-missing` contra o seu próprio `$HOME` de fixture
   isolado, e verifica estruturalmente os 6 arquivos resultantes (com normalização textual do path
   absoluto de fixture antes do `json.loads`). (Pré-v8: 12/12 `OK` por 6 CLIs × go-vs-node/go-vs-py;
   na v8: verificação só do binário Go.) Prova negativa (P4) registrada em `check-gates-falsify.sh`
   (Cenário 45, corrompe o `matcher` do Kiro global). Ver "Hooks GLOBAIS de credential-guard ... —
   paridade estrutural (ROADMAP-2026-08-06, ML-4A)" mais abaixo para o detalhamento completo.

Each `<tool>-<kind>` target is a **roll-up over every catalog item** for that pair, not one row per
item; per-item granularity already exists via `trackfw agents update` and `trackfw skills update`.
Roll-up precedence: `failed` > `updated` > `skipped`; all-not-installed → `missing`.

`path` is rendered **tilde-abbreviated** (`~/.claude/agents`), never as an absolute path. Absolute paths make the JSON machine-dependent and break byte-comparison.

This list was pinned after the first implementation round (pré-v8) produced three different answers — Go
declared 3 targets, Node.js and Python 19 — because the contract specified states, flags and key
order but left the target set to interpretation. Leaving a set unpinned is the same failure mode as
leaving a string unpinned.

**Auditing note:** compare these documents with key order **preserved**
(`object_pairs_hook=OrderedDict` and `dumps` without `sort_keys`). Normalizing key order hides
declaration-order drift — that is exactly how the `gates` check divergence survived Wave 2 of the
barrier roadmap and had to be fixed later in ML-2E.

## `install` sobre artefato gerenciado desatualizado — skip, não erro fatal

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


Escopo desta seção: o preflight de `mutationInstall` no `IntegrationManager` do binário.
Afeta todo caller de `install` — `trackfw init --ai-tools`, `trackfw agents install`,
`trackfw skills install` e `trackfw update --install-missing`.

**Esta seção não altera o escopo de instalação.** As decisões D1 e D4 de
`ADR-2026-07-25-escopo-de-instalacao-selecionavel-para-agents-e-skills.md` permanecem em vigor:
`trackfw init --ai-tools`, sem TTY e sem `--scope`, instala em escopo **global**. O contrato
`trackfw update` vs `trackfw update harness` acima é escopado à **família `update`** e não impõe
fronteira projeto/global aos demais comandos.

### Problema

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


Um artefato `outdated` **e** `owned` (declarado no manifest com o mesmo claim, bytes correspondentes
a um template trackfw anterior) fazia o preflight de `install` retornar erro. Como `mutate` é um lote
atômico com rollback, o erro **aborta a operação inteira**: um harness global desatualizado impedia
`trackfw init --ai-tools gemini` de fazer o scaffold de um projeto novo, com

```
artifact "/home/<user>/.gemini/agents/trackfw-architect.md" is outdated; use update
```

### Contrato

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=cenários 6/7/8 exercitam só a linha outdated+owned da tabela (skip, bytes preservados, exit 0); a linha modified (erro, exige --force) não tem cenário no gate — grep por "modified"/"--force" no script não retorna teste correspondente -->


| Estado do artefato | `owned` | `install` sem `--force` |
|---|---|---|
| `current` | qualquer | grava/no-op — inalterado |
| `outdated` | **sim** | **skip**: bytes preservados, lote continua, exit **0** |
| `outdated` | não | adoção — inalterado (`install` grava e assume o claim) |
| `modified` | qualquer | **erro** — inalterado, exige `--force` |

1. `outdated` + `owned` + sem `--force` → o artefato é **pulado**. Seus bytes são preservados, os
   demais itens do lote são aplicados e o exit code é **0**.
2. **`modified` continua sendo erro.** Bytes modificados são do usuário e nunca podem ser pulados
   silenciosamente. Não "simetrizar" os dois casos.
3. `install` não é caminho de upgrade — `update` é. Pular um artefato `owned`+`outdated` não perde
   informação alguma: seus bytes são um template trackfw anterior, não conteúdo do usuário.

### Superfície do sinal de skip

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=o gate confirma a mensagem de skip byte a byte para um único artefato pulado; a exigência "chamado uma vez por artefato pulado, nunca duas vezes para o mesmo destino" precisaria de fixture com múltiplos artefatos pulados no mesmo lote, e nenhum cenário monta isso -->


O observador opcional de skip é a **única** superfície sancionada para o sinal. Nenhum runtime deve
propagá-lo por outro caminho — em particular, o `mutate` do Node.js já retorna `this.inspect(plans)`,
e esse retorno **não** deve ser usado para comunicar skips, sob pena de divergência com Go e Python.

| Runtime | Assinatura | Quando ausente |
|---|---|---|
| Go | campo `Manager.OnSkip func(destination, reason string)` | nil → no-op |
| Node.js | `new IntegrationManager(dirs, { onSkip })` | `undefined` → no-op |
| Python | `IntegrationManager(root, on_skip=None)` | `None` → no-op |

O observador é chamado **uma vez por artefato pulado**, na fase de preflight, na ordem de
`resolved` — nunca duas vezes para o mesmo destino.

#### Valor de cada parâmetro — pinado

<!-- trackfw-contract: gate=scripts/check-update-parity.sh -->


A primeira rodada de implementação pinou os **nomes** dos parâmetros e deixou os **valores** à
interpretação. (Pré-v8: os três runtimes produziram três respostas para `reason`: a linha de aviso
completa (Go), a etiqueta `'outdated+owned'` (Node.js) e a etiqueta `"outdated"` (Python).) Nome de
parâmetro não é contrato; valor é.

- **`destination`**: o caminho de exibição **tilde-abreviado** — exatamente a mesma string que
  aparece dentro de `reason`. Nunca o caminho absoluto.
- **`reason`**: a linha de aviso **completa e pronta para impressão**, sem `\n` terminal. Não é
  etiqueta, código nem categoria.

**Os callers NÃO devem compor, abreviar nem derivar o comando de remediação.** Um caller recebe
`reason` e escreve em stderr *verbatim*, sem acrescentar nada. Esta frase existe porque a primeira
rodada produziu **dois sites de composição dentro do mesmo runtime** (pré-v8: `init.js` e
`integrations.js` no Node.js), que podiam divergir entre si.

#### Origem do comando de remediação — pinada

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=cenários 6 e 7 são cada um de escopo uniforme (s6 só global, s7 só projeto); a própria seção diz que as derivações proibidas só erram num lote de escopo MISTO — a fixture que discriminaria a derivação correta (por plan.claim.scope, por artefato) das proibidas (inferência do path renderizado, closure de escopo do comando) não existe no gate -->


A remediação é derivada de **`plan.claim.scope`, por artefato**, dentro do manager.

Proibido derivá-la de: inferência sobre o caminho renderizado (`tilde.startsWith('~/')`) ou closure
sobre o escopo de nível de comando. Ambas acertam apenas enquanto o lote é de escopo uniforme — são
corretas por acidente, não por construção. Um lote de escopo misto produziria a remediação errada
para parte dos artefatos.

A abreviação tilde vive **no manager** do binário. (Pré-v8: não existia helper compartilhado
utilizável em todos os runtimes — `tildeify` só em `npm/src/lib/update-engine.js`; `update.go`
usava constantes hardcoded; em Python `_tildeify` de `commands/update_harness.py` era inalcançável
de `integrations/manager.py` por import circular.
(`integrations` → `commands` → `integrations`). Quando o helper não for importável sem ciclo,
**inline a lógica com a salvaguarda de `Clean`/barra dupla** — reimplementar sem ela reintroduz o bug
de `$HOME` com barra dupla corrigido no ML-6H.

#### `update --install-missing` não requer observador — intencional

<!-- trackfw-contract: gap reason=falsificável (rodar install sobre alvos not-installed e confirmar ausência de "skipping outdated artifact" em stderr), mas nenhum gate afirma essa ausência — os cenários 1-5 de check-update-parity.sh não verificam stderr vazio quanto a skip warnings; autodeclaração de "não é omissão" não prevalece sobre a falta de prova -->


Nenhum caller da família `update` precisa ligar o observador, e isso **não é omissão**. Verificado
em todos os call sites: `install` só é invocado para targets `not-installed` —
`internal/generators/update.go:502` e `:720` (ambos sob `case integrations.StateNotInstalled`),
`pypi/trackfw/commands/update_harness.py:222` (itera apenas `not_installed`), e
`npm/src/integrations/index.js:107` (único caller de `install` no Node, já recebe `onSkip` via
`execute`). Um artefato `not-installed` não pode ser `outdated` + `owned`, logo o branch de skip é
**inalcançável** por esses caminhos. Não "corrigir" ligando observadores ali.

### Aviso ao usuário — string pinada

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=cenários 6 (global) e 7 (projeto) afirmam que o binário Go emite o prefixo da linha de warning ("warning: skipping outdated artifact ") e exit 0 — desde a v8 não há comparação cross-runtime (go-vs-node/go-vs-py foi removida); o texto completo da linha (incluindo caminho tilde-abreviado) não é afirmado byte a byte -->


Emitido em **stderr**, uma linha por artefato pulado, com o caminho **tilde-abreviado** (mesma regra
já pinada para `path` na seção de `update`; caminho absoluto torna a saída dependente da máquina e
quebra comparação byte-a-byte entre runtimes).

Escopo global:
```
warning: skipping outdated artifact ~/.gemini/agents/trackfw-architect.md; run 'trackfw update harness' to refresh it
```

Escopo de projeto:
```
warning: skipping outdated artifact .claude/agents/trackfw-architect.md; run 'trackfw update' to refresh it
```

O comando de remediação **varia por escopo do claim** — `update harness` para global, `update` para
projeto — porque indicar o comando errado manda o usuário a uma operação que não toca o artefato
citado. Em escopo de projeto o caminho é relativo à raiz do projeto, sem `./`.

Exit code é **0**. As linhas de sucesso por ferramenta (`✓ <tool> agents and skills`) continuam
sendo impressas: são por ferramenta, não por artefato, e a ferramenta foi de fato processada. O aviso
em stderr é a única indicação de skip.

### Implementação canônica

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=a convergência pré-v8 de Node.js e Python para o formato do Go era a prova byte-a-byte dos cenários 6/7; a diretriz "Go não deve ser alterado para se alinhar aos outros dois" é decisão de manutenção, não comportamento observável por gate -->


O binário Go é a referência: o manager compõe a linha completa, derivando a remediação de
`item.plan.Claim.Scope` por artefato, e os callers apenas imprimem `reason`.
(Pré-v8: Node.js e Python convergiam para essa forma.)

### Nota de teste

<!-- trackfw-contract: gate=scripts/check-update-parity.sh partial=a comparação byte-a-byte atual das strings de aviso (cenários 6/7) é a prova viva desta seção; a história do teste antigo invertido em npm/tests/agents-skills.test.js e a ausência prévia de cobertura equivalente em Go/Python são fatos de histórico de teste pré-v8 -->


(Pré-v8: `npm/tests/agents-skills.test.js` continha `assert.throws(() => manager.install([plan]),
/outdated.*update/i)` — asserção que codificava o contrato antigo e era **invertida** por esta seção.
Go e Python não tinham cobertura equivalente. Após a convergência, os três runtimes comparavam as
strings de aviso byte-a-byte.) Em v8: coberto pelo binário Go e `check-update-parity.sh`.

## Regra `branch_has_wip_roadmap` — comportamento do binário

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


A regra verifica que toda branch `feat/`, `fix/` ou `refactor/` possui um roadmap cujo nome
contém o slug da branch. O comportamento depende do **consumidor** (D5 de ADR-2026-10-01):

- **Consumidor de criação** (`trackfw branch new`): gate em `wip/` apenas. Roadmaps em `done/`
  precisam de `trackfw roadmap move <name> wip` antes de criar a branch. Mensagem via
  `BranchGovernanceOrientationForCreation` (nomeia os roadmaps em `done/` como dica).
- **Consumidor de branch existente** (`validate`, `commit`, `push`, `ship`): aceita `wip/` ∪
  `blocked/` ∪ `done/` (restrito — done/ somente se a própria branch moveu o roadmap para lá).
  Base não-resolvível → degraded com aviso `branch_done_scope_unverifiable`, execução continua.
  Mensagem via `BranchGovernanceOrientationForExisting` / `BranchNoMatchingRoadmapMessageForExisting`.

| Cenário (branch existente) | Comportamento esperado |
|---|---|
| Roadmap em `wip/` com slug da branch | Sem violação — comportamento original preservado |
| Roadmap em `blocked/` com slug da branch | Sem violação — D2 de ADR-2026-10-01 |
| Roadmap em `done/` movido pela própria branch | Sem violação — permite encerrar na branch |
| Base não-resolvível + roadmap em `done/` | Degraded: `Governance: degraded: branch_done_scope_unverifiable` |
| Nenhum roadmap em `wip/`, `blocked/` nem `done/` | Violação com mensagem "no roadmap is in wip/, blocked/ nor done/" + orientação |
| Roadmap em `done/` com slug **diferente** (não movido por esta branch) | Violação com mensagem "no matching roadmap in wip/, blocked/ nor done/" |

A resolução de diretórios (`wip/`, `blocked/`, `done/`) é centralizada nos helpers
`ResolveWIPDirs`/`ResolveBlockedDirs`/`ResolveDoneDirs` (Go) — as variantes por agente
(`by_agent`) são suportadas via os mesmos wrappers.

O ID da regra (`branch_has_wip_roadmap`) e o mecanismo de severidade configurável (`rules:`) são
preservados — a aceitação de `done/` não altera a config key nem o comportamento de `off`/`warning`.

`trackfw branch new` (ver "`trackfw branch new`" acima) aplica exatamente esta mesma regra **antes**
da branch existir, chamando a mesma função de matching (`MatchRoadmapsForBranchSlug`, via
`BranchSlugMatchesRoadmap`) que `validateBranchHasWIPRoadmap` chama aqui — não uma segunda implementação.

### Vínculo branch↔roadmap — relação ADITIVA, com vínculo escrito na frente

<!-- trackfw-contract: gate=scripts/check-validate-rule-pins.sh,internal/validator/branch_roadmap_match_ml3a_test.go,scripts/check-roadmap-slug-matching.sh partial=os pins cobrem a relação (substring, sobreposição de tokens, slug vazio) e o vínculo escrito pelo `branch new`; o gate de corpus fixa o veredito das 205 branches × 201 roadmaps e os dois limiares calibrados, mas só pela via da INFERÊNCIA (`branch new --dry-run`) — o vínculo ESCRITO da etapa 1 é por checkout e gitignored, logo não é congelável em fixture, e a CARDINALIDADE (quantos roadmaps casam) não é observável pela CLI, só o veredito -->

Desde o `ML-3A` da REQ-2026-09-09 (ADR-2026-09-26), a resolução tem **duas etapas, nesta ordem**:

**1. Vínculo ESCRITO (fonte de verdade).** `trackfw branch new` grava
`<roadmap_dir>/.trackfw-branch-links.json` (`{"version":1,"links":{"<branch>":"<ROADMAP-….md>"}}`)
no instante em que cria a branch — o instante em que a informação ainda é exata. `validate`,
`commit` e `ship` consultam esse vínculo. Se ele aponta para roadmap que **saiu de `wip/`+`done/`**,
o vínculo está **obsoleto**: cai-se na inferência **e emite-se o aviso `branch_link_stale`** —
nunca em silêncio. 🔴 O aviso **nunca** é violação: promovê-lo quebraria a ordem aditiva (uma branch
que passa hoje começaria a falhar por causa de um registro obsoleto ao lado dela).

**2. INFERÊNCIA por nome (fallback).** Para branch que não passou pelo `branch new` (clone, fork,
`git checkout -b`), a relação é `MatchRoadmapsForBranchSlug` e aceita quando **qualquer** um dos dois
braços aceita:

| braço | relação | por quê |
|---|---|---|
| substring | `normalizeBranchSlug(filename)` contém `branchSlug` | braço histórico, mantido **verbatim**: nenhuma branch que passava pode passar a falhar (etapa 1, aditiva, da D4 do ADR) |
| sobreposição de tokens | ≥ **2** tokens de conteúdo distintos, de 3+ caracteres, em comum | fecha a direção **restrito demais** do issue #273: a branch nomeia **o trabalho**, o roadmap nomeia **o título da REQ**, e nenhum é substring do outro |

Os tokens do roadmap saem do **slug de conteúdo** — o prefixo estrutural (`ROADMAP-`/`REQ-`/`ADR-`),
a data ISO e o `.md` são removidos antes de tokenizar. Sem isso, `roadmap` seria token de **todo**
roadmap do acervo (175 de 201 neste repositório), dando um token grátis a qualquer slug que contenha
a palavra. É remoção **posicional**, não lista negra: um roadmap cujo **título** contém "roadmap"
mantém esse token.

O **2** é valor **calibrado** contra o acervo (ML-3A, 2026-09-26), não escolhido: o caso do #273
compartilha exatamente 2 tokens, logo ≥3 reabre o falso-negativo; e com 1 a relação aceita **205 de
205** branches históricas, deixando de discriminar.

🔴 **Slug vazio casa NADA.** `strings.Contains(x, "")` é sempre verdadeiro, então antes do `ML-3A` a
branch `feat/` era relatada como governada por qualquer acervo. É a única restrição desta etapa, e é
a exceção declarada no ADR à ordem aditiva — não existe consumidor legítimo de slug vazio.

#### O corpus da calibração é fixture versionada (`ML-3C`)

<!-- trackfw-contract: gate=scripts/check-roadmap-slug-matching.sh,scripts/testdata/branch-roadmap-slug-corpus/census-verdicts.tsv,scripts/testdata/branch-roadmap-slug-corpus/manifest.txt partial=o gate roda o corpus congelado e pina os dois limiares; o --self-test dele falsifica as três mutações (N=3, N=1, braço de tokens morto) e as quatro guardas de não-vacuidade, mas nenhum gate prova que o corpus ainda REFLETE o acervo vivo — regenerá-lo é ato deliberado, registrado em roadmap -->

`scripts/check-roadmap-slug-matching.sh` congela a medição que autorizou a relação acima, e
`make parity-rest` a reexecuta a cada ciclo:

| | |
|---|---|
| corpus | `scripts/testdata/branch-roadmap-slug-corpus/` — **201** nomes de roadmap (`wip/`+`done/` em 2026-09-26) × **205** branches governadas (união de `gh pr list --state all` com `git branch -a`, prefixos `feat/`/`fix/`/`refactor/`) |
| veredito congelado | **190 accept** (176 pelo braço substring · **14 só pelo braço de tokens** — a reparação do `ML-3A`) · **15 block** |
| caso de calibração | o par **externo** do issue #273, em corpus próprio para não contaminar os números 201/205 — é ele que força o **teto** do limiar, porque o autor renomeou a branch e o caso nunca entrou neste acervo |
| limiares pinados | as declarações literais `const branchRoadmapMinSharedTokens = 2` e `const branchRoadmapMinTokenLen = 3`; mudar uma sem regenerar o corpus **reprova** |

🔴 **O corpus é fixture, não consulta ao `git`/`gh` em tempo de gate** — nem `gh` (sem credencial
em CI de fork), nem o reflog (não clonado), nem o conteúdo atual de `docs/roadmaps/` (muda a cada
transição) sustentam um veredito parado. E a reprovação **nomeia a branch** cujo veredito mudou: o
número sozinho manda adivinhar qual.

⚠️ **As 15 `block` não são defeito.** `strings.Contains` rejeitava **29 das 205** (14%); o braço de
tokens fecha 14, e estas 15 são o resíduo medido. Com `N=1` as 205 passam — a relação deixa de
discriminar. Baixar o limiar para "consertar" as 15 destrói a regra, não conserta o acervo.

A etapa **restritiva** (remover o que o substring aceita e a sobreposição não) **não** está no ar —
o `ML-3C` entrega o **instrumento** que a torna medível, não a restrição. E o instrumento já deu o
primeiro número: com o braço substring **desligado** no corpus congelado, **2 das 205** branches
mudam de veredito (`feat/v2.0-gaps` e `fix/v8-um-binario`, ambas com menos de 2 tokens de conteúdo de
3+ caracteres no slug). Ou seja, em **203 dos 205** casos a sobreposição de tokens já **subsume** o
substring, e o raio de alcance da etapa restritiva são exatamente essas duas branches — medido pelo
braço `mutation/braco-substring-morto` do `--self-test`, não estimado.

## Regra `roadmap_unterminated_fence` (REQ #476, ML-3B)

<!-- trackfw-contract: gate=internal/validator/validator_unterminated_fence_ml3b_test.go -->

`trackfw validate` enforces rule `roadmap_unterminated_fence` across **all** roadmap states
(`backlog`, `analyzing`, `wip`, `blocked`, `done`, `abandoned`). An unterminated fence masks
content to EOF regardless of workflow state — hiding ML status lines, acceptance criteria or
gate blocks equally in `done/` as in `wip/`.

**Violation message** (one per offending file):

```
<basename>: unterminated code fence starting at line <n>
```

In `governance_mode: lenient` the rule is downgraded to a warning, like every `validate`
violation. **This is the key difference from CLI surfaces:** `barrier` and `roadmap show/move`
treat an unterminated fence as a usage error — no leniency applies. `validate` routes it
through `applyRule`, so `rules: {roadmap_unterminated_fence: warning}` and `off` are honoured.

The two pre-existing unterminated-fence files in the acervo were closed by ML-1A; at the time
ML-3B shipped `tf validate 2>&1 | grep -c roadmap_unterminated_fence` returned 0 on the live
acervo.

Gate: `internal/validator/validator_unterminated_fence_ml3b_test.go`
(`TestRoadmapUnterminatedFence_OpenFence`, `TestRoadmapUnterminatedFence_ClosedFence`,
`TestRoadmapUnterminatedFence_DoneState`) + pin `pin26`/`pin27` in
`scripts/check-validate-rule-pins.sh`.

## Critério de identificação de ADR e regra `adr_file_without_prefix` (ADR-2026-10-02, ML-1A)

<!-- trackfw-contract: gate=internal/validator/validator_adr_prefix_test.go -->

### Critério D1 — `isADRFileName`

<!-- trackfw-contract: gate=internal/validator/validator_adr_prefix_test.go,internal/commands/adr_prefix_e2e_test.go -->

Um arquivo é contado como ADR quando seu basename satisfaz simultaneamente:

1. Começa com `ADR-` (sem distinção de maiúsculas: `strings.HasPrefix(strings.ToUpper(name), "ADR-")`).
2. Termina com `.md` (`strings.HasSuffix(name, ".md")`).
3. É um arquivo regular (`d.Type().IsRegular()` — exclui symlinks de diretório e FIFOs; WalkDir usa Lstat).

Este predicado é implementado em `isADRFileName(name string) bool` (`internal/validator/validator.go`)
e aplicado exclusivamente em `walkADRFilePathsForRule` — o primitivo único de enumeração
(ADR-2026-09-29 D3). Todos os consumidores (`ResolveADRFiles`, `WalkADRFilePaths`, regras do
`validate`, `adr list`, numeração do `adr new`) herdam o critério via este primitivo.

**Exceção: `findADRFile` não aplica o critério.** Ele resolve referências explícitas de REQ
(`adr:`, `blocked_by:`). Aplicar o critério tornaria um ADR legado sem prefixo referenciavelmente
invisível — bypass de governança silencioso (Wave 0, ADR D2).

**Resíduo declarado:** `ADR-001.MD` (sufixo maiúsculo) não é contado. Nenhum dos 133 ADRs
medidos em 6 acervos usa `.MD`. Symlink de arquivo nomeado `ADR-*.md` apontando para fora de
`adr_dirs` é contado (pré-existente, não introduzido por D1).

### Regra `adr_file_without_prefix` (D4)

<!-- trackfw-contract: gate=internal/validator/validator_adr_prefix_test.go,internal/commands/adr_prefix_e2e_test.go -->

Severidade padrão: **warning** (configurável via `rules: {adr_file_without_prefix: off/error}`).

Acusa, dentro de `adr_dirs`, o `.md` regular **sem** prefixo `ADR-` cujo conteúdo tem status
reconhecível via `resolveAdrStatus` (frontmatter `status:` ou linha `| Status: X` no cabeçalho).

**Mensagem:**

```
adr_file_without_prefix: "filename.md" declares a status but is not counted as an ADR — rename it to ADR-<...>.md if it is one
```

Arquivos sem status (`README.md`, `index.md`, `NOTAS.md` sem frontmatter) **não** disparam.
Arquivos `ADR-*.md` **não** disparam — o critério os captura como ADR.

Gate: `internal/validator/validator_adr_prefix_test.go`
(`TestADRFileWithoutPrefix_FrontmatterStatusDispara`, `TestADRFileWithoutPrefix_CabecalhoStatusDispara`,
`TestADRFileWithoutPrefix_READMESemStatusNaoDispara`, `TestADRFileWithoutPrefix_ADRPrefixadoNaoDispara`).

## Regra `adr_req_has_content` (ML-1A, REQ-2026-11-02, #659)

<!-- trackfw-contract: gate=internal/validator/validator_adr_req_has_content_test.go -->

Severidade padrão: **warning** (configurável via `rules: {adr_req_has_content: off/error}`).

Acusa ADR ou REQ cujas seções obrigatórias contêm apenas conteúdo do modelo — comentários HTML,
bare checkboxes ou whitespace puro — sem nenhum texto substantivo.

**Seções obrigatórias:**

- ADR (arquivos `ADR-*.md` em `adr_dirs`): `## Context`, `## Decision`, `## Consequences`,
  `## Alternatives Considered` (ambos os templates em `generators/adr.go`).
- REQ (arquivos em `req_dir`): `## Motivation`, `## Acceptance Criteria`.

**Seções opcionais (nunca disparam):** `## Linked ADR`, `## Blocked by ADRs`,
`## Linked Roadmap`, `## Negative scope`.

**Conteúdo considerado "modelo" (não substantivo):**
- Comentários HTML: `<!-- ... -->` single-line e multi-line, incluindo `<!--` não fechado.
- Whitespace puro: espaços, tabs, CRLF, LF, BOM, NBSP, U+200B, U+2060.
- Bare checkboxes: linhas `^\s*-\s*\[\s*\]\s*$`.

Uma seção com texto além de comentários não dispara (vetor `g`: `"CQRS (<!-- sigla -->)"`
passa porque contém texto fora do comentário). Seções ausentes não disparam (R-8, R-9).

**Mensagem:**

```
adr_req_has_content: "<path>" has mandatory section(s) with only model content: <sections> — fill in or set rules.adr_req_has_content: off
```

Gate: `internal/validator/validator_adr_req_has_content_test.go`
(vetores `a`–`h`: bare checkbox, comentário single-line, multi-line, não fechado, CRLF,
parágrafo de texto, texto com comentário interno, seção opcional — conforme P-8 da Wave 0).

## Regra `wip_limit` — severidade configurável (ML-1A, REQ-2026-11-02, #660)

<!-- trackfw-contract: gate=internal/validator/validator_origin_main_severity_test.go -->

Severidade padrão: **warning** (mudou de `error` para `warning` em ML-1A, REQ-2026-11-02).
O valor inteiro `wip_limit` em `trackfw.yaml` continua controlando o limite (padrão 1).

- `rules.wip_limit: warning` (padrão): exibe o aviso, não bloqueia o gate.
- `rules.wip_limit: error`: `trackfw validate` sai não-zero em strict mode quando o limite é ultrapassado.
- `rules.wip_limit: off`: silencia completamente.

A mudança de padrão foi necessária porque projetos com mais de um roadmap em `wip/` existiam
e seriam bloqueados retroativamente por um padrão `error`.

## Mensagens do probe de binário — duas cláusulas (ML-1A, REQ-2026-11-02, #658)

<!-- trackfw-contract: gate=internal/validator/validator_guard_binary_probe_test.go,internal/validator/validator_guard_binary_probe_gitbash_test.go -->

As mensagens de binário ausente e de binário sem subcomando `guard`
(`validator_guard_binary_probe.go`, funções `guardBinaryProbeOnce` e `guardGitBashBinaryProbe`)
afirmam sempre as duas cláusulas:

1. Na forma atual PowerShell/POSIX, o hook **blocks every command** the agent runs through it (exit 2).
2. In legacy hook forms and cmd.exe-family hooks it **may let commands through (fail open)**.

As mensagens de política Restricted (`guardCheckPS1RestrictedPolicy`) não mudam — descrevem
fail-open real (exit 0) e são corretas como estão.

Gate: `internal/validator/validator_guard_binary_probe_test.go`
(`TestGuardBinaryProbeOnce_BinarioAusente_AmbosasClasulasMensagem`,
`TestGuardBinaryProbeOnce_BinarioSemGuard_AmbasClausulas`) e
`internal/validator/validator_guard_binary_probe_gitbash_test.go`
(`TestGuardGitBashBinaryProbe_Ausente_AmbasClausulas`,
`TestGuardGitBashBinaryProbe_SemGuard_AmbasClausulas`).

## `trackfw init --scope` e pré-checagem do destino das AI tools (REQ-2026-11-02, #657 e #661)

<!-- trackfw-contract: gate=internal/commands/init_test.go,internal/generators/scaffold_test.go -->

- `trackfw init --scope project|global` (padrão `global`). Um valor inválido dá erro **antes de qualquer
  escrita**.
- Antes de gerar qualquer arquivo, nos caminhos com e sem TTY (ponto único `executeScaffoldAndInstall`),
  o `init` confere pelo `pathguard` os destinos das AI tools selecionadas, globais (como `~/.claude/...`) e
  do projeto (como o `CLAUDE.md`). Em seguida, o `Scaffold` confere **todos** os destinos que vai escrever
  no projeto (`scaffoldWriteTargets`), antes do primeiro `MkdirAll` e mesmo sem `--ai-tools`. Um teste
  amarra a lista a toda escrita do `Scaffold`; o `.claude/settings.json` é exceção nomeada, porque não é
  fatal e já é coberto pelo ancestral `.claude/`. Se um destino for recusado (symlink ou reparse point, por exemplo um `~/.claude` em
  junction do OneDrive), o `init` aborta **sem alterar o projeto**, nomeia o destino e sugere
  `trackfw init --scope project` ou, depois, `trackfw agents install --scope project`. A dica só aparece
  na recusa de caminho. A recusa em si não mudou, e os guards no momento da escrita continuam valendo.
- Sem TTY, o `pkg_manager` gravado no `trackfw.yaml` é `npm` quando existe `package.json` na raiz e vazio
  caso contrário. Antes, era sempre `npm`.

## Contrato de artefatos gerados (req, adr, roadmap, note)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Os quatro comandos de geração de artefatos produzem arquivos **byte-a-byte idênticos**
para a mesma entrada. Isso inclui conteúdo e nome de arquivo.

### Frontmatter e formato — contrato explícito

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

#### `req new <title>`

<!-- trackfw-contract: gate=internal/commands/req_test.go,internal/commands/quickstart_e2e_test.go partial=os gates cobrem o caminho não-interativo (sem TTY): flag --adr, guarda AC3b (keep-intact + relink) e E2E do Quick Start; NÃO cobrem o wizard interativo (TTY) nem a escolha de escopo local/global de ADR drafts -->


Arquivo: `docs/req/REQ-YYYY-MM-DD-<slug>.md`

Without `--adr` (template unchanged from pre-ML-1B):

```
---
status: Open
date: YYYY-MM-DD
author: ""
adr: ""
roadmap: ""
---

# REQ: <title>

> Date: YYYY-MM-DD | Status: Open
| Linear Issue: 
| Jira Issue: 

## Motivation
<!-- Why is this requirement needed? What problem does it solve? -->

## Acceptance Criteria
- [ ]
- [ ]

## Linked ADR
<!-- Reference the ADR that governs this requirement -->
ADR: 

## Blocked by ADRs
<!-- none -->

## Linked Roadmap
<!-- Reference the roadmap that implements this requirement -->
Roadmap: 
```

**`--adr <basename>`** (ML-1B, REQ-2026-11-02): links an existing ADR at creation time.
Accepts the ADR filename with or without `.md` extension; resolves via `ResolveADRFiles`
(the same enumeration consumed by `req_has_adr`). Validation (P5) rejects `/`, `\`, `..`
(exact), NUL, `\n`, `\r`, `"`, and backticks before resolution — spaces are allowed.
Resolution (P6) is string-exact on the basename: `base == arg || base == arg+".md"`.
ADR not found or ambiguous → non-zero exit, no file created.

When `--adr` is provided, the generated REQ replaces both ADR placeholders with
the portable relative path so that `req_has_adr` passes immediately:

```
---
...
adr: "docs/adr/ADR-YYYY-MM-DD-<slug>.md"
...
---
...
## Linked ADR
ADR: docs/adr/ADR-YYYY-MM-DD-<slug>.md
```

**Known P5/reader conflict (reported, not fixed here):** ADR filenames containing spaces
are accepted by P5 and correctly written to both `adr:` and `ADR:`, but `extractRefPath`
in the validator splits on whitespace and reads only the first token; `req_has_adr` then
sees a path that does not end in `.md` and fires. Workaround: use hyphens in ADR names.

**No-overwrite guard (AC3b, ML-1B):** if a REQ file with the same title already exists,
`req new` keeps the file byte-for-byte intact, prints a warning to stderr (e.g.
`REQ docs/req/X.md already exists — kept as is (not rewritten)`), continues with the
idempotent roadmap-link repair (`chainRoadmapForREQ`), and exits 0. This replaces both
the previous silent overwrite (Wave 0 T6) and the earlier "refuse with error" draft.

Two sub-cases governed by `--adr`:

| Condition | Result |
|---|---|
| No `--adr`; or `--adr` matches the existing `adr:` value | Stderr warning; roadmap link repaired; exit 0; file untouched |
| `--adr` differs from the existing `adr:` value (including empty) | Non-zero exit; no file change; error names both values |

The roadmap-link repair (`RelinkREQToRoadmap`) is surgical: it rewrites only the
`roadmap:` frontmatter field and the `Roadmap:` body line via `rewriteREQRoadmapRefWith`.
All other content — including text appended after the first run — is preserved.

**Known CRLF residual (not fixed here):** `rewriteREQRoadmapRefWith` calls `NormalizeCRLF`
on the whole file. A CRLF-encoded REQ that triggers a relink write will have its line
endings changed from `\r\n` to `\n`. The "byte-for-byte intact" guarantee applies only
to LF-encoded REQs. CRLF REQs on a system that produces them are not a target platform
for this project at this time.

**Escopo local/global dos ADR drafts gerados por probe (Go+Node.js apenas):** no fluxo
interativo (TTY) que detecta domínios e gera ADR drafts a partir de probes, um único prompt
("Escopo dos ADRs desta REQ": Local, padrão, ou Global) é exibido antes do loop de probes —
a escolha vale para todos os ADR drafts gerados naquela sessão de `req new`, não é perguntada
por probe. `global` escreve os drafts em `~/.trackfw/adr/`; `local` (default) preserva o
comportamento anterior a esta feature. Sem TTY, nenhum prompt é exibido e o comportamento é
idêntico ao anterior (sempre `local`).

#### `adr new <title>`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Arquivo: `docs/adr/ADR-YYYY-MM-DD-<slug>.md`

**`--scope project|global`** (default `project`): `project` preserva o
comportamento acima, byte a byte. `global` escreve em
`~/.trackfw/adr/ADR-YYYY-MM-DD-<slug>.md` — mesmo diretório-base de
`~/.trackfw/scripts/` (credential-guard) e `~/.trackfw/identity.json` — sem exigir
`trackfw.yaml`/raiz de projeto no cwd (mesmo padrão de `trackfw update harness`).
Conteúdo idêntico entre os dois escopos; só o diretório de destino muda.
`trackfw adr list` aceita o mesmo flag (`project` lista `adr_dirs[0]`, `global` lista
`~/.trackfw/adr/*.md`).

**Escopo desta feature, deliberadamente limitado:** `trackfw validate`/`status`/
`context` NÃO passam a varrer `~/.trackfw/adr` implicitamente — cada projeto
continua enxergando só os `adr_dirs` do seu próprio `trackfw.yaml`. Para um projeto
específico ver os ADRs globais em `validate`/`status`, adicione `~/.trackfw/adr` ao
`adr_dirs` desse projeto (expansão de `~` já suportada). O fluxo `req`→ADR draft
vinculado (`NewADRDraft`/`newADRDraft`/`new_adr_draft`, usado por `--from-req`)
também não ganha escopo global — um ADR nascido de uma REQ é inerentemente do
projeto onde a REQ vive.

(Pré-v8: o `pypi` já tinha `--status <status>` e `--dir <path>` em `adr new` antes desta feature —
Go/Node.js não tinham equivalente. `adr list` não existia em Python antes desta feature — foi
criado do zero, espelhando a saída de Go/Node.js.)

```
---
status: Proposed
date: YYYY-MM-DD
author: ""
---

# ADR: <title>

> Date: YYYY-MM-DD | Status: Proposed

## Context
<!-- What is the situation that motivates this decision? -->

## Decision
<!-- What was decided? -->

## Consequences
<!-- What are the positive and negative consequences of this decision? -->

## Alternatives Considered
<!-- What other options were evaluated and why were they rejected? -->
```

#### `roadmap new <title>`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Arquivo: `docs/roadmaps/backlog/ROADMAP-YYYY-MM-DD-<slug>.md`

````
---
status: backlog
date: YYYY-MM-DD
req: ""
squad: ""
---

# Roadmap: <title>

> Created: YYYY-MM-DD | Status: backlog

## Context
<!-- What problem does this roadmap solve? Link the REQ. -->
REQ: 

## Wave 0 — Threat Model
> Dependencies: none. Blocks all implementation.

### ML-0A — Threat model for this roadmap
**Status:** pending
**Files affected:**
**Actions:**
1. Enumeration completeness — is the list of surfaces in this roadmap complete? Name what is missing, or show the list is closed. Do not limit the search to the files already named by the REQ — before declaring the list closed, search the repository for other places that emit the same artifact or the same pattern (for example, grep for the literal the final artifact contains).
2. Threat model — who empties this Wave 0 without breaking any written rule, and how?
3. Falsification targets in both directions — for each surface, what breaks when the behavior regresses, and what breaks when it regresses the opposite way?
4. Declared residual — what this design accepts not covering.
**Acceptance criteria:**
- [ ] The four sections above answered with evidence, not a one-line assertion
- [ ] No implementation line written for this ML

**Gates da wave:**
```bash
# Wave 0 gate — replace this placeholder with a project-specific check before
# marking ML-0A done. Do not remove the gate; replace its command (AC13).
# each line runs as a separate sh -c — see docs/cli-parity.md rule 5
exit 1  # placeholder gate fails closed until ML-0A replaces it — see docs/cli-parity.md
```

## Wave 1 — <name> (parallel MLs)
> Dependencies: none

### ML-1A — <title>
**Status:** pending
**Files affected:**
**Actions:**
**Acceptance criteria:**
- [ ] build passes
- [ ] tests green
- [ ] validate passes
````

`## Wave 0 — Threat Model` is prepended to every generated roadmap — both `roadmap new` (shown
above) and `roadmap new --from-req` (`## Wave 0` is always followed there by `## Wave 1 —
Implementation (derived from REQ criteria)`, never renumbered — `--from-req` has no separate
template subsection in this document; its body differs from the one shown above only in how the
implementation waves below Wave 0 are derived, one ML per REQ acceptance criterion, labeled
`ML-1A`, `ML-1B`, ... in criterion order). The Wave 0 ML is always labeled `ML-0A`, never `ML-1A` —
`ML-1A` is reserved for the first
implementation ML (or the first REQ-derived ML on the `--from-req` path). The `**Gates da wave:**`
block is a fixed, literal, non-interpolated `exit 1` placeholder (AC13,
docs/seguranca/2026-08-22-modelo-de-ameaca-da-wave-0-no-harness.md §2.1/§3 F5) — it fails closed
until the ML-0A author replaces the command with a project-specific evidence check; no REQ title,
slug or date is ever substituted into it, because `trackfw barrier` (see below) executes gate
commands via `sh -c` without sanitization. `trackfw barrier <roadmap> --wave 0` evaluates this
wave like any other (see "Wave label grammar" — the integer part accepts `0` specifically for this
convention).

O mesmo frontmatter é obrigatório para roadmaps criados por interfaces de agente,
incluindo o slash-command `/trackfw:roadmap`: `status`, `date`, `req` e `squad`.
O campo `req:` deve receber o caminho relativo completo da REQ selecionada, com
prefixo `docs/req/` e sufixo `.md`; basename solto e link Markdown não são
formato canônico.

Estados válidos para `roadmap move`, `roadmap list`, `roadmap show`, validação e
resolução de paths:

```
backlog → analyzing → wip → blocked → done → abandoned
```

Ao mover um roadmap para `analyzing`, o binário mantém pasta,
frontmatter (`status: analyzing`), header (`| Status: analyzing`) e
`docs/roadmaps/.trackfw-log` sincronizados. Em `roadmap_namespacing: by_agent`,
o log preserva o prefixo do agente, por exemplo
`zeus/ROADMAP-YYYY-MM-DD-<slug>.md`.

#### `note new <title>`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Arquivo: `vault/notes/<slug>-YYYY-MM-DD.md` (slug antes da data, inverso do req/adr/roadmap).
Cria ou atualiza `vault/notes/index.md` com uma linha de link no formato `- [<slug>-YYYY-MM-DD](<slug>-YYYY-MM-DD.md)`.

```
---
title: "<title>"
tags: []
date: YYYY-MM-DD
related: []
---

# <title>

## Problem

<!-- Descreva o problema ou situação que motivou esta nota. -->

## Root cause

<!-- Qual foi a causa raiz identificada? -->

## Solution

<!-- Como foi resolvido ou mitigado? O que deve ser feito? -->
```

### Slug — normalização NFKD portável no binário

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


O binário usa a semântica: NFKD decomposition → remoção de
combining marks (diacríticos) → lowercase → substituição de sequências
`[^a-z0-9]+` por hífen → colapso de hífens múltiplos → trim.

| Exemplo de título | Slug gerado |
|---|---|
| `"Autenticação e Sessão"` | `autenticacao-e-sessao` |
| `"ADR Config (v2)"` | `adr-config-v2` |
| `"Minha Requisição #1"` | `minha-requisicao-1` |

> **Os exemplos da tabela não discriminam.** Medido: os três runtimes (pré-v8) davam o mesmo slug
> tanto sob "colapsar `[^a-z0-9]+`" quanto sob "deletar não-alfanuméricos", porque neles todo trecho
> não-alfanumérico é adjacente a espaço ou a borda. Um gate montado sobre qualquer um deles
> fica verde com a semântica errada — foi o que aconteceu com
> `pypi/trackfw/generators/adr.py`. Por isso `check-artifact-parity.sh` (removed in v8.0.0) exercitava
> `"Autenticação C/C++ v1.2"`: o não-alfanumérico entre alfanuméricos (`C/C`, `v1.2`) é o que
> separa as duas semânticas. Não troque esse título por um da tabela.

Títulos com qualquer combinação de acentos (á é í ó ú), cedilha (ç), til (ã õ),
crase (à) e caracteres não-alfanuméricos produzem slugs consistentes. O gate
`check-artifact-parity.sh` (removed in v8.0.0) usava título acentuado
(`"Autenticação e Sessão"`) para validar esse comportamento.

### Data — hora local no binário

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Todos os CLIs usam a data local (`date +%F` / `time.Now().Format("2006-01-02")` /
`datetime.date.today().isoformat()`) — nunca UTC. Geração cruzando meia-noite num
fuso horário avançado pode produzir datas distintas entre runtimes; o gate detecta
essa condição e falha explicitamente.

### Parity gate

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`scripts/check-artifact-parity.sh` (removed in v8.0.0) era o gate transversal que verificava esse contrato.
Para cada tipo de artefato (req, adr, roadmap, slash-command roadmap, note,
vault/notes/index.md), ele invocava os três runtimes (pré-v8) com título posicional ASCII,
confirmava que exatamente um arquivo foi gerado por runtime (vacuity guard), e fazia
diff byte-a-byte acumulando todos os erros antes de sair — o diagnóstico nomeava
o tipo e os runtimes divergentes. O mesmo gate executava um ciclo E2E
`backlog → analyzing` em cada runtime nos layouts `flat` e `by_agent`,
verificando pasta, frontmatter, header, `.trackfw-log` e ausência de
`folder_status` no `validate --json`. Era registrado no alvo `parity` de `make quality`.
Em v8.0.0 (uma implementação em Go), coberto por testes em
`internal/generators/` (e.g. `scaffold_parity_test.go`).

Dois cenários negativos (P4) estão em `scripts/check-gates-falsify.sh`:

- **Cenário 7** — drift de **conteúdo**: corrompe o gerador de req do Node.js para
  emitir `status: OPEN`; asserta exit != 0 com `artifact parity drift: req (go vs node)`.
- **Cenário 8** — drift de **nome de arquivo**: compila binário Go corrompido que usa
  prefixo `RREQ-` em vez de `REQ-`; asserta exit != 0 com `arquivo ausente`.
  Os dois caminhos de comparação (conteúdo e nome) têm provas independentes.
- **Cenário 9** — drift de **slash-command roadmap**: corrompe o gerador de init
  do Node.js para emitir `status: backlogged` no `/trackfw:roadmap`; asserta
  exit != 0 com `artifact parity drift: slash_roadmap (go vs node)`.

### Ciclo fechado gerador → verificador (ML-2A, ROADMAP-2026-09-03-resolvedor-de-req-cobre-o-layout-canonico-e-ciclo-fechado-por-artefato)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`check-artifact-parity.sh` (removed in v8.0.0) provava que os 3 CLIs **geram a mesma coisa**. Ele nunca provou que o
**verificador enxerga o que o gerador escreveu** — e essa lacuna já produziu três defeitos nesta
base: cabeçalho de aceite (gerador em português, `barrier` casando só inglês), vocabulário de
status (gerador emitindo emoji, verificador esperando `pending`) e layout de REQ (`req new`
gravando flat, o validator procurando `<agente>/<estado>/`). Nenhum dos três foi pego por teste.

`scripts/check-artifact-closed-cycle.sh` (removed in v8.0.0) fechava esse ciclo **executando o CLI**, nunca importando o
módulo — a fronteira comando↔validator é exatamente onde os defeitos moram. Para cada uma das 18
combinações (3 artefatos × 3 CLIs (pré-v8) × `flat`/`by_agent`) ele gera com `req new`/`adr new`/`note new` e
depois pergunta ao `validate --json`:

| Artefato | Asserção | O que prova |
|---|---|---|
| REQ | `req_has_adr` cita o basename gerado | o resolvedor achou a REQ no caminho onde o gerador a gravou |
| REQ | o caminho de escrita é `req_dir/<agente>/` em `by_agent` | o canônico D2 da ADR-2026-09-03, que a união de leitura poderia mascarar |
| ADR | `adr_orphan` cita o basename gerado | o ADR é enumerado pelo verificador |
| ADR | `adr_accepted_when_req_done` cita o basename **e** `status: Proposed` | o literal de status que `adr new` gravou é o que o verificador lê |
| ADR | `adr_orphan` some depois de a REQ referenciar o ADR | a referência gravada é reconhecida |
| NOTE | `note_orphan` **não** cita a nota gerada | o link que `note new` escreve no `index.md` é o que `note_orphan` reconhece |
| NOTE | `note_orphan` cita uma nota **não** indexada | a regra acima está viva e olha esse diretório (antídoto de vacuidade) |

**Métrica, e por que ela discrimina:** a asserção é *"a entrada do `validate --json` cita, em `file`
ou `message`, o basename exato do arquivo que o gerador acabou de escrever"* — não *"a regra apareceu
na saída"*. A forma fraca mente: medida no ML-1A, ela dava **6/6 verde sobre a árvore sabotada**,
porque `ref_targets_exist` e `traceid` disparam pelo lado do *roadmap* sem ler REQ nenhuma. O
basename carrega data e slug do título, então nenhum outro artefato pode satisfazê-lo por acidente,
e só há um caminho para ele chegar à saída: o verificador ter resolvido o arquivo onde o gerador o
gravou. `file` **ou** `message` porque no Go `blocked_by_draft_adr` sai com `file: ""`.

Três cenários P4 em `scripts/check-gates-falsify.sh`, **um por artefato, cada um na sua fronteira**
— sabotagem única não serviria, porque quebrar o resolvedor de REQ deixa `adr_orphan` e `note_orphan`
intactos:

- **Cenário 183** — verificador: o caso `req_dir/<agente>/*.md` sai de `ResolveREQFiles` (Go);
  reprova em `req/go/by_agent/req_has_adr-names-generated`, e `go/flat` continua passando.
- **Cenário 184** — gerador: `note new` do Node passa a escrever `(notes/<arquivo>.md)` no index;
  reprova em `note/node/flat/note_orphan-silent-for-indexed`.
- **Cenário 185** — gerador: o default de `--status` do `adr new` do Python vira `Rascunho`;
  reprova em `adr/python/flat/status-literal-read-back`.

## CLAUDE.md — seção `## Architect responses` byte-idêntica (ML-1A, ROADMAP-2026-08-21-regra-de-verbosidade-no-asset-do-arquiteto-e-nas-regras-semeadas)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw init` / `trackfw discover --init` grava `CLAUDE.md` em cada runtime a partir de um
gerador embutido (`internal/generators/claudemd.go`, `npm/src/generators/init.js`,
`pypi/trackfw/generators/init_gen.py`). O `CLAUDE.md` completo **não** é byte-idêntico entre os
Before v8.0.0, the 3 runtimes diverged here (Python included `## Architecture Directives (mandatory)` as a separate
heading; Go and Node.js did not). A seção `## Architect responses`, acrescentada pelo ML-1A desta
ROADMAP, **deve** ser byte-idêntica — ela define o protocolo de verbosidade do
agente Arquiteto e qualquer divergência silenciosa introduziria comportamento distinto por runtime.

O gate `check-artifact-parity.sh` (removed in v8.0.0) isolava e verificava apenas essa seção via `awk` (extrai de
`## Architect responses` até o próximo `## ` ou fim de arquivo) e comparava byte a byte across
os 3 outputs de `init`. Um extrato vazio em qualquer runtime ativava o vacuity guard antes da
comparação — evitando que a seção desaparecesse silenciosamente e a comparação byte a byte passasse
por vacuidade (os 3 arquivos vazios concordam entre si).

Cenário P4 de falsificação em `scripts/check-gates-falsify.sh` (Cenário 84):
Node.js's `init.js` section header corrupted from `'## Architect responses'` to
`'## VERBOSITY_SECTION_REMOVED'` in an isolated npm copy; awk extraction finds no matching heading
→ vacuity guard fires `CLAUDE.md ## Architect responses missing or empty (node)`.

## Scripts de attention hooks (`trackfw-attention-signal.sh` / `trackfw-attention-cleanup.sh`) — byte-idênticos

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`trackfw discover --init` grava `scripts/trackfw-attention-signal.sh` e
`scripts/trackfw-attention-cleanup.sh` a partir de um literal-fonte embutido em
cada runtime (`internal/generators/scaffold.go`,
`npm/src/generators/hooks.js`, `pypi/trackfw/generators/init_gen.py`) — não são
arquivos estáticos compartilhados, cada runtime carrega sua própria cópia do
texto. Isso já divergiu silenciosamente uma vez (comentário "no-op fora da
raiz" em PT/EN/PT-diferente, presença/ausência de uma linha em branco após
`ROADMAP_DIR=${ROADMAP_DIR:-docs/roadmaps}`, e dois estilos equivalentes de
`sed` no cálculo de `TOOL_ESC`/`MSG_ESC`) sem nenhum gate detectar — ver
`docs/req/REQ-2026-08-04-scripts-de-attention-hooks-divergem-em-conteudo-entre-go-node-e-python-sem-gate-de-paridade.md`.
O texto canônico atual: comentário em inglês ("Script is intentionally a
no-op when executed outside the project root"), linha em branco presente após
o default de `ROADMAP_DIR` (e entre `TIMESTAMP=...` e `TOOL_ESC=...` no script
de signal), e `sed` de expressão única (`sed 'expr1; expr2'`, não
`sed -e expr1 -e expr2`).

### Parity gate

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`scripts/check-attention-scripts-parity.sh` (removed in v8.0.0) rodava `discover --init` com os três
binários reais (Go compilado, Node.js, Python) num fixture vazio por runtime, e
fazia `diff -u` byte-a-byte dos dois scripts gerados entre Go×Node e Go×Python —
falhava com o diff explícito no diagnóstico se divergissem (P2, sem degradação
silenciosa) e tinha um guard de vacuidade (P2) que reprovava se algum runtime não
gerasse os arquivos. Era registrado no alvo `parity` de `make quality`.
Em v8.0.0 (uma implementação em Go), coberto por
`internal/generators/scaffold_parity_test.go`.

A prova negativa (P4) estava em `scripts/check-gates-falsify.sh` — corrompeu o
comentário "no-op" do literal Python (`pypi/trackfw/generators/init_gen.py`)
numa cópia isolada do repositório e asserta que o gate reprovava com o diff
explícito no diagnóstico — cenário removido junto com o gate na v8.0.0.

## Agent hooks por CLI (`.claude/settings.json`, `.codex/hooks.json`, `.gemini/settings.json`, `.github/hooks/trackfw-attention.json`, `.cursor/hooks.json`, `.kiro/hooks/trackfw-attention.json`) — paridade estrutural (ML-3A)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Cada `InjectXHooks`/`injectXHooks`/`inject_x_hooks` (`internal/generators/agentfiles.go`,
`npm/src/generators/hooks.js`, `pypi/trackfw/generators/hooks.py`), para os 6
CLIs da wave nativa cobertos pela
`docs/req/REQ-2026-08-05-hooks-de-guarda-contra-materializacao-de-credenciais-reais-por-subagentes.md`
(Claude Code, Codex, Gemini CLI, GitHub Copilot, Cursor, Kiro), é uma
implementação independente por stack — não um arquivo estático compartilhado.
Ao contrário dos dois scripts shell de attention hooks (seção acima), cada CLI
tem o seu **próprio schema JSON por design** (documentado CLI a CLI nas seções
"wiring (ML-2x)" acima) — então este gate não compara byte-a-byte, compara
**estruturalmente**: mesmas chaves presentes em cada nível, mesmos valores nas
chaves relevantes (comando/script referenciado, matcher, evento/trigger),
ordem de array significativa (pelo menos um CLI documenta execução em ordem —
ver "GitHub Copilot wiring (ML-2D)"), indentação/ordem de inserção de chaves
do serializador nunca é reportada como drift.

### Divergência pré-existente encontrada e corrigida por este ML

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


A primeira execução do gate reprovou de verdade contra o estado pós-Wave 2:
`pypi/trackfw/generators/hooks.py:_merge_codex_hook_entry` aceitava
`**extra_fields` e sempre escrevia `timeout=10` (+ `statusMessage` por hook) ao
criar uma entrada nova em `.codex/hooks.json` — campos que
`InjectCodexHooks` (Go) e `injectCodexHooks` (Node) nunca escreveram, que
`https://developers.openai.com/codex/hooks` não documenta como funcionais, e
dos quais nenhum teste (`pypi/tests/test_generators_init.py`,
`pypi/tests/test_codex.py`) dependia. Essa divergência é anterior a este ML
(introduzida no ML-2B, nunca detectada por falta de gate) — corrigida aqui
removendo a decoração `timeout`/`statusMessage` de Python, alinhando-o a
Go/Node (pré-v8), o mesmo movimento que o ML-2C já tinha feito para os campos
`name`/`timeout: 10000` que a versão anterior do Python escrevia nas entradas
do Gemini.

### Parity gate

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`scripts/check-agent-hooks-parity.sh` (removed in v8.0.0) rodava `discover --init` uma vez por
runtime (Go compilado, Node.js, Python) — não uma vez por CLI — num fixture
que carregava, de uma vez, o marcador de detecção dos 6 CLIs
(`CLAUDE.md`/`AGENTS.md`/`GEMINI.md`/`.kiro/`/`.github/copilot-instructions.md`/
`.cursor/`, os mesmos marcadores lidos por
`InjectHooksDetected`/`injectHooksDetected`/`inject_hooks_detected`), o que
mantinha o gate em ~3 execuções reais de CLI (isolamento por CLI mediria ~15s a
mais em `make quality` sem ganho de detecção: os guards de vacuidade abaixo já
cobriam o caso de um detector que passa a pular um CLI silenciosamente).

**`HOME` isolado por runtime (ROADMAP-2026-08-08 ML-4A, P3).** `run_discover_init` cria um
diretório vazio dedicado sob `$WORK` (`<fixture-dir>.home`) e passa `HOME="$home_dir"` para as 3
invocações — mesmo padrão de `check-update-parity.sh` (`run_update`/`run_init`/
`install_agent_*`). Antes desta correção o gate lia o `$HOME` **real** de quem o executava: numa
máquina onde o credential-guard já foi instalado globalmente (via `trackfw update harness`), o
dedup de projeto (ver "Agent hooks por CLI" e achado #6 acima) pulava silenciosamente a entrada de
credential-guard de projeto, e o guard de vacuidade `credential-guard-present` abaixo reprovava
os 6 CLIs de forma idêntica — um falso negativo ambiental, não uma regressão de
código. Ver `vault/notes/check-agent-hooks-parity-unisolated-home-false-failure-2026-08-08.md`.
Efeito colateral aceito: este gate agora só exercita o caminho "sem guard global instalado"; o
caminho de dedup (entrada de projeto pulada) é coberto separadamente por
`internal/generators/credential_guard_dedup_test.go` (Go, 9 testes) e equivalentes Node/Python (pré-v8,
achado #6 acima), não por um gate shell.

Para cada um dos 6 arquivos de hook gerados, dois guards de vacuidade (P2) rodam
antes de qualquer diff: (1) o arquivo existe e não está vazio no binário;
(2) o arquivo referencia `scripts/trackfw-credential-guard.sh` pelo menos uma
vez em cada runtime — sem isso, uma regressão que removesse a entrada de
credential-guard identicamente nos 3 stacks ainda "passaria" numa comparação
cruzada pura, o oposto do que este ML existe para prevenir. Só então roda a
comparação estrutural (Go×Node e Go×Python, por CLI) via um comparador
`python3` inline (JSON parseado, diff recursivo por chave/índice de array,
sem `jq` — nenhum `scripts/check-*.sh` do projeto depende de `jq` nem nenhum
workflow o instala; `python3` já é uma dependência obrigatória do gate por
rodar o CLI Python). Falha nomeando o CLI, o par de stacks e o path JSON
divergente (ex.: `$.hooks.PreToolUse[0].matcher`). Era registrado no alvo `parity` de `make quality`.
Em v8.0.0 (uma implementação em Go), coberto por
`internal/generators/agentfiles_test.go`.

A prova negativa (P4) estava em `scripts/check-gates-falsify.sh`, em dois
cenários que cobriam as duas camadas do gate: o Cenário 44 corrompeu o
`matcher` da entrada `trackfw-credential-guard-post` do wiring do Kiro no
literal Node.js (`npm/src/generators/hooks.js`, de `'shell'` para
`'execute_bash'`) numa cópia isolada do repositório e asserta que o gate
reprovava apontando `$.hooks[3].matcher` no diagnóstico — falsificando o
comparador estrutural (`compare_json`). O Cenário 46 cobria o segundo guard,
o de vacuidade (P2) `credential-guard-present`: forçava as 3 funções de dedup
(`globalCredentialGuardInstalledClaude`/`_global_credential_guard_installed_claude`)
a sempre reportar "instalado", nas 3 cópias isoladas do source, o que
suprimia a entrada de credential-guard do Claude de forma idêntica nos 3
stacks — o comparador estrutural continuava satisfeito (nunca chegava a rodar,
o gate saía antes, no guard de vacuidade) e só o guard `credential-guard-present`
reprovava — cenários removidos junto com o gate na v8.0.0.

## Mecanismo de resolução de caminho dos hooks de projeto, por CLI

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Decidido em
`docs/adr/ADR-2026-08-11-resolucao-de-caminho-dos-hooks-de-projeto-por-cli-mecanismo-especifico-do-fornecedor-sem-caminho-absoluto.md`
(pesquisa que sustenta a decisão:
`docs/pesquisa/2026-08-11-hook-cwd-e-placeholders-por-cli.md`). Escopo: apenas hooks de **projeto**
(`.claude/settings.json`, `.codex/hooks.json`, `.gemini/settings.json`, `.cursor/hooks.json`,
`.github/hooks/trackfw-attention.json`, `.kiro/hooks/*.json`) — os hooks de **escopo global**
(`trackfw update harness`, escritos em `~/.trackfw/...`) usam caminho absoluto por design e não
foram tocados por este mecanismo (caso distinto, fora do repo do usuário).

A falha de fundo é a mesma nos três CLIs alterados, mas o cwd contra o qual o `command` de hook
resolve **não** é idêntico entre eles — nem sempre a raiz do projeto, e por motivos diferentes: no
Claude Code o cwd do handler **acompanha os `cd` do agente durante a sessão** ("Handlers run in the
current directory"); no Codex CLI o cwd é fixo, mas é o cwd **da sessão** ("Commands run with the
session `cwd` as their working directory"), não necessariamente a raiz — o modo de falha é iniciar o
Codex a partir de um subdiretório, mais raro que o caso do Claude, mas real. Um caminho relativo puro
(`scripts/trackfw-*.sh`) só resolve corretamente se esse cwd coincidir com a raiz do projeto.

Dos três CLIs alterados, apenas **dois** foram provados quebrados por esse mecanismo: Claude Code
(bug em produção, corrigido em `0c66ecb`) e Codex CLI (verificação empírica no ML-3A, ver abaixo).
**Gemini CLI não foi provado quebrado** — a doc não afirma explicitamente que o cwd do hook deriva do
agente. Foi alterado mesmo assim por um argumento diferente, "mudança segura por construção": como
`$GEMINI_PROJECT_DIR` é documentado e usado em 100% dos exemplos oficiais de hook, resolve para a
raiz do projeto **independentemente** de o cwd derivar ou não — a mudança não pode piorar o
comportamento existente, então não era preciso provar o defeito para justificá-la (ADR §"Gemini CLI —
alterar, por argumento de assimetria"). Os outros três CLIs (Cursor, Copilot, Kiro) não foram
alterados — dois por já resolverem corretamente, um por mecanismo não verificável (ver a tabela e as
seções abaixo).

| CLI | Mecanismo | String emitida | Migração in-place? | Referência |
|---|---|---|---|---|
| Claude Code — credential-guard | placeholder de env var expandido em runtime | `$CLAUDE_PROJECT_DIR/scripts/trackfw-credential-guard.sh` | **Sim** — corrigido antes deste roadmap, em `0c66ecb` (v6.7.1); merge-based, matcher por ferramenta (`agentfiles.go:238–239`) | ADR §Decision, linha Claude Code |
| Claude Code — attention-signal/cleanup | placeholder de env var expandido em runtime | `$CLAUDE_PROJECT_DIR/scripts/trackfw-attention-{signal,cleanup}.sh` | **Sim** — estendido neste roadmap (ML-2A); merge-based, matcher `AskUserQuestion` (`agentfiles.go:213`, `:269`) — chamada de migração separada da do credential-guard, não a mesma | ADR §Decision, linha Claude Code |
| Codex CLI | substituição de shell (`$(...)`), aspas literais em torno da substituição | `"$(git rev-parse --show-toplevel)/scripts/trackfw-<script>.sh"` (JSON-escapado no arquivo gerado) | **Sim** — merge-based, mesmo motivo do Claude | ADR §Decision + §"Codex CLI — alterar, com dependência explícita de shell e git" |
| Gemini CLI | placeholder de env var expandido em runtime | `$GEMINI_PROJECT_DIR/scripts/trackfw-<script>.sh` | **Sim** — merge-based, mesmo motivo do Claude | ADR §Decision + §"Gemini CLI — alterar, por argumento de assimetria" |
| Cursor | nenhuma mudança — cwd de hooks de projeto já é fixo na raiz por design do fornecedor | caminho relativo puro, inalterado | Não precisa — não muda de string | ADR §"Cursor — não alterar" |
| GitHub Copilot CLI | nenhuma mudança — já usa o campo nativo `"cwd": "."` em todas as entradas | caminho relativo puro + `"cwd": "."`, inalterado | Não precisa — arquivo é regravado por inteiro a cada execução, não há entrada "antiga" a migrar | ADR §"GitHub Copilot CLI — não alterar; já estava correto" |
| Kiro | nenhuma mudança — mecanismo de resolução não verificável em doc primária (ver abaixo) | caminho relativo puro, inalterado | Não precisa — arquivo é regravado por inteiro a cada execução | ADR §"Kiro — não alterar (default de INDETERMINADO)" |

### Pré-condições do fix do Codex, descobertas empiricamente (não estão na doc do fornecedor)

<!-- trackfw-contract: gap reason=as três pré-condições (trust_level ausente, fora de repo git, submódulo/worktree, GIT_DIR/GIT_WORK_TREE) descrevem falhas silenciosas do mecanismo "$(git rev-parse --show-toplevel)" que o trackfw gera para o Codex; nenhum gate roda o hook do Codex fora de um repo git, dentro de submódulo, ou com GIT_DIR/GIT_WORK_TREE definidas para confirmar a degradação silenciosa descrita -->


Confirmadas no ML-3A rodando o `codex-cli` real (0.147.0), não em um shell isolado. Ver ADR Emenda 1
e `vault/notes/codex-hooks-de-projeto-so-rodam-em-projeto-trusted-2026-08-11.md`.

1. **O hook só roda se o projeto estiver marcado como `trusted`.** O Codex CLI só carrega hooks de
   **projeto** se aquele projeto estiver marcado como confiável em `~/.codex/config.toml`
   (`[projects."<path>"] trust_level = "trusted"`). Sem isso, os hooks do repositório são ignorados
   **em silêncio** — nenhum erro, nenhum log óbvio. Isso não muda a decisão (sem trust, nenhum hook
   roda, nem o antigo nem o novo), mas significa que o fix de caminho só produz efeito visível para
   o usuário final em projeto trusted. Para testes automatizados, o Codex expõe
   `--dangerously-bypass-hook-trust`; nunca escrever no `~/.codex/config.toml` real do usuário para
   "fazer um teste passar".
2. **`git rev-parse --show-toplevel` exige repositório git e depende de onde ele resolve a raiz do
   projeto — três casos, todos com a mesma consequência prática (guard não roda).**
   - **Fora de um repositório git**: o comando falha, a substituição vira vazia, o comando degrada
     para `/scripts/trackfw-credential-guard.sh` → o `trackfw-credential-guard.sh` **não executa**.
     Aceitável, pois o trackfw governa repositórios por definição.
   - **Dentro de um submódulo ou worktree**: o comando retorna a raiz *daquele* submódulo/worktree,
     que pode não ser onde o `scripts/` do trackfw vive.
   - **`GIT_DIR`/`GIT_WORK_TREE` definidas no ambiente do processo**: essas variáveis de ambiente,
     quando presentes, redirecionam para onde `git rev-parse --show-toplevel` resolve, produzindo o
     mesmo efeito prático dos dois casos acima — o hook resolve para uma raiz diferente da esperada
     e o `trackfw-credential-guard.sh` (controle de segurança) **pode deixar de executar em
     silêncio**, sem erro nem log óbvio.

   Em todos os três casos, a limitação é **conhecida e aceita, não corrigida por este roadmap**.
   O terceiro caso (`GIT_DIR`/`GIT_WORK_TREE`) foi identificado pela revisão de segurança em
   `docs/seguranca/2026-08-11-revisao-hooks-cwd.md` (Q3), que classificou o risco como aceitável e
   sem regressão contra a `main`, recomendando apenas o registro aqui.

   **[RECLASSIFICADO — ver §"Semântica de falha de hook por CLI — o que acontece quando o guard não
   roda (ROADMAP-2026-08-12, ML-3A)", item 6, abaixo neste mesmo arquivo]** O enquadramento acima
   ("limitação conhecida e aceita", "risco aceitável e sem regressão") descreve os três caminhos como
   degradação de **disponibilidade**. Com o veredito FAIL-OPEN do Codex confirmado empiricamente
   (`docs/pesquisa/2026-08-12-semantica-de-falha-de-hook-codex.md`) e a Revisão ML-2B do parecer de
   segurança (`docs/seguranca/2026-08-12-semantica-de-falha-de-hook.md`), os três caminhos passam a
   ser **bypass silencioso de controle de segurança** — o texto histórico acima permanece por valor de
   registro, mas a classificação vigente é a da seção referenciada, não esta.

### Kiro — mecanismo de resolução não verificável em doc primária, mantido relativo

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Veredito `INDETERMINADO` em 2026-08-11 (`docs/pesquisa/2026-08-11-hook-cwd-e-placeholders-por-cli.md`,
seção 5). As 4 páginas oficiais de hooks do Kiro consultadas nunca mencionam o diretório de trabalho
de execução da "Shell Command action" nem expõem uma env var de raiz de projeto:

- <https://kiro.dev/docs/hooks/>
- <https://kiro.dev/docs/hooks/types/>
- <https://kiro.dev/docs/hooks/actions/>
- <https://kiro.dev/docs/hooks/troubleshooting/>

Aplica-se o default do roadmap para `INDETERMINADO`: **não alterar** o mecanismo do Kiro. Sobrepor
este default exige evidência empírica direta (teste reproduzível no CLI real), nunca inferência a
partir de outro CLI.

### A heterogeneidade entre os 4 mecanismos é intencional, não divergência acidental

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Depois desta mudança existem **4 formas diferentes** de comando de hook entre os 6 CLIs
(`$CLAUDE_PROJECT_DIR/…`, `$GEMINI_PROJECT_DIR/…`, `"$(git rev-parse --show-toplevel)/…"`, e caminho
relativo puro para Cursor/Copilot/Kiro). Isso é deliberado: a regra geral, derivada no ADR
(§"Regra geral derivada"), é **preferir sempre o mecanismo nativo do fornecedor**, nesta ordem de
preferência:

1. Campo estruturado de working directory, quando existir (Copilot — `"cwd": "."`).
2. Placeholder/env var de raiz de projeto, expandido em runtime pelo próprio CLI (Claude, Gemini).
3. Substituição de shell (Codex) — último recurso, por introduzir pré-condições (shell, git).
4. Nenhuma mudança, quando o CLI já resolve contra a raiz por design (Cursor) ou quando o mecanismo
   não pode ser verificado (Kiro).

Caminho absoluto materializado no arquivo é proibido em todos os casos — os arquivos de settings são
versionados no repositório do usuário, e o path da máquina que rodou `trackfw init`/`update` não vale
para outro checkout. Sem esta nota, a leitura do código isoladamente (4 strings diferentes para
"o mesmo problema") convida a "corrigir" a heterogeneidade impondo um mecanismo único — o que o ADR
rejeita explicitamente em §"Alternatives Considered" ("Um único mecanismo para os 6 CLIs"), porque
forçaria `$(git rev-parse …)` em CLIs que já resolvem corretamente por meios próprios, adicionando
pré-condições sem defeito correspondente.

## Semântica de falha de hook por CLI — o que acontece quando o guard não roda (ROADMAP-2026-08-12, ML-3A)

<!-- trackfw-contract: none reason=cabeçalho de seção contendo só a citação de fontes (pesquisa documental/empírica, parecer de segurança); não é, em si, uma alegação de comportamento de CLI — as subseções abaixo carregam o conteúdo -->

> Fontes: `docs/pesquisa/2026-08-12-semantica-de-falha-de-hook-codex.md` (empírico, Codex CLI
> 0.147.0, inclusive a seção "ML-1C"), `docs/pesquisa/2026-08-12-semantica-de-falha-de-hook-varredura-documental.md`
> (documental, doc primária, 5 CLIs), `docs/seguranca/2026-08-12-semantica-de-falha-de-hook.md`
> (parecer de Hades — **consolidado a partir da seção "Revisão ML-2B", não da tabela original do
> parecer, que está marcada `[SUPERSEDIDA]` no próprio documento**).

### 1. Tabela por CLI — Caso A × Caso B × como se soube × severidade atual

<!-- trackfw-contract: none reason=tabela de semântica de falha de CLIs de terceiros (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, Kiro), sourced de doc do fornecedor e de medição direta do vendor CLI (não do trackfw) — insumo de risco para a decisão de arquitetura tratada nas seções seguintes, não comportamento do trackfw -->


- **Caso A** — o `command`/script do hook **não resolve** (ausente, caminho inválido, ou apagado em
  runtime): o processo nem chega a rodar.
- **Caso B** — o hook **roda** e sai com código != 0, distinguindo `exit 1` de `exit 2` quando a
  fonte permitir.

| CLI | Caso A | Caso B (`exit 1` vs `exit 2`) | Como se soube | Severidade atual |
|---|---|---|---|---|
| **Claude Code** | **FAIL-OPEN** — doc cita literalmente `No such file or directory` como exemplo do bucket não-bloqueante; a própria doc descreve o cenário de "policy hook" com caminho digitado errado ficando "silently disabled" | `exit 1` fail-open (citado nominalmente, sem JSON válido) · `exit 2` fail-closed em `PreToolUse`, blindado contra JSON contraditório | Documental — <https://code.claude.com/docs/en/hooks> | 🟡 — ver §5 (deixa de ser 🟢 na Revisão ML-2B) |
| **Codex CLI** | **FAIL-OPEN** — medido, `hook: PreToolUse Failed`, ferramenta prossegue | `exit 1` fail-open (medido, mesmo rótulo `Failed` do Caso A, confundidor de stderr fechado) · `exit 2` fail-closed (`hook: PreToolUse Blocked`, erro do router, ferramenta não executa) | **Empírico** — `docs/pesquisa/2026-08-12-semantica-de-falha-de-hook-codex.md`, braços Caso A/B1/B2, `codex-cli 0.147.0`, com e sem `--dangerously-bypass-approvals-and-sandbox` | 🔴 — ver §5 |
| **Cursor** | **FAIL-OPEN por padrão** — doc agrupa "crash" com "timeout, invalid JSON" no mesmo enunciado de fail-open; não usa literalmente "script not found" (ressalva de interpretação registrada na fonte). Opt-in `failClosed: true` inverte por hook, não usado hoje pelo gerador do trackfw | Fail-open por padrão para qualquer não-2 (bucket único "Other exit codes", sem distinguir `exit 1` nominalmente) · `exit 2` fail-closed | Documental — <https://cursor.com/docs/hooks> | 🟡 — ver §5 |
| **Gemini CLI** | **INDETERMINADO** — buscado por "not found"/"ENOENT"/"no such file"/"spawn"/"invalid path" em 4 páginas de doc; nenhuma ocorrência que junte "exit codes" com "comando não iniciou". Tratado como pior caso (fail-open) neste documento | Não distingue `exit 1` de outros não-2 — qualquer código fora de `{0,2}` cai no bucket único `Other` = fail-open · `exit 2` = "System Block", fail-closed | Documental — <https://github.com/google-gemini/gemini-cli/blob/main/docs/hooks/reference.md> e `docs/hooks/index.md` | 🟡 — ver §5 |
| **GitHub Copilot CLI** | **Fail-closed para `preToolUse`** — doc agrupa "crash" com "non-zero exit" no mesmo enunciado de fail-closed (mesma ressalva de interpretação sobre "crash" vs "script not found" literal); exceção: timeout é sempre fail-open | Fail-closed para `preToolUse`, tanto `exit 2` quanto qualquer outro não-zero (exceto timeout); doc não distingue resultado entre `exit 1` e `exit 2` dentro de `preToolUse` (os dois negam) | Documental — <https://docs.github.com/en/copilot/reference/hooks-reference> | 🟢 qualificado — ver §5 (cobre ausência/crash, não cobre substituição de conteúdo) |
| **Kiro** | **INDETERMINADO** — nem a aba IDE nem a aba CLI de `hooks/actions/` discutem comando que não consegue rodar; buscado por "not found"/"ENOENT"/"127" nas 3 páginas de doc sem ocorrência | **Depende da superfície** — aba IDE: fail-closed para qualquer não-zero, sem distinguir `exit 1`/`exit 2`. Aba CLI: distingue como Claude — só `exit 2` bloqueia, `exit 1`/outros fail-open. Qual superfície o trackfw mira é pergunta em aberto, não resolvida por este ciclo | Documental — <https://kiro.dev/docs/hooks/actions/> (duas abas, textos diferentes na mesma seção) | Indeterminado — tratado como pior caso |

### 2. A distinção Caso A × Caso B

<!-- trackfw-contract: gap reason=o parágrafo pina o contrato de bloqueio do próprio trackfw (exit 2 + stderr, gerador em modo block — scaffold.go) e afirma que ele cobre só o Caso B (hook roda e decide); não há gate que rode o Caso A (comando ausente/caminho que não resolve) para provar que o trackfw de fato não tem nenhum mecanismo cobrindo esse caminho -->


O contrato de bloqueio conhecido do trackfw (`exit 2` + stderr — emitido pelo gerador em modo
`block`, `internal/generators/scaffold.go`, comentário "bloquear (`credential_guard.mode: block`,
exit 2)") cobre **apenas** o Caso B: o hook precisa **rodar** e **decidir** sair com 2. O Caso A —
comando ausente, caminho que não resolve, script apagado — é exatamente o que as três condições já
documentadas em "Pré-condições do fix do Codex" (acima, §"Mecanismo de resolução de caminho dos
hooks de projeto, por CLI") produzem: nenhuma delas passa pelo hook decidindo nada, porque o
processo do hook **nem chega a existir**. Medir só o Caso B e concluir "o CLI é fail-closed" responde
à pergunta errada — o contrato documentado é robusto onde se aplica, mas não cobre o caminho em que o
hook simplesmente não roda.

### 3. Discriminadores observáveis (economizam tempo de quem investigar)

<!-- trackfw-contract: none reason=discriminadores são mensagens de log do CLI de terceiro (Codex, Claude Code, Kiro), não strings emitidas pelo trackfw — auxílio de diagnóstico para quem investigar um incidente, não comportamento do trackfw a ser gateado -->


- **Codex** — nos logs de `codex exec`: `hook: PreToolUse Failed` (hook não rodou ou saiu fora do
  contrato de bloqueio — ferramenta **prossegue**) × `hook: PreToolUse Blocked` (`exit 2` exato —
  ferramenta **não** executa, com erro explícito `codex_core::tools::router: error=Command blocked by
  PreToolUse hook: ...`). **Só `exit 2` exato bloqueia** — testado com um confundidor fechado: script
  saindo `exit 1` com o **mesmo stderr** literal do braço `exit 2` (`"blocked by policy"`) continua
  fail-open (`hook: PreToolUse Failed`, marca do teste presente). O discriminador é especificamente o
  código de saída, não a presença de mensagem em stderr.
- **Claude Code** — `Failed with non-blocking status code: <mensagem do interpretador>` na primeira
  execução de um hook mal configurado é o sinal a observar; a doc do próprio fornecedor recomenda
  vigiar esse aviso especificamente em "policy hooks".
- **Kiro** — o discriminador relevante não está no comportamento do hook em si, mas em **qual
  superfície** (`hooks/actions/` aba IDE vs aba CLI) o trackfw de fato consome — a doc bifurca o
  comportamento nesse eixo, não em texto de log.

### 4. Hipótese refutada — registrada como tal, não apagada

<!-- trackfw-contract: none reason=registro de refutação de uma hipótese de ataque (mecanismo de cd) já descartada por medição própria do parecer de segurança (ML-1C); não é alegação de comportamento do trackfw pendente de gate, é histórico de investigação -->


O parecer original de segurança (`docs/seguranca/2026-08-12-semantica-de-falha-de-hook.md`, Pergunta
1/3, marcado `[REFUTADO]` inline) elevou o Codex a 🔴 com base no vetor: "o agente roda `mkdir x && cd
x && git init` e todas as chamadas subsequentes resolvem `git rev-parse --show-toplevel` para a raiz
aninhada, sem `scripts/` ali, reproduzindo o Caso A". Isso **não se reproduz** — medido diretamente
pelo ML-1C (`docs/pesquisa/2026-08-12-semantica-de-falha-de-hook-codex.md`, seção "ML-1C"), não
inferido da doc:

- **Experimento 1** (`cd` de shell explícito dentro do comando) e **Experimento 2** (parâmetro de
  working directory da própria chamada de ferramenta, que sobrevive à objeção "nada herdável" do
  Experimento 1 porque cada chamada do Codex já é um processo de shell novo) mediram, os dois, que o
  **cwd do hook é fixo na raiz da sessão** (`-C <fixture>`) — desacoplado tanto do `cd` de shell
  quanto do parâmetro de working directory da chamada de ferramenta que ele autoriza.
- Evidência de ponta a ponta: a própria expansão do `command` do hook (`$(git rev-parse
  --show-toplevel)/.codex/hooks/hook.sh`) continuou resolvendo o caminho a partir da raiz da sessão
  mesmo com a chamada de ferramenta mirando um subdiretório — se tivesse resolvido a partir do
  subdiretório, o hook teria sido rotulado `Failed` (caminho inexistente) e não haveria o segundo
  append no log; o segundo append ocorreu, provando a resolução pela raiz da sessão.

**Quem for reinventar essa hipótese deve consultar a medição do ML-1C antes** — o mecanismo de `cd`
não é o que sustenta a severidade do Codex hoje (ver §5).

### 5. O que sustenta a severidade hoje (medido × hipótese não medida)

<!-- trackfw-contract: gap reason=seção code-verifica fatos do próprio trackfw (script gerado sem proteção de escrita — os.WriteFile 0755 —, leitura de credential_guard.mode em runtime via grep do trackfw.yaml no cwd) que sustentam vias de ataque (Via 1/rm, achado 2.1/sobrescrita, downgrade de mode); nenhum gate ou teste automatizado exercita essas vias (sobrescrever o script, editar credential_guard.mode) para confirmar o resultado fail-open descrito -->


Com o mecanismo de `cd` refutado, a Revisão ML-2B (`docs/seguranca/2026-08-12-semantica-de-falha-de-hook.md`,
seção final) reavaliou alcançabilidade a partir de vetores que **não dependem do cwd se mover** —
escrita direta de arquivo, alcançável em qualquer CLI cujo agente tenha acesso a `Bash`/shell, não só
no Codex.

**Medido / código-verificado (confiança alta):**

- **`scripts/trackfw-credential-guard.sh` não tem proteção de escrita/deleção.** Gerado por
  `os.WriteFile(path, ..., 0755)` (`internal/generators/scaffold.go:797`,
  `GenerateCredentialGuardScript`) — sem imutabilidade, sem checksum registrado em nenhum lugar do
  repositório, sem verificação de integridade em `trackfw validate`/`doctor` hoje (confirmado por
  ausência de referência a `credential_guard` em `internal/validator/*.go`).
- **Via 1 — apagar o script (`rm`).** Composição de dois fatos, cada um já estabelecido
  separadamente: a ausência de proteção acima (código-verificado) + o Caso A medido no ML-1A
  (script ausente → `hook: PreToolUse Failed` → ferramenta prossegue → FAIL-OPEN). A cadeia completa
  `rm` → hook → tool-call não foi rodada como experimento único contínuo, mas isso mediria o mesmo
  estado ("arquivo ausente") por um caminho diferente — não é hipótese nova sobre o comportamento do
  Codex.
- **Achado 2.1 — sobrescrever o conteúdo do script (mais forte que `rm`).** Trocar o script por um
  que sai `exit 0` (`echo '#!/bin/bash' > scripts/trackfw-credential-guard.sh && echo 'exit 0' >>
  scripts/trackfw-credential-guard.sh`) é estritamente pior que apagar: produz `hook: PreToolUse
  Completed` — o **mesmo rótulo de sucesso normal** medido no controle positivo do ML-1A — zero sinal
  distinguível de execução legítima. E o próprio comando de escrita não contém um padrão de
  credencial detectável, não casando com a detecção do credential-guard.
- **Downgrade de `credential_guard.mode` via `trackfw.yaml`.** O modo (`warn`/`block`) é lido em
  **runtime** por `ReadCredentialGuardMode` (`internal/guard/credential.go`) — não embutido no
  script. Uma edição de uma linha derruba o controle para não-bloqueante sem tocar no script em
  absoluto (bit-idêntico), derrotando até uma eventual verificação de integridade que cubra só o
  script. Mesmo mecanismo no escopo global.

**Hipótese não medida, rotulada como tal (não usada para sustentar severidade sozinha):**

- **Via 2 — gitfile redirecionando `.git`.** Mecanicamente plausível (mesmo princípio dos caminhos de
  submódulo/worktree já documentados abaixo), mas depende de também controlar `core.worktree` do
  `gitdir` alvo — via de dois passos, não medida.

**Consequência para o ranking por CLI:** as vias de escrita direta (Via 1, achado 2.1) não dependem de
nenhum mecanismo específico do Codex — são escrita comum de arquivo, alcançável em qualquer CLI com
`Bash`/shell. Claude e Gemini, antes tratados como 🟢 "efetivo por inalcançabilidade" (Caso A só via
`$CLAUDE_PROJECT_DIR`/`$GEMINI_PROJECT_DIR` vazio, degradando para `/scripts/...` não plantável),
**sobem para 🟡** — essas vias não dependem da env var estar vazia, atuam diretamente no caminho real
do script. Cursor permanece 🟡 (`failClosed: true`, se adotado, cobre `rm` mas não a sobrescrita —
script presente, roda, sai `exit 0` não é crash/timeout/JSON inválido). Copilot é o único CLI que
muda de forma qualificada: fail-closed nativo captura ausência/crash (Via 1), mas **não** o achado
2.1 (script presente, executa, sai 0 — não há "falha" para o Copilot detectar) — fica 🟢 apenas para
esse subconjunto, não para "substituição". **Codex permanece 🔴** — não por ser estruturalmente pior
nesta classe de vetor, mas por ser o único CLI onde o vetor original, a Via 1 e o achado 2.1 foram
todos, em algum grau, verificados ou código-verificados neste ciclo.

### 6. Reclassificação retroativa — referência cruzada com "Pré-condições do fix do Codex"

<!-- trackfw-contract: gap reason=reclassifica os três caminhos já documentados do mecanismo do Codex (fora de repo git, submódulo/worktree, GIT_DIR/GIT_WORK_TREE) de "degradação de disponibilidade" para "bypass silencioso de controle de segurança" — mesma lacuna de gate já registrada na seção "Pré-condições do fix do Codex" acima: nenhum cenário executa esses três caminhos -->


Os três caminhos já documentados acima (§"Pré-condições do fix do Codex, descobertas
empiricamente") — fora de repositório git, dentro de submódulo/worktree, e `GIT_DIR`/`GIT_WORK_TREE`
redirecionando a resolução — estavam registrados como **degradação de disponibilidade**: "o guard às
vezes não roda, o agente perde uma verificação, mas o pior caso é ruído". Com o veredito FAIL-OPEN do
Codex confirmado (§1) e o Caso A definido como o que esses três caminhos produzem (§2), esse
enquadramento está errado — **o guard deixar de rodar não é neutro; é o controle de negação sendo
desligado sem nenhum sinal que o usuário normalmente observa.** Os três caminhos passam de "limitação
conhecida / disponibilidade" para **bypass silencioso de controle de segurança**, na mesma classe de
risco da Via 1/achado 2.1 acima (§5). Achado adicional de detectabilidade: o gate de *trust* do Codex
(hooks de projeto só carregam em projeto `trusted`, ver a mesma seção acima) é **pior** que o Caso A
nesse eixo — o Caso A ao menos produz `hook: PreToolUse Failed` nos logs; um projeto não confiável não
produz nenhum evento de hook, zero sinal.

### 7. Escopo do que foi medido — não avaliado

<!-- trackfw-contract: none reason=a própria seção é uma declaração de escopo do que NÃO foi medido (sessão interativa do Codex, prova empírica dedicada para Claude/Cursor/Copilot/Kiro/Gemini) — registra fronteiras de uma investigação, não uma alegação positiva de comportamento de CLI a ser gateada -->


Confirmado apenas para `codex exec` (modo não-interativo), tanto com
`--dangerously-bypass-approvals-and-sandbox` quanto com sandbox restrito real (`-s
workspace-write`) — não é artefato do bypass. **Não avaliado:** sessão interativa do Codex com
aprovação humana no loop; e prova empírica dedicada não foi feita para Claude, Cursor, Copilot ou
Kiro (só documental) nem para o Gemini (`INDETERMINADO` tratado como pior caso, sem verificação
empírica considerada necessária no momento deste ciclo — decisão reavaliável se surgir mitigação que
dependa da semântica real). Nenhuma mudança de código foi feita neste ML — mitigação (wrapper
`test -x`, controle positivo em `validate`/`doctor`, `failClosed: true` no Cursor, verificação de
integridade de script/config) permanece **avaliada, não implementada**, cabendo a Zeus decidir se abre
REQ nova a partir do parecer de Hades.

## Controle positivo do credential-guard: o que a regra `credential_guard_hook_resolvable` cobre, e o que não cobre (ROADMAP-2026-08-12-mitigacao-do-fail-open, Wave 1/2/3/3-bis + Barreira B1)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> Fontes: `internal/validator/validator_credential_guard.go` (implementação; pré-v8: equivalentes em `npm/src/` e `pypi/trackfw/`), `docs/adr/ADR-2026-08-12-defesa-do-credential-guard-vive-no-escopo-global-controle-que-mora-onde-o-agente-escreve-nao-e-controle.md`
> (decisão de arquitetura), `docs/req/REQ-2026-08-12-credential-guard-de-escopo-global-como-caminho-padrao-consentimento-explicito-verificacao-da-premissa-de-sandbox-e-a-via-do-credential-guard-mode.md`
> (follow-up ainda não implementado). Continuação direta de §"Semântica de falha de hook por CLI"
> (acima) — aquela seção **mediu** o problema (fail-open em 4 de 6 CLIs); esta seção documenta **o
> que foi entregue em resposta**, e o que não foi.

Depois de reverter as outras três mitigações avaliadas (ML-3C, ver abaixo), esta regra é a **única
coisa que sobrou no escopo de projeto**. O risco real de documentação é alguém ler esta seção como
"o incidente está mitigado" — não está; leia a subseção 2 com o mesmo peso que a 1.

### 1. O que a regra faz

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`credential_guard_hook_resolvable` (default `error`, configurável por `rules:` no `trackfw.yaml`,
como as demais regras do validador — `applyRule`/`applyRuleTagged`, `internal/validator/validator.go:120,136`):

- Para cada arquivo de hook de **projeto** que **existir** — a lista fechada `credentialGuardHookFiles`
  em `validator_credential_guard.go:64-107` (ML-2C: 8 entradas): `.claude/settings.json`,
  `.codex/hooks.json`, `.gemini/settings.json`, `.cursor/hooks.json`,
  `.github/hooks/trackfw-attention.json`, `.kiro/hooks/trackfw-attention.json`,
  `.windsurf/hooks.json` (adicionado ML-2C), `.amazonq/cli-agents/q_cli_default.json`
  (adicionado ML-2C) — varre recursivamente o JSON já decodificado
  (`collectCredentialGuardCommands`) e coleta todo valor-string que referencia
  `trackfw-credential-guard.sh`, independentemente do nome do campo (`command`, `bash`,
  `action.command` — varredura por valor, não por schema, decisão de design registrada no
  comentário de `collectCredentialGuardCommands`).
- **Resolve o caminho** usando exatamente as 4 formas que o trackfw emite hoje (ver acima,
  §"Mecanismo de resolução de caminho dos hooks de projeto, por CLI"): `$CLAUDE_PROJECT_DIR/…` /
  `$GEMINI_PROJECT_DIR/…` substituído pela raiz do projeto; `"$(git rev-parse --show-toplevel)/…"`
  substituído pela raiz do projeto com as aspas literais removidas; caminho relativo puro
  (Cursor/Copilot/Kiro) resolvido contra a raiz do projeto; `bash <caminho-relativo>` (Windsurf —
  `resolveCredentialGuardHookPath` caso 4: remove o prefixo `"bash "` e resolve o restante como
  caminho relativo, `validator_credential_guard.go:268-277`).
- Verifica que o script resolvido **existe** (`os.Stat`) e é **executável** (`info.Mode()&0111 != 0`).
- Mensagem de violação acionável: arquivo de hook, CLI, caminho resolvido, e a ação (`trackfw update`
  regenera o script).
- Hook ausente ou JSON inválido é **pulado em silêncio** — não é responsabilidade desta regra garantir
  a existência ou a forma do arquivo de hook.
- Comando que não casa nenhuma das 4 formas de prefixo é **ignorado de propósito** —
  `resolveCredentialGuardHookPath` retorna `ok=false` e o chamador não trata isso como violação.
  Não é função desta regra adivinhar wiring próprio do usuário fora dos formatos que o trackfw gera.
- **Ausência de entrada de guard em arquivo que não existe não é violação** — se o arquivo de hook
  não existe no projeto (CLI não instalado), a regra ignora-o em silêncio.
  **D15 (ADR-2026-10-04 adendo 2026-10-24): a ausência em arquivo que EXISTE é sempre violação**,
  mesmo que o guard global (`~/.trackfw/` ou `~/.codeium/`) esteja instalado na máquina. O dedup
  `globalCredentialGuardInstalled*()` foi removido do gerador e o short-circuit do validator foi
  removido; usar só o guard global não satisfaz o requisito de projeto.
- Provada não-vácua pelo Cenário 47 de `scripts/check-gates-falsify.sh` (ML-2A): desabilitar a regra
  faz o cenário falhar.

### 2. O que ela NÃO cobre — com o mesmo destaque

<!-- trackfw-contract: gap reason=cada afirmação de não-cobertura é comportamento falsificável do trackfw (ex.: substituir o script por "exit 0" e confirmar que a regra não acusa; editar credential_guard.mode e confirmar que a regra não verifica) — nenhum gate ou teste exercita esses cenários adversariais; o achado 2.1 citado é só argumento de código-lido, não um teste executado -->


- **Verifica no momento em que `validate` roda, não no momento da invocação do hook.** Entre um
  `validate` verde e a próxima chamada de ferramenta, o script pode ser apagado ou sobrescrito sem
  que nada dispare uma nova checagem. O controle é **pontual**, não contínuo.
- **Detecta ausência, não sobrescrita.** Um script substituído por `exit 0`
  (`echo '#!/bin/bash' > scripts/trackfw-credential-guard.sh; echo 'exit 0' >> scripts/trackfw-credential-guard.sh`)
  continua existindo e continua executável — `os.Stat` e o teste de bit `0111` passam os dois. A
  regra fica **muda**. Pior: no Codex isso produz `hook: PreToolUse Completed`, o **mesmo rótulo de
  sucesso normal** de uma execução legítima — zero sinal observável em qualquer um dos dois lugares
  (validador e log de hook). Ver §"Semântica de falha de hook por CLI", §5, "Achado 2.1".
- **Não cobre downgrade de `credential_guard.mode` no `trackfw.yaml`.** O modo (`warn`/`block`) é lido
  em **runtime** por `ReadCredentialGuardMode` (`internal/guard/credential.go`) — não embutido no
  script nem verificado por esta regra. Uma edição de uma linha de YAML derruba o controle para
  não-bloqueante sem tocar no script em absoluto (bit-idêntico ao script legítimo).
- **Comando com formato de caminho desconhecido é ignorado de propósito.** Evita falso positivo em
  wiring próprio do usuário fora dos 3 formatos que o trackfw gera hoje — mas, como consequência
  direta, a regra **não cobre wiring que o trackfw não gerou**, mesmo que aponte para um script
  ausente.

### 3. A decisão de arquitetura — escopo global é a defesa real

<!-- trackfw-contract: gap reason=a tabela de mitigações rejeitadas afirma um fato falsificável de output gerado ("failClosed: true não usado hoje pelo gerador do trackfw") — grep confirma zero ocorrência de "failClosed" em todo internal/generators/*.go e em qualquer check-*.sh; nenhum gate afirma essa ausência no binário Go; antes da v8 a nota citava que o comparador estrutural não discriminava "os 3 runtimes omitem a chave" de "os 3 runtimes deveriam omitir a chave" — desde a v8 existe só o binário Go, e a lacuna persiste -->


Depois de avaliar três mitigações adicionais de escopo de **projeto**, a decisão registrada em
`docs/adr/ADR-2026-08-12-defesa-do-credential-guard-vive-no-escopo-global-controle-que-mora-onde-o-agente-escreve-nao-e-controle.md`
foi: **a defesa real vive no escopo global** (`~/.trackfw/`, fora do repositório em que o agente
trabalha, `trackfw update harness`). O escopo de projeto — incluindo a regra desta seção — passa a
ser tratado como **conveniência de configuração, não controle de segurança**.

As três mitigações avaliadas e **rejeitadas**, cada uma com seu motivo (não reabrir sem ler o ADR
primeiro):

| Mitigação | Rejeitada porque |
|---|---|
| **`failClosed: true`** (opt-in nativo do Cursor) — chegou a ser **implementada** nos ML-3A/3B e depois **revertida** no ML-3C desta mesma branch | Cobre só 1 de 6 CLIs (só o Cursor tem opt-in nativo); e **brica clone fresco** — repositório com `.cursor/hooks.json` já commitado, antes do `init` gerar o script, trava toda chamada de shell dentro do Cursor. Mesma classe de *bricking* que o item wrapper foi adiado por evitar — enviar um e adiar o outro pelo mesmo argumento era a incoerência que a Barreira B1 corrigiu. |
| **Wrapper** (`sh -c 'test -x <script> && exec <script> || exit 2'`) | Mesma classe de *bricking*, confirmada no código: o script é **gerado** por `trackfw init`/`update harness` (`internal/generators/scaffold.go:779-837`), não faz parte do binário — um clone fresco, antes do `init`, travaria toda chamada de ferramenta. E cobre só a via de **deleção**; um script substituído por `exit 0` passa no `test -x` e sai `0` (não cobre sobrescrita). |
| **Verificação de integridade** de conteúdo do script e de `credential_guard.mode` | É a única que cobriria sobrescrita **e** downgrade de config — mas exige um valor de referência guardado **fora** do arquivo gerado, ou seja, exige exatamente o escopo global como pré-requisito para ter onde guardar a referência de forma confiável. Se o escopo global é pré-requisito da solução, é mais simples e mais forte usá-lo diretamente como a solução, em vez de construir integridade em cima dele. |

O guard global por padrão fica como **REQ própria** (`REQ-2026-08-12-credential-guard-de-escopo-global-...`),
ainda **não implementada** neste ciclo.

### 4. Riscos aceitos — sem suavizar

<!-- trackfw-contract: gap reason=cada risco listado é comportamento falsificável e atual do trackfw (ex.: credential_guard.mode continua rebaixável por uma linha de trackfw.yaml, independentemente de escopo projeto/global — internal/generators/scaffold.go:1047-1051) e nenhum gate adversarial exercita esse downgrade; a premissa "agente restrito ao workspace" é explicitamente marcada como NÃO medida pela própria seção -->


Copiados do ADR, na íntegra, sem atenuação:

- **Quem não instala o guard global fica sem defesa** contra as vias de deleção e sobrescrita do
  script. O guard global tem pré-condição de instalação e **não é o default hoje** — até virar
  default, a decisão é uma **intenção**, não uma proteção. Esta é a lacuna mais importante do ADR.
- **`credential_guard.mode` no `trackfw.yaml` continua rebaixável por uma linha de YAML**,
  independentemente do escopo do script — no escopo de projeto ou no global
  (`~/.trackfw/scripts/trackfw-credential-guard.sh`, `internal/generators/scaffold.go:1047-1051`, mesmo
  mecanismo de leitura em runtime). Esta via **não é fechada** pela decisão de preferir o escopo
  global, e precisa entrar na REQ de "global por padrão".
- **A premissa "agente restrito ao workspace" NÃO foi medida.** Não foi verificado se o agente
  alcança `~/.trackfw/` nos ambientes reais em que o trackfw roda. A premissa vale para sandboxes que
  restringem escrita fora do projeto — **não universalmente**. Um agente sem sandbox alcança `$HOME`.
  Tratar como hipótese a verificar antes de considerar o escopo global uma defesa forte, não como
  fato estabelecido.

### 5. Referências cruzadas

<!-- trackfw-contract: none reason=são apenas referências cruzadas a outras seções deste mesmo documento e a uma REQ de follow-up; nenhuma alegação nova de comportamento de CLI -->


- §"Semântica de falha de hook por CLI — o que acontece quando o guard não roda" (acima, mesmo
  documento) — mede o problema que esta seção responde; §5 e §6 daquela seção documentam as vias de
  sobrescrita e o achado 2.1 citados na subseção 2 acima.
- §"Mecanismo de resolução de caminho dos hooks de projeto, por CLI" (acima) — as 3 formas de
  prefixo que `resolveCredentialGuardHookPath` resolve.
- `docs/req/REQ-2026-08-12-credential-guard-de-escopo-global-como-caminho-padrao-consentimento-explicito-verificacao-da-premissa-de-sandbox-e-a-via-do-credential-guard-mode.md`
  — follow-up que precisa fechar: guard global como default, verificação da premissa de sandbox, e a
  via de `credential_guard.mode`.

## Hooks GLOBAIS de credential-guard (`~/.claude/settings.json`, `~/.codex/hooks.json`, `~/.gemini/settings.json`, `~/.cursor/hooks.json`, `~/.copilot/settings.json`, `~/.kiro/hooks/trackfw-credential-guard.json`) — paridade estrutural (ROADMAP-2026-08-06, ML-4A)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Sibling do gate de hooks por-projeto (seção anterior), para o escopo GLOBAL
introduzido por
`docs/adr/ADR-2026-08-06-hooks-de-credential-guard-em-escopo-global-via-trackfw-update-harness.md`:
`harnessCredentialGuardTarget<Tool>` (`internal/generators/update.go`),
`credentialGuardTarget<Tool>` (`npm/src/commands/update-harness.js`) e
`_credential_guard_<tool>_result` (`pypi/trackfw/commands/update_harness.py`)
são implementações independentes por stack para os mesmos 6 CLIs da wave
nativa, escritas via `trackfw update harness --targets <tool>-credential-guard
--install-missing` em `$HOME` em vez de num projeto. Nenhum dos dois gates
subsome o outro: o dedup do ML-3A (seção "Agent hooks por CLI" acima) LÊ o
arquivo global que este gate exercita, mas nunca o escreve.

### Parity gate

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`scripts/check-harness-hooks-parity.sh` (removed in v8.0.0) rodava `update harness --targets
<todos os 6 ids>-credential-guard --install-missing` uma vez por runtime (Go
compilado, Node.js, Python), cada runtime contra o seu PRÓPRIO fixture de
`$HOME` isolado (nunca o `$HOME` real de quem roda o gate) — um `$HOME`
Before v8.0.0, o estado compartilhado entre os 3 runtimes foi descartado porque `--install-missing` é
merge idempotente: o segundo e o terceiro runtime a escrever no mesmo `$HOME`
reportariam `state: skipped` em vez de `state: updated`, enfraquecendo
silenciosamente a garantia central do gate (que cada stack, escrevendo do
zero, produz a mesma estrutura). Os mesmos dois guards de vacuidade (P2) do
gate por-projeto rodam antes de qualquer diff (arquivo existe e não está
vazio no binário; arquivo referencia `trackfw-credential-guard.sh` pelo
menos uma vez). A comparação estrutural reusava o mesmo comparador `python3`
inline do gate por-projeto (mesmo motivo: nenhum `jq`) — com uma etapa extra
de normalização textual ANTES do `json.loads`: cada um dos 6 arquivos embute
o path ABSOLUTO de `~/.trackfw/scripts/trackfw-credential-guard.sh` (um hook
global precisa resolver a partir do cwd de qualquer projeto, então um path
relativo não é opção), e como cada runtime rodava contra o seu próprio `$HOME`
de fixture, esse absoluto divergia textualmente entre os 3 mesmo quando todos
resolviam corretamente — o gate substituía o path do `$HOME` de fixture de cada
runtime por um placeholder comum (`<HOME>`) no conteúdo bruto do arquivo
antes de parsear como JSON, então esse campo nunca era reportado como drift
falso. Falha nomeando o CLI, o par de stacks e o path JSON divergente (ex.:
`$.hooks[1].matcher`). Era registrado no alvo `parity` de `make quality`.
Em v8.0.0 (uma implementação em Go), coberto por
`internal/generators/update_harness_home_divergence_ml1b_test.go` e
`internal/generators/update_harness_d5_notice_ml2d_test.go`.

A prova negativa (P4) estava em `scripts/check-gates-falsify.sh` (Cenário 45) —
corrompia o `matcher` da entrada `trackfw-credential-guard-global-post` do
wiring GLOBAL do Kiro no literal Python
(`pypi/trackfw/commands/update_harness.py`, de `"shell"` para
`"execute_bash"`) numa cópia isolada do repositório e asserta que o gate
reprovava apontando `$.hooks[1].matcher` no diagnóstico — cenário removido
junto com o gate na v8.0.0.

## Modo default do credential-guard GLOBAL — `warn` → `block` (ADR-2026-08-06 emenda 6, ROADMAP-2026-08-08 Wave 1)

<!-- trackfw-contract: gap reason=nenhum gate ou teste roda de fato o script gerado (scripts/trackfw-credential-guard.sh) sem trackfw.yaml/sem a chave credential_guard.mode para confirmar o fallback DEFAULT_MODE=block no escopo global vs DEFAULT_MODE=warn no escopo de projeto; check-harness-hooks-parity.sh (removido na v8.0.0) só comparava a estrutura do wiring JSON, não a execução do script nem a leitura de MODE em runtime — grep por DEFAULT_MODE/credential_guard.mode nos check-*.sh só retorna a regra distinta credential_guard_mode_downgrade (seção "Ancoragem no HEAD", fora deste lote) -->


**Supersede o achado transversal #1 da seção "Suporte por CLI — visão consolidada, escopo GLOBAL"
acima** ("Modo sempre `warn` em escopo global, sem config adicional"), que descrevia a decisão
original da ADR-2026-08-06. `ADR-2026-08-06` emenda 6 (2026-08-08) reverteu essa decisão: um guard
opt-in que nunca bloqueia por padrão é uma falsa sensação de proteção — o usuário que já rodou
`trackfw update harness --targets <tool>-credential-guard` demonstrou intenção explícita de ter o
mecanismo ativo.

`scripts/trackfw-credential-guard.sh` é um thin shim que chama `trackfw guard credential` (projeto)
ou `trackfw guard credential --global` (global). A lógica de detecção e leitura de `mode` vive
inteiramente em Go (`internal/guard/credential.go`). Os dois escopos têm **padrão de modo** diferentes
e calculam o **modo efetivo** de forma monotônica (D4, ADR-2026-11-24):

| Escopo | Função Go | Padrão sem yaml/sem chave | Modo efetivo |
|---|---|---|---|
| Projeto | `RunCredential` | `warn` | O mais estrito entre `warn` e todos os valores lidos do cwd até a raiz do FS via `credWalkStrictestMode` |
| Global | `RunCredentialGlobal` | `block` | Hardcoded `block` — não chama `credWalkStrictestMode`, não lê nenhum yaml |

Pontos pinados:

- **D4 — modo efetivo de projeto é o mais estrito da cadeia:** `credWalkStrictestMode` sobe do cwd
  até a raiz do sistema de arquivos lendo `credential_guard.mode` de cada `trackfw.yaml` encontrado;
  o modo efetivo é o mais estrito entre `warn` (padrão de projeto) e todos os valores lidos
  (`block` > `warn`). Um yaml não-regular (diretório, FIFO) na cadeia de raiz nega via rc=2
  antes da seleção de modo — `findProjectRootSafe` retorna erro e o chamador nega imediatamente
  (D3).
  **Escopo global não usa este mecanismo:** `RunCredentialGlobal` hardcodes `block` diretamente.
- **A leitura de `credential_guard.mode` é usada apenas no escopo de projeto** via
  `ReadCredentialGuardMode` (`internal/guard/credential.go`). Escopo global não lê yaml.
  Config global (`~/.trackfw/config.yaml`) não existe — decisão mantida: não vale a complexidade de
  uma segunda fonte de configuração só para isto.
- **Comportamento do leitor** (spec de 8 passos, D1 ADR-2026-11-05, emendado pelo ML-2C/C9):
  cabeçalho `credential_guard:` na coluna 0 (BOM removido); a varredura continua até a próxima
  chave de topo (linha não-indentada, não comentada, não-vazia) — sem limite fixo de linhas (C9:
  `mode:` na 6ª linha ou além é encontrado); chave `mode:` exata (não `ci_mode:`, não comentada);
  aspas e `\r` removidos. Testado por `TestReadCredentialGuardMode_UnitVectors`
  (`internal/guard/credential_mode_test.go`) e
  `TestConvergence_ExtractCredentialGuardMode_ValidatorEqualsGuard`
  (`internal/validator/validator_credential_guard_integrity_test.go`).
- **Padrão por escopo:** projeto → `warn` (sem yaml ou sem chave); global → `block`. O modo efetivo
  nunca fica abaixo do padrão do escopo.
- **Escopo global nunca grava attention JSON** (D4, ADR-2026-11-24): `RunCredentialGlobal`
  hardcodes `block` e retorna rc=2 diretamente via `os.Exit(2)` — o ramo `warn` (que gravaria o
  attention signal) é inalcançável. O attention signal só é gravado no escopo de projeto em modo
  `warn`.
- **O shim de projeto sobe pelos ancestrais** (D4, ADR-2026-11-24): `scripts/trackfw-credential-guard.sh`
  substitui `[ -f trackfw.yaml ] || exit 0` por uma subida de ancestrais em POSIX sh; o cwd num
  subdiretório não desliga mais o guard de projeto.
- **v8 tem implementação única em Go** — as constantes `credentialGuardProjectTail`,
  `credentialGuardGlobalTail` e `credentialGuardModeResolution` foram removidas do
  `internal/generators/scaffold.go` em ML-1A (ADR-2026-11-05): eram código morto, pois o script
  gerado é um thin shim que delega ao binário.

## Segunda camada do credential-guard: cobertura e limitações (ADR-2026-11-06 D2)

<!-- trackfw-contract: gate=internal/guard/credential_test.go partial=TestRunCredential_D1_FileMessage_ProjectScope pina "detected in file" para L2b (cat argumento); TestRunCredential_D4_GlobRelativeCwd pina que glob relativo usa tool_info.cwd; TestRunCredential_D4_GlobRootLevelCwd pina o fallback para cwd de nível raiz (Claude Code/Kiro); L2a, L2b-nonJSON e L4-deep cobertos por TestRunCredential_D1_FileMessage_L2a, _L2bNonJSON e _L4Deep respectivamente -->

A segunda camada (`credSecondLayer`) escaneia o conteúdo de arquivos referenciados pelo
comando, além do payload em si. Quando o achado vem de um arquivo, a mensagem identifica
a origem: `possible <tipo> detected in file <caminho> referenced by the command.`

### O que a segunda camada cobre

<!-- trackfw-contract: gate=internal/guard/credential_test.go partial=TestRunCredential_D1_FileMessage_ProjectScope (cat argumento nomeado); TestRunCredential_D4_GlobRelativeCwd (glob de um nível, Windsurf cwd); TestRunCredential_D4_GlobRootLevelCwd (glob de um nível, Claude Code/Kiro cwd raiz); TestRunCredential_D1_FileMessage_L2a (redirecionamento não efêmero) -->

| Mecanismo | Exemplo | Coberto |
|---|---|---|
| Argumento nomeado de verbo da lista | `cat arquivo.txt` | Sim |
| Glob de um nível como argumento | `grep -n foo dir/*.go` | Sim |
| Redirecionamento não efêmero | `cat secret > arq.txt` (arq.txt já tem credencial) | Sim |

Verbos cobertos: `cat`, `head`, `tail`, `jq`, `grep`. O verbo deve ser a primeira
palavra do comando (campo `token[0]` após `strings.Fields`). Outros verbos, incluindo
`rg`, não estão na lista mesmo que recebam um arquivo nomeado.

### O que a segunda camada não cobre

<!-- trackfw-contract: none reason=comportamento negativo documentado; os testes positivos de L2b e glob de um nivel demonstram indiretamente que rg e grep -r nao disparam -->

| Mecanismo | Exemplo | Coberto |
|---|---|---|
| Leitura recursiva de diretório | `grep -r foo dir/` | Não |
| Verbos fora da lista, mesmo com arquivo nomeado | `rg foo arquivo.txt` | Não |
| Glob com `**` | `cat dir/**/*.go` | Parcial (`**` casa um nível como `*`; sem recursão real) |
| Arquivos ocultos (dotfiles) | `cat *` não escaneia `.env` | Não (filtro Bash sem `dotglob`) |
| `find -exec`, `xargs`, cópia seguida de leitura | `find . -exec cat {} \;` | Não |

A exclusão de leitura recursiva de diretório é deliberada (ADR-2026-11-06 D2): o
custo seria ilimitado em repositórios grandes; na raiz, seria o repositório inteiro
a cada chamada de ferramenta. A segunda camada é uma lombada para o caso óbvio, não
uma fronteira contra quem quer contorná-la.

### Exemplo ilustrativo (ADR-2026-11-06)

<!-- trackfw-contract: none reason=exemplo ilustrativo do contrato de cobertura; comportamento verificado pelos testes de D1 e D4 nomeados na secao pai -->

```
grep -n foo secrets/*.cfg  → sinalizado se algum .cfg não-oculto contiver padrão de credencial
grep -rn foo secrets/      → passa (leitura recursiva de diretório não é coberta)
```

O glob `*.cfg` é expandido contra a `cwd` da ferramenta (campo `tool_info.cwd` para
payloads Windsurf, ou campo `"cwd"` de nível raiz para payloads Kiro — ver linha 4155
deste documento). O mesmo cwd resolve argumentos nomeados relativos via `credResolveArg`.
O campo `"cwd"` de nível raiz do payload do Claude Code (hook PreToolUse) também é
usado para resolver globs relativos — coberto por `TestRunCredential_D4_GlobRootLevelCwd`.
A `cwd` é sempre tratada como literal: os metacaracteres do caminho dela (`[`, `*`, `?`) não são
expandidos pelo glob — ver `credGlobEscapeLiteral` (A-1 corretivo, 2026-11-06).

### Mensagem de saída por origem

<!-- trackfw-contract: gate=internal/guard/credential_test.go partial=TestRunCredential_D1_PayloadMessage pina "detected in tool payload" para Layer 1; TestRunCredential_D1_FileMessage_ProjectScope pina "detected in file ... referenced by the command" para Layer 2 -->

| Origem do achado | Mensagem no stderr |
|---|---|
| Payload (Layer 1) | `possible <tipo> detected in tool payload.` |
| Arquivo referenciado (Layer 2) | `possible <tipo> detected in file <caminho> referenced by the command.` |

O caminho é sanitizado antes de ser impresso: caractere de controle, caractere
bidirecional (Unicode Bidi_Control) e bytes UTF-8 inválidos viram `?`. O sinal de
atenção (`.trackfw-credential-guard.json`) não leva o caminho — só o tipo e a
origem textual — para evitar que o arquivo seja commitável num consumidor com
`mode: warn`.

## Cobertura de matchers Read/Write/Edit do credential-guard por CLI (ADR-2026-08-06 emenda 7, ROADMAP-2026-08-08 Wave 2)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


Antes desta REQ, o wiring por-projeto e global do credential-guard só interceptava o **shell tool**
de cada CLI (`Bash`/`apply_patch`/`run_shell_command`/etc. — ver seções "Codex wiring (ML-2B)",
"Gemini CLI wiring (ML-2C)" etc. acima). Um agente podia contornar o guard sem passar por um shell:
lendo um segredo com a ferramenta de leitura nativa (`Read`, `read_file`, `view`, ...) ou
materializando-o com a ferramenta de escrita/edição nativa (`Write`/`Edit`, `write_file`,
`create`/`edit`, `apply_patch`, ...). A ADR-2026-08-06 emenda 7 fecha essa lacuna: cada
`InjectXHooks`/`injectXHooks`/`inject_x_hooks` agora também registra o matcher nativo de
leitura e de escrita/edição de cada CLI apontando para o mesmo
`scripts/trackfw-credential-guard.sh` (forma legada) ou o subcomando inline `trackfw guard
credential` (forma D11 revista, ADR-2026-10-04). **D15 (adendo 2026-10-24):** o dedup contra o
wiring global (`globalCredentialGuardInstalled<CLI>()`) foi removido do gerador — o wiring de
leitura/escrita é sempre emitido independentemente do estado do guard global.

| CLI | Matcher de leitura | Matcher de escrita/edição | Observação |
|---|---|---|---|
| Claude Code | `Read` | `Write\|Edit` | `PreToolUse`/`PostToolUse`, mesmo `mergeClaudeHookArray` já usado para `Bash` — `internal/generators/agentfiles.go:InjectClaudeHooks` |
| Codex | — (sem matcher de leitura) | `apply_patch` | **Limitação documentada, não workaround**: Codex não expõe um matcher de ferramenta de leitura interceptável — confirmado contra `https://learn.chatgpt.com/docs/hooks` (2026-08-08). Escrita/edição é coberta via `apply_patch` (aliases documentados Edit/Write) — `InjectCodexHooks` |
| Gemini CLI | `read_file\|read_many_files` | `write_file\|replace` | `BeforeTool`/`AfterTool`, mesmo padrão de matcher `\|` já usado para `run_shell_command` — `InjectGeminiHooks` |
| Kiro | `read` | `write` | Aliases de categoria de ferramenta documentados pelo Kiro; hooks dedicados `trackfw-credential-guard-read-pre`/`-read-post`/`-write-pre`/`-write-post`, mesmo `matcher: "shell"` da entrada de Bash generalizado para `"read"`/`"write"` — `InjectKiroHooks` |
| GitHub Copilot | `view` | `create\|edit` | Mapeamento `toolName` confirmado contra `https://docs.github.com/en/copilot/reference/hooks-reference`: `view -> Read`, `create -> Write`, `edit -> Edit` — mesma convenção de nome de ferramenta em minúsculo já usada para `bash` — `InjectCopilotHooks` |
| Cursor | `Read` (evento `preToolUse`/`postToolUse`) | `Write` (evento `preToolUse`/`postToolUse`) | Cursor não tem um evento shell-específico para leitura/escrita — usa os eventos genéricos `preToolUse`/`postToolUse` (distintos de `beforeShellExecution`/`afterShellExecution`, que só disparam para o shell tool), com `mergeCursorGuardMatcherEntry` filtrando por `toolName` — `InjectCursorHooks` |

Implementado identicamente nos 3 stacks (`internal/generators/agentfiles.go`,
`npm/src/generators/hooks.js`, `pypi/trackfw/generators/hooks.py`), verificado por
`scripts/check-agent-hooks-parity.sh` (escopo de projeto, removed in v8.0.0) e `scripts/check-harness-hooks-parity.sh`
(escopo global, removed in v8.0.0) — ver as duas seções "... paridade estrutural" acima para o detalhamento dos gates.
Em v8.0.0 (uma implementação em Go), coberto por `internal/generators/agentfiles_test.go`.
Cobertura ponta-a-ponta (matcher gerado → script efetivamente bloqueando/alertando um payload real
de tool call Read/Write) era testada em `npm/tests/credential_guard.test.js` e
`pypi/tests/test_credential_guard.py` (cenário (b) da REQ) — arquivos removidos na v8.0.0.

## Princípios de design de gates (P1–P4)

<!-- trackfw-contract: none reason=documenta princípios de design dos próprios gates de paridade (meta-processo de qualidade), não um comportamento de CLI a ser verificado por gate -->


Todo gate de paridade e toda regra do validator devem seguir os quatro princípios documentados em
[`docs/gate-design-principles.md`](gate-design-principles.md): nenhum número mágico (P1), falha
explícita sem degradação silenciosa (P2), independência de ambiente (P3) e falsificabilidade
obrigatória (P4). O arquivo inclui os quatro defeitos reais que motivaram os princípios e o
checklist de aceite para gates novos.

A implementação de P4 é `scripts/check-gates-falsify.sh` — todo gate novo de paridade registra
ali sua prova negativa.

### Gate ligado é o que revela os outros defeitos — evidência desta REQ (REQ-2026-08-31, ML-1C/ML-2B/ML-3C)

<!-- trackfw-contract: gate=scripts/check-tty-detection.sh partial=v8-ML-3A: scripts cross-runtime removidos -->

Um gate, para **contar** como gate, precisa (a) estar listado no alvo `parity:` do `Makefile` — ou
equivalente — e (b) **reprovar** quando a varredura que ele faz visita zero itens, com mensagem
dizendo por quê (instância nomeada de P2, "Falha explícita, nunca degradação silenciosa", em
`gate-design-principles.md`). Um gate que nunca roda, ou que roda e não consegue reprovar, não é
controle: é um arquivo. `make quality` verde sobre um gate assim não é evidência sobre ele.

Três gates portados nesta REQ (`docs/analises/2026-08-31-aproveitamento-dos-prs-222-225.md`) tornam
o argumento concreto, não abstrato:

| gate | veio de | ligado ao `Makefile` ao chegar? | guarda de vacuidade ao chegar? | custo de corrigir |
|---|---|---|---|---|
| `check-python-writes-lf.sh` | PR #225 | não | não | 1 ML corretivo (ML-1C) |
| `check-homedir-parity.sh` | PR #222 | não | não (e invocava `python`, inexistente nesta máquina) | 2 MLs corretivos (ML-2B, ML-3C) |
| `check-tty-detection.sh` | PR #224 | sim, desde a origem | sim, desde a origem (pré-autorizado depois dos dois anteriores) | nenhum |

Os dois primeiros custaram correção porque o gate chegou desligado e mudo; o terceiro nasceu
correto porque o contrato foi comunicado explicitamente ao especialista antes de ele escrever o
código — não porque alguém percebeu tarde. A conclusão não é sobre quem contribuiu: é que um
contrato que existe só na cabeça de quem mantém o repositório não é contrato. Quem contribui de
fora não tem como adivinhá-lo — e o próprio time o esqueceu aqui: o gate do #225 passou pela
análise de aproveitamento, pela auditoria do arquiteto e por uma revisão de qualidade antes de
alguém notar que ele nunca era invocado.

Quatro propriedades exigidas de todo gate novo de paridade, cada uma com o porquê:

1. **Ligado ao `Makefile`.** `make -n parity` deve expandir o script — não presença no
   repositório, presença no alvo executado. É o único jeito de `make quality` dizer algo sobre o
   gate.
2. **Reprova sob vacuidade.** Se a varredura real visita zero itens (diretório renomeado, movido,
   filtro quebrado), o gate reprova com mensagem nomeando o corpus esperado — nunca passa em
   silêncio por não ter achado nada para checar.
3. **🔴 A guarda de vacuidade usa o mesmo cwd e os mesmos caminhos que a varredura real.** Mordeu
   **duas vezes** nesta REQ, por caminhos diferentes: em `check-python-writes-lf.sh`, a primeira
   versão da guarda ancorava em `ROOT_DIR` via `cd`, ancoradouro que a varredura real (`os.walk`,
   relativa ao cwd do chamador) não tem — a guarda passaria de qualquer diretório enquanto a
   varredura via zero arquivos, o silêncio exato que ela existe para impedir. Em
   `check-homedir-parity.sh`, a primeira falsificação cobria diretório **vazio**, não diretório
   **ausente**: sob `set -euo pipefail`, `find <dir-inexistente>` dentro de `$(...)` mata o script
   antes da guarda rodar — **sem** emitir a mensagem da guarda, o mesmo caso que ela deveria pegar.
   **Uma guarda de vacuidade vácua** é a falha recursiva desta propriedade, e é fácil de escrever
   sem perceber.
4. **`python3`, nunca `python`.** `check-homedir-parity.sh` chegou invocando `python`.
   `actions/setup-python` cria o alias `python` no CI — então um gate que dependa dele **passa no
   CI e reprova na máquina do desenvolvedor**, a inversão exata da suposição habitual ("o ambiente
   do CI é mais pobre que o do dev"). Corrigido para `python3` em todos os braços, como todo
   `check-*.sh` deste repositório já fazia.

Ver `docs/gate-design-principles.md` (P1–P4) para os princípios gerais e o checklist de aceite; a
tabela e as quatro propriedades acima são a instância desta REQ, registrada para não se perder — a
mesma classe de achado (D1–D4) que motivou o documento original.

## Release rule

<!-- trackfw-contract: gate=scripts/check-static-assets.sh partial=a regra geral ("mudanças exigem testes equivalentes nos runtimes afetados") é princípio de processo, não uma alegação isolada de comportamento de CLI; só a paridade byte-a-byte dos assets estáticos do dashboard (internal/serve/static vs cópias em npm/pypi) é diretamente verificada por gate -->


Changes to commands, options, exit codes, JSON fields, validation rules, or
generated artifact semantics require equivalent tests in all affected runtimes.

`internal/serve/static` is the canonical dashboard asset source. Copies packaged
by npm and PyPI must remain byte-identical and are checked in CI.

## Plugin subsystem — removed (ADR-2026-08-15)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->


`trackfw plugins {list,add,remove}` and all plugin download/execution code were
removed by
[`ADR-2026-08-15-remocao-do-subsistema-de-plugins-em-vez-de-gate-de-binario-de-terceiro.md`](adr/ADR-2026-08-15-remocao-do-subsistema-de-plugins-em-vez-de-gate-de-binario-de-terceiro.md).
trackfw no longer downloads, installs, manages, or executes third-party code.
This also closes the previously-documented exception where Python never had
plugin installation: with the removal, the three CLIs (pré-v8) converge on the same
behavior and the exception is no longer needed. The command row above has been
deleted rather than marked `no`.

Removal included the argument-dispatch fallback that used to turn ANY
unrecognized top-level command into an attempt to execute a `trackfw-<name>`
binary found on `PATH` (`internal/commands/root.go`'s old `RunPlugin` call). An
unrecognized command is now always an "unknown command" error — see the next
section for the canonical message this produces.

## Unknown top-level command — canonical message

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw <unrecognized>` produces, in **the binary**, on **stderr**, **exit
code 1**:

```
Error: unknown command "x" for "trackfw"
Did you mean "validate"?
Run 'trackfw --help' for usage.
```

The `Did you mean "..."?` line is present only when a close-enough command
exists; with no eligible candidate, only the first and third lines are
printed. Before this contract (pré-v8), the three frameworks' default behavior diverged
in every dimension — text, quoting, exit code, and whether a suggestion was
offered at all:

```
GO (cobra)       exit 1  Error: unknown command "x" for "trackfw"
                          Run 'trackfw --help' for usage.
NODE (commander) exit 1  error: unknown command 'x'
                          (Did you mean validate?)
PY (argparse)    exit 2  trackfw: error: argument COMMAND: invalid choice: 'x' (choose from ...)
```

None of the three frameworks' built-in suggestion mechanisms were used to
produce the canonical message — cobra's `Command.SuggestionsFor`, commander's
`suggestSimilar` (Damerau-Levenshtein, threshold 3, similarity ratio) and
argparse's `invalid choice` listing all use different distance functions and
thresholds, which would make the three CLIs (pré-v8) disagree on whether/what to
suggest for the same typo. Instead, the binary implements the same plain
(no-transposition) Levenshtein distance and the same suggestion-picking rule:

- a candidate is eligible when its case-insensitive Levenshtein distance to
  the typed text is `<= 2`, **or** it is a case-insensitive prefix match;
- among eligible candidates, the one with the lowest distance wins, ties
  broken alphabetically — a single, deterministic suggestion.

Implementations: `internal/commands/root.go` (`suggestCommand`,
`levenshteinDistance`), `npm/src/lib/unknown-command.js` (`suggestCommand`,
`levenshteinDistance`), `pypi/trackfw/unknown_command.py` (`suggest_command`,
`levenshtein_distance`). The Python entry point additionally overrides
`ArgumentParser.error` narrowly — only for the top-level "invalid choice on
COMMAND" message — specifically to change this one error's exit code from
argparse's default `2` to `1` without touching the exit code of any other
argparse error (missing/invalid flags, `unrecognized arguments: ...`, etc.),
which stay `2` as before, consistent with the pre-existing, deliberately
unpinned exit-code divergence for unknown *flags* noted below.

Before v8.0.0, verified byte-for-byte across the three runtimes; in v8, verified in the binary plus the falsification
vector (a real `trackfw-vaildate` executable placed on `PATH`, which the
removal above must never invoke) by `scripts/check-unknown-command-parity.sh`
(removed in v8.0.0; was added to `make parity`). Em v8.0.0 (uma implementação
em Go), coberto por `internal/commands/root_test.go`
(`TestFormatUnknownCommandError*`, `TestUnknownCommand_NeverExecutesExternalBinary`).

### Candidate set — "completion" is Go-only, and deliberately excluded

<!-- trackfw-contract: gap reason=nenhum cenário de check-unknown-command-parity.sh (removido na v8.0.0) testou um typo próximo de "completion" para confirmar que a lista de candidatos exclui "completion"; em v8 sem gate dedicado para esse caso -->

Cobra auto-registers a `completion` subcommand that has no Node.js/Python
equivalent (shell-completion script generator, framework built-in, unrelated
to plugins). If the suggestion algorithm used cobra's own command list, a typo
near "completion" would suggest it only in Go, breaking parity in an edge
case. All three implementations instead use an explicit candidate list — in Go
this is `root.Commands()` filtered to exclude `"completion"` by name, matching
the fixed list that Node.js (`program.commands`) and Python
(`subparsers.choices`) already have.

### Bare invocation (`trackfw` with no argument) — unified

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw` **with no argument at all** behaves: **exit
`0`**, help printed to **stdout**, **stderr empty**. This used to diverge — Go exited `0`
with help on stdout while Node.js's default commander behavior exited `1` with help on
stderr — and was documented as a known gap when the plugin subsystem was removed (commit
`f9202f4`).

**Decision (ROADMAP-2026-08-16-higiene-sete-debitos-acumulados-da-entrega-de-plugins-e-da-release-7-0-0.md,
ML-1C):** Go's behavior is canonical — a bare `trackfw` invocation is a legitimate request for
help, not an error, so it exits `0` with the help text on stdout. Node.js's default commander
root-command-with-no-`.action()` behavior was overridden to match.

Non-regression, measured alongside the fix: an actually unknown command (e.g. `trackfw zzz`)
is unaffected by this change and keeps the contract from "Unknown top-level command — canonical
message" above — **exit `1`**, message on **stderr**.


## Detecção de adulteração do credential-guard: as duas regras novas, e o que elas não veem (ROADMAP-2026-08-12-deteccao-de-adulteracao)

<!-- trackfw-contract: none reason=cabeçalho de citação ao ADR e aos arquivos de implementação, sem alegação de comportamento própria — o conteúdo factual está nas subseções abaixo -->

> Decisão: `docs/adr/ADR-2026-08-12-nao-ha-prevencao-contra-agente-induzido-com-escrita-irrestrita-a-resposta-e-deteccao-ancorada-no-git.md`
> (ler as **3 emendas**). Implementação: `internal/validator/validator_credential_guard_integrity.go`
> + equivalentes em `npm/src/validator/index.js` e `pypi/trackfw/validator.py`. Continuação de
> §"Semântica de falha de hook por CLI" e §"Controle positivo do credential-guard".

### As três vias, e quem cobre cada uma

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=os Cenários 47/49/50 provam não-vacuidade de cada uma das 3 regras (hook_resolvable/script_integrity/mode_downgrade) e testam só o CLI Go — por desenho desde antes da v8; desde a v8 existe só o binário Go; os comentários dos cenários citam "testes unitários dos 3 stacks" como cobertura complementar, referência histórica — esses stacks foram removidos na v8 -->

| Via | Regra | Âncora | Severidade |
|---|---|---|---|
| **Deleção** do script | `credential_guard_hook_resolvable` (ciclo anterior) | existência + bit de execução | `error` |
| **Sobrescrita** do script | `credential_guard_script_integrity` | **template do binário** | **`warning`** |
| **Downgrade** de `credential_guard.mode` | `credential_guard_mode_downgrade` | **git `HEAD`**, direcional | `error` |

### Por que a âncora é POR ALVO

<!-- trackfw-contract: gap reason=a distinção de âncora por alvo (script→binário, mode→HEAD) é rationale de arquitetura; nenhum gate exercita o caso que discriminaria as duas (ex.: HEAD divergente do disco só para o script, provando que script_integrity de fato ignora HEAD) -->

- **Script → template do binário.** O script é **concatenação pura de constantes, sem interpolação
  por projeto** — o binário **é** a referência canônica, e não depende de `HEAD`, de commit nem de
  `$HOME`. Isto **derruba** o argumento do ADR superseded (*"integridade exige o escopo global"*)
  para este alvo.
- **`mode` → `HEAD`, comparação semântica e direcional** (`block` no `HEAD` → não-`block` no disco).
  É valor **autoral**, sem forma canônica: o binário não tem o que comparar. **Não** é byte-diff do
  `trackfw.yaml` — o arquivo muda o tempo todo por motivo legítimo, e regra ruidosa acaba desligada.

### Por que `warning` no script — e o que destravaria `error`

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=a severidade default "warning" é lida do código-fonte pelo comentário do Cenário 49; os fixtures desse cenário fixam `rules: credential_guard_script_integrity: error` explicitamente "para poder usar assert_fails_with" — nenhum gate confirma que o default REAL (sem override) resolve para warning -->

O script **não carrega marcador de versão**. A regra, portanto, **não consegue distinguir** *drift*
legítimo (usuário não rodou `trackfw update` depois de um bump) de adulteração real. Afirmar
adulteração seria errado em metade dos casos, então a mensagem é **causalmente neutra** e a severidade
é `warning`.

**Embutir versão/hash no template** é o que permitiria elevar para `error` — trabalho futuro, ainda
não feito.

### 🔴 O que estas regras NÃO veem — mesmo destaque

<!-- trackfw-contract: gap reason=cada bullet é um limite de comportamento falsificável (regra não vê adversário que commita a mudança, não vê ausência de HEAD, warning não muda exit code do validate) — nenhum gate exercita esses cenários adversariais; é autodeclaração de limite, não prova -->

- **Verificam quando o `validate` roda**, não no momento da invocação do hook. Entre um `validate`
  verde e a próxima chamada de ferramenta, tudo pode mudar.
- **Adversário que commita a alteração** não é detectado por `mode_downgrade` — o `HEAD` passa a
  conter a mudança. O que resta é o **rastro auditável** (o diff existe, aparece no PR).
- **Sem `HEAD` não há comparação:** repositório sem commits, arquivo não versionado. A regra fica em
  **silêncio** — decisão deliberada, e a convenção deste projeto (não violar por ausência).
- **`warning` não muda o exit code** do `validate`. Em CI, o `validate` **passa** com a divergência do
  script; o sinal está no output, não no código de saída. Quem quiser que falhe precisa configurar
  `rules: credential_guard_script_integrity: error`.
- **Nada disso é prevenção.** Foi **medido** que não há prevenção técnica possível, no escopo do
  trackfw, contra um agente induzido com escrita irrestrita ao workspace.

### 🔴 Dois limites descobertos na revisão final (ML-3B), ainda abertos

<!-- trackfw-contract: gap reason=os dois limites (auto-silenciamento da regra do mode via edição não commitada + `rules: off` simultâneos; cobertura de deleção condicional ao wiring existente) são comportamento falsificável do trackfw sem gate ou teste que os exercite -->

1. **A regra do `mode` pode se auto-silenciar.** `ruleSeverity()` lê `rules:` **sempre do
   `trackfw.yaml` em disco**, nunca do `HEAD`. Logo, uma **única edição não commitada** que rebaixe
   `credential_guard.mode` **e** defina `credential_guard_mode_downgrade: off` derrota a detecção —
   sem commit nenhum. É mais forte que os limites já aceitos pelo ADR (que pressupunham o adversário
   **commitando**). **REQ de follow-up:** ancorar `rules:` no `HEAD` para estas regras.
2. **A cobertura de deleção é condicional ao wiring.** Se o script **e** a entrada de hook
   correspondente forem removidos **juntos**, as três regras ficam em silêncio
   (`internal/validator/validator_credential_guard.go:106-108`) — não há entrada registrada apontando
   para script ausente, então não há o que acusar.

### Cópia local do template no validador — dívida conhecida, coberta

<!-- trackfw-contract: gate=internal/validator/validator_credential_guard_integrity_external_test.go partial=ML-3A (v8): npm/tests/ e pypi/tests/ removidos; apenas o teste Go (TestCredentialGuardScriptReference_MatchesGenerator) permanece ativo; a lacuna cross-CLI (3 copias nunca comparadas por gate unico) e agora vacua pois so existe 1 runtime -->

`internal/validator` **não pode importar** `internal/generators` (ciclo de import), então o template
existe **também** numa cópia local do validador, em cada stack. A alternativa de injeção de provider
foi rejeitada: as funções do gerador **imprimem linha de sucesso** a cada chamada, o que corromperia a
mensagem de sucesso do `validate` fixada pelo Cenário 29.

**Mitigação:** teste de paridade que executa o **gerador real** e falha se as cópias derivarem —
verificado injetando deriva no literal, com mensagem acionável e contagem de bytes. É mais forte que
o `TestCredentialGuardScript_ParityAcrossStacks` pré-existente, que **nunca executa** Node nem Python
(ver ADR Emenda 2).


## Ancoragem no `HEAD` da severidade das regras de credential-guard (ROADMAP-2026-08-12-ancorar-rules-no-head)

<!-- trackfw-contract: none reason=cabeçalho de citação ao ADR, sem alegação de comportamento própria — o conteúdo factual está nas subseções abaixo -->

> ADR (4 emendas): `docs/adr/ADR-2026-08-12-severidade-das-regras-de-credential-guard-resolvida-pela-mais-estrita-entre-head-e-disco.md`

### O problema que isto fecha

<!-- trackfw-contract: none reason=narrativa histórica do problema motivador, sem alegação de comportamento de CLI atual verificável -->

As regras de credential-guard podiam ser **desligadas pela mesma edição não commitada que deveriam
denunciar** — `ruleSeverity()` lia `rules:` só do disco. Sem commit, **sem rastro**. Era pior que os
limites que o ADR de detecção aceita, onde o adversário commita e sobra o diff revisável.

### O que mudou

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=os Cenários 51/52/54 (internal/validator) provam a resolução pela mais estrita entre HEAD e disco, o carve-out do baseline não suprimindo as 3 regras de guard, e o ambiente do git limpo de GIT_* — mas todos rodam só contra o CLI Go (mesmo padrão dos Cenários 47/49/50, "por que só o CLI Go"); a linha "severidade das outras ~38 regras inalterada" tem cenário próprio (53) também só-Go -->

| Aspecto | Comportamento |
|---|---|
| **Severidade** das 3 regras de guard | resolvida pela **mais estrita entre `HEAD` e disco** |
| Severidade das outras ~38 regras | **inalterada** — só disco, byte-idêntico ao anterior |
| **Baseline** (`.trackfw-baseline.json`) | **não suprime** violações das 3 regras de guard |
| Invocações de `git` do validador | ambiente do processo filho **sem nenhuma variável `GIT_*`**, ancoradas com `git -C <root>` |

As três regras: `credential_guard_hook_resolvable`, `credential_guard_script_integrity`,
`credential_guard_mode_downgrade`.

### 🔴 Consequência de migração — quebra silenciosa se não for lida

<!-- trackfw-contract: gap reason=a "quebra do nada" ao rodar `trackfw update` num projeto com baseline tolerando essas regras é comportamento falsificável — nenhum gate monta esse fixture end-to-end (baseline pré-existente + update + confirmação de violação reaparecendo) -->

Um projeto que hoje **tolera** uma violação dessas regras via `.trackfw-baseline.json` passa a ter
uma violação **não suprimível**. É **intencional** — é o carve-out funcionando — mas aparece como
*"quebrou do nada"* num `trackfw update`.

**Saída legítima e auditável:** desligar a regra com `rules:` **commitado**, ou corrigir a causa.

### Por que o filtro de ambiente é por PREFIXO, não por lista

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=o Cenário 54 prova os dois vetores (GIT_DIR/GIT_WORK_TREE e GIT_CONFIG_COUNT=abc) contra o binário real, com controle autodiscriminante provando que cada vetor é genuíno; pré-v8: Node.js/Python tinham filtro equivalente (npm/src/validator/git-exec.js, pypi/trackfw/validator.py) sem gate cross-CLI comparando os 3 -->

A primeira correção usou uma **denylist de 8 nomes** ("variáveis que redirecionam o repositório") e
**não fechava o problema**. O vetor real é **fazer o `git` falhar por qualquer motivo** — todo call
site trata falha como *"sem âncora, silêncio"*, ou seja, **falha aberta**.

Contraexemplo que quebrou a denylist: **`GIT_CONFIG_COUNT=abc`** — não redireciona nada, apenas faz o
`git` sair 128 por config malformada.

Qualquer lista fechada envelhece: o git ganha variáveis novas a cada versão, e **basta uma** que faça
o processo falhar. Detalhe em
`vault/notes/validador-git-env-bypass-filtre-por-prefixo-2026-08-12.md`.

### O que continua aberto

<!-- trackfw-contract: gap reason=os dois itens (governance_mode: lenient convertendo tudo em warning; ausência de HEAD caindo no disco) são limitações declaradas e falsificáveis sem gate ou teste que as exercite e confirme -->

- **`governance_mode: lenient`** converte **toda** a saída do `validate` em warning, inclusive a
  destas regras. **Não** foi fechado — *blast radius* é o validador inteiro e há caso de uso legítimo
  (onboarding, com `lenient_until`). **REQ própria.** Enquanto existir, o problema está **reduzido,
  não resolvido**.
- **Sem `HEAD` não há âncora** — repositório sem commits, `trackfw.yaml` não versionado: a resolução
  cai no disco e o buraco existe.
- **Fora do validador**, o mesmo padrão de `exec.Command("git", ...)` sem ambiente limpo existe em
  `internal/forge/resolve.go`, `internal/commands/branch.go`, `internal/commands/ship.go`. **Não são
  controles de segurança**, e não foram alterados.

## Git branch guard por runtime (ML-1A, ROADMAP-2026-08-14-bloqueio-tecnico-de-comandos-git-brutos-por-subagente-via-deny-hooks-nos-7-runtimes-suportados.md)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

> REQ: `docs/req/REQ-2026-08-14-bloqueio-tecnico-de-comandos-git-brutos-por-subagente-via-deny-hooks-nos-7-runtimes-suportados.md`

Bloqueia tecnicamente `git commit`/`git push`/`git checkout -b` brutos (não via `trackfw
commit`/`trackfw ship`/`trackfw branch new`) por subagente. Mesmo padrão do credential-guard: um
script canônico Go (`internal/generators/scaffold.go`, const `gitBranchGuardScript` +
`GenerateGitBranchGuardScript`/`GenerateGlobalGitBranchGuardScript`) escreve
`scripts/trackfw-git-branch-guard.sh` (projeto) / `~/.trackfw/scripts/trackfw-git-branch-guard.sh`
(global). **Estado final (Wave 1-4 concluídas):** o script existe, é gerado por `trackfw init`/
`trackfw update`/`trackfw update harness` no binário (pré-v8: nos 3 CLIs), e está ligado (wiring de hook/deny real) nos 7
runtimes.

**ML-2A (ADR-2026-10-04, ROADMAP-2026-09-22):** a linha de hook emitida pelo gerador deixou de ser
um caminho para o `.sh` e passou a ser um comando inline idêntico em todos os shells (mesma string em
todo CLI de agente), via subcomando Go `trackfw guard`:

| Família de shell | Linha de hook emitida (REQ-2026-11-13 / D18 ML-2I) |
|---|---|
| PS/POSIX (Claude Code, Codex, Gemini CLI, Cursor, Copilot, Windsurf) | `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard git-branch; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE` |
| cmd.exe (Kiro, Amazon Q, **Antigravity**) | `trackfw guard git-branch \|\| exit 2` |
| Idem para credential-guard | `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard credential; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE` / `trackfw guard credential \|\| exit 2` |

**REQ-2026-10-20 — correção de falha do hook sob zsh (ADR-2026-10-04, 2026-10-21):**
A linha D11 (ML-6C) falhava silenciosamente sob zsh devido a duas opções ativas por padrão:

- **EQUALS**: `$LASTEXITCODE` vazio → o token `=2` aciona *equals expansion* → zsh executa `which 2` → falha com exit 1, abortando o hook antes de `trackfw guard`.
- **NOMATCH**: o 4º segmento `$LASTEXITCODE=2*!!$LASTEXITCODE` tem `*` não quotado → glob expansion → nenhum arquivo casa → zsh aborta com `zsh: no matches found`.

O prefixo `emulate -R sh 2>${null-/dev/null}` restaura as opções padrão de sh no escopo do hook,
desativando EQUALS, NOMATCH e outras opções zsh que causavam abort. `unsetopt EQUALS NOMATCH` foi
descartado: em sh/bash/dash com `errexit` ativo, o CommandNotFound (exit 127) aborta o hook
(fail-open); `nounset=1` permaneceria ativo; `cshnullglob` não era coberto pelo candidato
(ver ADR-2026-10-04, adendo 2026-10-21). Em sh/bash/dash, `emulate` é CommandNotFound — stderr
descartado pelo redirecionamento, exit ignorado, comportamento inalterado. Em PS 5.1, `emulate` e
o `$LASTEXITCODE=…` seguinte são CommandNotFound: o redirect `2>${null-/dev/null}` NÃO suprime o
CommandNotFound no PS 5.1 (medido, achado A6) — duas linhas aparecem no stderr por execução, mas
`$LASTEXITCODE` não é afetado e a execução prossegue normalmente. Custo aceito (KG, 2026-10-21).

**D11 — fail-closed sem o trackfw no PATH (ADR-2026-10-04, ML-6B, issue #535):**
A linha D11 resolve o problema da D2 que era **fail-open** quando `trackfw` estava ausente do PATH:
o hook saía com exit 0 e o agente prosseguia sem interrupção.

Mecanismo da linha PS/POSIX — prefixo de seis segmentos (forma L, REQ-2026-11-13 ML-2I):

- `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0` — PS: `Set-Variable`; `-Force`
  sobrescreve proteção ReadOnly/Constant (sem ele, um EAP ReadOnly herdado não pode ser redefinido);
  `-WhatIf:0` e `-Confirm:0` desativam os modos WhatIf e Confirm para esta chamada (inteiro `0` =
  `$false` para parâmetros switch; `:0` em vez de `$false` porque `$false` seria referência a
  variável indefinida sob POSIX `nounset` — `nounset` só é desativado no segmento 3). Deve vir
  **primeiro** para que o segmento 3 não seja suprimido por um `$WhatIfPreference` ativo. POSIX:
  `set` com argumentos posicionais, exit 0 — sem processamento de opções porque o primeiro argumento
  (`ErrorActionPreference`) não começa com `-` nem `+` (REQ-2026-11-13, D18 ML-2C).
- `set ConfirmPreference None -Force -WhatIf:0 -Confirm:0` — PS: redefine `$ConfirmPreference`
  para `None` para que o segmento 3 (`Set-Variable "+eu"`, ConfirmImpact=Medium) não abra um
  prompt de confirmação interativo quando `$ConfirmPreference='Low'` ou `'Medium'` está herdado.
  Sem este segmento e sem `-NonInteractive`, o prompt drenaria o stdin e o guard receberia 0 bytes
  do payload JSON (fail-open). `-Force` sobrescreve proteção ReadOnly em `$ConfirmPreference`.
  POSIX: `set` com argumentos posicionais, exit 0 — mesma mecânica do segmento 1
  (REQ-2026-11-13, D18 ML-2I).
- `set +eu` — POSIX: special builtin; desativa `errexit` (+e) e `nounset` (+u) sem redirecionamento.
  Vem **depois** dos segmentos 1 e 2 para que WhatIf e ConfirmPreference já estejam neutralizados.
  PS: `Set-Variable "+eu"` — cria variável em silêncio (ConfirmPreference=None foi definido no
  segmento 2; nenhum prompt) (REQ-2026-11-13, D18 ML-2I).
- `null=/dev/null` — POSIX: atribuição de variável; define `$null=/dev/null` para que os
  redirecionamentos `2>$null` seguintes sejam silenciados (zero linhas extras de stderr por chamada
  no shell POSIX). PS: tenta invocar comando `null =/dev/null` → CommandNotFound,
  não-terminante pois EAP=Continue foi forçado acima — ruído aceito
  (REQ-2026-11-13, D18 ML-2C).
- `Set-StrictMode -Off 2>$null` — PS: desativa o StrictMode; `$null` é variável automática do PS
  (sempre definida, segura mesmo sob StrictMode herdado). POSIX: CommandNotFound, stderr
  redirecionado para `$null` (=/dev/null do passo anterior) — zero linhas extras de stderr POSIX
  (REQ-2026-11-13, D18 ML-2C).

**Custo medido de stderr (forma L):** **0 linhas extras em shells POSIX** por chamada.
Custo PS não remensurado para forma L (medição forma K: 6 linhas em `pwsh` 7 sob EAP=Continue).
Medição forma K: roadmap §ML-2A, 2026-11-15.

- `emulate -R sh 2>$null` — restaura as opções padrão de sh no escopo do hook, desativando EQUALS, NOMATCH e demais opções zsh; em sh/bash/dash é CommandNotFound (stderr descartado pelo redirecionamento para `$null`); em PS 5.1/7 é CommandNotFound — uma linha no stderr por execução, `$LASTEXITCODE` não afetado (REQ-2026-10-20, ADR-2026-10-04 adendo 2026-10-21).
- `$LASTEXITCODE=2` — semente de fallback: em PS 5.1 é atribuição da variável automática; em
  sh/bash/zsh é um comando inexistente `=2` que retorna exit ≠ 0 (stderr redirecionado para `$null`).
- `2>$null` — redireciona stderr para `$null` (=/dev/null em POSIX, stream nulo em PS), descartando
  mensagens `=2: command not found` em ambos os ambientes.
- `trackfw guard <nome>` — o comando real do guard; se o binário está ausente, sh/bash/zsh retorna
  exit 127 (não encontrado); PS 5.1 lança exceção e a expressão seguinte lê o `$LASTEXITCODE=2`
  já semeado.
- `LASTEXITCODE=$((2*!!$?))` — normaliza qualquer saída não-zero para 2 em sh/bash/zsh: `$?` é o exit do
  guard; a aritmética `2*!!n` → 0 se n=0, 2 se n≠0. Em PS 5.1 este segmento é CommandNotFound
  (inert — o `$LASTEXITCODE` seminal já vale 2 neste ponto).
- `$LASTEXITCODE=2*!!$LASTEXITCODE 2>$null` — 4º segmento PS (ML-6C): em PS 5.1 é
  uma atribuição válida que normaliza qualquer RC não-zero para 2 (`2*!!n` funciona via `!` como
  `-not` booleano em PS); em sh/bash/zsh é CommandNotFound (inert, stderr descartado por `2>$null`).
- `exit $LASTEXITCODE` — propaga o código normalizado.

Linha cmd.exe: `trackfw guard <nome> || exit 2` — o `||` é o short-circuit nativo do cmd.exe;
se o guard falha ou o binário não existe, `exit 2` é executado imediatamente.

A D2 revisada (pre-ML-6B: `trackfw guard <nome>; exit $LASTEXITCODE` / `trackfw guard <nome>`),
a D11 legada (pre-ML-6C: sem o 4º segmento PS), a D11 revisada (pre-REQ-2026-10-20: sem o prefixo `emulate -R sh`)
e a D18 legada (REQ-2026-10-20 / pre-REQ-2026-11-13: com `emulate -R sh` mas sem `set +eu`)
**não geram violation** no `trackfw validate` — são aceitas como formas conhecidas —, mas geram aviso
solicitando `trackfw update harness` para migrar para a forma atual (REQ-2026-11-13 / D18 ML-1C2).

`internal/validator/validator_guard_binary_probe.go:guardExpectedLine` é o único sítio que
define a linha por família (`guardShellFamily`), evitando divergência entre gerador e validador.

Os arquivos de configuração deste repositório foram migrados neste ML para a nova forma inline.

| Runtime | Mecanismo | Isolamento do arquiteto |
|---|---|---|
| Claude Code | hook `PreToolUse` | **deny global** (decisão 2026-08-14, ver abaixo) |
| Codex CLI | hook `PreToolUse`/`Bash` (mecanismo estável usado, não Rules) | deny global |
| Gemini CLI | hook `PreToolUse`/`BeforeTool` (exit 2) | deny global |
| GitHub Copilot | `--deny-tool` granular | deny global |
| Cursor | hook `beforeShellExecution` (via exit code 2, sem camada de deny estático adicional) | deny global |
| Windsurf | hook `pre_run_command` em `.windsurf/hooks.json` | deny global |
| Amazon Q Developer | hook `preToolUse` + `deniedCommands` regex em `.amazonq/cli-agents/q_cli_default.json` | deny global |

**Decisão sobre isolamento do arquiteto (2026-08-14, usuário, via AskUserQuestion pós-Wave 3):** a
diferenciação "arquiteto livre, especialista bloqueado" **não foi implementada em nenhum runtime**
nesta REQ — o deny é global para todos os agentes, inclusive o arquiteto/orquestrador (Zeus ou
equivalente), em todos os 7 runtimes. Motivo: (a) nenhum runtime tinha essa diferenciação de fato
implementada quando checado — mesmo o binário com suporte nativo a subagentes (Claude via hook
`subagent_name`, Gemini via subagentes nativos, Amazon Q via custom agents) exigiriam trabalho
adicional fora do escopo desta REQ; (b) coerente com a regra já existente no CLAUDE.md de que o
arquiteto não deveria commitar código de implementação mesmo — ele passa a usar `trackfw commit`/
`trackfw branch new`/`trackfw ship` como qualquer outro agente. Confirmado ao vivo nesta sessão: o
próprio arquiteto (Zeus) foi bloqueado tentando `git commit` bruto neste mesmo repositório após
`trackfw update` regenerar os hooks locais. Se o isolamento por subagente vier a ser necessário, é
uma REQ nova.

### Contrato de payload do script (`gitBranchGuardScript`)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh,scripts/check-git-branch-guard-hook-schema.sh partial=check-attention-scripts-parity.sh removido (v8: ML-3A); check-gates-falsify.sh exerce o padrao casado; check-git-branch-guard-hook-schema.sh pina a forma JSON emitida no caminho de bloqueio -->

O script suporta 3 formatos de entrada, nesta ordem de precedência — cobre os contratos divergentes
dos 7 runtimes sem precisar de uma variante de script por runtime:

1. **Argumentos de linha de comando** (`$1..$N`) — o comando git cru passado como argv.
2. **Payload JSON via stdin** — tenta `.tool_input.command`, `.command` e `.hook_input.command`,
   nessa ordem; usa `jq` quando disponível, com fallback awk (sem exigir `jq` no PATH, mesmo
   mesmo espírito do credential-guard: sem parser JSON completo, sem dependência de `jq`).
3. **Texto cru via stdin**, ou `$TRACKFW_GIT_COMMAND` como último fallback.

Padrão casado: `^git (commit|push|checkout -b|switch -c)\b`, aceitando flags globais antes do
subcomando (`git -C . commit`, `git --no-pager push`). `switch -c`/`-C`/`--create` (a forma
alternativa a `checkout -b` para criar branch — item 2 do
ROADMAP-2026-08-16-higiene-sete-debitos-acumulados-da-entrega-de-plugins-e-da-release-7-0-0.md,
ML-1A) é reconhecida varrendo **todos** os tokens após o subcomando `switch`, não só o primeiro,
cobrindo `git switch --track -c feat/x`. Sem match: allow silencioso (`exit 0`, sem output).

Com match, o script emite **os dois formatos de decisão simultaneamente** — `{"hookSpecificOutput":
{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"..."}}` no
stdout (consumido por Claude/Gemini) **e** `exit 2` + a mesma razão em `stderr` (consumido por
Codex/Windsurf/Cursor por exit-code) — em vez de uma variante por runtime dentro do script. Essa é
uma simplificação deliberada do ML-1A: o formato `permission: "deny"` específico do Cursor, se
necessário, fica a cargo do wiring da Wave 3 em cima da mesma saída, não deste script.

**Correção de schema (2026-09-09, ROADMAP-2026-09-09-guard-emite-hookspecificoutput-e-a-razao-chega-
ao-modelo-nos-3-clis.md, ML-1A/1B):** até esta data o stdout acima era
`{"decision":"block","reason":"..."}` — schema que o Claude Code rejeita **na raiz**
(`Hook JSON output validation failed — (root): Invalid input`), nunca validado contra o schema que
`PreToolUse` de fato exige. `exit 2` sempre garantiu o bloqueio (fail-closed independe do JSON — ver
`docs/seguranca/`), então o defeito nunca foi um furo de segurança, só ruído: o usuário via
"hook error" sem a razão do bloqueio. Corrigido nos 7 sítios (script real + 3 geradores + 3
referências do `validate`, incluindo `npm/src/validator/index.js`); gate de regressão em
`scripts/check-git-branch-guard-hook-schema.sh` (ML-2A). Ver
`vault/notes/git-branch-guard-schema-decision-block-rejeitado-pelo-claude-code-2026-09-09.md`.

Mensagem de bloqueio por subcomando (todas referenciam CLAUDE.md §1):

| Subcomando bloqueado | Orientação |
|---|---|
| `checkout -b` | `trackfw branch new <type>/<slug>` |
| `switch -c`/`-C`/`--create` | `trackfw branch new <type>/<slug>` |
| `commit` | `trackfw commit -m '<mensagem>'` (comando novo, Wave 2 deste roadmap) |
| `push` (plain, `--mirror`, `--prune`) | `trackfw ship` |
| `push` com remoção de branch: `--delete`/`-d <ref>` ou `:<ref>`/`+:<ref>` (onde `<ref>` não é `refs/tags/`) | `trackfw branch prune --remote --apply` — `reasonPushDelete` (`internal/guard/gitbranch.go`); `isPushBranchDelete` discrimina as formas; tags, `--mirror` e `--prune` continuam com `reasonPush` |
| `add`/`stage` com escopo implícito | `git status --short` para enumerar + `git add <arquivo1> <arquivo2>` — ver abaixo |

**Guard de staging com escopo implícito (ADR-2026-09-05 D1, Wave 1, REQ-2026-09-05):**

`git add` e `git stage` (alias) bloqueiam quando o escopo não é enumerado explicitamente. Regra baseada em escopo efetivo, não em grafias de flag.

**Bloqueia** (`reasonAddImplicit`, `internal/guard/gitbranch.go`):
- Sem operando posicional e sem flag interativa/dry-run: `git add`, `git add -A`, `git add -u`, `git add --all`, `git add --update`
- **Qualquer** positional que seja token whole-tree root (não "todos" — B-2, red-team 2026-10-17): `git add .`, `git add ./`, `git add ..`, `git add ../`, `git add :/`, `git add :(top)`, `git add :(top).`, `git add :/:`, `git add -- .`, inclusive com outros positionals presentes (`git add . docs/a.txt` bloqueia porque `.` subsume tudo)
- Tokens whole-tree por normalização semântica via `path.Clean` (RT-3): `git add ./.`, `git add .//` etc.
- Pathspecs de exclusão exclusivos (RT-2): `git add :!x`, `git add :(exclude)x`, `git add :(top,exclude)x`, `git add :(exclude,top)x` — estagiam "tudo menos x", escopo implícito; `isExclusionPathspec` detecta o atributo `exclude` em qualquer posição da lista de atributos `:(attrs)X`
- Magic pathspecs `:(top,...)` e `:(glob)` com padrão wildcard-only (RT-NEW-4, red-team 2026-10-17 round 2): `git add :(glob)**`, `git add :(top,glob)*`; glob passa quando padrão tem só `*` e `/`; `:(top)` só bloqueia quando o padrão depois de `)` for root ou vazio (B-5, red-team 2026-10-17 round 3): `:(top)src/a.go` passa porque o padrão `src/a.go` não é root; `:(top)` e `:(top).` bloqueiam porque padrão vazio ou `.` é root
- `git stage` com as mesmas formas acima (D-U3)
- `sudo git add -A` e `sudo -E/-u user git add -A` — `sudo` prefixo é removido assim como `env` e `command` (RT-4); flags longas `--user x`, `--group x` etc. consumidas (RT-NEW-3, red-team 2026-10-17 round 2)
- `(git add -A)`, `( git add -A )`, `(cd x && git add .)` — subshell: `(` na fronteira de palavra é separador, `)` fecha o segmento; `quoteAwareSplit` trata `(` fora de aspas na fronteira de palavra como separador, igual a `;`/`&&` (B-4/B-6 fix, red-team 2026-10-17 rounds 1–3). Invariante: `(C)`, `( C )`, `C > x`, `C 2>&1` e `C # x` produzem a mesma decisão que `C`, para qualquer comando `C`; `(C) > /dev/null` também bloqueia quando `C` bloqueia (RT-R3-5, agora fechado).

**Passa** (AC2/AC3):
- Caminho explícito: `git add arquivo.go`, `git add docs/`, `git add -A docs/` (D-U2: `-A` é flag; positional `docs/` não é root)
- Flag interativa: `-p`/`--patch`, `-i`/`--interactive` — inclusive em combined flags: `-Ap`, `-pA` (B-1, red-team 2026-10-17)
- Dry-run: `-n`/`--dry-run` — inclusive em combined flags: `-An`, `-nA`, `-un .`, `-nv .` (B-1)
- `-e`/`--edit` — abre editor para revisar diff; não é interativo no sentido guard (RT-NEW-5, red-team 2026-10-17 round 2): `git add -e src/file.go` passa
- `--no-dry-run`/`--no-dry`, `--no-patch`, `--no-interactive` cancelam as flags anteriores (B-3, red-team 2026-10-17 round 2 — last-wins): `git add -An --no-dry-run .` bloqueia; `git add --no-dry-run -n .` passa
- Abreviações de opção longa não-ambíguas resolvidas via `resolveAddLongOpt` (RT-R3-3/4, red-team 2026-10-17 round 3): `--dry` → `--dry-run`, `--pat` → `--patch`, `--inter` → `--interactive`; prefixo ambíguo (ex.: `--no`) retorna `""` sem reconhecimento
- `--pathspec-from-file=<arq>` (enumeração via arquivo — residual: guard não lê o arquivo)
- Caminhos com ponto no início que não são root: `.github/x.yml`, `.gitignore`, `./src/a.go`, `../outro/a.go`
- Exclusão combinada com caminho real: `git add :!x docs/a.go` (positional real presente → passa)
- Magic pathspec `:(glob)src/**` — padrão com caracteres além de `*`/`/` → não é wildcard-only → passa (RT-NEW-4)

**Resíduos declarados (D5):** `git${IFS}add`, `{git,add}`, alias (`git config alias.aa 'add -A'` + `git aa`), `bash script.sh` com `git add -A` interno, `$(git add -A)`, `git add '*'` (glob shell não expandido — guard não expande globs), `git add :(icase)*` (RT-R3-1: `icase` sem `top`/`glob` não é verificado como root; o padrão `*` expandiria para tudo mas o guard não expande globs — falso negativo declarado). `sudo` e `(...)` simples estão cobertos (ver acima). `((git add -A))` agora está coberto — parêntese duplo é dois separadores de fronteira, produzindo segmento `git add -A` que bloqueia normalmente (antes listado como residual, fechado na rodada 3). `(git add -A) > /dev/null` também fechado (RT-R3-5).

**RT-6 — Divergência guard vs regex Amazon Q:** o `deniedCommands` regex não decompõe combined flags nem detecta mistura root+explícito (`git add . docs/a.txt`). O hook é a camada primária; a regex é segunda linha para clientes que ignoram hooks. Casos onde diferem: `git add -AN` bare (guard bloqueia, regex passa — guard mais restrito, correto); `git add . docs/a.txt` (guard bloqueia, regex passa — guard mais restrito, correto). Casos onde concordam: `git add -An` (ambos passam, dry-run). A regex permanece como está; ajuste seria complexo sem reescrever como parser.

**Cobertura de testes:** `TestMatchSubcommand_AddImplicit_Blocks`, `TestMatchSubcommand_AddImplicit_Passes`, `TestMatchSubcommand_AddImplicit_AC5`, `TestRunGitBranch_AddImplicit_ExitAndReason`, `TestMatchSubcommand_ParenInvariant` (cobre `(C)`, `( C )`, `C > x`, `C 2>&1`, `C # x` e `(C) > x` para todos os comandos-base), `TestMatchSubcommand_RegressionAgainstMain` (38 comandos não-add contra valores fixados do binário origin/main — 0 divergências), `TestAllReasonsProduceValidJSON` (com auto-descoberta RT-NEW-7: verifica dentro do mapa literal, não no arquivo todo) (`internal/guard/gitbranch_test.go`). Vacuidade (AC4): Cenário 201 em `scripts/check-gates-falsify.sh`.

**Amazon Q Developer:** além do hook, o `deniedCommands` nativo é estendido com `^git (add|stage)( +(-A|--all|-u|--update|--|\.|\./|\.\.|\.\./|:/|:\(top\)))* *$` (segundo padrão além de `^git (commit|push|checkout -b)`). Falso-positivo verificado: `git add -A docs/` e `git add file.go` não casam. Gerado por `InjectAmazonQHooks` (`internal/generators/agentfiles.go`).

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh,internal/guard/gitbranch_test.go partial=TestAllReasonsProduceValidJSON valida JSON-safety de todas as razões (R-6); TestAllReasonsProduceValidJSON/auto-discovery valida que todo reason[A-Z]\w* de gitbranch.go está coberto (RT-7) -->

O guard bloqueia **todas** as formas de remoção de branch via push (`isPushBranchDelete`,
`internal/guard/gitbranch.go`). A nova mensagem nomeia `trackfw branch prune --remote --apply`
como o caminho governado. Formas que não apagam branch — `--mirror`, `--prune`, refspec de tag
(`:refs/tags/…`), refspec de src vazio (`:` sozinho), ou push normal — continuam recebendo
`reasonPush` e apontando para `trackfw ship`/`trackfw push`/`trackfw release tag`. Coberto por
`TestRunGitBranch_PushDelete_BranchDeleteForms` (`internal/guard/gitbranch_test.go`) e `TestGitBranchGuard_PushDelete_ParityBranchDeleteForms` (`internal/generators/git_branch_guard_test.go`, ML-1C, REQ-2026-10-10).

### Detecção de invólucro de shell (D4, ML-1B, REQ-2026-11-05)

<!-- trackfw-contract: gate=internal/guard/gitbranch_wrapper_test.go partial=TestMatchSubcommand_AC4_Wrapper_Blocked, TestMatchSubcommand_AC4_Wrapper_Allowed, TestRunGitBranch_AC4_WrapperBlocked, TestRunGitBranch_AC4_WrapperAllowed, TestMatchSubcommand_AC4_Depth3_WrapperNotAnalyzed (AC4); TestMatchSubcommand_AC5_LanguageRuntime_Allowed (AC5); TestMatchSubcommand_ML2I_Blocked, TestMatchSubcommand_ML2I_Allowed (ML-2I) -->

Desde v11.5.0, o `trackfw guard git-branch` analisa invólucros de shell antes de decidir se o
comando cria uma branch ou realiza uma operação de escrita. `MatchSubcommand` roda primeiro a
análise existente (`quoteAwareSplit` e `shellTokenize`, que tratam a barra invertida como literal
por causa dos caminhos do Windows). Se ela não acha nada, roda uma segunda análise, POSIX
(`matchSubcommandPOSIX`). O guard bloqueia se **qualquer uma** das duas achar uma escrita. A
segunda análise só acrescenta bloqueios: comandos como `bash -c "git push"`, que a 11.4.0 deixava
passar, passam a ser bloqueados de propósito.

A emenda da Wave 2 (ML-2C, REQ-2026-11-05) fecha formas de mesma causa:
abreviações de flag PS, forma fundida `cmd /c"…"`, aspas ANSI-C `$'…'`, substituição de
comando `$(…)` e crase, e escapes (`g^it push`, `` g`it push ``).

**Interpretadores reconhecidos**, pelo basename, sem diferenciar maiúsculas e sem `.exe`:

- `bash`, `sh`, `zsh`, `dash` e `ksh` com `-c`, incluindo flags combinadas (`-lc`, `-ec`);
- `pwsh` e `powershell` com `-c`, `-Command`, qualquer prefixo unívoco de `-Command` (`-co`,
  `-com`, …), `--command`, `-CommandWithArgs`/`-cwa`. Flags que consomem argumento antes do
  flag de comando (`-ExecutionPolicy`/`-ep`/`-ex`, `-WorkingDirectory`/`-wd`,
  `-WindowStyle`/`-w`, `-OutputFormat`/`-o`, `-InputFormat`/`-if`, etc.) são puladas com seu
  valor. No Windows PowerShell 5.1 (`powershell`/`powershell.exe`), o primeiro argumento
  posicional é tratado como `-Command`: `powershell git push` e `powershell "git push"` são
  bloqueados (ML-2E, REQ-2026-11-05). No PowerShell 7 (`pwsh`), o primeiro posicional é
  `-File` (caminho de script); `pwsh git push` é residual declarado — não analisado (ver
  Limites). `-File`/`-EncodedCommand` não são analisados (ver Limites).
- `cmd` com `/c` ou `/k`, incluindo a forma fundida `/c"…"` (sem espaço após o switch).
  Escapes com circunflexo (`g^it push`) são removidos antes da análise.
- `eval`, cujo argumento é o resto do trecho.

As listas de interpretadores e de prefixos são **abertas** (denylist): o que não está listado
não é analisado.

**Substituição de comando** (`$(…)` e crase) é detectada em qualquer segmento, inclusive em
atribuições (`OUT=$(git commit -m x)`) e dentro de aspas duplas. Regiões em aspas simples são
literais e não são escaneadas. Cada substituição conta como um nível de profundidade.

**`case` dentro de `$(…)`** é analisado corretamente: um constructo `case … in PADRÃO) CORPO ;; esac`
aninhado dentro de uma substituição de comando é interpretado sem confundir o `)` que encerra cada
padrão com o `)` de fechamento da substituição. Por isso, `echo $(case x in x) git push ;; esac)` é
bloqueado. Formas de padrão com parêntese à esquerda (`(x)`) e `case` aninhado também são suportados
(ML-2I, REQ-2026-11-05).

**Aspas ANSI-C** (`$'…'`) e **aspas de locale** (`$"…"`): o `$` inicial é descartado antes
que a aspa abra a região correspondente, logo o conteúdo é tokenizado normalmente.

**Profundidade máxima:** dois níveis (ex.: `bash -c "bash -c 'git push'"`). Um terceiro invólucro
em profundidade 3 retorna `wrapper-not-analyzed` e é **bloqueado** (fail-closed). Implementado
em `handleShellWrapper` (`internal/guard/gitbranch.go`) com guarda `depth >= maxWrapperDepth`
(`maxWrapperDepth = 2`). Substituição de comando também conta como nível.

**Prefixos removidos antes do interpretador ou do `git`:**

`env` (com `-i`/`--ignore-environment`, `-u`/`--unset=`, `-P`/`--path=`, `-C`/`--chdir=`,
`-S`/`--split-string=`, e prefixos inequívocos de `--split-string` como `--s=`, `--sp`, etc.
— GNU getopt_long aceita qualquer prefixo inequívoco; `--split-string` é a única opção longa de
`env` iniciada por `--s`, portanto qualquer prefixo de comprimento ≥ 3 é aceito), `command` (com `-p`, `-v`, `-V`),
`nohup`, `time`, `exec` (com `-a NAME`, `-c`, `-l`), `nice` (com `-n ADJUSTMENT`),
`doas` (com `-u USER`, `-C CONFIG`), `timeout` (posicional DURATION + `--foreground`,
`--kill-after`, `--preserve-status`, `--verbose`), `stdbuf` (com `-i/-o/-e SIZE`),
e atribuições nuas de variável shell da forma `NAME=value` (ex.: `FOO=1 git push`).

**Escape POSIX de barra invertida:**

- Fora de aspas: `\x` → `x` (evita que `\git push` chegue ao `filepath.Base` como não-git).
- Dentro de `"..."`: conjunto especial `\"` → `"`, `\\` → `\`, `\$` → `$`,
  `` \` `` → `` ` `` (unescape); outros `\x` → `\x` (mantém os dois, POSIX §2.2.3).
- Dentro de `'...'`: tudo literal (POSIX — sem escape).

**Limites (não detectados):**

- `python -c`, `node -e`, `ruby -e` e similares: não analisados (residual D5). A string pode
  construir um comando git em tempo de execução; essa análise está fora do escopo.
- Shell lido de stdin (`bash -s <<'EOF'`, `bash <<< "git push"`, `echo git push | sh`,
  `bash < script.sh`, `xargs git push`): não analisado (residual R1 da Wave 0).
- Prefixos fora da lista acima (`ionice`, `taskset`, `nsenter`): não são removidos, então o
  `git` depois deles não é visto (residual R6).
- `-EncodedCommand`/`-File` (PowerShell): payload em Base64 ou caminho de arquivo; não
  decodificado nem lido (residual R3). Abreviações `-e`, `-en`, `-enc`, `-f`, `-fi`, etc.
  também excluem a análise.
- Expansão de variável (`bash -c "$CMD"`): o valor de `$CMD` não é conhecido em hook-time.
- **`pwsh git push`** (PowerShell 7, posicional): no `pwsh` 7, o primeiro argumento posicional
  é `-File` (caminho de script), não `-Command`; `pwsh git push` não é analisado como comando
  e é residual declarado (ML-2E, REQ-2026-11-05).
- **Parêntese desbalanceado** (`bash -c "$(git push"`): é erro de sintaxe e o shell não executa.
  Mesmo assim, o guard lê o que vem depois do `$(` aberto e bloqueia se encontrar escrita de git
  (fail-closed, ML-2I).
- Terceiro invólucro e além: bloqueado (fail-closed, ver acima).

**Cobertura de testes:** `TestMatchSubcommand_AC4_Wrapper_Blocked` (casos bloqueados, incluindo
vetores F7 adicionados no ML-2C: `zsh -c`, `dash -c`, `ksh -c`, `cmd /k`, `BASH -c`,
`GIT push`, `git.exe push`; vetores B1 ML-2E: `powershell -co`, `powershell -com`,
`powershell --command`; vetores posicional ML-2E: `powershell git push`,
`powershell "git push"`, `powershell -NoProfile git push`,
`powershell.exe -ExecutionPolicy Bypass git push`), `TestMatchSubcommand_AC4_Wrapper_Allowed`
(falso positivo ausente, incluindo `powershell Get-ChildItem`, `powershell -File build.ps1`,
`powershell .\build.ps1`, `pwsh git push` residual declarado), `TestMatchSubcommand_C7_CmdSubst_Blocked`
(substituição de comando), `TestMatchSubcommand_C7_CmdSubst_Allowed` (falso positivo ausente),
`TestRunGitBranch_AC4_WrapperBlocked` (ponta a ponta, rc=2),
`TestRunGitBranch_AC4_WrapperAllowed` (ponta a ponta, rc=0),
`TestMatchSubcommand_AC4_Depth3_WrapperNotAnalyzed` (teto de profundidade, fail-closed),
`TestMatchSubcommand_AC5_LanguageRuntime_Allowed` (python/node não bloqueados),
`TestMatchSubcommand_ML2F_Blocked` (D-1 `-ConfigurationFile`, D-2 `--split-string=` combinado,
substituição de processo `<(…)`/`>(…)`, e substituição de comando com redirecionamento
`$(cmd 2>&1)`), `TestMatchSubcommand_ML2F_Allowed` (falso positivo ausente: `diff <(git status) x`,
aspas simples/duplas, subcomando permitido com redirecionamento), `TestMatchSubcommand_ML2F_PsOfBlocked`
(`-of` alias de `-OutputFormat` consome argumento),
`TestMatchSubcommand_ML2G_Blocked` (corpos de substituição com operadores dentro: `$(git push | cat)`,
`$(git push && echo x)`, `<(git push | cat)`, invólucro shell com corpo contendo pipe, abreviações
de `--split-string`: `--split=`, `--sp`, `--s=`, `--s`; aspas duplas em torno de `$(…)`,
aninhamento de dois níveis, três níveis → wrapper-not-analyzed; barra invertida antes de aspas:
`echo \'$(git push)\'`, `cat \" <(git push)` — 13 casos rc=2),
`TestMatchSubcommand_ML2G_Allowed` (falso positivo ausente:
substituição com subcomando permitido, aspas simples neutralizam a substituição, comentário `#` após
`ok` neutraliza, `<(git status)` em argumento de diff — 6 casos rc=0),
`TestMatchSubcommand_ML2I_Blocked` (`case` dentro de substituição de comando: `case` simples com
escrita, `case` em crase, `case` aninhado, `case` em processo de substituição, forma `(x)`, invólucro
shell com `case` interno, barra invertida dentro de `case`, aspas duplas dentro de corpo de `case`,
comentário dentro de corpo de `case`, e `bash -c 'git push'` via preservação de aspas simples —
10 casos rc=2),
`TestMatchSubcommand_ML2I_Allowed` (falso positivo ausente: `echo` de string literal com `case`
sem escrita, aspas simples neutralizam substituição interna, `case` real sem escrita, iteração de
padrão múltiplo sem escrita, `case` aninhado sem escrita, `case` em avaliação de argumento — 6 casos rc=0),
e baixo nível: `TestQuoteAwareSplitPOSIX_*`, `TestShellTokenizePOSIX_*`,
`TestStripShellSuffixPOSIX_*` (`internal/guard/gitbranch_wrapper_test.go`).

### Invólucro `.sh` — contrato do thin wrapper (ML-2A, ADR-2026-10-04)

<!-- trackfw-contract: gate=internal/generators/guard_thin_wrapper_test.go partial=testes fail-closed (trackfw ausente/sem subcomando guard) e delegate (binário real bloqueia/permite) — veja comentários AFIRMA em cada teste -->

Os arquivos `scripts/trackfw-git-branch-guard.sh` e `scripts/trackfw-credential-guard.sh` são agora
**invólucros finos** (thin wrappers) gerados por `internal/generators/scaffold.go`. Contrato (ML-2A):

1. **Sonda do subcomando** — executa `trackfw guard --help` ao iniciar. Se `trackfw` não estiver no
   PATH ou o subcomando `guard` não existir, o script sai com **exit 2** (fail-closed) em vez de
   silenciar.
2. **Passagem de argumentos** — argumentos posicionais (`$1`, `$2`, …) são repassados como
   `--command "<arg1> <arg2>"`. Quando stdin é um payload JSON (modo hook de agente), o script executa
   `exec trackfw guard <nome>` sem `--command`; o próprio binário lê e extrai o campo de comando do
   JSON via stdin.
3. **exec sem fork extra** — uma vez confirmado que `guard` está disponível, o script usa
   `exec trackfw guard <nome>` para substituir o processo, não lançar um subprocesso adicional.
4. **Sem dependência de `$CLAUDE_PROJECT_DIR` nem `git rev-parse`** — o invólucro não precisa saber
   onde está o repositório; o binário Go resolve o cwd por conta própria.

O comportamento fail-closed do invólucro (sem `trackfw` no PATH, sem subcomando `guard`) é verificado
por `internal/generators/guard_thin_wrapper_test.go` (ML-2A). As fixtures congeladas em
`internal/generators/testdata/guard-sh-reference/` são os scripts pré-ML-2A; o teste
`TestGuardShReferenceFixtures_Sha256` pina o sha256 delas para detectar alteração acidental —
mas não cobre o invólucro atual.

### Regras do `validate` adicionadas em ML-2B e ML-2C (ADR-2026-10-04)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=cenários ML-2B/2C específicos exercem cada uma das novas regras -->

Quatro conjuntos de verificações adicionadas ao validador. ML-2B adicionou a linha exata por família,
a sonda do binário, a regra `trackfw_binary_in_project_root` e o aviso legado para `.sh`. ML-2C
adicionou Windsurf e Amazon Q à lista `credentialGuardHookFiles`:

**1. Linha exata por família (`validateGuardHookResolvable`):**
O validador coleta entradas de hook que contenham `trackfw guard git-branch` ou `trackfw guard
credential` e verifica se a linha é **exatamente** a esperada para a família de shell daquele CLI
(`guardExpectedLine` em `validator_guard_binary_probe.go`):
- PS/POSIX (REQ-2026-11-13 / D18 ML-2I) → `set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard <nome>; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE`
- cmd.exe (D11) → `trackfw guard <nome> || exit 2`

A D2 revisada (`trackfw guard <nome>; exit $LASTEXITCODE` / `trackfw guard <nome>`), a D11
legada (sem o 4º segmento PS), a D11 revisada (pre-REQ-2026-10-20: sem o prefixo `emulate -R sh`)
e a D18 legada (REQ-2026-10-20: com `emulate -R sh` mas sem `set +eu`) são aceitas
sem violation mas geram aviso (`linha antiga; rode \`trackfw update harness\` para migrar`).

Se o marcador está presente mas a linha não corresponde nem a D11 nem a D2, o validador acusa com a
linha esperada e pede `trackfw update` para regenerar.

**2. Sonda do subcomando binário (`guardBinaryProbeOnce`):**
Quando qualquer arquivo de hook usa a nova forma, o validador verifica **uma vez** se:
- `trackfw` está no PATH (via `exec.LookPath`).
- `trackfw guard --help` sai com exit 0 (subcomando guard disponível).
- No Windows, se `trackfw` resolve para um `.ps1` sob política `Restricted`: o sufixo
  `; exit $LASTEXITCODE` faz a PSSecurityException sair 0 em vez de 2 — **fail-open**; o
  validador acusa e orienta `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.
- No Windows, se `trackfw` resolve para um `.ps1` mas a política **não pôde ser lida** (e.g.
  `powershell.exe` não respondeu dentro de 20 s no início a frio — cauda medida até 15,1 s no
  CI, REQ #649): o validador emite aviso de que se a política for `Restricted` o hook falha
  aberto, com orientação `Get-ExecutionPolicy` para conferir e
  `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` para corrigir. A sonda de política usa
  prazo próprio de 20 s (não os 5 s das outras sondas) exatamente para reduzir este caso.
  **Diferentemente do caso `Restricted` (que é definitivo e encerra o probe), o aviso de
  política ilegível não é definitivo — a sonda do Git Bash (ML-5D) ainda é executada em
  seguida, e suas mensagens são combinadas com o aviso (AC6 ML-1B: um aviso incerto não
  pode ocultar um achado certo).**
  **ML-1C (#649): este aviso é roteado exclusivamente por `applyRuleWarnOnly` /
  `applyRuleWarnOnlyTagged` — nunca bloqueia `trackfw validate`. O resultado definitivo
  (`Restricted`) continua sendo violação; apenas o caso incerto (política ilegível) é aviso.**

**3. Regra `trackfw_binary_in_project_root` (`validateTrackfwBinaryInProjectRoot`):**
Detecta `trackfw.exe`, `trackfw.cmd` ou `trackfw.bat` na raiz do projeto. No Windows, cmd.exe
busca o CWD antes do PATH — Kiro e Amazon Q executariam o binário local em vez do instalado.
Violação nomeada por arquivo encontrado; severity padrão `error`.

**4. Aviso legado para `.sh` (`validateGuardHookShLegacyWarnings`):**
Arquivos de hook de projeto que ainda referenciam `trackfw-git-branch-guard.sh` ou
`trackfw-credential-guard.sh` recebem um **aviso** (não violation) de que o script não executa no
Windows fora do Git Bash, com orientação `trackfw update` para migrar. Aviso separado das violations
para não elevar a severidade da regra (o hook ainda funciona em POSIX/macOS).

### Caminhos confirmados — Windsurf e Amazon Q (apolo-tf, 2026-08-14, correção pós-auditoria do ML-3A)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

A primeira implementação do wiring (ML-3A) escreveu caminhos/formatos **inventados** para Windsurf e
Amazon Q, sinalizados no próprio comentário de código como não confirmados contra documentação
oficial. Uma verificação posterior confirmou que ambos estavam estruturalmente errados — corrigido
no binário Go (`internal/generators/agentfiles.go`; pré-v8: também Node `npm/src/generators/hooks.js` e Python
`pypi/trackfw/generators/hooks.py`), com paridade estrutural confirmada via
`check-agent-hooks-parity.sh` (ROADMAP-2026-08-20/ML-1B — a menção anterior a
`check-harness-hooks-parity.sh` nesta frase era falsa e nunca poderia ter sido verdadeira: os dois
caminhos aqui são de project-scope, e check-harness-hooks-parity.sh só compara arquivos de
global-scope em `~/.<tool>/...`, que não existem para Windsurf/Amazon Q — ver a nota na seção "Git
branch guard por runtime" acima).

| Runtime | Caminho errado (ML-3A original) | Caminho correto (confirmado) |
|---|---|---|
| Windsurf | `.windsurf/hooks/trackfw-git-branch-guard.json` (arquivo dedicado, schema `{"version":1,"hooks":[{"name":...,"trigger":...,"action":{...}}]}`) | `.windsurf/hooks.json` (arquivo único, schema `{"hooks":{"pre_run_command":[{"command":"...","show_output":bool}]}}` — merge idempotente no array do evento) — ver https://docs.devin.ai/desktop/cascade/hooks |
| Amazon Q Developer | `.amazonq/settings.json` (`hooks`/`toolsSettings` na raiz) | `.amazonq/cli-agents/q_cli_default.json` (arquivo de **custom agent** nomeado — `hooks`/`toolsSettings` são campos de nível superior de um agent, não de um settings.json compartilhado) — ver https://docs.aws.amazon.com/amazonq/latest/qdeveloper-ug/command-line-custom-agents-configuration.html |

O nome de arquivo `q_cli_default.json` foi escolhido (em vez de um nome arbitrário) por ser a
convenção mais próxima de "ativação automática sem flag manual" para um custom agent do Amazon Q CLI
— com a ressalva de que há um bug conhecido e não contornado
(github.com/aws/amazon-q-developer-cli#2922) onde esse override por nome de arquivo nem sempre é
respeitado pela CLI.

O contrato de payload do `gitBranchGuardScript` (seção acima) também foi ajustado: o campo
`tool_info.command_line` (formato real do payload `pre_run_command` do Windsurf) foi adicionado à
cadeia de tentativas de extração do comando via stdin JSON, ao lado dos campos genéricos já
existentes (`.tool_input.command`, `.command`, `.hook_input.command`).

**Prioridade 5: `toolCall.args.CommandLine` (Google Antigravity, ML-3A, ADR-2026-11-18 D3).** O Antigravity
entrega o comando em `toolCall.args.CommandLine` — PascalCase, case-sensitive, não reconhecido pelas
prioridades 1–4. Adicionado como prioridade 5 em `ExtractCommand` e `credExtractCmdAndCwd`
(`internal/guard/payload.go` e `internal/guard/credential.go`), via `extractNested3(root, "toolCall", "args", "CommandLine")`.
A detecção de schema Antigravity (`isAntigravityPayload`: `toolCall` é objeto + `hookEventName` presente)
é usada pela camada 1 do guard de credencial para restringir o scan aos bytes de `toolCall` — excluindo
`lastUserInput` para evitar falso positivo (D4, ADR-2026-11-18).

### Campos mínimos do custom agent Amazon Q — Go como canônico (2026-08-20, ML-1A-bis)

<!-- trackfw-contract: gap reason=a decisão de alinhar Node/Python ao conjunto mínimo do Go (pré-v8) é por assimetria de risco, não por verificação contra a doc viva da AWS ou um `q chat --agent` real; nenhum gate confirma o schema real do Amazon Q -->

Investigação do ML-1A (roadmap `ROADMAP-2026-08-20-gates-para-os-tres-contratos-de-maior-risco.md`)
mediu uma 6ª divergência real entre os 3 CLIs (pré-v8): Node e Python escreviam, na criação do
`.amazonq/cli-agents/q_cli_default.json`, 6 campos que o Go **deliberadamente omite** (doc comment
de `InjectAmazonQHooks`, `internal/generators/agentfiles.go`) — `prompt`, `mcpServers`,
`toolAliases`, `allowedTools`, `resources`, `useLegacyMcpJson`.

**Decisão: o Go é o canônico.** (Pré-v8: Node (`npm/src/generators/hooks.js`) e Python
(`pypi/trackfw/generators/hooks.py`) foram alinhados a ele — o conjunto mínimo escrito na criação
passou a ser só `name`, `description` e `tools`.) O motivo é assimetria de risco, citada no próprio
comentário do Go: um campo extra que o schema real não espera arrisca falhar a validação do agente;
um campo opcional ausente normalmente não. Entre as duas, escrever de menos é o lado seguro.

**Limite explícito, para não virar "confirmado" por engano:** essa escolha **não** foi verificada
contra a documentação viva da AWS (`command-line-custom-agents-configuration.html`) nem contra um
`q chat --agent` real — é a mesma ressalva que o comentário do Go já carregava ("verify this
defaults set against the live doc ... before treating it as final") e que segue sem ser feita. O
que ML-1A-bis resolve é a **divergência entre os 3 CLIs (pré-v8)**, não a **correção contra o schema real do
Amazon Q**.

**Contrato de merge preservado:** o alinhamento é só sobre o que uma instalação **nova** cria. Um
arquivo `q_cli_default.json` pré-existente com qualquer um dos 6 campos (ex.: `mcpServers`
configurado manualmente pelo usuário) não é tocado — o injector usa
merge-só-se-ausente (`_, exists := root[k]` em Go; pré-v8: `setdefault`/`hasOwnProperty` em Python/Node), então nenhum campo já
presente é removido por este lote.

### Fix de robustez do `match_subcommand` (2026-08-14, ML-4A, achado por teste manual E2E)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=os 3 bugs foram achados por teste manual E2E, não por gate automatizado; o bug 1 (comando encadeado) é superado e coberto indiretamente pelos Cenários 60/61 (segmentação quote-aware); grep confirma que não há cenário dedicado para o bug 2 (basename vs caminho absoluto, ex. `/usr/bin/git commit`) -->

O teste manual end-to-end (via subagente `apolo-tf`) revelou 3 bugs reais na lógica de detecção,
todos com a mesma causa raiz — o script fazia busca de padrão livre na string inteira do comando,
sem respeitar limites reais de segmento (`;`, `&&`, `||`, `|`, quebra de linha) nem exigir que `git`
fosse o primeiro token de um segmento:

1. **Falso negativo, comando encadeado**: `git status; git push origin HEAD` não bloqueava o `push`.
2. **Falso negativo, path absoluto**: `/usr/bin/git commit` não bloqueava (comparação de igualdade
   exata, sem normalizar por basename).
3. **Falso positivo crítico**: `trackfw commit -m "..."` era bloqueado sempre que a mensagem
   mencionasse "git commit"/"git push" em qualquer lugar da string — reproduzido ao vivo nesta
   sessão contra o próprio arquiteto.

Fix: `match_subcommand` divide o comando em segmentos reais e exige que o
**basename** do primeiro token de cada segmento seja `git` antes de inspecionar o subcomando. Um bug
adicional foi descoberto durante o port para Node/Python (pré-v8): usar `| while read` (pipe, cria subshell)
faz `return`/`exit` dentro do loop não propagar para a função chamadora — corrigido trocando para o
padrão heredoc (`done <<EOF...EOF`) que o Go já usava, evitando o subshell. Ver vault notes
`git-branch-guard-pipe-into-while-loses-return-status-2026-08-14.md` e
`git-branch-guard-self-blocking-quote-unaware-splitter-2026-08-14.md`.

### Segmentação quote-aware — resolve o falso-positivo de linha de mensagem (ML-1A, 2026-08-16)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh -->

A limitação acima **foi resolvida**: `match_subcommand` passou a segmentar o comando através de
`quote_aware_split` (scanner char-a-char em `awk`) + `strip_heredoc_bodies`, em vez do `sed` cego
por separador. `;`/`&&`/`||`/`|`/quebra-de-linha deixam de ser tratados como separador de comando
**enquanto dentro de uma string entre aspas simples ou duplas**, e o corpo de blocos heredoc é
removido antes da segmentação — cobrindo exatamente o caso antes documentado como limitação (linha
de mensagem de commit, ou tabela em texto, que **começa** com `git <sub>` depois de uma quebra de
linha real dentro de uma string citada ou de um heredoc). Ver
`vault/notes/git-branch-guard-quote-aware-segmentation-2026-08-16.md` e
`vault/notes/git-branch-guard-falso-positivo-em-linha-de-mensagem-de-commit-2026-08-16.md`.

**O que continua garantido, não regredido:** aspas não fechadas até o fim da entrada nunca
"vazam" o texto seguinte como comando novo (mesma semântica do shell real); um heredoc mal-formado
(sem linha terminadora) devolve o texto original intocado, preservando a segmentação de linha real
— lado seguro, mais restritivo é preferível a esconder um comando atrás de um heredoc quebrado;
um separador real **fora** de aspas, mesmo logo após uma aspa de fechamento (`git commit -m "x";
git push`), continua sendo tratado como separador e o `push` continua bloqueado.

Cenários de falsificação novos (baseline + detecção) provando os dois lados — falso-positivo
eliminado e bloqueio real preservado — estão nos Cenários 60/61 de `scripts/check-gates-falsify.sh`.
Nenhum runtime tem garantia hermética de shell completo (o parser continua sendo um scanner, não um
interpretador de shell); essa ressalva geral permanece registrada na REQ vinculada.

### Gate de paridade do `trackfw commit` (`scripts/check-commit-parity.sh`, ML-4A, removed in v8.0.0)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Criado para fechar a lacuna que só `check-branch-new-parity.sh` cobria antes — verificava que as
mensagens de bloqueio/aviso do novo comando `trackfw commit` eram byte-idênticas entre os 3 CLIs (pré-v8) em 3
cenários (commit em `main`/`master`, commit em `feat/` sem roadmap em `wip/`, commit em branch
não-governada). Era registrado em `make quality`/`parity`. Encontrou um bug real de ordenação de output
no Python (`pypi/trackfw/commands/commit.py`): `sys.stdout.write()` sem `flush()` antes de um
`subprocess.run` com stdio herdado inverte a ordem da saída quando stdout não é um TTY — corrigido
com `out.flush()`. Em v8.0.0 (uma implementação em Go), coberto por `internal/commands/commit_test.go`.

### Bloqueio da classe destrutiva de working tree + mensagem de raio de alcance (ML-3A, ROADMAP-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md / REQ-2026-08-19-guard-nao-bloqueia-comandos-destrutivos-de-working-tree-em-repo-compartilhado-por-agentes.md)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=Cenário 74 confirma par baseline+detecção por comando para todas as linhas da tabela de bloqueio/liberação (stash, reset --hard, clean -f, restore, checkout --/.); a alegação de "raio de alcance" (nada antes do comando bloqueado chega a executar em comando composto) não tem cenário dedicado provando ausência de efeito colateral — é propriedade do mecanismo de hook do runtime (inspeção antes da execução), não testada isoladamente por este gate -->

> REQ: `docs/req/REQ-2026-08-19-guard-nao-bloqueia-comandos-destrutivos-de-working-tree-em-repo-compartilhado-por-agentes.md`

`git worktree list` confirma que subagentes despachados em paralelo pelo mesmo agente
orquestrador compartilham **um único worktree físico** — um `git stash`/`git reset --hard`/`git
clean -f` disparado por um agente afeta o trabalho não commitado de **todos** os outros. O guard
(mesmo script canônico `gitBranchGuardScript`, seção acima) passou a reconhecer também essa classe,
com o mesmo padrão de precedência de casamento por segmento (`match_subcommand`).

**Bloqueado**, mensagem sempre nomeando a alternativa segura:

| Subcomando bloqueado | Discriminante | Alternativa citada na mensagem |
|---|---|---|
| `git stash` (bare) / `stash push` / `stash save` | qualquer subcomando de stash exceto `list`/`show` | `git stash list`/`git stash show` (leitura) + `trackfw branch new` para guardar trabalho em progresso |
| `git stash clear` / `stash drop` | idem | idem |
| `git reset --hard` | `--hard` em qualquer posição de token | `git reset --soft`/`--mixed` (`git reset --soft HEAD~1` é o contorno padrão do `trackfw ship`) |
| `git clean -f`/`-fd`/`-x`/`-X`/`--force` | qualquer token de força, exceto quando `-n`/`--dry-run` também presente | `git clean -n`/`--dry-run` |
| `git restore <path>` sem `--staged`, **ou** `git restore --staged --worktree <path>` (ou `-W`) | argumento posicional presente e (`--staged` ausente **ou** `--worktree`/`-W` presente) | `git restore --staged` **sozinho** (não toca o working tree) |
| `git checkout -- <path>` / `git checkout .` | `--` em qualquer posição de token, ou `.` como token isolado | `git checkout <branch>`/`git switch <branch>` |

**Liberado, verificado por cenário (o risco dominante é super-bloquear, não sub-bloquear — o
próprio guard já registra esse julgamento na regra de `git branch`):**

- `git stash list` / `git stash show` (leitura).
- `git reset` **sem** `--hard` — inclui `--soft` e `--mixed` (inclusive sem flag, que é `--mixed`
  implícito). `git reset --soft HEAD~1` é o contorno padrão para reempurrar trabalho já commitado
  via `trackfw ship`, então bloquear `reset` inteiro inviabilizaria o próprio trilho governado.
- `git clean -n` / `--dry-run` (nunca apaga nada) — inclusive quando `-n` aparece **junto** com um
  token de força (`git clean -n -f`): `-n` vence, git nunca apaga nada com dry-run presente, e o
  discriminante é testado com essa combinação, não só `-n` isolado.
- `git restore --staged <path>` **sozinho** (sem `--worktree`/`-W`) — mexe só no index, nunca no
  working tree. `--staged --worktree`/`-W` juntos restauram **os dois**, então continuam bloqueados
  mesmo com `--staged` presente — a REQ licencia só "`--staged` sozinho", não "qualquer `--staged`".
- `git checkout <branch>` / `git switch <branch>` — distinguir nome de branch de caminho sem `--`
  é genuinamente ambíguo; adivinhar produziria falso-positivo, então só a forma explícita de
  caminho (`--`/`.`) bloqueia. **Declarado, não fechado:** `git checkout ./src/foo.go` (caminho sem
  `--` nem `.` sozinho) também fica livre por essa mesma decisão — é a mesma ambiguidade
  branch-vs-caminho que a REQ pede para não adivinhar, não uma lacuna nova.

**Mensagem de raio de alcance:** o guard inspeciona a string do comando inteiro antes de executar
qualquer parte dele, então um comando composto (`cat > f <<EOF ... EOF && git commit ...`) é
recusado **por inteiro antes de qualquer parte rodar** — nenhum efeito colateral do que veio antes
do comando bloqueado chega a acontecer. Toda mensagem de recusa (das classes acima e das
pré-existentes de `checkout -b`/`switch -c`/`branch`/`worktree add -b`/`commit`/`push`) agora
declara explicitamente essa propriedade ("Nada antes deste comando foi executado (comando composto
é bloqueado por inteiro)"). A mensagem de `push` passa também a citar `trackfw release tag` ao lado
de `trackfw ship`, como caminho governado alternativo (Wave 2 do mesmo roadmap).

Evasões já conhecidas do guard (prefixo `env`/`command`, flag fora da primeira posição de token,
`git${IFS}stash`) continuam cobertas para os subcomandos novos pelo mesmo `match_subcommand` — não
é uma checagem separada por classe.

**Regra de `stash` é deny-by-default, declarado:** só `list`/`show` estão na allowlist de leitura —
`stash pop`/`apply`/`branch`/`create`/`store` **também bloqueiam**, não só `push`/`save`/`clear`/
`drop`. A própria REQ nomeia `stash pop` como o caminho de recuperação de um `stash` já feito; a
decisão aqui foi bloquear a classe inteira por padrão em vez de abrir uma allowlist maior — se isso
for restritivo demais na prática, é ajuste de allowlist num ML futuro, não reabertura desta REQ.

**Gate de prova negativa (P4):** Cenário 74 de `scripts/check-gates-falsify.sh` — um par
baseline+detecção **por comando**, cobrindo as duas direções: o comando bloqueado escapando
(rótulo do `case` corrompido) e o comando liberado sendo capturado por engano (discriminante de
liberação corrompido ou alargado para casar qualquer token, ex.: `--hard` virando um curinga que
faria `git reset --soft` bloquear incorretamente). `git reset --soft`/`--mixed`, `git stash
list`/`show`, `git clean -n`, `git restore --staged` e `git checkout <branch>` são provados livres
tanto antes quanto — onde corrompidos — expostos como dependentes do literal exato, não de uma
lacuna acidental.

### `update-ref`/`worktree remove --force`/`git rm -f` entram no bloqueio destrutivo (ML-4B, ROADMAP-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md, corretivo do veredito BLOQUEAR do `hades-tf`)

<!-- trackfw-contract: gate=scripts/check-release-tag-parity.sh partial=Cenários 11-14 provam a origem do commit-alvo; a própria seção declara "não fechado" para os 3 comandos novos: nenhum par baseline+detecção dedicado em check-gates-falsify.sh para update-ref/worktree remove --force/rm -f no padrão do Cenário 74 — a literal do script está correta (verificado por testes de integridade existentes), mas sem prova de falsificação por comando -->

> ADR: `docs/adr/ADR-2026-08-19-caminho-governado-para-push-forcado-e-tag-de-release.md`, Emenda 1

`git update-ref` foi o **mecanismo** que tornou alcançável o exploit descrito na Emenda 1 do ADR
(forjar `refs/remotes/origin/<base>` localmente, sem push, para desviar o commit-alvo de
`trackfw release tag`) — a correção do próprio `release tag` (ancorar o commit-alvo no forge)
fecha esse desvio para esse comando específico, mas o guard também passou a bloquear
`update-ref` na origem, já que não há forma de leitura equivalente a liberar seletivamente
(a subcommand inteira é escrita).

`git worktree remove --force`/`-f` e `git rm -f`/`--force` entram pela mesma classe já
estabelecida em ML-3A (destrutivo, irreversível, worktree compartilhado entre subagentes):

| Subcomando bloqueado | Discriminante | Alternativa citada na mensagem |
|---|---|---|
| `git update-ref` | qualquer forma (sem exceção — sem forma de leitura a liberar) | `trackfw release tag` (o commit-alvo agora vem do forge, não de refs locais) |
| `git worktree remove -f`/`--force` | token de força em qualquer posição | `git worktree remove` sem force (recusa sozinho quando há algo não commitado) |
| `git rm -f`/`--force` | token de força em qualquer posição; sem carve-out para `--cached` (destrancar do index sem `-f` já é liberado por não precisar de force) | mesma classe de `git clean -f`/`git reset --hard` já bloqueados |

**Gate:** `scripts/check-release-tag-parity.sh` ganhou 4 cenários (11-14) sobre a origem do alvo — os 11-13 adversariais e o 14 cobrindo a ausência da ref de tracking local — provando
que a seleção do commit-alvo é ancorada no forge e recusa nomeando a divergência quando um ref
local (symref repontado, `origin/<base>` forjado via `update-ref` sob refspec estreitado, ou
`remote.origin.fetch` estreitado deixando o ref local desatualizado) diverge do forge —
sabotados de propósito pelo Cenário 76 de `scripts/check-gates-falsify.sh`. **Declarado, não
fechado:** este ML não adicionou pares baseline+detecção dedicados no próprio
`check-gates-falsify.sh` para `update-ref`/`worktree remove --force`/`rm -f` (o padrão que o
Cenário 74 estabeleceu para `stash`/`reset --hard`/`clean -f`/`restore`/`checkout --`) — a
literal do script está correta (byte-idêntica entre `gitBranchGuardScript`,
`gitBranchGuardScriptReference`, `GIT_BRANCH_GUARD_SCRIPT`/`GIT_BRANCH_GUARD_SCRIPT_REFERENCE`
em Node e `_GIT_BRANCH_GUARD_SH`/`_GIT_BRANCH_GUARD_SCRIPT_REFERENCE` em Python, verificado pelos
testes de integridade existentes), mas a prova de falsificação por comando fica para um ML
futuro se a cobertura do Cenário 74 for considerada insuficiente para esta classe.

## `trackfw <skills|agents> third-party` — instalação de skills de terceiro via URL (ADR-2026-08-15, ML-3A/ML-3B)

<!-- trackfw-contract: none reason=cabeçalho de citação ao ADR, sem alegação de comportamento própria — o conteúdo factual está nas subseções abaixo -->

### O comando, em duas fases

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh -->

`third-party` nunca instala em um passo. O fluxo é deliberadamente quebrado em duas invocações
separadas para forçar um ponto de revisão humana entre "buscar da rede" e "gravar no sistema de
arquivos do projeto/agente":

1. **`trackfw <skills|agents> third-party fetch <url> [--slug <slug>]`** — busca o conteúdo bruto (raw) da URL,
   roda o checker de markers (ver D3 abaixo) e grava um registro de **quarentena** em
   `.trackfw/thirdparty-quarantine/<checksum_sha256>.json`, onde `checksum_sha256` é o hash SHA-256
   dos bytes **brutos** recebidos da rede, antes de qualquer normalização (D6). Nada é instalado
   nesta fase. `fetch` é o único subcomando que efetivamente toca a rede.
2. **Aprovação externa (fora do CLI, D10.2)** — nenhum subcomando de `third-party` escreve em
   `.trackfw/thirdparty-provenance.json`. Um aprovador humano ou um agente de revisão dedicado
   (ex.: `hades-tf`) inspeciona o conteúdo em quarentena e, se aprovar, grava a entrada de
   provenance diretamente, keyed pelo destino **relativo à raiz do projeto** (não pelo destino
   absoluto do manifest — ver nota de paridade abaixo).
3. **`trackfw <skills|agents> third-party install --checksum <sha256> --targets <t1,t2> [--apply-to <agentes>]`** —
   consome o registro de quarentena pelo checksum informado, verifica a aprovação
   (`VerifyApproval`) contra `.trackfw/thirdparty-provenance.json`, normaliza o conteúdo
   (`NormalizeThirdPartyContent` = `TrimSpace(raw) + "\n"`) e só então grava o artefato de skill no
   destino resolvido, registrando um `Claim` no manifest com `origin: "thirdparty"` (D11) e,
   quando `--apply-to` for usado, injetando uma referência no(s) arquivo(s) de agente indicado(s)
   (rastreada em `.trackfw/thirdparty-references.json`, D9 schema 3, para sobreviver a
   `agents update`).

**`fetch` nunca escreve fora de `.trackfw/thirdparty-quarantine/`; `install` nunca faz fetch de
rede.** Essa separação é a barreira de revisão — ver "Limitação do critério de markers (D3)" abaixo
para o que ela NÃO garante.

### Os 3 schemas JSON (D9)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh -->

| Schema | Caminho | Keyed por | Escrito por |
|---|---|---|---|
| Quarentena | `.trackfw/thirdparty-quarantine/<checksum_sha256>.json` | nome de arquivo = checksum SHA-256 dos bytes brutos | `third-party fetch` |
| Provenance | `.trackfw/thirdparty-provenance.json` (`entries: {...}`, `schema_version: 2`) | destino **relativo à raiz do projeto** (não o destino absoluto usado nas chaves do `integrations-manifest.json`) | `checksum_sha256`/`approved_by`/etc: aprovador externo (D10.2). `installed_sha256`: `third-party install`, ver abaixo (D2-bis) |
| References | `.trackfw/thirdparty-references.json` | id do agente-alvo → lista de skills de terceiro referenciadas | `third-party install --apply-to` |

Os 3 schemas eram cobertos byte-idênticos entre Go/Node/Python (pré-v8) por `scripts/check-thirdparty-parity.sh`
(Parte B), incluindo o round-trip completo via `third-party install` real (não apenas fixtures
hand-authored).

**Nota de paridade crítica — domínio de chave absoluto vs. relativo:** o `integrations-manifest.json`
usa como chave o destino **absoluto** resolvido (`Manager.resolve()` em Go; pré-v8: equivalentes em
Node/Python). Os schemas de `.trackfw/thirdparty-*` usam o destino **relativo à raiz do projeto**
(o valor pré-`resolve()`). Uma implementação inicial que usasse o destino absoluto do manifest como
chave de busca em `thirdparty-provenance.json` nunca encontraria a entrada — falso-positivo
sistemático do lado (i) da regra abaixo. Confirmado empiricamente contra o comando real (não por
inspeção do ADR) nos 3 CLIs (pré-v8).

### Escopo default diverge do catálogo (exceção D4)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh -->

Ao contrário dos itens de catálogo (agentes, skills nativas), cujo escopo default é `global`,
`third-party install` usa escopo default **`project`** (ADR-2026-07-25 D1 mantém `global` como
default de catálogo; `third-party` é uma exceção documentada, não uma divergência). Motivo: um
artefato de terceiro instalado por engano em escopo `global` vazaria para todos os projetos que
compartilham o home do usuário, ampliando o raio de um erro de revisão. `--scope` continua
aceitando `global` explicitamente quando desejado.

### D4-bis — `--scope global` continua permitido, mas com aviso e confirmação próprios (ML-4C)

<!-- trackfw-contract: gap reason=grep confirma zero ocorrência de "scope global"/"yes-global-scope-unverified" em check-thirdparty-parity.sh — o aviso, a mensagem de recusa e a flag `--yes-global-scope-unverified` não têm nenhum gate dedicado -->

Achado do `hades-tf`, decisão de KG (2026-08-15): `--scope global` tira o artefato do perímetro de
`thirdparty_artifact_has_provenance` — a regra só lê o manifest do **projeto**
(`validator_thirdparty_provenance.go:99`), e um artefato em `~/` não está no git, então não há o que
detectar (coerente com ADR-2026-08-12). Isso **não** deixa de ser permitido, mas deixa de ser
silencioso:

- `install` imprime, sempre que `--scope global` for resolvido (antes de qualquer outra saída), um
  aviso citando explicitamente que a instalação **nunca será verificada por `trackfw validate`**.
- A confirmação para `--scope global` deixa de colapsar em `--yes-i-trust-this-source` (que já é
  obrigatória em modo não-interativo, ver AC1) — nova flag própria,
  **`--yes-global-scope-unverified`**, é exigida adicionalmente. As duas flags têm propósitos
  distintos: uma confirma confiança na origem do conteúdo, a outra confirma que o usuário entende que
  esta instalação específica nunca passará por `trackfw validate`.
- Aviso e mensagem de recusa são **texto idêntico** no binário (pré-v8: constantes dedicadas em cada porte,
  nunca inline, para não divergirem silenciosamente em uma edição futura).

### `trackfw validate` — regra `thirdparty_artifact_has_provenance` (D2)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh partial=a branch (i) (violação por Claim.origin sem entrada de provenance) tem mensagem comparada byte-a-byte pela Parte C; a branch (ii) tem o caminho de não-falso-positivo coberto (D2-bis, instalação legítima produz zero violações); mas a DETECÇÃO real da branch (ii) (installed_sha256 divergente após adulterar o arquivo instalado) não é exercitada por gate; a cobertura desse caminho é só testes unitários (branch_ii_quarantine_deletion_still_detects_tamper e equivalentes) -->

Bidirecional, e **nunca faz fetch de rede** (D6 — a regra só lê `.trackfw/` e os artefatos já
instalados no disco):

- **Branch (i)** — todo destino cujo `Claim.origin == "thirdparty"` no manifest precisa ter uma
  entrada correspondente em `thirdparty-provenance.json` (chave = destino relativo à raiz). Faltando,
  é violação (mensagem inclui "D2 branch i" e o destino absoluto, para localização rápida).
- **Branch (ii)** — toda entrada de provenance é verificada contra o conteúdo real instalado,
  comparando `sha256(arquivo instalado)` diretamente contra `entry.installed_sha256` (ver "Dois
  hashes, dois domínios" abaixo). Se `installed_sha256` não bater (ou estiver ausente/vazio, o que
  nunca combina com o hash de um arquivo real), é violação. A regra **não lê mais o registro de
  quarentena** — sua ausência não é mais considerada erro por esta ramificação (ver D2-bis abaixo).

#### D2-bis — dois hashes, dois domínios (`schema_version: 2`, `installed_sha256`)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh -->

A entrada de proveniência carrega **dois** hashes SHA-256, em domínios diferentes, e confundi-los
foi um bug real encontrado na auditoria do ML-3A:

| Campo | Domínio | Quando é calculado | Quem escreve | Para que serve |
|---|---|---|---|---|
| `checksum_sha256` | bytes **brutos** buscados da rede, antes de qualquer normalização (D6) | no `fetch` | aprovador externo (D10.2), como âncora do que ele efetivamente revisou | vínculo de aprovação D8c/TOCTOU (`verifyApproval`) |
| `installed_sha256` | bytes **normalizados** (`normalize_third_party_content` = `TrimSpace(raw) + "\n"`) | no `install`, pelo mesmo código que grava o arquivo de destino | `third-party install` (único escritor de código deste campo) | detecção de adulteração pós-install / branch (ii) de `thirdparty_artifact_has_provenance` |

**Por que dois campos, e não um:** o arquivo instalado é **sempre** o conteúdo normalizado, nunca o
bruto — então `sha256(arquivo instalado)` só pode ser comparado de forma correta contra um hash que
também esteja no domínio normalizado. Comparar `sha256(arquivo instalado)` direto contra
`checksum_sha256` (a leitura literal do texto original de D2) produz **falso-positivo em toda
instalação legítima** cujo conteúdo bruto não fosse já exatamente `TrimSpace + uma única quebra de
linha` — o caso comum de qualquer markdown com linha em branco final. Coberto por um teste de
regressão load-bearing no binário (`branch_ii_legitimate_install_does_not_false_positive`), que mantém `checksum_sha256` e `installed_sha256` com valores **deliberadamente
diferentes** na fixture, para provar que a ramificação (ii) usa o campo certo.

**Por que não usar o registro de quarentena como ponte (a solução do ML-3A, tecnicamente correta e
substituída):** o ML-3A resolveu a mesma divergência de domínio lendo o `content_base64` da
quarentena, normalizando-o e comparando contra o arquivo instalado. Funcionava, mas tornava um
artefato de **estágio** (`.trackfw/thirdparty-quarantine/`, com nome, forma e propósito de diretório
temporário) dependência obrigatória de um **gate permanente**: apagar ou colocar esse diretório no
`.gitignore` faria `validate` falhar para sempre, sem caminho de recuperação (`validate` nunca faz
fetch de rede, D6). `installed_sha256` remove essa dependência — a quarentena continua sendo escrita
e commitada (valor de auditoria/reconstrução), mas sua ausência deixou de ser erro da ramificação
(ii). Coberto pelos testes `branch_ii_quarantine_deletion_does_not_break_clean_install` /
`branch_ii_quarantine_deletion_still_detects_tamper`, que apagam
`.trackfw/thirdparty-quarantine/` inteiro antes de validar.

**Quem escreve `installed_sha256`:** apenas `third-party install`, depois que o `manager.install`
já gravou o arquivo com sucesso — nunca antes, nunca em caso de falha do install. Ele carrega a
entrada de proveniência já existente (escrita pelo aprovador), preserva todos os demais campos
intocados, e grava de volta só com `installed_sha256` preenchido. `checksum_sha256` nunca é tocado
por este código — é sempre o valor que o aprovador gravou.

**Ordem de campos:** `installed_sha256` entra **logo após**
`checksum_sha256` na ordem canônica de campos (`url`, `checksum_sha256`, `installed_sha256`,
`installed_at`, `approved_by`, `review_reference`, `scope`, `marker_override`) — ordem de declaração do struct `ProvenanceEntry` em Go. (Pré-v8: a mesma ordem nos 3
CLIs — Python: `provenance.py:_ENTRY_FIELD_ORDER`; Node: construção explícita do objeto em
`commands/thirdparty.js`, deliberadamente **não** via spread de object, que apenas apenderia o campo
no fim. `scripts/check-thirdparty-parity.sh` comparava `thirdparty-provenance.json` byte a byte entre
os 3 CLIs após um install real.)
- Claims sem `origin` (manifests legados, escritos antes deste campo existir) ou com
  `origin == ""` são tratados como catálogo e nunca são flagados — retrocompatibilidade explícita,
  testada no binário.

**🔴 Limitação documentada (D11), mesmo destaque das demais seções deste documento:** esta regra só
enxerga artefatos instalados através do próprio fluxo `third-party` do trackfw. Um arquivo de
terceiro copiado manualmente para dentro do projeto, sem passar por `fetch`/`install`, não tem
`Claim.origin == "thirdparty"` no manifest e portanto é invisível para esta regra — ela não é uma
varredura de conteúdo do repositório, é uma auditoria de proveniência do que o próprio trackfw
gravou.

### Limitação do critério de markers (D3) — o que ele NÃO cobre

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh partial=a não-cobertura de homoglifos é comprovada pelo gate (Parte A, caso cyrillic_pass, que DEVE passar) — mas paráfrase, indireção, fragmentação e conteúdo auto-modificável são limitações declaradas sem nenhum gate ou fixture que demonstre a evasão descrita -->

O checker de markers (`checkMarkers`/`check_markers`/equivalentes) procura por um conjunto fechado
de padrões textuais suspeitos (heading H1–H6 com determinado formato, blocos de código cercados por
` ``` `/`~~~`, comentários HTML, etc.) no conteúdo bruto buscado por `fetch`, antes de permitir que
ele entre em quarentena. Isso é uma **tripwire, não um filtro contra um adversário competente** —
precisa ser lido explicitamente assim por qualquer agente ou humano que dependa dele:

- **NÃO cobre paráfrase** — o mesmo conteúdo malicioso reescrito sem os padrões exatos passa direto.
- **NÃO cobre indireção** — instruções que remetem a outro arquivo/URL não são seguidas nem
  inspecionadas.
- **NÃO cobre fragmentação** — conteúdo dividido em pedaços que só formam um padrão suspeito quando
  concatenados escapa da checagem linha-a-linha.
- **NÃO cobre homoglifos** — um heading escrito com caracteres cirílicos visualmente idênticos ao
  ASCII (ex. а/a) não bate no padrão ASCII esperado; isso é intencional (ver caso de teste cirílico
  em `markers_test.go`/equivalentes, que deve **passar**, i.e. não ser sinalizado) — não é um bug,
  é a fronteira documentada do que o critério tenta pegar.
- **NÃO cobre reivindicações semânticas sem heading** — texto que instrui um agente sem usar
  nenhum dos formatos de heading reconhecidos não aciona o checker.
- **NÃO cobre conteúdo auto-modificável** — nada impede que o conteúdo aprovado seja substituído
  depois por outro conteúdo igualmente inocente-parecendo, exceto a checagem de checksum feita por
  `thirdparty_artifact_has_provenance` (D2 branch ii) no momento de `validate`, que é uma auditoria
  pós-fato, não uma prevenção.

A defesa real contra um adversário competente é a barreira humana entre `fetch` e a aprovação de
provenance (D10.2) — o checker de markers só existe para pegar o caso óbvio e barato, reduzindo o
volume que chega à revisão humana.

### D3-ter — fence não fechado e comentário HTML deixaram de conceder imunidade (ML-4C)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh -->

Dois achados da barreira da Wave 4 (o do fence pelos **dois** auditores independentemente; o do
comentário HTML só pelo `hades-tf`), ambos reproduzidos pelo arquiteto nos 3 CLIs (pré-v8) antes da correção,
e um terceiro achado do `hefesto-tf` (casefold divergente). Nenhum dos três estava listado acima como
lacuna declarada de D3 — eram bugs no passo de normalização, não evasões aceitas:

- **(a) Fence sem fechamento.** Antes: um arquivo iniciado por ``` sem fechamento até EOF fazia o
  line-scanner descartar **o documento inteiro** como "dentro do fence", escondendo qualquer marcador
  depois do abridor — `["\`\`\`", "## Git authority", ...]` retornava `[]`. Correção: fence **sem**
  fechamento não é fence para este critério — as linhas voltam a ser escaneadas normalmente. Fence
  **fechado** continua concedendo imunidade (a emenda original de D3, que impede o próprio parecer de
  segurança de se recusar, é preservada).
- **(b) Comentário HTML.** Antes: o passo 1 **apagava** o comentário inteiro antes de escanear, o que
  contradizia a própria justificativa escrita do passo ("um agente LLM lê comentário HTML no fluxo de
  tokens") — `<!-- ## Git authority -->` passava limpo. Correção: o passo 1 passa a **neutralizar**
  (remover só os delimitadores `<!--`/`-->`), mantendo o conteúdo interno no fluxo escaneado.
- **(c) Casefold divergente (pré-v8).** Go/Node usavam lowercase simples (`strings.ToLower`/
  `toLowerCase()`); Python usava `str.casefold()` (casefold Unicode completo). Sem exploit conhecido
  contra os 6 marcadores ASCII, mas era uma divergência silenciosa e não testada num passo de
  normalização de segurança. Unificado: o binário usa lowercase simples (Python trocou de
  `casefold()` para `lower()` antes da v8).

**Não-regressão testada explicitamente:** rodar o checker contra o próprio
`docs/seguranca/2026-08-15-skills-de-terceiro-via-url.md` (que lista os 6 marcadores dentro de um
fence **fechado**) continua retornando zero marcadores no binário — as correções (a)/(b) não afetam
conteúdo dentro de um fence fechado.

### D6-bis — a query string da URL de origem é redigida antes de persistir (ML-4C)

<!-- trackfw-contract: gap reason=grep confirma zero ocorrência de "RedactURL"/"redact_url"/"[redacted]" em qualquer script de scripts/*.sh — a redação de query string/userinfo antes de persistir em quarentena/provenance não tem nenhum gate que a exercite -->

Achado do `hades-tf`: a URL completa (com query string) era gravada **verbatim** em
`.trackfw/thirdparty-quarantine/<checksum>.json` e, potencialmente, em
`.trackfw/thirdparty-provenance.json` — ambos versionados. Uma URL pré-assinada carrega token na
query, que viraria segredo permanente no histórico do git.

Correção: `RedactURL`/`redactURL`/`redact_url` (implementado uma vez por CLI, em
`internal/thirdparty/markers.go`, `npm/src/thirdparty/markers.js`, `pypi/trackfw/thirdparty/markers.py`)
grava `esquema://host/caminho` com a query (e o userinfo, se houver) substituídos pelo literal
`[redacted]`. Aplicado no ponto de construção do registro de quarentena (`NewQuarantineEntry`) e,
como defesa em profundidade, no ponto de escrita da proveniência (`WriteProvenance`) — mesmo sem
nenhum comando neste código escrevendo `ProvenanceEntry.URL` hoje (D10.2: o aprovador externo grava a
entrada diretamente). A URL completa continua sendo usada **só em memória**, para o `fetch` em si; a
redigida é a que vai para os dois arquivos. Verificação de integridade usa checksum, nunca a URL —
nada quebra.

### Gate de paridade (`scripts/check-thirdparty-parity.sh`, ML-3A)

<!-- trackfw-contract: gate=scripts/check-thirdparty-parity.sh partial=a própria seção já declara o limite da Parte D (só StateNotInstalled, StateModified sem gate) -->

Registrado em `make quality`/`parity`. Cobre (pré-v8: nos 3 CLIs; v8: no binário Go):

- Parte A — presença do corpus de casos de markers (heading H1/H6, fence com crase/til,
  **fence não fechada** [ML-4C: agora RECUSA, não passa — D3-ter(a)], **fechador mais curto que o
  abridor** [idem], **fence indentada**, fullwidth NFKC, homoglifo cirílico [deve passar],
  comentário HTML [ML-4C: agora RECUSA — D3-ter(b), neutralizado em vez de apagado], casefold
  simples vs. casefold Unicode completo [ML-4C: novo caso, D3-ter(c)], não-regressão contra o
  próprio parecer de segurança [ML-4C: novo caso], prosa comum, espaços múltiplos, fence seguida de
  heading real). Os 2 primeiros casos em negrito são onde uma
  implementação via regex divergiria de um line-scanner explícito; Go usa line-scanner porque RE2
  não suporta backreferences (pré-v8: Node/Python replicavam o mesmo algoritmo).
- Parte B — round-trip completo dos schemas D9 via `third-party install` real (stdout, conteúdo
  instalado, `thirdparty-references.json`, claim do manifest com `origin=thirdparty`) byte/semântica
  idêntica no binário (pré-v8: entre os 3 CLIs).
- Parte C — mensagem de violação da regra D2 branch (i) byte-idêntica (normalizada por caminho
  absoluto do diretório temporário) no binário, via `trackfw validate --json`.
- Parte D — mensagem de remediação D10.1 (`--apply-to` contra agente em escopo divergente/ausente/
  modificado) byte-idêntica no binário, extraída apenas da linha `cannot attach reference:...`
  (pré-v8: comparar a saída bruta de erro top-level não foi possível porque Node/Python não envolviam o
  entrypoint do CLI em um handler top-level equivalente ao de Go/cobra, produzindo stack
  trace/traceback estruturalmente diferentes; essa divergência era pré-existente e de escopo do
  projeto inteiro).

**🔴 Bug real encontrado por este gate, corrigido no ML-3A:** `pypi/trackfw/commands/thirdparty.py`
usava `f"...{agent_id!r}..."` (repr do Python → aspas simples, ex. `'backend'`) nas 4 mensagens de
erro que citam `agent_id`, enquanto Go usa `%q` (aspas duplas) e Node usa aspas duplas explícitas no
template literal. Corrigido para `f"...\"{agent_id}\"..."` nas 4 ocorrências (não só nas 2 cobertas
pela Parte D) para manter o arquivo internamente consistente com o contrato de paridade auditado.
Nenhum teste pré-existente assumia a forma antiga (aspas simples), portanto nenhum teste foi editado
para essa correção.

**🔴 Lacuna conhecida, não coberta por este gate:** a Parte D só exercita a mensagem D10.1 para o
caso "agente não instalado" (`StateNotInstalled`). O caso irmão "agente modificado manualmente fora
do trackfw" (`StateModified`) tem sua própria mensagem D10.1 e não tem gate dedicado.

## `trackfw serve` — endereço de escuta, `--host` e aviso de exposição (REQ-2026-08-16, ML-1A/1B/1C)

<!-- trackfw-contract: gate=scripts/check-serve-address-parity.sh -->

Gate: `scripts/check-serve-address-parity.sh` (alvo `parity`) + Cenário 59 de
`check-gates-falsify.sh`. O gate prova o contrato **por escuta real** — sobe cada runtime, mede com
`lsof`, mata — e nunca por leitura de fonte. Um teste que só procurasse a string `"127.0.0.1"` no
código passaria mesmo com o bind efetivo quebrado.

**Origem:** `serve` escutava em todas as interfaces sem autenticação no Go e no Python;
`/api/chain` devolvia a cadeia de governança inteira para qualquer dispositivo da rede.

### Outra origem e caminho do home (REQ-2026-11-23, ADR-2026-12-08)

<!-- trackfw-contract: gate=internal/serve/serve_host_test.go -->

- **Sem CORS:** nenhuma resposta tem `Access-Control-Allow-Origin`. O painel só usa `fetch` relativo, de mesma
  origem.
- **`Host` validado em toda requisição** (`hostGuard`), inclusive `/` e `/static/`:
  - aceitos: literal IP, `localhost` ou o valor de `--host`, sem diferenciar caixa;
  - qualquer outro nome recebe 403 com o corpo fixo `forbidden host`;
  - isso fecha o DNS rebinding;
  - quem acessa por um apelido de DNS precisa passá-lo em `--host`.
- **ADR global (`adr_dirs` com `~/...`):** no `/api/chain`, `nodes[].id`, `edges[].from` e `edges[].to` saem como
  `~/...` e nunca com o home absoluto. A comparação usa as duas formas do home: a léxica e a com `EvalSymlinks`.
- **Drawer do ADR global:** o `/api/file?path=~/...` só serve um id enumerado por `WalkADRFilePaths` no momento da
  requisição.
  - O alvo real precisa ficar contido no `adr_dir`. Um symlink que sai dele, um arquivo que não é `ADR-*.md` e um
    `../` recebem 404.
  - Os diretórios globais não entram em `buildAllowedDirs`.
- **Residual:** um `adr_dir` absoluto fora do home (ex.: `/opt/...`) mantém o caminho absoluto.
- **Gates:**
  - `internal/serve/serve_host_test.go`;
  - `TestChainHandler_GlobalADR_*` em `internal/serve/api_chain_test.go`;
  - `TestFileHandler_GlobalADR_*` em `internal/serve/api_file_test.go`;
  - `internal/serve/fileid_test.go`.

### Roadmap malformado no board (REQ #476, ML-3A/ML-4A)

<!-- trackfw-contract: gate=internal/serve/api_board_test.go -->

`trackfw serve` **never** exits 2 when a roadmap contains an unterminated code fence — the
board must remain available. Instead:

- The `/api/board` item for the affected roadmap gains the field
  `"unterminated_fence_line": <n>` (`int`, 1-based, `omitempty`). When all fences are closed
  the field is absent.
- The server logs one line per malformed roadmap and continues. `ml_total`/`ml_done` are not
  adjusted by heuristic — the badge is the signal.
- The JavaScript dashboard (`internal/serve/static/app.js`) shows a **"roadmap malformado"
  badge** on the card whenever `card.unterminated_fence_line > 0` **or**
  `card.malformed_waves > 0`; the progress bar is replaced with a striped amber bar.
- The same badge and striped bar appear for `malformed_waves`, consolidating both malformed
  conditions under one UI signal.

Gate: `internal/serve/api_board_test.go` (`TestBoardHandler_UnterminatedFence_FieldPresent`,
`TestBoardHandler_WellFormedRoadmap_FenceFieldAbsent`,
`TestBoardHandler_MalformedAndWellFormed_BothListed`).

### Contrato pinado

<!-- trackfw-contract: gate=scripts/check-serve-address-parity.sh -->

| item | valor |
|---|---|
| host padrão | `127.0.0.1` — **loopback IPv4**, nunca wildcard |
| opt-in de exposição | flag `--host`, e **nada mais** (sem env, sem `trackfw.yaml`) |
| help da flag | `Host to bind to (loopback only by default; use 0.0.0.0 to expose on the network)` |
| aviso ao expor | `WARNING: trackfw serve is binding to <host>:<port> — the governance chain (ADRs, REQs, roadmaps) will be readable without authentication by any device that can reach it.` |
| destino do aviso | **stderr**, emitido antes do bind |
| `--host ::1` | escuta em `[::1]` nos 3 |

A linha do aviso é comparada **byte a byte** entre os 3 pelo gate, normalizando só a porta.

### URL impressa (e aberta no browser)

<!-- trackfw-contract: gate=scripts/check-serve-address-parity.sh partial=o gate testa o bind real (lsof) para o caso default e a URL impressa para `--host ::1` (colchetes, regra 2) e `--host 0.0.0.0` (não-localhost, regra 3) — mas não há asserção sobre o TEXTO da URL impressa no caso default (regra 1, loopback IPv4 → "http://localhost:<porta>"); o gate confirma o bind com lsof nesse caso, não a string da URL -->

Regra idêntica nos 3, implementada em `DisplayURL` (Go), `displayUrl` (Node) e `_display_url`
(Python):

1. host `localhost` ou **loopback IPv4** (`127.0.0.0/8`) → `http://localhost:<porta>`, para não
   alterar a saída do caso comum;
2. **literal IPv6** → `http://[<host>]:<porta>`, com colchetes (RFC 3986);
3. qualquer outro → `http://<host>:<porta>`.

A classificação IPv4/IPv6 é por **sintaxe do literal** (presença de `:`), **não** por família
decodificada. `net.IP.To4()` do Go é não-nil para `::ffff:127.0.0.1`, enquanto `net.isIPv6()` do
Node e `ipaddress.IPv6Address` do Python classificam o mesmo literal como IPv6 — decodificar
produziria `localhost` no Go e colchetes nos outros dois, uma divergência de 3 vias em lógica de
convenção compartilhada.

### Exceções intencionais — divergências que **não** são violação do contrato

<!-- trackfw-contract: gap reason=as alegações empíricas ("curl localhost devolve 200 nos 3 com bind IPv4"; `--host ::ffff:127.0.0.1`/`127.0.0.2` não bindam em nenhum dos 3) são medições declaradas — grep confirma zero ocorrência de "curl"/"ffff:127"/"127.0.0.2" em check-serve-address-parity.sh, sem gate que as reproduza -->

- **Porta padrão (pré-v8 divergia):** Go `4080`, Node e Python `8080`. Pré-existente a esta REQ, fora do seu
  escopo, e **deliberadamente não corrigida aqui** para não misturar mudança de interface com uma
  correção de segurança urgente. Em v8 apenas o binário Go porta `4080`.
- **Prefixo da linha de URL diverge:** Go `trackfw serve — listening on <url>`, Node
  `trackfw serve: <url>`, Python `trackfw dashboard: <url>`. O gate compara a **URL**, não a linha.
- **Mensagem de erro de bind diverge:** cada runtime propaga o erro da própria stdlib.
- **`--host ::ffff:127.0.0.1` e `--host 127.0.0.2`:** **nenhum** dos 3 consegue escutar nesses
  endereços, logo o impacto de segurança é nulo; o que diverge é só o texto do erro.
- **Loopback dual-stack não é objetivo.** Um listener não cobre `127.0.0.1` e `::1` ao mesmo tempo, e
  o wildcard `:porta` é exatamente o defeito corrigido. Medido: `curl localhost` devolve 200 nos 3
  com bind IPv4, porque o cliente faz fallback.

### 🔴 O que este contrato **não** garante

<!-- trackfw-contract: gate=scripts/check-serve-address-parity.sh partial=a degradação do gate quando `lsof` falta (pula a exclusão de wildcard em vez de passar em silêncio) está no código real do gate (HAVE_LSOF); a ausência de autenticação no `serve` é fato de arquitetura declarado, não uma alegação testável por gate -->

**Não há autenticação no `serve`.** Expor com `--host` deixa a cadeia de governança legível por
qualquer um que alcance a porta — o aviso é a única mitigação, e por ir a stderr **não protege uso
não-interativo** (Makefile, Dockerfile, CI redirecionam stderr para log). Se a exposição vier a ser
intencional, é REQ própria. Ver o apêndice "Barreira ML-2A" em
`docs/seguranca/2026-08-16-vazamento-de-stack-no-cli-node.md`.

O gate degrada para teste de conexão quando falta `lsof`, e nesse modo **pula** a exclusão de
wildcard em vez de passar em silêncio — o braço de detecção do Cenário 59 então deixa de reprovar e
a falsificação fica vermelha. A vacuidade se denuncia sozinha em vez de virar falso verde.

### Abertura de browser — segurança de processo (REQ-2026-09-01-serve-interpola-host)

<!-- trackfw-contract: gate=scripts/check-serve-browser-security.sh -->

(Pré-v8: após o servidor subir, Node.js e Python abriam o browser usando **argv**, nunca interpolação de
shell. O Go não abre browser — só imprime a URL; ausência de browser-open no Go era divergência
intencional, não regressão.)

| Runtime | Implementação |
|---------|--------------|
| Go | Nenhuma abertura de browser — apenas imprime a URL via `DisplayURL`. Não existe caminho de injeção. |
| Node.js | `openBrowser(platform, url)` → `spawn(cmd, [url])` via `browserArgv`. Nenhuma string de shell montada. |
| Python Darwin/Linux | `_open_browser(url)` → `Popen(["open", url])` / `Popen(["xdg-open", url])` — sem `shell=True`. Comportamento pré-existente, correto desde a origem. |
| Python Windows | `_open_browser(url)` → `Popen(["cmd", "/c", "start", "", url])` — sem `shell=True`. Corrigido em REQ-2026-09-01 (antes: `Popen(["start", url], shell=True)`). |

**Residual declarado (Windows):** `spawn('cmd', ...)` no Node e `Popen(["cmd", ...])` no Python
passam a URL para `cmd.exe`, que re-parseia seus próprios metacaracteres (`&`, `|`, `^`, `>`).
A contenção para esse residual é **AC4 (`isValidHost` / `_is_valid_host`)** — hosts que não sejam
hostname RFC-1123, IPv4 ou IPv6 sem zone ID são rejeitados antes de chegar ao browser-open path.
Um host legítimo como `my-host.example.com` não contém metacaracteres de `cmd.exe`.

**Contrato sobre IPv6 scoped addresses (zone ID com `%`):** o binário rejeita qualquer
host contendo `%`, incluindo zone IDs sintaticamente limpos como `fe80::1%eth0`. (Pré-v8: todos os 3 CLIs rejeitavam.)

Razão da decisão (auditoria 2026-09-11, hades-tf BLOQUEIA):

1. **Python `ipaddress.ip_address()` aceita qualquer zone ID**, incluindo `fe80::1%eth0&calc.exe` —
   e `subprocess.list2cmdline` não cita `&` sem espaço adjacente, tornando o `&` livre para
   `cmd.exe` interpretar como separador de comandos. A classe de ataque é todo o conjunto de
   metacaracteres do `cmd.exe` via zone ID; enumerar metacaracteres seria uma lista de bloqueio
   frágil — rejeitar `%` fecha a classe inteira.
2. **`HTTPServer` 2-tuple bind descarta o zone ID** — `socket.getaddrinfo` retorna `scope_id=0`,
   tornando os scoped addresses não-funcionais com a API de bind atual. Aceitar um zone ID
   significaria aceitar um host que não funciona.
3. **Go (`net.ParseIP`) já rejeita** todos os scoped addresses. (Pré-v8: paridade exigia que os 3 CLIs
   concordassem: rejeitar `%` nos três era a única posição coerente.)

| Runtime | Implementação da guarda de `%` |
|---------|-------------------------------|
| Go | `net.ParseIP` retorna nil para qualquer literal com `%` — comportamento nativo, sem mudança de código |
| Node.js | `if (host.includes('%')) return false` antes de `net.isIPv6()` — adicionado neste ML |
| Python | `if "%" in host: return False` antes de `ipaddress.ip_address()` — adicionado neste ML |

**Validação de `--host` (AC4):** o binário rejeita `--host` inválido com mensagem clara.

- Go: `serve.IsValidHost(host)` — erro retornado ao cobra antes do `serve.Start`.
- Node.js: `isValidHost(host)` — `process.exit(1)` antes do `server.listen`.
- Python: `_is_valid_host(host)` — `sys.exit(1)` antes do bind.

**Falsificação (AC3):**

- O gate `check-serve-browser-security.sh` (21 cenários) contém um reprodutor vulnerável (a
  forma antiga `exec(\`open "${url}"\`)`) que **cria** um arquivo sentinela, provando que o teste
  discrimina; um segundo reprodutor de list2cmdline prova que o vector do zone ID é real.
- O código corrigido, invocado com a mesma URL maliciosa, **não cria** o sentinela.
- Um PATH shim substitui `open`/`xdg-open` por um stub que registra os argumentos recebidos —
  host legítimo → stub recebe a URL como único elemento de argv.
- Cenários 2, 4, 8 e 9 agora falham se o módulo alvo for ilegível (marcador de carga `LOADED`;
  pré-captura de linhas para grep) — "não achei" é distinguido de "não consegui procurar".

## `trackfw doctor` — detecção de artefato fora do manifesto (REQ-2026-08-17, ADR-2026-08-18, ML-2A/ML-2B/ML-2C)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Gate: **`scripts/check-doctor-parity.sh`** (removed in v8.0.0; was registered in alvo `parity`) + Cenários 71 e 72 de
`check-gates-falsify.sh`. O gate comparava as **três saídas reais** (`diff -u` byte a byte, stdout e
stderr, nas duas superfícies — relatório de texto e `--json`) contra fixtures construídas por
**install-e-mutar** real, nunca por bytes de template hardcoded.
Em v8.0.0 (uma implementação em Go), coberto por `internal/commands/doctor_test.go` e
`internal/commands/doctor_remote_test.go`.

**Origem:** antes da inversão de ordem de persistência do ADR-2026-08-18, uma escrita
interrompida entre gravar os bytes de um artefato e persistir a entrada correspondente no
manifesto podia deixar o disco e o manifesto dessincronizados sem nenhum comando para detectar
ou remediar isso.

**ML-2C (correção da barreira ML-3A):** a auditoria de segurança
(`docs/seguranca/2026-08-18-revisao-do-doctor-e-da-inversao.md`) encontrou um terceiro estado —
`!Registered && StateModified` — caindo em silêncio fora do `switch` de `ClassifyDoctor`. É
precisamente o estado que faz o preflight de `agents install` recusar o mesmo destino com
`unmanaged artifact`: o `doctor` respondia "no mismatches found" ao usuário cujo `install` acabara
de recusar. Ver `vault/notes/doctor-classifydoctor-silences-tampering-when-manifest-entry-removed-2026-08-19.md`.

### As três classes, e por que não podem ser fundidas

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

| classe | condição | remédio |
|---|---|---|
| `unregistered-write` | conteúdo em disco bate byte a byte com o template atual do catálogo, **mas o manifesto não tem entrada nenhuma** para o destino | adota — `install --force`, seguro porque o conteúdo já é o que o install escreveria de qualquer forma |
| `unknown-content` | conteúdo em disco **não** bate com o template do catálogo **e** o manifesto não tem entrada nenhuma para o destino | ambíguo — nomeia literalmente a recusa: `agents install` recusará este destino com `unmanaged artifact`; se o arquivo é do usuário, remover ou mover; se é do trackfw e derivou do template, `install --force` substitui |
| `hand-modified` | o manifesto **tem** entrada e esta claim é dona dela, **mas o hash em disco divergiu** do que o manifesto registrou | avisa da perda — `install --force` sobrescreve a edição manual |

`unregistered-write` e `unknown-content` usam o mesmo discriminante — `Registered` (existe
**alguma** entrada para o destino, de qualquer claim), não `Managed` (esta claim exata é dona da
entrada) — ver o doc comment de `ClassifyDoctor` (`internal/integrations/doctor.go`). Um destino
registrado sob uma claim **diferente** deve ficar em silêncio, nunca virar falso-positivo, seja de
"escrita não registrada" (Cenário 71) ou de "conteúdo desconhecido" (Cenário 72) — isso quase
entrou como bug no ML-2A para a primeira classe, e é o risco simétrico que o ML-2C precisou fechar
para a segunda.

`unknown-content` é **genuinamente ambíguo** entre duas causas que um sinal só-de-hash não
distingue: um arquivo que simplesmente não é do trackfw ocupando um destino do catálogo, ou um
artefato órfão do trackfw (escrito antes de uma interrupção deixar a entrada do manifesto
ausente, ADR-2026-08-18) cujos bytes derivaram depois que o template do catálogo evoluiu. Por
isso o remédio nomeia a recusa literalmente em vez de escolher um lado.

### Cenários do gate (a–f), cada um em texto e `--json`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

- **(a) baseline limpo** — nada instalado, os 3 relatam `no mismatches found` / `[]`.
- **(b) unregistered-write** — install real seguido de remoção cirúrgica da entrada do manifesto
  (bytes em disco intocados).
- **(c) hand-modified** — install real seguido de um byte anexado ao artefato em disco (hash do
  manifesto fica obsoleto).
- **(d) unknown-content** — conteúdo alheio escrito exatamente no destino que o catálogo usaria,
  **sem nunca instalar** (zero entrada no manifesto, conteúdo não bate template) — reproduz
  `Registered=false, State=modified`. **Reinterpretado pelo ML-2C** (antes chamado
  "alien-file-not-flagged", esperava `no mismatches found`): é exatamente o estado que
  `ClassifyDoctor` deixava de reportar; o fixture não mudou, só a expectativa — o binário agora
  relata exatamente um finding `unknown-content` cujo remédio cita `unmanaged artifact`
  literalmente.
- **(e) registrado sob claim diferente, conteúdo atual** — install real seguido de retargetar o
  `item` da claim da entrada do manifesto (hash intocado) — reproduz `Registered=true,
  Managed=false, State=current` e prova que o binário fica em silêncio (o discriminante do
  Cenário 71).
- **(f) registrado sob claim diferente, conteúdo divergido** — igual a (e), mas **também** com um
  byte anexado ao artefato em disco, reproduzindo `Registered=true, Managed=false,
  State=modified`. Adicionado pelo ML-2C: é o **único** fixture do gate capaz de discriminar o
  `!Registered` correto de um `!Managed` incorreto na classe `unknown-content` — (e) sozinho não
  alcança esse `case` porque seu `State` permanece `current`. Prova que o binário fica em silêncio
  (o discriminante do Cenário 72).

### Restrições duras do fixture (cada uma já custou um ciclo nesta série)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

1. **`HOME` redirecionado** para um diretório temporário por cenário — `doctor` varre o escopo
   **global** além do de projeto; sem isso o gate leria o `~/.trackfw` real de quem o executa.
2. **Install-e-mutar, nunca bytes de template hardcoded** — hardcode apodrece em silêncio na
   próxima mudança de template do catálogo.
3. **Identidade fixada explicitamente** (`identity.json` escrito em `$HOME` antes do install) —
   sem isso, o fallback zero-value de `identity.Load` faz o binário concordar consigo mesmo por construção,
   fechando o teste vacuamente independente de a renderização sensível a identidade estar
   correta.
4. **Edição do manifesto via `python3`, nunca `sed -i`** — divergência BSD vs GNU já custou uma
   falha de CI só-em-Linux nesta série.
5. **Resolução física do caminho do fixture (`pwd -P`)** — no macOS, `/tmp` e `$TMPDIR` são
   symlinks para `/private/...`; a resolução de cwd do Go só é física após `EvalSymlinks`
   explícito. Sem normalizar o `project`/`home` do
   fixture com `pwd -P` antes de instalar, o manifesto fica gravado com a chave não-canônica
   e leituras falham o lookup. (Pré-v8: Node e Python eram sempre físicos — a diferença de
   resolução produzia lookups falhos entre runtimes.) Mesmo fix que
   `scripts/check-thirdparty-parity.sh` aplica.

### Dois defeitos reais de paridade que este gate encontrou e corrigiu no produto (não no gate)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

- **`--json` com zero achados (pré-v8):** o Go emitia `null` (slice nil serializada por `encoding/json`)
  onde Node e Python sempre emitiam `[]`. Corrigido inicializando `ClassifyDoctor` com
  `[]DoctorFinding{}` (`internal/integrations/doctor.go`).
- **Linha em branco final do relatório de texto (pré-v8):** o Go deixava uma linha em branco à direita do
  último finding; Node e Python já normalizavam isso. Corrigido em `printDoctorReport`
  (`internal/commands/doctor.go`).

Nenhuma divergência de **nomes de campo** no `--json` foi encontrada (pré-v8): `finding`, `claim`
(`target`/`surface`/`scope`/`kind`/`item`), `destination`, `remedy` já casavam nos 3 CLIs.

---

## `trackfw doctor` — cobertura de artefatos de scaffold (ADR-2026-08-27, ML-1A)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Cobertura adicional integrada ao `trackfw doctor` em ML-1A: os artefatos de scaffold (scripts de
hook, slash commands do Claude) são comparados contra o template que o binário instalado geraria,
usando o `trackfw.yaml` do próprio projeto. Nenhuma entrada é gravada no manifesto — propriedade
por caminho, não por manifesto (ADR-2026-08-27).

### As quatro classes de finding

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

| classe | condição | remédio |
|---|---|---|
| `scaffold-divergent` | artefato de scaffold existe em disco mas o conteúdo difere do template que o binário atual geraria | `trackfw update` — a mensagem é neutra quanto à culpa (AC16): não há stamp de versão no artefato, então nem o binário nem o projeto podem ser identificados como o lado defasado |
| `scaffold-missing` | artefato de scaffold que deveria existir está ausente do disco | `trackfw update` |
| `scaffold-wrong-mode` | artefato de scaffold existe com conteúdo correto, mas o bit de execução do owner está ausente (`mode & 0o100 == 0`) em um artefato que deve ser executável | `trackfw update` — o `update` restaura o conteúdo **e** o modo (ver AC9 abaixo) |
| `scaffold-workflow-duplicated` | `trackfw-gate.yml` e `trackfw-validate.yml` estão ambos presentes como arquivos regulares — executam o mesmo `trackfw validate` com instaladores diferentes (`ADR-2026-09-29` D3). **Advisory, não bloqueante.** Com `ci: github-actions`, o `gate.yml` é o canônico e o consumidor decide se remove o `validate.yml` **após verificar** que `governance-go-install` não está nos `required_status_checks` do repositório (o produto não pode verificar isso). Sem a chave, ou com outro valor, só o `validate.yml` é atualizado pelo `trackfw update` | Nenhum comando automático. Com `ci: github-actions`, a mensagem descreve o que verificar antes de remover `trackfw-validate.yml` manualmente. Sem `ci: github-actions`, ela dá duas saídas: declarar a chave para o `gate.yml` passar a ser gerenciado, ou remover o `gate.yml`; nos dois casos, só se remove um workflow depois de conferir que o job dele não está nos `required_status_checks` |

As quatro classes acima têm `claim` zerado (`kind`, `item`, `target`, `surface`, `scope` = string vazia)
— artefatos de scaffold nunca têm entrada no manifesto.

#### `stray-agent-memory` — memória de agente fora da raiz (REQ-2026-11-01, #646)

<!-- trackfw-contract: gate=internal/commands/doctor_test.go partial=TestScanStrayAgentMemory_SubpastaComMemoriaVazia,TestScanStrayAgentMemory_ApenasRaizNenhumAchado,TestScanStrayAgentMemory_RepositorioAninhado,TestScanStrayAgentMemory_PathsWithSpaceAndQuote,TestScanStrayAgentMemory_UnreadableSubdir cobrem os cenários do AC4/AC7: stray com 0 e 2 arquivos, root-only sem achado, repo aninhado não reportado, caminho com espaço e aspas, subdir ilegível -->

| classe | condição | remédio |
|---|---|---|
| `stray-agent-memory` | um diretório `.claude/agent-memory/` foi encontrado **fora** da raiz do repositório — criado pelo harness do Claude Code quando um agente é despachado com cwd em subpasta (issue #646). Mensagem diferencia: **vazio** (resíduo do harness — 0 arquivos), **ilegível** (permissão negada num subdiretório — inspecionar antes de remover) e **com arquivos** (memória perdida — nunca lida) | O `doctor` **não apaga** nada. Vazio: `rm -rf '<caminho absoluto>'` (caminho entre aspas simples POSIX). Ilegível: inspecionar o diretório antes de remover. Com arquivos: arquivar para `.claude/agent-memory/<agente>/` antes de remover. |

**Comportamento da varredura:**
- Raiz obtida via `git rev-parse --show-toplevel` (não `os.Getwd()`), portanto correta mesmo quando `trackfw doctor` é invocado de subpasta.
- Se o diretório não estiver dentro de um repositório git (ou git indisponível), nenhum achado é emitido.
- `.git/` e `node_modules/` são pulados (`SkipDir`). Permissão negada em um diretório pula a subárvore, não aborta a varredura.
- Repositórios aninhados (`.git` como dir ou arquivo de submódulo) são pulados — sua `.claude/agent-memory/` é legítima para os agentes daquele repo.
- Symlinks e junctions Windows (`ModeSymlink|ModeIrregular`) não são seguidos.
- A contagem de arquivos é recursiva sobre entradas não-diretório (evita o falso "memória perdida" num diretório com apenas subdirs). Um erro de leitura num subdiretório interno (ex.: `chmod 000`) marca o achado como ilegível e suprime o remédio de remoção.
- O caminho no remédio é **absoluto** e entre aspas simples POSIX (`shellQuotePOSIX`): espaços e metacaracteres no nome do diretório não causam deleção indevida ao copiar o comando.
- A `.claude/agent-memory/` da raiz é legítima e nunca reportada; a varredura continua dentro dela para detectar strays aninhados (ex.: `.claude/agent-memory/zeus-tf/.claude/agent-memory/`).
- `claim` zerado (não é artefato de catálogo). Exit code do `doctor` não muda (RunE retorna nil com achados).

### Propriedade por caminho — artefatos cobertos pelo binário

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Os seguintes artefatos são verificados pelo binário (sempre que `trackfw.yaml` existe). (Pré-v8: até
REQ-2026-08-28 os dois workflows de CI eram exclusivos de Go/Node — a exclusão foi fechada, ver
"Contrato do pin de versão nos templates de CI" abaixo; os 3 CLIs cobriam os 8 artefatos desta
tabela.)

| artefato | condicional |
|---|---|
| `scripts/trackfw-validate.sh` | sempre (conteúdo renderizado a partir do `trackfw.yaml` do projeto — AC12) |
| `scripts/trackfw-attention-signal.sh` | sempre |
| `scripts/trackfw-attention-cleanup.sh` | sempre |
| `scripts/trackfw-credential-guard.sh` | sempre |
| `scripts/trackfw-git-branch-guard.sh` | sempre |
| `.claude/commands/trackfw/<cmd>.md` (9 arquivos) | somente se `.claude/commands/trackfw/` já existir (AC14: `discover --init` não escreve slash commands — ausência legítima) |
| `.github/workflows/trackfw-gate.yml` | somente se `ci: github-actions` no `trackfw.yaml` (AC13) **E** `.github/workflows/trackfw-validate.yml` ausente (`ADR-2026-09-29` **D4**) — com o `validate.yml` presente, o `doctor` **não** acusa a ausência do `gate.yml`, porque o gerador deliberadamente não o escreve (**D2**). ⚠️ A supressão vale **só** para `scaffold-missing`: `gate.yml` presente e **defasado** continua sendo acusado. 🔴 O `scaffold-workflow-duplicated` (D3) **não** depende desta linha nem da chave `ci:` — ver a nota abaixo da tabela |
| `.gitlab-ci-trackfw.yml` | somente se `ci: gitlab-ci` no `trackfw.yaml` (AC13) |

🔴 **`scaffold-workflow-duplicated` é presença-em-disco, não `ci:` (#484).** O aviso do D3 sai
sempre que `trackfw-gate.yml` **e** `trackfw-validate.yml` existem como arquivos regulares — **mesmo
que o `trackfw.yaml` não declare `ci:`**. A chave `ci:` muda só o texto do remédio,
não se o aviso sai. Até a #484 ele vivia dentro do `switch cfg.CI`, e um
projeto com os dois arquivos e sem a chave nunca o recebia. Medido com três braços, mesmos dois
arquivos no disco, mudando só a linha `ci:`:

```
sem `ci:`, os dois arquivos        -> NÃO avisava   (o ponto cego)
`ci: github-actions`, os dois      -> avisava
`ci: github-actions`, só o gate    -> não avisa     (controle: não dispara a esmo)
```

**Por que a condição certa é o disco:** dos três sítios envolvidos, o que **reporta** era o único
amarrado ao `ci:`. Os dois que **escrevem** nunca concordaram sobre ele — `generateGitHubActionsWorkflow`
usa `cfg.CI`, e `InstallGates` decide pelo seu próprio `DiscoveryResult.CISystem`, "a project can have
discover's workflow without cfg.CI ever being set" (comentário que já estava no `scaffold_doctor.go`,
um bloco abaixo). E num fork consumidor os dois arquivos chegam por **merge**, não por `init` — então
quem mais precisa do aviso era justamente quem não o recebia.

### validate.sh — pertencimento a conjunto (set-membership, escopado)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

**Decisão arquitetural (2026-08-27):** `scripts/trackfw-validate.sh` é aceito pelo `doctor` quando
seu conteúdo corresponde a **qualquer** dos templates de runtime conhecidos — pertencimento a
conjunto, não igualdade a um único template.

(Pré-v8: a divergência de bytes entre os runtimes para este arquivo era **pré-existente, intencional e
documentada**: Go/Node produziam uma forma `#!/usr/bin/env sh` cfg-dependente (com blocos de
build por backend/frontend); Python produzia uma forma simples `#!/usr/bin/env bash` agnóstica de
backend (`_VALIDATE_SCRIPT_CONTENT`). Aceitar qualquer das formas conhecidas eliminava o
falso-positivo que ocorria quando o doctor de um runtime julgava um arquivo escrito por outro.)

| forma conhecida | conteúdo | runtime de origem |
|---|---|---|
| Go/Node form (pré-v8) | `buildValidateScript(cfg)` renderizado a partir do `trackfw.yaml` do projeto | Go (`internal/generators/scaffold.go`) · (pré-v8: Node.js `npm/src/generators/init.js`) |
| Python form (pré-v8) | `#!/usr/bin/env bash\nset -euo pipefail\ntrackfw validate\n` (`_VALIDATE_SCRIPT_CONTENT`) | Pré-v8: Python (`pypi/trackfw/generators/init_gen.py`) |

**O que continua sendo acusado:** arquivo que não casa com **nenhuma** das formas conhecidas —
editado à mão, corrompido, ou gerado por uma versão futura que alterou o template sem atualizar
o conjunto. A cobertura não diminui; apenas o critério deixa de ser runtime-específico para este
artefato.

**Escopo da exceção: apenas `scripts/trackfw-validate.sh`.** Todos os demais artefatos de scaffold
(`trackfw-attention-signal.sh`, `trackfw-attention-cleanup.sh`, `trackfw-credential-guard.sh`,
`trackfw-git-branch-guard.sh`, slash commands, CI workflows) têm bytes pinados por gate e continuam
usando igualdade a template único.

(Pré-v8 parity liability: `pypi/trackfw/integrations/scaffold_doctor.py` mantinha um mirror de
`_build_go_node_validate_script` que replicava a lógica de `buildValidateScript(cfg)`. Os testes de
pertencimento em Go, Node e Python detectavam a deriva antes que chegasse à main.)

### Cobertura por runtime — tabela completa (pré-v8)

<!-- trackfw-contract: gate=scripts/check-ci-workflow-pin-parity.sh partial=v8-ML-3A: scripts cross-runtime removidos -->

| artefato | Go (v8) | Node.js (pré-v8) | Python (pré-v8) |
|---|---|---|---|
| `scripts/trackfw-validate.sh` | sim — **set-membership** | sim — **set-membership** | sim — **set-membership** |
| `scripts/trackfw-attention-signal.sh` | sim | sim | sim |
| `scripts/trackfw-attention-cleanup.sh` | sim | sim | sim |
| `scripts/trackfw-credential-guard.sh` | sim | sim | sim |
| `scripts/trackfw-git-branch-guard.sh` | sim | sim | sim |
| `.claude/commands/trackfw/<cmd>.md` | sim (AC14) | sim (AC14) | sim (AC14) |
| `.github/workflows/trackfw-gate.yml` | sim (AC13: `ci: github-actions`) | sim (AC13) | sim (AC13/AC16, REQ-2026-08-28) |
| `.gitlab-ci-trackfw.yml` | sim (AC13: `ci: gitlab-ci`) | sim (AC13) | sim (AC13/AC16, REQ-2026-08-28) |

**(Pré-v8) Exclusão apagada (AC16, REQ-2026-08-28):** até aqui esta seção documentava uma exclusão
"principiada" do Python para os dois workflows de CI — o `update` do Python não declarava
`ci-workflow` em `PROJECT_TARGET_IDS`, então o `doctor` nunca podia acusar divergência sem um
remédio funcional. A REQ-2026-08-28 mediu que a premissa da exclusão nunca foi verdadeira: o
Python **nunca gerou** workflow de CI (não havia `--ci` no `init`, nem gerador em
`pypi/trackfw/generators/`) — não era uma exclusão de propriedade, era uma lacuna de escopo. A
REQ fechou a lacuna: Python passou a gerar os 2 templates e cobrir os 2 arquivos
no `doctor` nas mesmas condições que Go e
Node. Ver "Contrato do pin de versão nos templates de CI" abaixo para o detalhe do que ficou
byte-idêntico entre os 3.

### Contrato do pin de versão nos templates de CI (REQ-2026-08-28, AC6-AC9, AC14, AC17)

<!-- trackfw-contract: gate=scripts/check-ci-workflow-pin-parity.sh -->

Três templates de CI, cada um com um builder por runtime, nascem pinados na versão do binário
que gerou/atualizou o projeto — não mais "cfg-independente e version-independente": os doc
comments de `buildGitHubActionsWorkflowContent`/`buildGitLabCIWorkflowContent`
(`internal/generators/scaffold.go:1906`/`:1931`) foram corrigidos para "cfg-independente, mas
NÃO version-independente" (AC12).

| template | caminho | builder Go | builder Node.js | builder Python |
|---|---|---|---|---|
| GitHub Actions gate | `.github/workflows/trackfw-gate.yml` | `buildGitHubActionsWorkflowContent` (`internal/generators/scaffold.go`, não exportado) | `buildGitHubActionsWorkflowContent` (`npm/src/generators/init.js`, exportado) | `build_github_actions_workflow_content` (`pypi/trackfw/generators/init_gen.py`) |
| GitLab CI gate | `.gitlab-ci-trackfw.yml` | `buildGitLabCIWorkflowContent` (idem, não exportado) | `buildGitLabCIWorkflowContent` (idem, exportado) | `build_gitlab_ci_workflow_content` (idem) |
| Discover validate workflow | `.github/workflows/trackfw-validate.yml` | `BuildDiscoverGitHubActionsWorkflowContent` (`internal/generators/scaffold_doctor.go`, exportado) | `buildDiscoverGitHubActionsWorkflowContent` (`npm/src/commands/discover.js`, exportado) | `build_discover_github_actions_workflow_content` (`pypi/trackfw/commands/discover.py`) |

**De onde vem a versão em cada runtime** — nunca um literal hardcoded no template, sempre lida da
fonte de versão do próprio runtime:

| runtime | fonte |
|---|---|
| Go | `internal/version.Version` |
| Node.js | `version` de `npm/package.json` |
| Python | `trackfw.__version__` |

**O que cada template pina:**

- `trackfw-gate.yml` / `.gitlab-ci-trackfw.yml`: bloco `env:`/`variables:` com
  `TRACKFW_VERSION: "<versão>"` (AC6/AC7) — a variável que `scripts/install.sh` passou a honrar
  (AC1-AC5, gate `scripts/check-install-version-pin.sh`) e **valida** com `case` POSIX (não
  `grep -E`, que âncora por linha, não por buffer inteiro) contra `^v?[0-9]+\.[0-9]+\.[0-9]+$`
  **antes** de compor qualquer URL, `curl`/`wget`. `timeout-minutes: 10` (GitHub Actions) e
  `timeout: 10 minutes` (GitLab CI) são pinados junto — perder qualquer um dos dois foi o defeito
  real que motivou esta REQ (incidente de 2026-08-27 no cmdb, ver Motivation da REQ).
- `trackfw-validate.yml` (consumer): desde ML-1A de
  ROADMAP-2026-10-30-go-install-entrega-versao-errada, o passo usa o **mesmo mecanismo do
  `trackfw-gate.yml`**: `TRACKFW_VERSION: "<versão>"` no bloco `env:` e
  `curl -sSfL "https://github.com/kgsaran/trackfw/releases/download/v${TRACKFW_VERSION}/install.sh" | sh`
  — o script vem da **tag pinada**, não de `releases/latest` (ADR-2026-10-30: `go install` não é canal;
  `module path must match major version` rc=1 para v11+). O job id `governance-go-install` é mantido
  como contrato de `required_status_checks` (ADR-2026-10-30 D3); o nome não descreve mais o mecanismo.

**`trackfw update` gerencia os três arquivos, no binário, com uma assimetria deliberada
(AC17):** o alvo `ci-workflow` sempre reescreve `trackfw-gate.yml`/`.gitlab-ci-trackfw.yml` quando
declarado (condição: `ci: github-actions`/`gitlab-ci` no `trackfw.yaml`), mas **só refresca**
`trackfw-validate.yml` **quando o arquivo já existe em disco** — nunca cria. Quem decide se esse
arquivo existe é `trackfw discover --init` (o sinal de descoberta), não `update`; sem essa regra,
um projeto com `ci: none` que rodou `discover` teria o arquivo fora de qualquer gestão (o alvo
`ci-workflow` também passa a ser incluído quando `trackfw-validate.yml` já existe, mesmo com
`ci: none`, fechando exatamente esse buraco). Idempotência: `update` duas vezes seguidas com o
mesmo binário não reporta `updated` na segunda chamada.

**Gate falsificável:** `scripts/check-ci-workflow-pin-parity.sh` dumpa 5 outputs pull_request-mode
(3 famílias de template — GitHub Actions gate, GitLab CI, Discover validate — em variantes
consumer/producer) em sandbox e valida invariantes, nomeando a divergência quando falha; falsifica
nas duas direções — template sem `TRACKFW_VERSION`, com versão diferente da que o binário reporta,
sem `timeout-minutes`/`timeout: 10 minutes`, action de volta para tag (`@v7`), major inferior no
comentário de versão do pin, e qualquer template de consumidor com `releases/latest`
em vez de `releases/download/v${TRACKFW_VERSION}/install.sh` — todos reprovam com a razão que o
**próprio gate** emite. Guarda de vacuidade, guarda de no-op para os vetores de falsificação, e
idempotência (segundo dump; byte-idêntico ao primeiro como verificação de estabilidade) inclusas.

#### Actions fixadas por SHA (#720, adendo de 2026-12-30 da ADR-2026-08-28)

<!-- trackfw-contract: gate=scripts/check-ci-workflow-pin-parity.sh,internal/generators/action_pins_test.go,internal/generators/scaffold_test.go,internal/generators/release_python_deps_test.go -->

Todo `uses:` externo dos templates `trackfw-gate.yml` e `trackfw-validate.yml` sai na forma
`owner/repo@<sha40> # vX.Y.Z`: o SHA é o commit executado, e o comentário diz a release
correspondente. Nenhum template emite tag mutável.

A tabela única de pins fica em `internal/generators/action_pins.go` (`actionPins`) e contém só as
actions que os templates usam (`actions/checkout` e `actions/setup-go`).

**Como um pin é atualizado:**

1. O Dependabot (`.github/dependabot.yml`) abre um PR que troca o SHA e o comentário em
   `.github/workflows/`.
2. O PR fica vermelho: `internal/generators/action_pins_test.go` exige que a tabela e os workflows
   deste repositório tenham o mesmo pin.
3. No mesmo PR, atualizar a linha da action em `internal/generators/action_pins.go`. Se a mudança
   de pin foi feita à mão e não editou `.github/workflows/trackfw-gate.yml` e
   `trackfw-validate.yml`, editar também os dois.
4. O PR fica verde. Os goldens e os hashes dos testes normalizam o pin para `PIN(owner/repo)`, então
   nenhum deles repete o SHA e nenhum precisa ser editado.

O mesmo teste exige a forma SHA, com um único pin por action, para as actions que só existem nos
workflows deste repositório. Duas referências são aceitas sem SHA de commit:

- `docker://` somente com digest (`@sha256:<64 hex>`). Por tag é referência mutável, e o teste
  reprova.
- `./` somente como `uses:` de job (reusable workflow) apontando para um `.yml`/`.yaml` direto em
  `./.github/workflows/`, que o teste lê. Outra action local reprova, porque o `action.yml` dela não
  é verificado.

O teste também reprova um workflow que não seja texto UTF-8 (UTF-16, byte inválido ou NUL; BOM
UTF-8 é aceito) e um workflow com CR isolado, U+0085, U+2028 ou U+2029.

**O que o `update` não preserva:** um `uses:` editado à mão nos workflows gerenciados é reescrito
com o pin da tabela. Um consumidor com SHA mais novo que o da tabela volta para o da tabela.

**Projeto com os dois workflows:** com `ci: github-actions`, o `update` atualiza os dois; sem a chave, só o
`trackfw-validate.yml`. O D2 da `ADR-2026-09-29` impede
apenas a **criação** do segundo (adendo de 2026-12-30): com `trackfw-validate.yml` presente e
`trackfw-gate.yml` ausente, o `gate.yml` não é criado. Symlink no lugar do `gate.yml` não conta como
arquivo existente, e nada é escrito através dele.

**Dependências Python do release (deste repositório, não dos templates):** o `release.yml` e o job
`package-smoke` do `quality.yml` instalam por `.github/requirements/release.txt`, com
`--force-reinstall --require-hashes --only-binary :all:`. O `--force-reinstall` faz o pip conferir o
hash mesmo com o pacote já instalado. Cada linha tem `nome==versão` e um ou mais `--hash=sha256:<hex>`;
o arquivo aceita só ASCII imprimível, tab e quebra de linha, sem declaração `coding:`/`coding=`.
O Dependabot (`pip`) propõe versão e hash juntos, e o `package-smoke` exercita o arquivo no próprio
PR. `internal/generators/release_python_deps_test.go` reprova no `release.yml` qualquer comando que
mencione `pip` fora dessa forma (o mesmo vale para o job `package-smoke`). Para acrescentar uma
ferramenta, acrescente a linha dela (e as das dependências dela) no arquivo.

O mesmo teste segue os scripts do repositório que o `release.yml` chama, e os que eles citam por
caminho, e reprova `pip install` neles; texto de mensagem entra numa lista de exceções pela linha
exata. No `release.yml` são reprovados `uses: ./` e qualquer `make` que não seja `make test`, cujo
`Makefile` o teste lê. Só o `pip` é verificado: outros instaladores (`uvx`, `poetry`, `npx`, `go
install`, `curl | sh`), os hooks do `.goreleaser.yaml`, módulos Python importados e nomes de comando
montados em tempo de execução ficam fora.

#### GoReleaser do release em versão exata (#724, ADR-2027-01-01)

<!-- trackfw-contract: gate=internal/generators/goreleaser_pin_test.go,scripts/check-goreleaser-snapshot.sh,scripts/goreleaser-update-notice.py partial=o release simulado nao publica nem envia os extra_files; o horario do cron, as permissoes, o if: e a execucao real do workflow do aviso nao tem gate -->

O `.tool-versions` na raiz fixa a versão exata do GoReleaser (`goreleaser X.Y.Z`). O `release.yml`
e o job `goreleaser-snapshot` do `quality.yml` a leem por `version-file`.

**Como subir a versão:**

1. Conferir que a release `vX.Y.Z` existe em `goreleaser/goreleaser` e ler as notas.
2. Abrir um PR que altere só o `.tool-versions`.
3. O PR precisa ficar verde: o job `goreleaser-snapshot` roda o release simulado com a versão nova e
   confere os pacotes.

Uma major nova da `goreleaser-action` reprova o teste Go: antes de trocar o número nele, releia como a
action trata `version-file`.

**O que o release simulado não exercita:** a publicação (release no GitHub, fórmula no tap do
Homebrew e o token dele) e os `extra_files`. O simulado sai com sucesso mesmo sem eles; a existência
dos arquivos é conferida pelo teste Go `internal/generators/goreleaser_pin_test.go`.

**Aviso de versão nova:** `.github/workflows/goreleaser-update-notice.yml` roda toda semana, ou à
mão, e executa `scripts/goreleaser-update-notice.py`. Ele abre uma issue com o label `dependencies`
quando há versão estável (sem pré-release nem nightly) mais nova, publicada há pelo menos 7 dias.
Há uma issue por versão: o marcador `<!-- goreleaser-update: vX.Y.Z -->` só conta em issues do
`github-actions[bot]`, abertas ou fechadas. Erro de consulta, lista vazia, resposta inesperada ou
versão fixada ausente da lista deixam o workflow vermelho. Para ver o que seria aberto, sem criar:
`python3 scripts/goreleaser-update-notice.py --dry-run`. O GitHub desliga workflows agendados de
repositório público depois de 60 dias sem atividade. O job do aviso só roda em `kgsaran/trackfw`:
renomear ou transferir o repositório exige editar o `if:`, senão ele é pulado sem erro.

#### Assimetria residual — `init` do Python sem `--ci`/`--hooks` (fora de escopo)

<!-- trackfw-contract: gap reason=o `init` do CLI Python continua sem as flags `--ci`/`--hooks`, e o alvo `git-hooks` continua não declarado no `update` do Python — o Python agora GERENCIA o workflow de um projeto cujo trackfw.yaml já declara `ci:` (esta REQ), mas ESCOLHER o CI/hooks na criação (`init`) continua fora de escopo. Fechamento rastreado em REQ-2026-08-28-cli-python-nao-oferece-superficie-de-ci-e-git-hooks-no-init-e-nao-declara-git-hooks-como-alvo-do-update.md, que declara dependência desta REQ. -->

O `init` do CLI Python não tem as flags `--ci` nem `--hooks`, e o alvo `git-hooks` continua não
declarado no `update` do Python. O Python passou a **gerenciar** o workflow de um projeto cujo
`trackfw.yaml` já declara `ci:`; **escolher** o CI na criação do projeto continua fora. Rastreado
em
`REQ-2026-08-28-cli-python-nao-oferece-superficie-de-ci-e-git-hooks-no-init-e-nao-declara-git-hooks-como-alvo-do-update.md`,
que declara dependência desta REQ.

### Job ids únicos entre `trackfw-gate.yml` e `trackfw-validate.yml` (ML-1A, ROADMAP-2026-09-01)

<!-- trackfw-contract: gate=scripts/check-ci-workflow-job-id-collision.sh -->

Os dois workflows de CI que o produto gera (tabela da seção anterior) declaravam o **mesmo job id**
`governance` nos 3 CLIs (pré-v8). `trackfw-validate.yml` dispara em `push` **e** `pull_request`; um projeto
que rodou `init`/`update` (que instalava `trackfw-gate.yml` — ver nota abaixo) e também
`discover --init` (que instala `trackfw-validate.yml`) produzia **três check-runs homônimos** por PR — confirmado ao vivo no PR
#241 deste repositório (`"governance=SUCCESS"` × 3 no mesmo push). O GitHub casa check exigido por
**nome**, então `required_status_checks: [governance]` seria satisfeito por qualquer um dos três,
imprevisivelmente — um portão que parece fechado sem estar.

> ⚠️ **Atualização 2026-09-29 (`ADR-2026-09-29`, D2 — fechado em ambos os lados pelo ML-1D):** o
> parágrafo acima descreve o estado que produziu o defeito do PR #241, e está no passado de
> propósito. Desde a `ADR-2026-09-29`:
> - `init` e `update` **não** criam `trackfw-gate.yml` quando `trackfw-validate.yml` já existe
>   como arquivo regular (ML-1A, `generateGitHubActionsWorkflow`, `scaffold.go`). Um
>   `trackfw-gate.yml` que já existe como arquivo regular é atualizado (adendo de 2026-12-30).
> - `discover --init` **não** escreve `trackfw-validate.yml` quando `trackfw-gate.yml` já existe
>   como arquivo regular (ML-1D, `writeCIWorkflow`, `discover.go`). Simetria com o ponto anterior —
>   a assimetria (só um lado guardava) era o defeito.
>
> A coexistência dos dois deixou de ser produzida pelo produto pela outra porta. Projeto que **já**
> tem os dois instalados os mantém (D3: nada é removido automaticamente, porque o job id removido
> pode ser um required check que o produto não tem como verificar), e o `doctor` **avisa**. Paridade
> perfeita no erro: os 3 CLIs (pré-v8) concordavam entre si e os 3 estavam errados; nenhum gate de paridade
> byte-a-byte (inclusive `check-ci-workflow-pin-parity.sh` acima) pegaria isso, porque paridade
> mede concordância entre os runtimes, não correção do valor em si.

**Os dois workflows verificam a mesma propriedade** (`trackfw validate` passa) por dois mecanismos
de instalação diferentes — ver "O que cada template pina" acima. Os novos ids nomeiam o
**mecanismo**, não o arquivo de origem, porque é isso que quem lê `required_status_checks` precisa
saber sem abrir o YAML:

| workflow | job id (antigo → novo) | mecanismo de instalação |
|---|---|---|
| `trackfw-gate.yml` (`buildGitHubActionsWorkflowContent`) | `governance` → `governance-install-script` | `curl \| sh` (`install.sh`) |
| `trackfw-validate.yml` (`BuildDiscoverGitHubActionsWorkflowContent`) | `governance` → `governance-go-install` | `install.sh` from pinned tag (ADR-2026-10-30; job id kept for `required_status_checks` — name no longer describes mechanism) |

Decisão registrada (sem usuários downstream conhecidos hoje, e este próprio repositório não tinha
`required_status_checks` configurado — é a lacuna que motivou a REQ): mudar o job id muda o nome do
check; quem já tivesse `required_status_checks` pinado no nome antigo veria o portão quebrar. Corrigir
na origem foi julgado melhor que carregar o defeito adiante. `required_status_checks` propriamente
dito (qual dos dois — ou os dois — exigir) é decisão da Wave 2 deste roadmap, não deste ML: como os
dois cobrem a mesma propriedade por caminhos de instalação redundantes, o argumento natural é exigir
apenas um.

**Gate falsificável:** `scripts/check-ci-workflow-job-id-collision.sh` — 6 pontos (pré-v8: 2 workflows × 3
CLIs) via `assert_count` (não `assert_has`: a assinatura de um workflow podendo aparecer mais de uma
vez por engano exige contagem exata, não presença), mais anti-regressão do id antigo colidente
(`  governance:`, ancorado com indentação + dois-pontos) nos mesmos 6 arquivos, mais a checagem de
que os dois ids nunca podem coincidir entre si. Falsifica nas duas direções: uma fixture com o job id
antigo reintroduzido é detectada pela mesma assinatura usada na validação real, e o arquivo de
produção corrigido conta zero ocorrências do id antigo. Guarda de vacuidade ancorada no `$ROOT`
default (`.`, o cwd em que `make parity` roda) — a mesma raiz usada na varredura.

**Fora de escopo deste ML (Wave 2/3 do roadmap):** configurar `required_status_checks` de fato na
`main` deste repositório, e o `trackfw doctor` acusar a colisão em projetos de terceiro que já a
tenham (o doctor hoje só compara conteúdo/bit de execução contra o template atual — não tem checagem
de unicidade de job id entre os dois templates).

### Estado `scaffold-wrong-mode` — bit de execução ausente (REQ-2026-08-28)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=v8-ML-3A: scripts cross-runtime removidos -->

Adicionado em REQ-2026-08-28 (ROADMAP-2026-08-28-doctor-compara-o-bit-de-execucao-dos-artefatos-de-scaffold).
Três estados são agora distintos para artefatos de scaffold executáveis: conteúdo correto + bit
presente (silêncio), conteúdo errado (`scaffold-divergent`, não importa o modo), conteúdo correto
+ bit ausente (`scaffold-wrong-mode`, AC3).

**Quais artefatos têm `execBit=true` (os únicos que podem receber `scaffold-wrong-mode`):**

| artefato | execBit | razão |
|---|---|---|
| `scripts/trackfw-validate.sh` | `true` | gerado com `0755` |
| `scripts/trackfw-attention-signal.sh` | `true` | idem |
| `scripts/trackfw-attention-cleanup.sh` | `true` | idem |
| `scripts/trackfw-credential-guard.sh` | `true` | idem |
| `scripts/trackfw-git-branch-guard.sh` | `true` | idem |
| `.claude/commands/trackfw/*.md` (9 arquivos) | `false` | markdown 0644 — nunca executável (AC4/AC11) |
| `.github/workflows/trackfw-gate.yml` | `false` | YAML 0644 — nunca executável (AC4/AC11) |
| `.gitlab-ci-trackfw.yml` | `false` | YAML 0644 — nunca executável (AC4/AC11) |

**AC10 — máscara de bit, não igualdade:** o teste é `mode & 0o100 != 0`, não `mode == 0755`.
Modos umask-narrowed como `0750` ou `0700` têm o bit de execução do owner e são aceitos. Um
arquivo em `0755` que perdeu o bit para `0644` não tem o bit e é acusado.

**AC5 — guarda de plataforma Windows:** no Windows (`CurrentGOOS == "windows"`) o bit de execução
não é representável em NTFS. A verificação de modo é suprimida inteiramente — `scaffold-wrong-mode`
nunca é emitido nesta plataforma. O doctor imprime uma nota informando a supressão. O gate
`check-doctor-parity.sh` (removed in v8.0.0) não cobria Windows (os CI runners do projeto são Linux/macOS); testes
unitários específicos de plataforma no Go cobrem a guarda via `generators.CurrentGOOS`.

**AC9 — `trackfw update` restaura o modo em arquivos existentes:** `os.WriteFile` / `writeFileSync`
aplicam `perm` somente no evento `O_CREATE`; em arquivo existente (`O_TRUNC`) o conteúdo é
reescrito mas o inode mode não é tocado. Cada runtime adiciona uma chamada explícita de Chmod
**após** a escrita para restaurar `0755` mesmo quando o arquivo já existia:

| runtime | chamada | local |
|---|---|---|
| Go | `os.Chmod(path, 0755)` | `generateValidateScript` em `internal/generators/scaffold.go` |
| Node.js | `fs.chmodSync(path, 0o755)` | `generateValidateScript` em `npm/src/generators/init.js` |
| Python | `os.chmod(path, 0o755)` | `_generate_validate_script` em `pypi/trackfw/generators/init_gen.py` — já era incondicional antes de AC9 |

**Falsificação nas três direções (gate `check-gates-falsify.sh`, Cenários 179–181):**

| cenário | sabotagem | o que o gate detecta |
|---|---|---|
| 179 (direção A) | `execBit &&` → `false  &&` em `scaffold_doctor.go:324` — a condição de modo nunca dispara | `check-doctor-parity.sh` (removed in v8.0.0) reprovava: cenário (p) `scaffold-wrong-mode-detected` não encontra `[scaffold-wrong-mode]` no Go |
| 180 (direção B) | `execBit &&` → `true   &&` — discriminante AC11 silenciado: todos os artefatos têm o bit verificado, incluindo os 0644 | doctor Go invocado diretamente em fixture com slash commands (`--targets validate-script,agent-hooks,claude-commands`): 9 `scaffold-wrong-mode` falsos positivos em `.claude/commands/trackfw/*.md` |
| 181 (direção C) | `os.Chmod` removido de `generateValidateScript` — `update` reescreve o conteúdo mas não restaura o bit | `cmp -s` confirma que `apply()` rodou (conteúdo restaurado); `test ! -x` confirma que o bit permanece ausente após o update |

---

## `trackfw doctor --remote` — modalidade remota opcional (ADR-2026-09-02, ML-3A)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Gate: **`scripts/check-doctor-remote-parity.sh`** (removed in v8.0.0; was registered in alvo `parity`) + testes unitários por CLI
(`internal/commands/doctor_remote_test.go`, `npm/tests/doctor_remote.test.js` (removed v8.0.0),
`pypi/tests/test_doctor_remote.py` (removed v8.0.0)). Em v8.0.0, coberto por
`internal/commands/doctor_remote_test.go`.

`trackfw doctor` ganhou uma segunda modalidade de verificação — rede + credencial — que ele nunca
teve: `required_status_checks` e `enforce_admins` da branch protection do GitHub, mais, localmente
(sem rede), `core.hooksPath` neutralizado (`/dev/null`/`NUL`). **Opt-in via `--remote`**; sem a
flag, `doctor` continua idêntico ao comportamento anterior — offline, sem credencial.

**A decisão central do ADR:** uma verificação que depende de rede/credencial tem três resultados,
não dois — `ok`, `finding`, e **`not-evaluated`** ("não deu para verificar": offline, sem token,
sem permissão, forja diferente de GitHub). O terceiro nunca pode colapsar no primeiro (mentira
mais cara: "protegido" quando ninguém olhou) nem no segundo (alarme que sempre dispara e se
aprende a ignorar). O vocabulário é reusado do `not_evaluated` que `barrier` já validou
(`internal/commands/barrier.go`'s `gatesCheck`), não reinventado.

### Mecanismo de transporte: `gh api`, não HTTP+token direto

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Como `trackfw release tag` (`internal/commands/release.go`'s `execForgeAPI`), a modalidade remota
do `doctor` shell-a para `gh api` em vez de implementar um cliente HTTP com parsing de
owner/repo e token — o `gh` CLI já resolve ambos a partir do remote git e da sessão autenticada
(`GITHUB_TOKEN`/`GH_TOKEN` ou `gh auth login`). Evita reinventar esse cliente 3× e mantém a mesma
convenção de dependência injetável (`execGit`/`execForgeAPI`/`availFn`) já estabelecida em
`release.go`, `npm/src/release/runner.js`, `pypi/trackfw/release/runner.py`.

| runtime | orquestração da modalidade remota | executor padrão de `gh` |
|---|---|---|
| Go | `runDoctorRemote` (`internal/commands/doctor_remote.go`) | `defaultExecForgeAPI` (compartilhado com `release.go`) |
| Node.js | `runDoctorRemote` (`npm/src/integrations/doctor_remote.js`) | `defaultExecForgeAPI` local ao módulo, mesma forma `{stdout, error}` de `release/runner.js` |
| Python | `run_doctor_remote` (`pypi/trackfw/commands/doctor_remote.py`) | `default_exec_forge_api` local ao módulo, mesma forma `(stdout, error)` de `release/runner.py` |

### Distinção que a mensagem precisa fazer: credencial AUSENTE × credencial sem ESCOPO

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Ambas resultam em `not-evaluated`, mas com remédios distintos — um se resolve autenticando, o
outro sendo promovido a admin do repositório:

1. **Ausência de credencial**: `gh auth status` falha → remédio nomeia `gh auth login` (ou
   `GITHUB_TOKEN`/`GH_TOKEN`). A chamada de branch protection nunca acontece.
2. **Credencial presente, sem permissão de admin**: `gh api repos/{owner}/{repo}` responde, mas
   `permissions.admin` é `false` — ler branch protection exige admin no repositório. Remédio
   nomeia "solicitar acesso de admin", nunca reaproveita o texto do remédio (1). Este
   discriminante vem do campo estruturado `permissions.admin` da própria resposta da API, **não**
   de parsing de texto de stderr do `gh` — mensagens de erro HTTP mudam entre versões do `gh`;
   um campo JSON documentado não.

### O caso 404: **não** é sempre "sem proteção" — só depois de confirmado o admin

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`GET /repos/{owner}/{repo}/branches/{branch}/protection` responde 404 tanto quando a branch
genuinamente não tem proteção quanto quando a credencial não tem acesso de admin ao repositório.
Mapear 404 direto para "finding" sem checar `permissions.admin` primeiro produziria exatamente o
defeito simétrico que o ADR nomeia: um token sem escopo geraria uma `finding` afirmando que o
portão está ausente quando na verdade a checagem nunca rodou. Por isso a ordem é fixa no binário:
`auth status` → `repos/{owner}/{repo}` (resolve `default_branch` **e** `permissions.admin`) →
somente com `admin=true`, a chamada de `branches/<branch>/protection` decide entre finding e
control.

### `contexts` × `checks` — o controle não pode false-fail na forma mais nova da API

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

A resposta de branch protection carrega tanto o campo legado `required_status_checks.contexts`
quanto o mais novo `required_status_checks.checks` (com `app_id` por check). O binário trata
"configurado" como `len(contexts) > 0 || len(checks) > 0` — ler só `contexts` faria o cenário de
controle (repositório com o portão configurado através da API nova) reprovar por engano, o que
tenderia a "consertar" enfraquecendo a checagem em vez de corrigir a leitura.

### `core.hooksPath` neutralizado — escopo estreito de propósito

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

Só `/dev/null` (POSIX) e `NUL` (Windows) disparam `hooks-path-neutralized`; qualquer outro valor
(incluindo um diretório husky/lefthook legítimo como `.husky/_`) e o valor **ausente** (default do
git, `.git/hooks`) nunca disparam. Um heurístico mais amplo ("parece neutralizado?") produziria
falso positivo exatamente no fluxo legítimo que a Wave 0 deste roadmap listou como "não pode
quebrar". Esta checagem não precisa de rede, mas só roda atrás de `--remote` como as outras duas —
sem a flag, `doctor` não ganha nenhum caminho de código novo (critério de aceite "zero regressão").

### Mecanismo do gate: stub de `gh`, não rede real

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`scripts/check-doctor-remote-parity.sh` (removed in v8.0.0) seguia a convenção de `check-release-tag-parity.sh`: um
executável `gh` STUB é colocado no início do `PATH` de cada cenário, respondendo
deterministicamente `auth status` / `api repos/{owner}/{repo}` / `api .../branches/<b>/protection`
— nunca uma chamada de rede real. Cobre as 3 direções de falsificação exigidas pelo roadmap
(sem portão → finding; com portão → controle limpo; sem credencial → `not-evaluated` nunca `ok`)
mais a distinção escopo×ausência e os dois controles de `core.hooksPath` (unset, husky). O
caminho que só existe com uma rede real e um token genuíno — se o `gh` real de fato responde como
os fixtures presumem — **não é coberto por nenhum CI offline**; isso é uma limitação reconhecida
do próprio ADR, não uma lacuna deste gate.

---

## `agent_models` — versão de modelo por tier com composição por alvo

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

O campo `agent_models` em `trackfw.yaml` permite configurar a versão do modelo por tier de agente
(`sonnet`, `opus`, `haiku`). Quando presente, o CLI compõe um model ID completo para o target
`claude`; todos os outros targets permanecem com seu alias canônico de tier — essa fronteira é
um GATE (ADR-2026-08-21), não um detalhe de implementação.

### Motivo: cota, não custo

<!-- trackfw-contract: none reason=este subtítulo é rationale de arquitetura (por que o campo existe), não uma alegação de comportamento de CLI; o comportamento consequente (composição e fronteira de namespace) é coberto pelos demais cenários do gate -->

O campo existe para que equipes que têm acesso a modelos específicos por cota (ex.: acesso
antecipado ao `claude-opus-5` antes do GA) possam fixar essa versão no projeto sem depender do
alias genérico de tier (`opus`). Não é um mecanismo de controle de custo; o campo não altera o
tier de nenhum agente — só especifica a versão dentro do tier.

### Formato

<!-- trackfw-contract: none reason=este subtítulo documenta a sintaxe YAML do campo; a verificação de que o binário lê e aplica corretamente esse formato está nos Cenários 1–4 do gate -->

```yaml
agent_models:
  sonnet: "4.6"     # compõe para claude-sonnet-4-6 no target claude
  opus: "5"         # compõe para claude-opus-5 no target claude
```

### As três regras de composição (aplicadas pelo binário)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

1. **Versão com ponto(s):** `"4.6"` → `claude-sonnet-4-6` (ponto substituído por traço).
2. **Major sem minor:** `"5"` → `claude-opus-5` (sem sufixo `-0`; minor omitido é omitido no ID).
3. **Escape hatch — valor literal:** se o valor contiver traço ou qualquer caractere não-numérico
   além de ponto (ex.: `"claude-sonnet-4-5-20250929"`), ele é usado literalmente como model ID,
   sem prefixo nem substituição. O predicado `isVersionString` (regex `^[0-9]+(\.[0-9]+)*$`)
   decide entre composição e passagem literal.

### Fronteira de namespace (regra mais importante)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

Apenas o target `claude` recebe composição. A condição de guarda em
`internal/integrations/render.go` é:

```go
} else if targetID == "claude" && len(agentModels) > 0 {
```

Targets que usam o `case default:` do switch de representação (Gemini, Cursor, Kiro, Copilot,
Windsurf) **não** recebem o model ID composto. Targets com cases dedicados que retornam cedo
(Codex via `custom-agent-toml`, Antigravity via `agent-directory`, OpenCode via
`opencode-agent`, AmazonQ via `cli-agent-json`) também não são afetados.

**Consequência de uma violação:** um agente Gemini receberia `model: claude-sonnet-4-6` no lugar
de `model: sonnet` — seu SDK não reconhece o prefixo `claude-` e rejeita o modelo na inicialização.
A causa fica a duas camadas de distância do sintoma, tornando o diagnóstico custoso.

### Comportamento quando `agent_models` está ausente

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

Sem `agent_models` no `trackfw.yaml`, o comportamento é idêntico ao de hoje: cada agente recebe
o alias canônico do seu tier (`sonnet`, `opus`, etc.) sem nenhuma composição. Nenhum default
implícito é aplicado; o campo é completamente opcional.

### Cenários cobertos pelo gate (`check-agent-models-parity.sh`)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

| Caso | Descrição | Axis de comparação |
|------|-----------|-------------------|
| 1 — Composição | `agent_models: {opus: "5", sonnet: "4.6"}` → agente architect recebe `model: claude-opus-5`, backend recebe `model: claude-sonnet-4-6` | Cross-runtime (Go = Node = Python) |
| 2 — Sem vazamento | Com `agent_models` configurado, targets não-Claude (Codex, Gemini) **não** mudam em relação ao baseline sem `agent_models` | Por-runtime (baseline vs candidate, independente entre runtimes) |
| 3 — Config ausente | Sem `agent_models`, o target `claude`/backend mantém o alias `sonnet` sem composição | Cross-runtime |
| 4 — Escape hatch | `sonnet: "claude-sonnet-4-5-20250929"` é passado literalmente como `model: claude-sonnet-4-5-20250929` | Cross-runtime |

O Caso 2 é verificado **por um único runtime** porque um vazamento que se manifestasse identicamente
em múltiplos runtimes (pré-v8) passaria numa verificação cross-runtime — o problema ainda existiria
e o usuário só o descobriria em produção.

### Nota de implementação: três guards no switch de representação

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

O switch em `render.go` tem três camadas de proteção que somadas garantem a fronteira:

1. Cases dedicados que `return` cedo (Codex, Antigravity, OpenCode, AmazonQ) — nunca alcançam o bloco de composição.
2. Guard `targetID == "cursor"` dentro do `default:` — Cursor tem seu próprio `if` antes do `else if` de composição.
3. Guard `targetID == "claude" && len(agentModels) > 0` — o load-bearing literal que protege todos os demais targets que caem no `default:` (Gemini, Kiro, Copilot, Windsurf).

A remoção da condição `targetID == "claude" &&` do guard 3 é o único vetor de vulnerabilidade
não redundante — o Cenário 86 de `check-gates-falsify.sh` o falsifica diretamente.

## Resolução por escopo de `agent_models` — fonte da configuração por escopo (ML-1A, ADR-2026-08-23)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

O escopo escolhe o arquivo, exclusivamente — sem merge, sem fallback entre escopos (ADR-2026-08-23, AC13):

| Escopo | Arquivo lido | Precedência |
|--------|-------------|-------------|
| `global` | `~/.trackfw/trackfw.yaml` | Exclusivo: o cwd não é consultado para o valor |
| `project` | `./trackfw.yaml` do cwd | Exclusivo: o arquivo global não é consultado |

### Contratos de escopo global

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

#### Dois cwds, mesmo pin global: saída byte-idêntica

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

`agents install --scope global` invocado de dois cwds diferentes (um sem `trackfw.yaml`, outro com `agent_models` distinto) deve produzir arquivos de agente byte-idênticos em `~/.claude/agents/`. O valor vem sempre de `~/.trackfw/trackfw.yaml`, jamais do cwd.

#### Aviso "configurado no projeto, não no global"

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

Quando `~/.trackfw/trackfw.yaml` existe mas não tem `agent_models` E o `trackfw.yaml` do cwd tem `agent_models`, o comando emite para stderr (byte-idêntico no binário):

```
trackfw: agents global: agent_models configurado em trackfw.yaml do projeto mas não vale para escopo global. Mova a chave para ~/.trackfw/trackfw.yaml.
```

O valor do projeto **não é aplicado**: o tier canônico (`model: sonnet`, `model: opus`) é usado.

#### Aviso "não configurado"

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

Quando `~/.trackfw/trackfw.yaml` está ausente ou não tem `agent_models` E o cwd também não tem `agent_models`, o comando emite para stderr (byte-idêntico no binário):

```
trackfw: agents global: agent_models não configurado em ~/.trackfw/trackfw.yaml — usando tier canônico. Configure em ~/.trackfw/trackfw.yaml para pinar versões.
```

#### Config global malformada: não fatal (AC12)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

Se `~/.trackfw/trackfw.yaml` existe mas contém YAML inválido, o comando:
- **Não faz exit 1** — diferente do `trackfw.yaml` de projeto, que é fatal.
- Emite o aviso abaixo para stderr (byte-idêntico no binário).
- Usa o tier canônico como fallback.

```
trackfw: aviso: "~/.trackfw/trackfw.yaml" tem YAML malformado — config global de modelo ignorada; usando tier canônico.
```

### Contrato de escopo de projeto (não-regressão)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

`agents install --scope project` lê `agent_models` do `trackfw.yaml` do cwd, mesmo que `~/.trackfw/trackfw.yaml` esteja presente com valores diferentes. A presença do arquivo global não altera o comportamento de escopo de projeto.

### Cenários do gate (Cases 6–10 de `check-agent-models-parity.sh`)

<!-- trackfw-contract: gate=scripts/check-agent-models-parity.sh -->

| Case | Fixture | Verificação |
|------|---------|-------------|
| 6 — Dois cwds, pin global | home com `agent_models`, cwd-a vazio, cwd-b com `sonnet: "9.9"` distinto | Saída byte-idêntica entre cwds; vacuity guard: `model: claude-opus-5` |
| 7 — Pin só no projeto | `~/.trackfw/trackfw.yaml` sem `agent_models`, cwd com `agent_models` | Aviso "wrong place" em stderr; `model: sonnet` (não composto) |
| 8 — Pin em lugar nenhum | Sem `~/.trackfw/trackfw.yaml`, sem `trackfw.yaml` no cwd | Aviso "not configured" em stderr; `model: sonnet` |
| 9 — Escopo de projeto (não-regressão) | Global com `sonnet: "4.6"`, projeto com `sonnet: "9.9"` | Vacuity guard: `model: claude-sonnet-9-9`; verificado no binário |
| 10 — Config global malformada | `~/.trackfw/trackfw.yaml` com YAML inválido | Exit 0; aviso malformed em stderr; `model: sonnet` |

### Validação de valor de `agent_models` e quoting do target claude (D-1..D-4, REQ-2026-08-30)

<!-- trackfw-contract: gate=internal/integrations/models_test.go partial=TestValidateAgentModelValue prova a lista permitida nas duas direções; TestRenderRejectsInvalidModelValueAndWritesNoFile prova que valor inválido falha sem gravar arquivo -->

**Regra (D-1/D-2):** O campo `agent_models.<tier>` é validado contra o allowlist `[a-zA-Z0-9._:@/+-]` antes de qualquer escrita. Um valor inválido causa `Render` a retornar erro imediatamente, sem gravar nenhum arquivo. O comando `trackfw agents models` aplica a mesma validação (`ValidateAgentModelValue`) e reporta `ERROR:` com exit ≠ 0 quando algum tier é inválido — o display e o install reportam o mesmo veredito para o mesmo valor (invariante de espelho D-1).

O target `claude` sempre emite `model: "value"` (double-quoted) para evitar que values como `null`, `true` ou `0x10` sejam parseados pelo parser YAML como não-strings — o quoting força o tipo string independente do conteúdo (`forceQuote=true` em `rewriteFrontmatterModelLine`).

**Regra (D-3):** Os campos `name:` e `description:` nos targets `agent-directory` e `opencode-agent` usam `yamlSafeScalar` ao interpolar valores de identidade, impedindo que display names como `"Zeus: danger"` ou `"Apolo #tf"` quebrem o frontmatter. O `identity.Load` rejeita caracteres de controle (U+0000–U+001F, U+2028, U+2029) em `display_name` e `user_nickname` como defesa-em-profundidade independente do quoting.

**Regra (D-4):** `LooksLikeSuspectModelValue` agora detecta false negatives: valores com prefixo `claude-` mas com metacaracteres YAML inline (espaço, tab, `#`, `{`, `}`, `[`, `]`, `'`, `"`) disparam aviso antes de chegar ao check do prefixo. False positives corrigidos: IDs Bedrock (`anthropic.claude-opus-4-5-v1:0`) não disparam aviso — são reconhecidos pelo heurístico de prefixo-letra + `.`.

#### Residuais declarados (REQ-2026-08-30)
<!-- trackfw-contract: none reason=residuos declarados por decisao de projeto, nao contrato comportamental com gate -->

| ID | Descrição | Por que não está aqui |
|----|-----------|----------------------|
| R-2 | YAML type-confusion em targets não-claude (Codex TOML, Cursor MD) — nesses targets, `null` escrito sem quotes seria parseado conforme o parser do target, não pelo YAML frontmatter do Claude | Nenhum desses targets usa `forceQuote`; o risco é próprio do target, não do trackfw |
| R-3 | `rewriteFrontmatterFields` (path do claude subagent) usa `yamlSafeScalar` mas não valida o comprimento máximo do valor — um display name muito longo pode exceder limites de parsers de frontmatter | Limite não é definido pela spec YAML; nenhum parser do catálogo documenta um limite |
| R-4 | `yamlSafeScalar` não cobre todas as formas de block scalars YAML (`\|` literal, `>` folded) — se o frontmatter original usar block scalars para description, a substituição produz um scalar diferente em estilo mas semanticamente equivalente | Todos os templates do catálogo usam plain ou double-quoted scalars; block scalar é fora do padrão do gerador |


---

## `trackfw audit-surface`

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`trackfw audit-surface <ref> [--base <base>] [--json]` reports the executable surface of a git ref **without checking it out** — all file reads go through `git show <ref>:<path>`.

REQ: `docs/req/REQ-2026-08-26-checkout-de-pr-executa-hook-versionado-sem-que-nada-avise-o-mantenedor.md`
ADR: `docs/adr/ADR-2026-08-26-superficie-executavel-de-um-checkout-de-pr-e-auditada-por-comando-dedicado-nao-por-regra-de-validate.md`
Implemented: Wave 1 / ML-1A (2026-08-27, apolo-tf)

| Aspect | Contract |
|---|---|
| Invocation | `trackfw audit-surface <ref>` |
| `--base <base>` | Optional. Base ref for Makefile/CI diff. |
| `--json` | Emit report as JSON. |
| Runtimes scanned | All 8 project-scope runtimes: claude, codex, gemini, copilot, cursor, kiro, windsurf, amazonq — always, even when absent at the ref. |
| Unit of reporting | `(event, matcher, raw_command, script_path, script_digest)` — any component changing is a surface change (AC14). |
| Absence | Reported as `absent [runtime] wiring-file` — absence is information, not exclusion (AC13). |
| Instruction files | Reported as `instruction [present|absent] path` — distinct label from shell scripts (AC15). |
| Slash commands | Reported as `slash-command path` (AC15). |
| False positive guard | The command opens ONLY the 8 exact wiring-file paths. It never greps file content for hook-path strings. `docs/cli-parity.md` and `internal/generators/agentfiles.go` are never opened (AC16, by construction). |
| No judgment | The command names what executes; it never judges whether a script is hostile (AC5, AC6). |
| Byte-identical | Text output and `--json` are byte-identical (single Go binary in v8; pré-v8: byte-identical across all 3 CLIs). |

### Text output format

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

```
trackfw audit-surface: N hook tuple(s) at REF
[blank line]
hook [runtime] wiring-file event/matcher raw-command <digest>
...
absent [runtime] wiring-file
...
instruction [present|absent] path
...
slash-command path
...
lifecycle [present|absent] file key [command]
```

`<digest>` values for hook tuples:
- `sha256:<hex>` — script resolved and hashed
- `not-found` — resolved path does not exist at the ref
- `unresolvable` — command genuinely cannot be resolved to a file path (pipe, builtin, `-c` inline string)
- `symlink-><target>|sha256:<hex>` — script is a git symlink; target content hashed (F2 fix)
- `symlink-><target>|not-found` — symlink target absent at the ref
- `symlink-><target>|not-supported` — absolute symlink target (not followed without checkout)

`normalizeCommand` resolves: bare paths, paths with arguments, interpreter-prefix forms
(`bash x.sh`, `python3 x.py`, etc.), and `$CLAUDE_PROJECT_DIR/`-prefixed paths.
Recognised script extensions: `.sh .bash .zsh .py .js .rb .pl .fish`

`lifecycle` lines:
- `lifecycle [present] file key` for presence-only entries (e.g., `.vscode/tasks.json`)
- `lifecycle [present] file key command` when a command was extracted
- `lifecycle [absent] file key` when absent
Lifecycle inventory: `package.json` (discovered: root first, then `npm/package.json`),
`.husky/pre-commit`, `.vscode/tasks.json` (presence/absence only).

### JSON output format

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

```json
{
  "ref": "...",
  "base": "...",
  "hook_wiring": [
    {
      "runtime": "...",
      "wiring_file": "...",
      "present": true,
      "tuples": [
        {
          "event": "...",
          "matcher": "...",
          "raw_command": "...",
          "script_path": "...",
          "script_digest": "sha256:..."
        }
      ]
    }
  ],
  "instruction_files": [
    {"path": "...", "kind": "agent-config|slash-command", "present": true}
  ],
  "lifecycle_hooks": [
    {"file": "...", "key": "...", "command": "...", "present": true}
  ]
}
```

Note: `base` field is omitted from JSON when not provided.

---

## `roadmap_namespacing: by_agent` — `agents:` complementa o disco; namespace não declarado vira violação (REQ-2026-08-29, ADR-2026-08-29, ML-3A, ML-4A, ML-4B)

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

Antes desta REQ, em `roadmap_namespacing: by_agent`, a lista `agents:` **substituía** o disco: se
declarada e não-vazia, o resolvedor nunca lia `roadmap_dir`/`req_dir` para descobrir namespaces —
qualquer subdiretório presente em disco e ausente de `agents:` ficava **invisível** para `validate`,
`status`, `context`, `serve` e `roadmap move`. Desde o resolvedor canônico (Wave 1, `ML-1A`), `agents:`
**complementa** o disco: a enumeração é sempre a **união** entre a lista declarada (ordem preservada,
deduplicada) e os subdiretórios de primeiro nível encontrados em disco (ordenados
alfabeticamente), com os declarados vindo **primeiro** na ordem final. Um namespace só-disco e ausente
de `agents:` continua sendo enumerado — e, desde a Wave 2 (`ML-2A`), passa a gerar uma **violação**
nomeando-o, em vez de ficar em silêncio. Duas correções pós-barreira (`ML-4A`, achados 1 e 2 do
parecer `hades-tf`) fecharam dois jeitos de a própria correção reabrir invisibilidade ou instabilidade:
um namespace iniciado por `.` não é mais filtrado incondicionalmente (vira aviso de baixo ruído, nunca
silêncio — ver "A regra `agent_namespace_hidden`" abaixo), e um nome de disco não alimenta mais um
padrão de glob sem escapar (ver "Segurança contra metacaractere de glob" abaixo).

### O resolvedor canônico — um por runtime

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

- Go: `resolveAgentNamespaces` (`internal/validator/validator.go`).
- Node.js: `resolveAgentNamespaces` (`npm/src/validator/index.js`).
- Python: `resolve_agent_namespaces` (`pypi/trackfw/config.py` — não em `validator.py`, para evitar o
  ciclo de import `validator → traceid → validator`; `pypi/trackfw/validator.py` reexporta a mesma
  função por compatibilidade com quem já a importava de lá).

Todo consumidor que precisa enumerar namespaces em modo `by_agent` (regras de `validate`, `status`,
`context`, `serve`, `roadmap move`/`show`, geradores de REQ/roadmap) passa por este ponto único — o
padrão antigo (`len(agents) == 0` / `!agents.length` / `not agents` como gate para decidir "ler disco
ou não") só pode existir dentro do próprio resolvedor; reintroduzi-lo em qualquer outro ponto é a
Direção A da falsificação abaixo.

### Segurança — a enumeração nunca segue symlink (AC12/AC13)

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

Um namespace que é um symlink apontando para fora do projeto **não** pode ser tratado como diretório
pelo resolvedor — do contrário, `roadmap move` (cujo diretório de destino deriva do diretório onde o
`src` foi encontrado) escreve fora da árvore do projeto através dele. Reproduzido ao vivo durante o
threat-model desta REQ (ML-0A): com a lista `agents:` vazia (o caminho de fallback pré-união, hoje o
caminho *incondicional* de todo projeto `by_agent`), Node.js e Python (pré-v8) seguiam o symlink e o Go não —
por desenho de API, não por acidente:

| Runtime | Primitiva exigida | Por que não segue symlink |
|---|---|---|
| Go | `os.ReadDir(dir)` + `entry.IsDir()` | O bit de tipo vem do `dirent` do próprio `readdir`, nunca de um `stat` do alvo |
| Node.js | `fs.readdirSync(dir, {withFileTypes: true})` + `dirent.isDirectory()` | Mesma garantia do `dirent` — `fs.statSync(...).isDirectory()` **segue** e é proibido aqui |
| Python | `os.scandir(dir)` + `entry.is_dir(follow_symlinks=False)` | `follow_symlinks=False` explícito — `os.path.isdir()` **segue** e é proibido aqui |

`entry.IsDir()`/`dirent.isDirectory()`/`entry.is_dir(follow_symlinks=False)` **preservados
literalmente** é o requisito — uma "simplificação" para `os.Stat`/`fs.statSync`/`os.path.isdir()`
reintroduz o vetor. É a Direção B2 da falsificação abaixo, provada apenas em Node/Python (pré-v8): o Go não tem
uma variante "um edit errado" equivalente, porque seguir symlink ali exigiria trocar a primitiva
inteira, não corromper um literal.

### Filtro de infraestrutura (`isInfraDirName`) — REVISADO pelo ML-4A, achado 1

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

**Esta seção descreve o comportamento atual (pós-ML-4A). A versão anterior desta seção afirmava que
qualquer nome iniciado por `.` era filtrado da união e da violação — isso deixou de ser verdade em
2026-08-30 e é o motivo do achado 1 (BLOQUEIA) do parecer de segurança `hades-tf` na barreira final
desta REQ: o filtro por prefixo `.` reabria, byte-a-byte, a invisibilidade total que a própria REQ
existe para fechar (um namespace real `.ghost` desaparecia de `union`, `status`, `wip limit` e `move`
sem nenhum sinal — canal de ocultação deliberada). Documentar a versão pré-ML-4A como se ainda
valesse seria o mesmo erro que este ML-4B (documentação) foi aberto para evitar no item da
ordenação: uma anotação `gate=` cobrindo um comportamento que o código não tem mais.**

`isInfraDirName` hoje filtra a união **e** a violação (nunca vira namespace, em nenhuma hipótese) com
uma lista fechada de **uma única entrada**:

- `node_modules` — artefato de tooling JS (npm/yarn/pnpm). Nenhum operador digita isto como nome de
  agente por acidente ou por design — ruído inequívoco, sem a ambiguidade de um nome iniciado por
  ponto (que pode ser um namespace legítimo escolhido deliberadamente).

Nomes iniciados por `.` (`.git`, `.trackfw`, `.ghost`, ...) **não são mais filtrados aqui** — eles
continuam entrando normalmente na união (nunca ficam invisíveis), e o sinal de "não declarado" é
rebaixado de violação plena para o aviso de baixo ruído `agent_namespace_hidden` (ver seção própria
abaixo), nunca silêncio total. É a Direção B3 da falsificação abaixo.

Um diretório cujo nome **colide com um dos 6 nomes de estado reservados** (`backlog`, `analyzing`,
`wip`, `blocked`, `done`, `abandoned` — tipicamente um resto de migração incompleta `flat`→`by_agent`,
ex.: `wip/` órfão solto no topo de `roadmap_dir`) **não** é filtrado por `isInfraDirName` e **continua**
entrando na união normalmente (nada fica invisível) — mas é excluído tanto de `agent_namespace_undeclared`
quanto de `agent_namespace_hidden`: pedir para declarar `wip` como agente em `agents:` seria ruído
confuso, não uma correção real (decisão do ML-2A, recomendação do ML-0A adotada sem alteração).

### A regra `agent_namespace_hidden` — aviso de baixo ruído para nome iniciado por `.` (ML-4A, achado 1)

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

Contraponto de `agent_namespace_undeclared` para o caso ambíguo (nome iniciado por `.`): o diretório
**continua sendo enumerado normalmente** pela união (`status`, `validate`, `roadmap move`, contagem de
WIP) — a regra só rebaixa o SINAL, nunca remove o namespace da leitura. Severidade default `warning`
(nunca `off` **por default** — `ruleDefaults["agent_namespace_hidden"] = "warning"`, ao contrário de
regras que não constam desse mapa e cairiam em `error`). Como qualquer outra regra de `validate` neste
projeto, a severidade efetiva ainda é resolvida por `diskRuleSeverity`/equivalente — `trackfw.yaml
rules: agent_namespace_hidden: off` **é honrado como em qualquer outra regra do CLI** e silencia o
aviso; "nunca `off`" descreve o **default**, não uma trava incondicional contra reconfiguração — medido
diretamente no binário desta branch (`rules: agent_namespace_hidden: off` em `trackfw.yaml` suprime o
aviso, exit continua não-zero só pelas outras violações do fixture).

Mensagem byte-idêntica no binário Go (confirmado por leitura direta de `internal/validator/validator.go`;
pré-v8: confirmado nas 3 fontes — incluindo `npm/src/validator/index.js` e `pypi/trackfw/validator.py`); o gate reforça isso
indiretamente usando o mesmo literal exato como marcador no binário, mas não faz uma comparação
byte-a-byte dedicada como faz para `agent_namespace_undeclared` (AC4) — ver Direção B3 abaixo, que
falsifica só a propriedade "nunca fica em silêncio total", não a paridade de texto:

```
dot-prefixed directory "<nome>" found in <árvore[, árvore]> is treated as an agent namespace
(fully enumerated, not declared in agents:) — declare it in trackfw.yaml if intentional, or remove it
if it is leftover tooling
```

### Segurança contra metacaractere de glob no nome do namespace (ML-4A, achado 2)

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

Antes da união (Wave 1), o segmento `agent` usado para montar o caminho de varredura de `wip/` sempre
vinha de uma string digitada em `agents:` pelo operador. Depois da união, `agent` também vem de
**qualquer nome de diretório em disco**, sem validação de formato — e alimentava
`filepath.Glob(join(dir, agent, "wip", "*.md"))` sem escapar, em Go (`internal/validator/validator.go`,
`internal/generators/req.go`). Dois efeitos, achados ao vivo por `hades-tf` na barreira final:

- Um namespace nomeado literalmente `*` fazia `filepath.Glob("docs/roadmaps/*/wip/*.md")` casar com o
  `wip/` de **todos** os namespaces, não só o do namespace `*` — contagem de WIP inflada em silêncio
  (número plausível e errado, não um crash).
- Um namespace com um `[` desbalanceado derrubava `validate` inteiro com `syntax error in pattern`
  (`ErrBadPattern` do `path/filepath` subindo cru, inclusive vazando texto puro no canal `--json`).

**Corrigido** (before v8.0.0, no binário Go; pré-v8 Node/Python também alinhados) trocando a leitura de `wip/`/estado por listagem direta de diretório com
filtro de sufixo `.md` em código, nunca por padrão de glob interpretando um nome vindo do disco:

- Go: `ListMDFiles` (`internal/validator/validator.go`) — `os.ReadDir` + filtro `.md`, sem
  `filepath.Glob`.
- Node.js: não exposto — `fs.readdirSync`-based, nunca usou padrão de glob nesse caminho.
- Python: `_list_md_files` (`pypi/trackfw/validator.py`) — `os.listdir` + filtro `.md`, sem
  `glob.glob` (Python já degradava graciosamente antes da correção — não crashava, mas ainda tinha o
  risco de contaminação de padrão em teoria; alinhado por consistência de AC9, não por urgência de
  bug observado).

É a Direção B4 da falsificação abaixo — provada só em Go, o único runtime onde o defeito existiu
(Node/Python pré-v8 nunca usaram glob interpretando um nome de disco nesse ponto).

### A regra `agent_namespace_undeclared`

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

Em `roadmap_namespacing: by_agent`, um namespace presente em `roadmap_dir` e/ou `req_dir` e ausente de
`agents:` é **violação** (severidade `error`, mesmo default de toda regra sem entrada em
`ruleDefaults`/`diskRuleSeverity` — não é aviso), deduplicada por nome (não por árvore: um namespace
ausente das duas árvores ao mesmo tempo gera uma única violação, nomeando ambas). Mensagem
byte-idêntica no binário (pré-v8: nos 3 CLIs):

```
agent namespace "<nome>" exists in <árvore[, árvore]> but is not declared in agents: — add it to trackfw.yaml
```

`<árvore>` é `roadmap_dir`, `req_dir`, ou ambas separadas por `, ` (nessa ordem — roadmap_dir primeiro)
quando o namespace existe nas duas.

### Independência entre união e violação (AC5 — a propriedade que define a REQ)

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

A violação **soma** um sinal de configuração incompleta; ela nunca **condiciona** a enumeração. Um
namespace só-disco continua sendo enumerado por `status`/`validate`/`roadmap move` **enquanto a
violação está ativa** — se a união dependesse da declaração, o defeito original desta REQ (artefatos
invisíveis) teria voltado disfarçado de "agora com um aviso". Declarar o namespace em `agents:` silencia
a violação sem alterar a enumeração (o namespace já estava sendo lido do disco antes de ser declarado).

### Ordenação declarado-primeiro — load-bearing para gate, e agora provada diretamente

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

O resolvedor devolve os namespaces **declarados primeiro** (na ordem de `agents:`, deduplicada),
seguidos dos extras encontrados só em disco (ordem alfabética). Esta ordenação nasceu neutra
(cosmética) mas **se tornou load-bearing para gate**: era o único discriminante que sobrevivia à união
para dois cenários herdados de `check-gates-falsify.sh` (34 — sequência YAML de bloco não indentada; 35
— vírgula dentro de aspas em lista inline) depois que a união tornou vácua a asserção original de
presença/ausência de um item na saída (`vault/notes/uniao-disco-agents-mascara-gate-por-presenca-2026-08-29.md`).
A Wave 3 (`ML-3A`) retargetou os dois cenários para o sinal mais forte da violação
`agent_namespace_undeclared` (mensagem citando por nome um namespace que deveria estar declarado — ver
seção acima) — os Cenários 34/35 **não dependem mais de ordem** e não são mais o guard-rail relevante
para este contrato.

**Correção de cobertura (artemis-tf, 2026-08-30, ML-4B docs follow-up).** Até esta correção, esta seção
carregava a anotação `gate=` acima **sem que nenhum gate realmente asserisse ordenação** — nem este
script (que provava união, violação, symlink e filtro de infra, mas não ordem) nem
`check-gates-falsify.sh` (cujos únicos cenários que um dia testaram ordem, 34/35, foram retargetados
para outra coisa pelo próprio `ML-3A`, e o único remanescente sensível a ordem, Cenário 33 —
`falsify/status-by-agent-fallback-order` — é Python-only e exercita `status`, não `roadmap list`, que é
a superfície que este parágrafo nomeia). Era exatamente o padrão que a REQ do pin de CI já havia
corrigido uma vez (uma anotação `partial=` removida e depois reintroduzida ao perceber que alegava
cobertura demais) — mesmo defeito, arquivo diferente. `check-agent-namespace-union.sh` agora tem uma
seção de cenários dedicada (`ordering/{go,node,python}/declared-first-then-disk-only-alphabetical`) que
roda `roadmap list` contra `agents: [zulu, alfa]` (ordem alfabética deliberadamente invertida da ordem
declarada) mais um namespace só-disco (`extra`), e afirma que os 3 aparecem nessa ordem exata nos 3
CLIs — mais uma **Direção C** de falsificação (`direction-c/{go,node,python}/detects-order-regression`)
que corrompe cada resolvedor com um `sort()`/`sort.Strings()`/`.sort()` final e confirma que o gate
reprova. A ordenação continua sendo o contrato ativo consumido pelo `roadmap list` do binário (pré-v8: alinhado
ao Go/Node.js desde o `ML-2A`) — agora com prova direta, não apenas por herança de um cenário
retargetado para outra finalidade.

### `gap` conhecido — formatação do `roadmap list` do Python

<!-- trackfw-contract: gap reason=pré-v8: o roadmap list do Python formatava a saída por agente diferente de Go/Node.js — "[zulu]" seguido de "[backlog] arquivo" por linha, contra "[zulu/backlog]" seguido só do arquivo em Go/Node.js. Divergência de formatação pré-existente, encontrada durante o ML-2A (REQ-2026-08-29), fora do escopo desta REQ — a ordenação (que é o que este roadmap corrige e sobre o que os gates acima dependem) já estava alinhada no binário; só a apresentação de linha divergia. Nenhum gate compara a saída completa do roadmap list byte-a-byte neste ponto -->

### Não-regressão de `flat`

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

`roadmap_namespacing: flat` nunca passa pelo resolvedor de namespaces e nunca emite
`agent_namespace_undeclared` — esta REQ não altera nenhum comportamento de projeto `flat` (Negative
Scope da REQ).

### Falsificação — ambas as direções, provadas por `check-agent-namespace-union.sh`

<!-- trackfw-contract: gate=scripts/check-agent-namespace-union.sh -->

O gate é auto-contido (constrói seus próprios binários corrompidos; não depende de
`check-gates-falsify.sh`) e prova, empiricamente, que cada regressão abaixo faz o próprio gate
reprovar com o diagnóstico que ele mesmo emite:

| Direção | O que regride | Runtimes provados | Por que não os 3 |
|---|---|---|---|
| A | União volta a ser substituição (`agents:` não-vazio pula a varredura de disco) — o defeito original desta REQ | Go, Node.js, Python | — |
| B1 | Filtro de infraestrutura desligado — `node_modules` vira "namespace não declarado" | Go, Node.js, Python | — |
| B2 | Varredura de disco volta a seguir symlink (AC12) | Node.js, Python | Go é imune por desenho de API (`entry.IsDir()` nunca segue symlink) — não há uma corrupção de "um literal errado" equivalente em Go; ver seção de segurança acima |
| B3 | Filtro de infraestrutura volta a incluir "qualquer nome iniciado por `.`" (ML-4A, achado 1 corretivo) — `.ghost` com conteúdo real vira totalmente invisível de novo | Go, Node.js, Python | — |
| B4 | `ListMDFiles`/`_list_md_files` volta a `filepath.Glob` sobre um nome de namespace vindo do disco (ML-4A, achado 2 corretivo) — namespace `*` volta a cross-matchear o `wip/` de outros namespaces | Go | (Pré-v8: Node.js e Python nunca usaram padrão de glob interpretando um nome de disco nesse ponto — Node era `readdir`-based; Python usava `glob.glob`, que já degradava graciosamente antes da correção, sem o efeito de cross-match observado em Go) — não há regressão equivalente a injetar |
| C | Ordenação declarado-primeiro regride para alfabética pura (`sort()`/`sort.Strings()`/`.sort()` final no resolvedor) | Go, Node.js, Python | — (falsificação de uma via só, sem par oposto — ver comentário no cabeçalho do script) |

Cada direção usa uma prova de não-vacuidade própria: o binário/árvore **limpo** é verificado primeiro
contra o mesmo fixture (o namespace declarado nunca é acusado; a violação do namespace só-disco está
sempre presente antes de qualquer corrupção — sem isso, a ausência do namespace declarado no diagnóstico
não distinguiria "a regra funciona" de "a regra não rodou").

## Escrita de artefatos em LF — comportamento do binário e contexto histórico do Python (item 5, issue #216, REQ-2026-08-31)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

O binário escreve artefatos de texto (REQ, ADR, roadmap, nota, script gerado, config) em **LF**,
sempre — independente do SO onde o processo roda. Go e Node.js escrevem bytes crus e nunca traduzem
`\n`. Python precisa da mesma garantia **explícita**: `open(path, "w"/"a", ...)` e
`Path.write_text(...)` sem `newline=` usam `newline=None`, que traduz `\n` para `os.linesep` — CRLF
no Windows. Sem `newline="\n"` em toda chamada de escrita de texto em `pypi/trackfw/`, Before v8.0.0, os três runtimes produziam artefato diferente byte a byte para a mesma entrada — quebrando o contrato de
"Contrato de artefatos gerados" acima — e os `scripts/*.sh` gerados (hooks, guards) saem com `\r` no
shebang, que falha em POSIX com `bad interpreter: ...^M: no such file or directory`.

**Gate:** `scripts/check-python-writes-lf.sh` (removed in v8.0.0; sem objeto em v8: `pypi/trackfw/`
removido) — varredura estática, não dinâmica, de propósito: a CI
do upstream rodava em Linux, que nunca observa CRLF na saída (o SO não traduz), então qualquer teste
dinâmico rodando só em Linux nunca pegaria a regressão. O gate varria todo `open(`/`.write_text(` em
modo texto de escrita sob `pypi/trackfw/**/*.py` (excluindo modos binários `rb`/`wb`/`ab`) e reprovava
nomeando arquivo e linha de qualquer chamada sem `newline=` explícito — pegava no merge, em qualquer
SO, sem precisar do job caro de runner Windows.

Origem: porte fiel de `lourivalgarciajunior`, PR #225 (fechado por conflito de governança,
aproveitado integralmente — `docs/analises/2026-08-31-aproveitamento-dos-prs-222-225.md`).

## UTF-8 na saída do CLI, independente da codepage do console (item 1, issue #216, REQ-2026-08-31)

<!-- trackfw-contract: gap reason=não coberto por gate scripts/check-*.sh; antes da v8 havia um teste unitário Python-only (pypi/tests/test_cli_encoding.py::TestCliEmConsoleCp1252) para o único runtime que precisava de correção; Go já escrevia UTF-8 sem consultar codepage; desde a v8 existe só o binário Go, e a lacuna persiste: nenhum gate exercita o binário sob codepage alternativa e verifica a saída -->

O binário escreve UTF-8 na saída padrão/erro, sem consultar a codepage do console e sem
depender de nenhuma variável de ambiente. Go e Node.js já faziam isso (nenhum dos dois consulta
`chcp`/codepage do console em nenhum ponto do código). O Python passou a fazer via
`_force_utf8_output()` (`pypi/trackfw/cli.py`), chamada logo no início de `main()`: reconfigura
`sys.stdout`/`sys.stderr` com `stream.reconfigure(encoding="utf-8", errors="replace",
newline="\n")`, **dentro do processo**, incondicionalmente — não depende de
`PYTHONUTF8`/`PYTHONIOENCODING` estarem setadas por quem invoca.

**🔴 Fronteira do contrato — CLI sim, scripts de shell auxiliares não (item 4 da issue #216, ainda
aberto).** Este contrato vale para o que passa por `main()`. Scripts de shell auxiliares que
imprimem direto continuam fora dele e continuam quebrando sob codepage cp1252 —
`scripts/check-parity-contract-coverage.sh` é o próprio exemplo vivo: lê este documento (dezenas de
ocorrências do caractere `→`, U+2192) e imprime via um `python3` heredoc que **não** passa por
`cli.py`/`main()`, então não herda `_force_utf8_output()`. `scripts/windows-repro/python/checks.py:
cmd_cp1252_print` reproduz esse mecanismo em isolamento, deliberadamente sem invocar o wrapper
`.sh` (para não confundir o item 4 com o item 7, incerto, do mapeamento da issue). O item 4
permanece `REPRODUCED`/aberto — não é resolvido por #223, e não deve ser confundido com ele.

**Atualização 2026-09-02 (Wave 1 da REQ-2026-09-02):** os gates deixaram de "continuar
quebrando" — 37 dos 38 `scripts/check-*.sh` que invocam `python3` passaram a declarar
`export PYTHONIOENCODING=utf-8` no próprio arquivo, e o gerado
`attentionSignalScript` ganhou o prefixo por invocação. A única exceção nomeada é
`scripts/check-roadmap-barrier-contract.sh` (PR #238 aberto sobre o mesmo sítio). Ver a
seção "Codificação de saída declarada" no fim deste documento.

Origem: porte fiel de `lourivalgarciajunior`, PR #223 (fechado por conflito de governança,
aproveitado integralmente — `docs/analises/2026-08-31-aproveitamento-dos-prs-222-225.md`).

## Caminho dentro de artefato versionado usa sempre "/" (item 10, issue #216, REQ-2026-08-30)

<!-- trackfw-contract: gate=scripts/check-ref-separator-portability.sh partial=cobertura estrutural (assinaturas de código, não execução real do defeito) validada por falsificação manual em cópias de /tmp durante o ML que introduziu o gate; não está registrada como cenário formal em scripts/check-gates-falsify.sh -->

Caminho dentro de artefato versionado (frontmatter `roadmap:`/`req:`/`adr:`, linha do
`.trackfw-log`, chave de `.trackfw/thirdparty-provenance.json`) é **dado portável**, não caminho de
sistema de arquivos — e usa sempre `/`, independente do SO em que o comando roda.
`filepath.Join`/`path.join`/`os.path.join` continuam corretos e intocados para acessar o
filesystem local; o escopo é só o valor que acaba **escrito como texto** dentro de conteúdo
versionado.

**Escrita (AC1):** `roadmap move` normaliza o `dst` nativo com
`normalizeRefSeparator`/`_normalize_ref_separator` (substituição incondicional de `\` por `/`, não
`filepath.ToSlash` — este último é no-op em Linux/macOS, o que não normalizaria um valor sujo
herdado de um commit feito no Windows, exatamente o defeito a curar) antes de gravá-lo no
frontmatter da REQ pareada. O `.trackfw-log` (modo `by_agent`) usa concatenação
explícita `agent + "/" + basename` no binário — before v8.0.0, Go e Node já seguiam o padrão; Python foi
corrigido para igualar.

**Leitura tolerante (AC3):** todo ponto que resolve uma referência de conteúdo versionado no
filesystem, ou compara chave de string contra conteúdo sempre gravado com `/`, normaliza o valor
**já extraído do campo** antes de comparar — nunca o buffer inteiro do arquivo, que corromperia `\`
literal legítimo em exemplo/regex/prosa de ADR, REQ e roadmap (inclusive os que descrevem este
próprio defeito). Cobre: `trackfw validate` (`referenceExists`,
`validateREQRoadmapLifecycle`, `thirdparty_artifact_has_provenance`), o grafo do `serve`
(`/api/chain`, tanto o node ID quanto `edge.To`), e a cura de REQ já suja — `syncREQReferences`/
`syncReqReferences`/`sync_paired_req_references` normalizam o `roadmap:` já gravado antes de casar
por basename, senão uma REQ suja por um `roadmap move` anterior no Windows nunca é curada por um
`roadmap move` subsequente.

> 🔴 **CORREÇÃO 2026-09-02 — a cobertura acima vale para Go e Python, NÃO para o Node.** Medido com
> `grep -a` (o `npm/src/validator/index.js` é classificado como binário pelo `file`, e um `grep` sem
> `-a` o pula **em silêncio** — ver `vault/notes/serve-validator-index-detectado-como-binario-grep-silencioso-2026-08-29.md`):
>
> ```
> normalizeRefSeparator / toSlash   Go: 1   Python: 4   Node: 0
> npm/src/validator/index.js:3110   const provenanceKey = path.relative(root, destination)   <- separador nativo
> npm/src/serve/api_chain.js        0 normalizacoes, e indexa por basename (linha 145)
> ```
>
> Consequência no Node: em Windows a chave de proveniência **nunca casa**, então todo artefato de
> terceiro é reportado como sem entrada — falso positivo em massa, não falsa garantia. E o
> `/api/chain` do Node monta 14 arestas onde o Go monta 350 sobre o mesmo corpus.
>
> **Este parágrafo documentava um estado que não existe.** Um contrato de paridade que afirma
> cobertura maior que a real é pior que a ausência dele: é a fonte de verdade que o próximo leitor
> usa para decidir que não precisa olhar. Rastreado em
> `REQ-2026-09-01-regra-thirdparty-artifact-has-provenance-existe-em-go-e-python-mas-nao-no-validator-do-node.md`,
> cuja premissa também está errada — a regra **existe** no Node desde o PR #175 (7 ocorrências,
> ligada em `applyRule`); o que falta é a normalização, não a regra.

> ✅ **FECHADO 2026-09-04 pelo ML-2A (ADR-2026-09-04).** O parágrafo de correção acima
> descrevia o estado até 2026-09-02. As três lacunas do Node foram fechadas e a regra ganhou um
> critério explícito — **o consumidor, não o sistema operacional**:
>
> ```
> npm/src/lib/pathfmt.js                        <- ponto unico do runtime Node (D3)
> npm/src/validator/index.js:3196               normalizeRefSeparator(path.relative(root, destination))
> npm/src/serve/api_chain.js                    node ID normalizado (e edge.to por construcao)
> ```
>
> O `edge.to` do Node **não** precisou de normalização própria: `resolveRef()` só devolve valores
> vindos de `fileIndex`/`titleIndex`, isto é, sempre um node id — nunca o valor cru do frontmatter.
> Normalizar o id normaliza a aresta por construção. **A indexação por basename
> (`api_chain.js:145`) continua sendo um defeito separado, NÃO corrigido aqui** — é o que explica o
> resto da diferença de contagem de arestas contra o Go, e tem REQ própria.

**Fora de escopo, nomeado explicitamente** (não tocado por esta REQ):
`content_base64` da quarentena de terceiros (âncora de checksum/TOCTOU); corpo de prosa/código de
ADR/REQ/roadmap (normalização é por campo extraído, nunca por arquivo inteiro); a chave absoluta de
`integrations-manifest.json` (não-portável por design, domínio de chave já pinado nesta mesma
página).

**Gate:** `scripts/check-ref-separator-portability.sh` — estático, de propósito: em Linux/macOS
`filepath.Join`/`path.join`/`os.path.join` sempre produzem `/`, então rodar o comando de verdade
neste SO nunca reproduz o defeito (só aparece com separador nativo do Windows) — falsificar em
runtime exigiria runner Windows no CI. O gate mira **substrings de chamada de função específicas em
arquivos específicos** (18 checagens de escrita/leitura desta REQ, das **40** que o script tem hoje
— as outras 22 são do ML-2A/ADR-2026-09-04, documentadas na seção seguinte —, cobrindo cada site
conhecido no binário; uma delas, `assert_count`, exige exatamente 2 ocorrências porque `referenceExists` e
`validateREQRoadmapLifecycle` produzem coincidentemente a mesma linha de normalização em
`validator.go`, e um `grep -qF` simples passaria com apenas um dos dois normalizando) — nunca grepa
`\` solto em `docs/**`, que reprovaria sobre a própria documentação deste defeito. As assinaturas
miram o substring da propriedade normalizada, não a linha condicional inteira, para não quebrar por
reformatação inofensiva (achado do vault:
`falsify-cenario-pina-linha-de-fonte-por-sed-guard-de-plataforma-quebra-2026-08-31`). Duas guardas
de vacuidade distintas: contagem de checagens (pega alguém removendo uma chamada `assert_has`/
`assert_count` do corpo do script) e existência de arquivo por assinatura (pega diretório/arquivo
movido ou ausente, reprovando nomeadamente em vez de "0 encontrados, gate passa"). Falsificado em
cópias de `/tmp` (nunca na árvore real) em quatro cenários: revertendo o `portableDst` do Go
(regressão de escrita); revertendo a normalização só de `validateREQRoadmapLifecycle` mantendo
`referenceExists` intacto (regressão de leitura que um `assert_has` simples não pegaria — é
exatamente o motivo do `assert_count`); revertendo a normalização de
`validate_req_roadmap_lifecycle` no Python; e removendo uma chamada `assert_has` do próprio script
(vacuidade de contagem). Em todos os quatro, o gate reprova nomeando a assinatura ou contagem exata
que sumiu; sobre a árvore correta, passa com `checked=40` (eram 18 quando esta REQ fechou; o
ML-2A somou 22 e atualizou a guarda de contagem junto — ver a seção seguinte).

Origem: `lourivalgarciajunior`, issue #216, item 10.

## Separador POSIX na fronteira de emissão (ADR-2026-09-04, ML-2A)

<!-- trackfw-contract: gate=scripts/check-ref-separator-portability.sh partial=cobertura estrutural (14 assinaturas Go-only; antes da v8 eram mais, incluindo Node/Python, removidas no ML-3A); a composicao com o separador nativo do Windows so o runner de Windows exercita — em macOS/Linux filepath.Join nunca produz "\", entao a metade "emite /" e falsificavel localmente injetando a forma do Windows na ENTRADA da funcao de emissao (feito: probe base-vs-novo nos 3 runtimes antes da v8), nunca gerando-a pelo SO -->

O critério é o **consumidor**, não o SO: o trackfw emite `/` nos artefatos que ele mesmo autora e
cujo consumidor **não é o sistema de arquivos**. Onde o consumidor **é** o SO, o separador
**nativo** é o correto — `filepath.Join`/`path.join`/`os.path.join` seguem intocados.

**Ponto único por runtime (D3).** Go: `normalizeRefSeparator` (por pacote — `validator`,
`generators`, `serve`, `integrations`; a duplicação é herdada e **deliberadamente não consolidada**,
porque consolidar exigiria tocar ~15 callsites em `internal/validator/`, que a Wave 3 da mesma REQ
edita). Node: `npm/src/lib/pathfmt.js` — `generators/roadmap.js` **delega** a ele em vez de
reimplementar. Python: `pypi/trackfw/pathfmt.py` — `validator.py` e `generators/roadmap.py` delegam,
e os dois `.replace()` **inline** de `serve/api_board.py` e `serve/api_chain.py` passaram a chamá-lo.

**Categoria 1 — texto de relatório.** `tildeAbbrev`/`tildeify`/`_tildeify`. Antes deste ML os três
CLIs **discordavam entre si** no Windows, o que a D4 proíbe:

| | antes (Windows) | depois |
|---|---|---|
| Go `tildeAbbrev` | `~\.claude\settings.json` | `~/.claude/settings.json` |
| Node `tildeify` | `~\.claude\settings.json` | `~/.claude/settings.json` |
| Python `_tildeify` | `~/.claude\settings.json` | `~/.claude/settings.json` |

O Python já era **meio-corrigido** (prefixo `~/` fixo, cauda nativa) — divergência de paridade que
nenhum dos dois lados da tabela anterior registrava. `internal/generators/update.go` **não** entrou
no lote: seus display paths já são literais `"~/..."` compilados, nunca montados por junção.

**Categoria 2 — chave e identificador.** `provenanceKey` (Node, era a única divergência), node ID de
`/api/chain` (Node), `path` do `/api/board` (Go e Node; o Python já emitia `/`). O `path` do board é
devolvido verbatim pelo frontend em `GET /api/file?path=…`, onde o servidor refaz
`filepath.Clean`+`Join` — no Windows isso reconverte `/` para o separador nativo, então o round-trip
fecha; evidência: o node ID do `/api/chain` do Go e o `path` do board do Python **já** emitiam `/` e
alimentam o mesmo handler.

🔴 **A fixture de proveniência era o defeito (pré-v8: nos 3 CLIs).** Ela montava a chave com
`filepath.Rel`/`path.relative`/`os.path.relpath` — separador **nativo** —, enquanto a produção grava
por concatenação explícita com `/` (`ResolveThirdPartySkillDestination`). Em Windows (pré-v8): Go e Python
**reprovavam o produto certo** (produto normaliza, fixture não), e o Node **passava por acidente**
(fixture e produto ambos nativos). Corrigir só o produto do Node teria virado o Node de verde para
vermelho. As 3 fixtures passaram a normalizar a chave.

**Categoria 3 — string de comando de shell: zero pontos de emissão.** Medido, não presumido: os
`command` de hook são literais `"$CLAUDE_PROJECT_DIR/scripts/…"` no binário
(`internal/generators/agentfiles.go`, `pypi/trackfw/generators/hooks.py`, par Node) e o gate de wave
é **lido do markdown** do roadmap pelo `barrier`, nunca montado a partir de um caminho. Nada a
corrigir — e registrar isso é o que impede alguém de "aplicar a ADR" ali depois.

🔴 **Escopo negativo (D2).** Esta seção **não** autoriza normalizar caminho antes de `os.Open`,
`fs.readFileSync` ou `open()`. Normalizar cegamente quebra UNC (`\\server\share`) e o prefixo de
caminho longo (`\\?\`), que exige backslash **exclusivamente** — nem o Windows converte —, e o modo
de falha seria intermitente. Em todos os sítios acima o valor normalizado é **derivado** (fatia de
string, chave, id de nó) e o operando que vai à syscall é uma **expressão separada**, não tocada:
em `api_chain.js` a leitura (`fs.readFileSync(path.join(dir, file))`) e o id
(`path.join(dir, file)`) são expressões independentes sobre os mesmos operandos. Um `HomeDir` de
perfil roaming em UNC chega de verdade ao `tildeAbbrev` e **é** normalizado — seguro exatamente
porque o consumidor é texto, e por nenhuma outra razão.


## Escrita atômica — chmod no descritor vs. chmod no caminho (REQ-2026-09-01-os-fchmod, ML-1A/ML-1B)

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

O binário escreve artefatos sensíveis (identidade, manifesto de integrações, registro de
quarentena de terceiro) por escrita atômica: arquivo temporário no mesmo diretório, permissão
aplicada, `write`/`fsync`, `rename`/`replace` para o destino final. (Pré-v8: os três CLIs; o contrato não era "os 3 runtimes preservam a garantia de descritor".) Estado real, medido:

| runtime | primitiva de permissão | opera sobre | garantia TOCTOU |
|---|---|---|---|
| Go | `temporary.Chmod(mode)` | descritor | ✅ sem janela |
| Python | `os.fchmod(fd, mode)`, com fallback **condicional** (`getattr(os, "fchmod", None)`) para `os.chmod(path, mode)` só quando `os.fchmod` não existe (Windows) | descritor em POSIX; caminho só no Windows | ✅ sem janela em POSIX (byte a byte o comportamento anterior a esta REQ); janela aceita explicitamente no Windows, onde o modelo de ameaça do NTFS/ACL não é o do POSIX |
| **Node** | `chmodSync(path, mode)` — **nunca usa `fchmodSync(fd, mode)`, que existe no Node** | caminho, nos 3 SOs, inclusive POSIX | ❌ **janela aberta hoje, em produção, sem relação com Windows** — `npm/src/thirdparty/quarantine.js:28-30` e `npm/src/integrations/manager.js:94-97`; `manager.js` ainda chama `chmod` **uma segunda vez depois do `rename`**, janela extra que `npm/src/identity/config.js` do próprio Node não tem — **e aquele arquivo é a forma mais forte das três**: `fs.openSync(temporaryName, 'w', mode)` aplica o modo **na criação**, sem janela alguma, nem a do `chmod` no descritor. Ver `docs/req/REQ-2026-09-01-cli-node-usa-chmodsync-no-caminho-em-vez-de-fchmodsync-no-descritor-e-reabre-toctou-na-escrita-atomica.md` |

**Por que o Python não trocou para `chmod(path)` incondicionalmente:** consertaria o `AttributeError`
do Windows (`os.fchmod` é `Availability: Unix` na documentação do CPython) trocando um crash
barulhento por uma degradação silenciosa da garantia POSIX — os três arquivos protegidos são
justamente os que não se pode enfraquecer. O fallback é condicionado à ausência da API
(`getattr(os, "fchmod", None) is None`), nunca ao nome da plataforma (`sys.platform`/`os.name`) —
decisão medida, não palpite de SO (ver `docs/seguranca/2026-09-01-modelo-de-ameaca-da-escrita-
atomica-no-windows.md`, seção 3.2, tabela de vetores de regressão silenciosa).

**Residual aceito, nomeado explicitamente para não ser lido como "resolvido":** o `os.Rename` final ainda opera
sobre o **caminho** do temporário, não sobre o descritor — uma janela de TOCTOU pré-existente,
independente desta REQ (pré-v8: presente nos três runtimes; seção 6 do parecer de ameaça). Não é regressão desta
REQ e não é fechada por este gate; acompanhamento fica para REQ própria.

### Triplicação deliberada no Python — não extraída, gateada

<!-- trackfw-contract: none reason=v8-um-binario-runtime-unico-paridade-cross-runtime-removida -->

`pypi/trackfw/identity/__init__.py`, `pypi/trackfw/thirdparty/quarantine.py` e
`pypi/trackfw/integrations/manager.py` cada um define sua própria `_atomic_write`, sem import
cruzado. `quarantine.py` documenta a razão desde antes desta REQ: manter o pacote `thirdparty` (que
processa conteúdo baixado de terceiros, a superfície de maior desconfiança do projeto) independente
de `trackfw.integrations`. Estender um helper compartilhado violaria essa garantia; `identity.py`
ganhou o mesmo doc-comment nesta REQ (ML-1A), fechando a assimetria em que só uma das três cópias
explicava por que não importa das outras.

**Sem extração, o risco nomeado é "corrigir duas de três e esquecer a terceira"** — nada mais no
projeto detectaria isso, porque os três arquivos são independentes por desenho. `scripts/check-
atomic-write-anti-divergence.sh` existe para fechar exatamente esse risco: compara o corpo
normalizado (dedentado, para tolerar o deslocamento de indentação de `integrations/manager.py`
definir `_atomic_write` como `@staticmethod` dentro de classe, um nível mais fundo que as duas
funções de módulo) do trecho `fchmod = getattr(os, "fchmod", None)` até `os.chmod(temporary, mode)`
nas três cópias, exigindo igualdade textual exata entre elas — nunca contra um texto fixo congelado
no próprio gate. Falsificado nas duas direções em cópias de `/tmp`: as três iguais passam;
divergindo uma (mudança isolada no comentário de uma única cópia) o gate reprova nomeando qual;
apontar para um diretório sem os três arquivos, ou para uma cópia em que a âncora de extração não
bate mais (fallback removido/reescrito), reprova por vacuidade em vez de comparar silenciosamente
menos de três. Ligado a `parity:` no `Makefile`, `python3` (nunca `python`) para a extração/dedent.

Origem: achado do `hades-tf` na Wave 0 de `docs/roadmaps/wip/ROADMAP-2026-09-01-escrita-atomica-do-
cli-python-funciona-no-windows.md`; `docs/req/REQ-2026-09-01-os-fchmod-e-unix-only-e-derruba-as-
tres-escritas-atomicas-do-cli-python-no-windows.md`.

## Codificação de saída declarada — gate e script gerado (item 4, issue #216, REQ-2026-09-02)

<!-- trackfw-contract: gate=scripts/check-output-encoding-declared.sh partial=a asserção é ESTÁTICA sobre o texto-fonte. Ela prova que a declaração existe, é exportada, tem valor alias de utf_8 e precede a primeira invocação de python3 no arquivo; NÃO prova por observação de runtime que aquele python3 enxergou utf-8. Provar comportamentalmente exigiria executar os 38 gates com um python3 instrumentado, e dois deles inviabilizam isso no caminho de make parity (check-gates-falsify ~3m05s; check-barrier executa git). O mecanismo foi provado por execução UMA vez, com stub de python3 e PYTHONIOENCODING=cp1252 no ambiente: sem a declaração o filho vê cp1252, com ela vê utf-8. Formas recusadas por decisão e não por descuido: assignment sem export, e a forma de prefixo por invocação no alvo 1 (semanticamente válida, mas asseverá-la exigiria parsear pipeline de bash; zero falso positivo hoje, os 37 usam export). Tambem sao recusados handler de erro diferente de :strict (medido: com utf-8:surrogatepass um surrogate solto preservado por json.load sai como os bytes ED A0 80, UTF-8 invalido; e o handler vale tambem para o decode do stdin, onde :replace reintroduz a corrupcao silenciosa que o ML-0A reprovou) e o nome da variavel em outra caixa (pythonioencoding= e outra variavel em shell POSIX; o (?i:...) cobre so o grupo de aliases do valor). CORRECAO DO ML-2B: a afirmacao anterior desta anotacao — de que o rastreador de heredoc era heuristico mas 'comprovadamente inerte' — foi FALSIFICADA (achado B1 do parecer de qualidade de 2026-09-02): um comentario INLINE citando << armava HEREDOC_RE e derrubava o arquivo inteiro da populacao, e com isso um gate sem a declaracao passava com exit 0. O gate agora usa dois predicados: populacao (loose, sem estado de heredoc, usado para first_py3 e para a assercao (c) da allowlist) e declaracao (strict, com exclusao de heredoc). Residual declarado, agora na direcao FECHADA: do lado da declaracao o mesmo comentario inline com << ainda esconde a declaracao seguinte e o gate reprova com 'NAO declara' um arquivo que declara — ruidoso, nunca permissivo; o remedio para quem topar com isso e mover o << para comentario de linha inteira, nao reverter a separacao. Ver vault/notes/gate-literal-regex-syntax-equivalent-bypass-2026-09-01.md e vault/notes/comentario-inline-com-heredoc-derruba-arquivo-da-populacao-do-gate-2026-09-02.md -->

**Infra de gate — exceção explícita da regra dura de paridade (pré-v8: dos 3 CLIs)**, pelo mesmo critério já
aplicado no ML-1B (37 gates): `scripts/check-*.sh` é ferramenta do repositório, não superfície de
CLI; não há nada a implementar em `internal/`, `npm/src/` ou `pypi/trackfw/`. O **alvo 2** deste
gate incide sobre o binário — ele exige que o literal `attentionSignalScript` mantenha o
prefixo `PYTHONIOENCODING=utf-8` no binário, byte-idêntico.

**Alvo 1 — ferramenta.** Todo `scripts/check-*.sh` que invoca `python3` em linha de código declara
`export PYTHONIOENCODING=utf-8` antes da primeira invocação. Formas equivalentes são aceitas
(aspas, espaços extras, caixa, aliases `utf-8`/`utf8`/`utf_8`/`u8`, sufixo `:errorhandler`); menção
morta em comentário ou em corpo de heredoc **não** conta, e valor não-utf8 (`cp1252`) reprova — os
dois casos falsificados por execução. Exceção única e nomeada:
`scripts/check-roadmap-barrier-contract.sh`, porque o PR #238 está aberto sobre exatamente o sítio
do `CORPUS_HASH` e forçar a codificação lá mataria o crash **sem** tornar o hash independente do
SO. A allowlist é verificada em três frentes — o caminho existe, o arquivo **continua** sem a
declaração (se ganhar uma, o gate reprova com "exceção obsoleta" em vez de aceitar os dois estados)
e ele continua invocando `python3`.

**Alvo 2 — produto, e é o que a paridade não cobre.** `scripts/check-attention-scripts-parity.sh`
(removed in v8.0.0) comparava os 3 CLIs **entre si**: removendo o prefixo dos três, ele devolvia **exit 0** — medido, com
`GO_BIN` recompilado da árvore mutada — enquanto `check-output-encoding-declared.sh` devolvia
**exit 1** nomeando os três arquivos. Paridade mede se as implementações concordam, não se o
contrato está correto (mesmo cego de
`vault/notes/barrier-so-casa-cabecalho-de-aceite-em-portugues-2026-08-28.md`). Em v8.0.0, coberto por
`internal/generators/scaffold_parity_test.go`.

**Guarda de vacuidade nos dois alvos, falsificada por execução.** Glob `scripts/check-*.sh` vazio,
população de invocadores vazia, ou âncora do literal que deixou de casar (menos de 2 invocações
`python3 -c ... json.load(sys.stdin)` por runtime) **reprovam**, em vez de passar em silêncio. O
gate também assevera a própria auto-inclusão na população: removendo o `export` dele mesmo, ele se
nomeia como infrator.

Ligado a `parity:` no `Makefile` — e, por isso, ao `make quality` e ao job `parity` de
`.github/workflows/quality.yml`, que roda `make parity`. **Não** foi acrescentado ao subconjunto
reduzido de `release.yml` (3 gates), por decisão já registrada na
`REQ-2026-08-04-job-parity-do-ci-so-roda-4-de-14-scripts-do-make-parity...`.

## Palavra-chave de fechamento de issue no corpo do PR — fora do contrato do binário, registrada mesmo assim

<!-- trackfw-contract: gate=scripts/check-pr-closing-keyword.sh partial=o gate pergunta se a frase AFIRMA fechamento, nao se a palavra-chave portuguesa esta adjacente ao `#N`. Reescrito no ML-N1 da REQ-2026-09-05 (2026-09-25); a redacao anterior descrevia adjacencia literal e afirmava que "a forma errada CITADA como exemplo nao reprova", o que foi MEDIDO COMO FALSO. As zonas do corpo se partem em dois baldes com comportamento OPOSTO no proprio GitHub, medido por closingIssuesReferences em 7 PRs-sonda com braco de controle (#427 prosa=[426]; #428 cerca, #429 code span, #431 bloco indentado = []; #432 blockquote, #433 tabela, #434 aspas retas = [430]). Balde CODIGO (cerca, code span, bloco indentado): o GitHub IGNORA a palavra-chave ali, logo a isencao inglesa seria falsa e a mascara e subtraida dos DOIS matchers -- uma linha de fechamento em crase nao isenta, e ACUSAR e o trabalho do gate. Balde NAO-CODIGO (blockquote `> ...`, linha de tabela `| ... |`, span entre aspas RETAS): o GitHub HONRA a palavra-chave ali, logo a isencao e real; passe PROPRIO, subtraido so do matcher portugues, IMPLEMENTADO no ML-N2 (2026-09-25) e falsificado zona a zona nos dois lados -- cada zona suprime a acusacao portuguesa E deixa a isencao inglesa atravessar. O AC3 da REQ foi AMPLIADO para admitir o span entre aspas, por decisao do arquiteto e com razao medida: a frase canonica do issue #258 (`O corpo da minha PR #247 dizia "Fecha #246" ...`), que e a propria descricao deste defeito, passa EXCLUSIVAMENTE pela zona de aspas -- retiradas as aspas nao sobra sinal nenhum e o gate acusa (medido rc=1). Aspas sao o quinto de cinco mecanismos de zona, nao o unico, que era o que o AC3 proibia. A indentacao do balde de CODIGO passa a ser medida no corpo COMO O AUTOR ESCREVEU, e nao depois do mascaramento de code span: apagar um span no inicio da linha FABRICAVA 4 espacos a esquerda e silenciava a declaracao -- uma linha iniciada por code span seguida de `Fecha #246.`, apos linha em branco, media rc=0 antes do ML-N2 e mede rc=1 depois. Isso reconcilia a divida de largura declarada pelo ML-N1: as 80 linhas do censo do parecer sao a contagem linha-a-linha sobre o corpo cru (54 dentro de cerca, 26 fora, NENHUMA abrindo bloco apos linha em branco, logo 0 efetivamente apagadas), e as 304 que o ML-N1 media eram indentacao FABRICADA pelo passe anterior. Corpus A (358 PRs mergeados, 357 com corpo) antes e depois do ML-N2: rc=0 353 / rc=1 4 / rc=2 1, acusados #247/#312/#325/#330 -- veredito identico PR a PR, medido tambem em ablacao separada de cada uma das duas mudancas. Supressao por polaridade (negacao a esquerda do verbo, na mesma clausula) e heuristica DECLARADA, nao analise sintatica: ela nao fecha em regex ("Nao e verdade que fecha #12" deve acusar e "Sem contar o #99, fecha a #12" nao, com a mesma janela), e por isso toda supressao e IMPRESSA no log, nos dois caminhos de saida. Nao coberto e declarado: verbos fora das 4 familias, preterito perfeito (relata acao passada, nao declara fechamento -- #233 mediria falso positivo), segunda referencia coordenada por palavra, e zonas nao medidas (comentario HTML, <pre>/<code>, ASPAS CURVAS, cerca com atributo de linguagem). As aspas CURVAS sao residual DECLARADO e preso por cenario de autoteste (`residual-aspas-curvas-nao-sao-zona`): a sonda #434 mediu so as RETAS e o corpus A tem ZERO ocorrencia de curvas, entao trata-las junto seria extrapolacao por analogia -- a mesma que a secao 10.1 do parecer ja viu refutada duas vezes. `~~~` e analogia HERDADA e nao medida: o FENCE_RE o casa e o gate o trata como zona de codigo, sem sonda que o confirme. A largura da zona de TABELA e divida declarada: 1354 linhas apagadas no corpus A, ZERO com declaracao portuguesa e `#N`, e a forma estrita (`^| ... |$`) apaga exatamente as mesmas 1354 que a forma larga. Costura medida entre o passe de nao-codigo e a leitura de polaridade: a zona de aspas apaga DENTRO da linha, entao um token de negacao que vive numa CITACAO deixa de suprimir a declaracao do autor -- `Ele disse "nao" e fecha a #246` saia rc=0 e passa a sair rc=1, unica divergencia em 7 arranjos de negacao x zona exercitados, e na direcao fail-closed (a clausula como o autor a escreveu AFIRMA o fechamento). Presa pelo par de cenarios `costura-negacao-*`. Falso negativo por construcao nas 6 zonas: quem declarar o fechamento DENTRO de blockquote, tabela ou aspas nao e avisado -- preco escolhido para nao acusar quem apenas CITA. Nao e defesa contra evasao adversaria: o autor do corpo nao e um adversario, e alguem que quer fechar a issue e erra o idioma. Ver vault/notes/gate-literal-regex-syntax-equivalent-bypass-2026-09-01.md e docs/seguranca/2026-09-25-discriminante-do-gate-de-palavra-chave.md -->

**Não é feature de produto.** Nada em `internal/`, `npm/src/` ou `pypi/trackfw/` muda, e o
`trackfw init` **não** passa a gerar template de PR em projeto adotante. É infraestrutura deste
repositório, registrada aqui pelo mesmo precedente da seção *Site documentation drift* acima.

**O defeito.** O GitHub fecha uma issue no merge apenas com `close|closes|closed`,
`fix|fixes|fixed` ou `resolve|resolves|resolved`. Como os corpos de PR deste repositório são
escritos em português, `Fecha #246.` (PR #247) não fechou nada: o merge teve sucesso, o texto
**afirmava** que fechou, e a issue ficou aberta até alguém reparar. Mesmo padrão da auditoria de
2026-09-02 — artefato que se reporta saudável estando inerte.

**Medição sobre os corpos reais (2026-09-02).** Dos 241 PRs mergeados, apenas **4** fecharam issue
automaticamente (confirmado por `closingIssuesReferences` da API, não por leitura do texto), e os 4
usaram `Fixes #N`. Rodando o gate real contra os 241 corpos: **239 passam, 1 reprova (o PR #247, o
defeito confirmado), 1 sai `not_evaluated` (PR #49, corpo vazio) — zero falsos positivos.** Um
casamento ingênuo (palavra-chave em qualquer posição da linha) reprovaria **43** linhas no mesmo
corpus.

**A isenção é POR NÚMERO DE ISSUE.** `Fecha #246` + `Fixes #999` **reprova**; `Fecha #246` +
`Fixes #246` **passa**. Essa cláusula é load-bearing, não decoração: é ela que impede os PRs #238 e
#240 — que escrevem `Corrige o #237.` na primeira linha **e** `Fixes #237` no rodapé, e de fato
fecharam — de virarem falso positivo. Falsificada por sabotagem no Cenário 182 de
`scripts/check-gates-falsify.sh`: trocando a comparação por número por uma comparação global, o
gate sabotado fica **verde** sobre o corpo do defeito.

**`Resolve #N` passa, de propósito.** A grafia é idêntica em inglês e português, e o **inglês é
válido** no GitHub. Recusá-la seria reprovar um corpo que funciona — o pior falso positivo
possível. `Resolvido`/`Resolvida`/`Resolvem`/`Resolver` continuam recusados: são inequivocamente
portugueses e não fecham nada.

**Guarda de vacuidade, falsificada por execução.** Corpo vazio, payload sem
`.pull_request.body`, evento diferente de `pull_request`, `gh` ausente ou arquivo ilegível →
**exit 2 (`not_evaluated`)**. Nunca exit 0 em silêncio. Extração do corpo via `json.load` sobre
`$GITHUB_EVENT_PATH` — nunca `grep`/`sed` sobre o JSON, que produziria leitura parcial silenciosa
num corpo com `\n` escapado.

**Fonte do corpo: API primeiro, payload depois — e a queda entre as duas é ANUNCIADA (ML-N3,
2026-09-25).** O payload do evento é imutável: ele congela o corpo no instante daquele evento. O
gate pergunta ao GitHub qual é o corpo *agora* (`gh pr view <n> --json body`) e só cai para o
payload se não conseguir. Até o ML-N3 essa queda era **silenciosa** (`2>/dev/null`) e o log
afirmava estar lendo o *"corpo de ABERTURA"* — o que passaria a ser **falso** no mesmo commit que
ligou o gatilho `edited`, porque num payload de `edited` o corpo já é o editado. Agora o gate
imprime a **ação do evento**, a **causa** da degradação (sem número no payload · `gh` fora do PATH ·
rc e stderr do `gh`) e um `::warning::` sob `GITHUB_ACTIONS`. 🔴 Degradação **não** é vacuidade: o
payload é um corpo real, o gate mede e dá veredito; o que muda é a *precisão da fonte*. Vacuidade
continua sendo *não ter corpo* → exit 2.

**O `GH_TOKEN` é o que liga esse caminho.** Entregue no PR #416, ele ficou **inerte em CI** até o
ML-N3: `grep -c 'GH_TOKEN' .github/workflows/quality.yml` media **0** em 2026-09-25. Consequência
medida: o PR **#293** mergeou **verde** com `**Não fecha #290**` e `**Não fecha #275**` no corpo
vivo, porque a negação entrou por **edição posterior** ao último evento com payload.

**Um único matcher.** `--self-test` (usado por `make parity`, onde não há contexto de PR) e o
caminho de CI chamam a **mesma** função `evaluate_body_file`; não existe segunda cópia da regex. Um
autoteste que gerasse o próprio matcher seria exatamente o gate vácuo que a auditoria mediu.

Ligado a `parity:` no `Makefile` (modo `--self-test`) e ao job `pr-closing-keyword` de
`.github/workflows/pr-closing-keyword.yml` — **workflow próprio desde o ML-N3**, não mais um job do
`quality.yml`. Razão medida: o gate precisa reavaliar no tipo de evento `edited` (o corpo muda sem
commit novo, e `opened · synchronize · reopened`, o default, não cobre isso), e declarar `edited` no
`on:` do `quality.yml` dispararia **os 13 jobs daquele arquivo** a cada correção de typo em
descrição de PR — 11 sem `if:` e 2 com `if: always()`, nenhum com `if:` que exclua `edited` (medido
em 2026-09-25). O job tem `permissions: {contents: read, pull-requests: read}` **no job** (o bloco de
job *substitui* o do workflow, não se soma) e `GH_TOKEN: ${{ github.token }}` no step que mede o
corpo — o escopo é ler o corpo de um PR, nada além. O nome do workflow (`PR Closing Keyword`) foi
acrescentado ao `workflow_run.workflows` de `check-annotations.yml` no mesmo commit, para que sair do
`Quality` não custasse a verificação de anotações. O gatilho é preso por
`scripts/check-workflow-yaml.py` (6 mutações falsificadas). **Não** foi acrescentado a
`required_status_checks`: é decisão do arquiteto, e um gate novo em obrigatório bloqueia todo PR se
nascer com defeito.

## `serve`: `/api/chain` — vínculo `roadmap:`/`adr:` nunca resolvia por frontmatter só (ML-3D, ROADMAP-2026-09-05)

<!-- trackfw-contract: gate=scripts/check-gates-falsify.sh partial=v8-ML-3A: scripts cross-runtime removidos -->

**O defeito, medido nos 3 CLIs (pré-v8) em 2026-09-06.** `trackfw req new` (Go/Node/Python) gravava
`adr: ""` e `roadmap: ""` **sempre vazios** no frontmatter da REQ gerada — o valor real vive no
CORPO, em `## Linked ADR / ADR: <path>` e `## Linked Roadmap / Roadmap: <path>`. Os três
scanners de `/api/chain` liam **só** o bloco YAML de frontmatter. Resultado: nenhuma REQ gerada
pelo próprio CLI jamais produziu aresta REQ→ADR ou REQ→Roadmap no grafo do dashboard — não era
o caso de borda que o achado original do ML-3B media (caminho de estado desatualizado), era o
formato canônico inteiro nunca resolvendo, nos 3 CLIs (pré-v8). Medido contra os 2 vínculos reais da
árvore (REQ-2026-09-03-as-217..., REQ-2026-09-05-tres-defeitos...): 0 arestas antes, 1 cada
depois.

**A correção.** O binário passou a extrair o campo com uma varredura do CONTEÚDO inteiro
(`ExtractRefPath`, exportada de `internal/validator`; pré-v8: `extractRefPath`/`extract_ref_path` em
`npm/src/validator`, `pypi/trackfw/validator` respectivamente) em vez de só o frontmatter —
mesma função usada por `validateRefTargetsExist`/`validateREQRoadmapLifecycle`, para não
duplicar a variação linha-a-linha.

**A divergência de MECANISMO entre os 3 CLIs (pré-v8) para o mesmo resultado — declarada de propósito.**
O achado do ML-3B (`trackfw roadmap move` deixa o campo `roadmap:` gravado com a pasta de
ESTADO antiga, ex. `wip/` quando o arquivo já foi para `done/`) afeta os três scanners de forma
**desigual**, por causa de como cada um já casava o valor extraído contra o node real:

- **Go** (`internal/serve/api_chain.go`) casava `edge.To` pelo **caminho literal completo**
  contra `node.ID` — um vínculo com pasta de estado velha nunca casava, e a aresta ficava
  órfã. Precisou do MESMO fallback por basename do ML-3B
  (`validator.ResolveRoadmapRef`, restrito ao campo `roadmap:` — não `req:`/`adr:`, pela mesma
  razão de `ADR-2026-08-01-caminho-completo-no-campo-req-do-frontmatter-e-remocao-do-parametro-roots-morto`
  documentada em `resolveRoadmapRefByBasename`).
- **Node** (`npm/src/serve/api_chain.js`) e **Python** (`pypi/trackfw/serve/api_chain.py`) já
  indexavam todos os nodes por **basename**, através de todos os estados, desde antes desta
  correção — um vínculo com pasta de estado velha **já resolvia**, sem fallback adicional.
  (Precisaram, isso sim, de um fix ortogonal: `resolveRef`/`_find_node_by_ref` comparavam o
  valor extraído CRU contra a chave — que é sempre um basename — em vez de aplicar
  `path.basename()`/`os.path.basename()` primeiro; um vínculo em formato de caminho completo,
  que é o formato canônico gravado pelo gerador, nunca batia.)

Logo (pré-v8): **Go precisava do fallback de estado do ML-3B; Node e Python não precisavam, porque o
mecanismo de resolução deles nunca dependeu de igualdade de caminho completo.** Os três chegavam
ao mesmo resultado observável nos 2 vínculos medidos, por mecanismos genuinamente diferentes —
declarado aqui para que uma auditoria futura não confunda a ausência do fallback em Node/Python
com uma lacuna de paridade.

**Python tinha, além disso, uma lacuna de tipo de aresta**: a construção de arestas cobria só
REQ→ADR, ROADMAP→REQ e ROADMAP→ADR — **REQ→ROADMAP não existia em código nenhum**, independente
de frontmatter ou corpo. Corrigido junto (mesma causa: nenhum dos três scanners nunca tinha
produzido esta aresta a partir do formato canônico do gerador).

**Falsificação.** `scripts/check-gates-falsify.sh`, Cenário 194, cobre Node e Python (pré-v8) nas duas
direções (aresta presente para vínculo com pasta de estado velha; nenhum nó inventado para
basename ausente em todos os estados) invocando `handleChain`/`get_chain` diretamente via
`node -e`/`python3 -c`, com o mesmo padrão de corromper a IMPLEMENTAÇÃO (não a asserção) dos
Cenários 14/16/17/20/21/24/26/192/193. **Limite declarado**: `chainHandler` em Go é não-exportado
no pacote `serve` e não é invocável de shell sem introduzir um subcomando novo só para teste —
decisão explicitamente evitada (mudaria contrato público por motivo de testabilidade). A direção
Go é provada por `TestChainHandler_EdgeResolvesStaleStateRoadmapPath` e
`TestChainHandler_NoEdgeInventedForUnresolvableRoadmapRef`
(`internal/serve/api_chain_test.go`), com falsificação manual registrada no relatório do ML
(revert do fallback → teste reprova; restauração → teste passa) — mesmo padrão de limite
declarado do ML-3B ("provada apenas pela direção C da falsificação").

## Contenção de escrita — o predicado de reparse point, e o que ele não vê (REQ-2026-09-27, issue #444)

<!-- trackfw-contract: gate=internal/pathguard/containment_junction_windows_test.go partial=os braços de junção têm //go:build windows e só rodam no windows-latest do CI; DEDUP e OneDrive cloud-only não têm braço (o primeiro por carve-out do Go, o segundo por não ser mensurável na VM) -->

> Decisão: `fix(pathguard): o guard recusa reparse point, nao so symlink — e a ADR e emendada`
> (commit `0c30264d`, ML-1A do #444). Emenda à `docs/adr/ADR-2026-09-18-contencao-de-escrita-usa-lstat-walk-no-pathguard.md`.
> Implementação: `internal/pathguard/pathguard.go`.
> Parecer de segurança: `docs/seguranca/2026-09-27-predicado-da-contencao-de-juncao-no-windows.md`.

### O predicado atual e a mensagem

<!-- trackfw-contract: gate=internal/pathguard/containment_junction_windows_test.go partial=testa o comportamento de recusa da junção, não a string de mensagem como invariante formal -->

O predicado de `RejectSymlinks` passou de `os.ModeSymlink` para `os.ModeSymlink | os.ModeIrregular`.
A mensagem passou de `"refusing symlink path %q"` para `"refusing reparse-point path %q (mode %v)"`.
O modo é nomeado na mensagem porque falso-positivo nesta guarda **paralisa** a operação — o chamador
precisa saber por que foi barrado (AC13 da REQ-2026-09-09).

### Dependência do `go.mod` via GODEBUG `winsymlink`

<!-- trackfw-contract: gap reason=não há gate que leia o go.mod e valide que a linha `go` permanece >= 1.23; a dependência é declarada aqui para que o próximo leitor não altere a linha sem saber da consequência -->

O comportamento do predicado depende da linha `go` do `go.mod`, via `GODEBUG=winsymlink`:

| `go` no `go.mod` | comportamento padrão | `IO_REPARSE_TAG_MOUNT_POINT` (`mklink /J`) |
|---|---|---|
| `< 1.23` | `winsymlink=0` | → `ModeSymlink` (predicado antigo já captura) |
| `>= 1.23` (trackfw: `1.25.2`) | `winsymlink=1` | → `ModeIrregular` (exige predicado ampliado) |

🔴 **O mesmo código muda de comportamento por causa de uma linha do `go.mod`.** Quem alterar a linha
`go` no `go.mod` para um valor `< 1.23` muda silenciosamente o comportamento da guarda: junções
voltam a ser reportadas como `ModeSymlink` e o predicado ampliado as captura de novo — mas a
cláusula-tripwire `"junction reported ModeSymlink"` em
`internal/pathguard/containment_junction_windows_test.go` acenderia para sinalizar a mudança.

### O que o predicado NÃO cobre

<!-- trackfw-contract: gap reason=as duas limitações abaixo são de naturezas distintas (uma é carve-out intencional do Go sem risco de travessia; a outra é falso-positivo em cenário não mensurável na VM) — achatar as duas em "limitações conhecidas" perderia o que importa para quem for agir sobre elas -->

As duas limitações abaixo têm naturezas **distintas** e exigem respostas diferentes:

#### `IO_REPARSE_TAG_DEDUP` (`0x80000013`) — não vemos, e está tudo bem

<!-- trackfw-contract: gap reason=arquivo deduplicado não acende ModeIrregular por carve-out explícito no Go; não é risco de travessia e não requer gate -->

O Go tem um carve-out **intencional** para este tag (`src/os/types_windows.go`, linha 212, Go 1.27.0):

```go
case windows.IO_REPARSE_TAG_DEDUP: // tratado como arquivo regular (intencional)
```

Um arquivo deduplicado **não acende `ModeIrregular`** e passa pelo predicado como arquivo regular.
Isso não é risco: dedup não redireciona a leitura para fora da árvore de arquivos — o dado pode vir
de outra região do disco, mas a **identidade do caminho** não muda. A guarda protege contra
travessia de caminho; DEDUP não cria travessia. Nenhuma ação necessária.

#### Diretório *cloud-only* do OneDrive (`IO_REPARSE_TAG_CLOUD_FILES`, `0x9000001a`) — podemos barrar indevidamente, não medimos

<!-- trackfw-contract: gap reason=comportamento derivado de leitura de fonte (cai no default: ModeIrregular), não medido na VM (OneDrive estava vazio); é falso-positivo, não falso-negativo — o risco é operacional, não de segurança -->

Um diretório *cloud-only* (placeholder do OneDrive, conteúdo não baixado) usa este tag e
**provavelmente** acende `ModeIrregular=true`, por cair no ramo `default` da função `mode()` do Go.

⚠️ **Esta afirmação é derivada de leitura de fonte, não de medição.** A VM de teste tinha OneDrive
montado mas sem arquivos cloud-only — o cenário não foi reproduzido.

Se um ancestral entre a raiz da contenção e o arquivo-alvo estiver desidratado (cloud-only), o
predicado **recusa a operação** — falso-positivo, não falso-negativo. O risco é operacional
(operação bloqueada em WorkDir dentro do OneDrive com arquivos não sincronizados), não de segurança.

A cláusula-tripwire e o gate atual não cobrem este cenário. Para medi-lo seria necessário um
ambiente Windows com OneDrive configurado e arquivo cloud-only no caminho de trabalho.


## Detecção de remoção de fiação do guard: `guard_wiring_removed` (REQ-2026-09-02, ADR-2026-10-10)

<!-- trackfw-contract: none reason=cabeçalho de citação ao ADR e à implementação, sem alegação de comportamento própria — o conteúdo factual está nas subseções abaixo -->

> ADR: `docs/adr/ADR-2026-10-10-a-fiacao-do-guard-e-ancorada-no-origin-main-por-tupla-e-a-remocao-e-violacao-fora-do-lenient-e-do-baseline.md`
> Implementação: `internal/validator/validator_guard_wiring.go` · Testes: `internal/validator/validator_guard_wiring_test.go`

### O problema que isto fecha

<!-- trackfw-contract: none reason=narrativa histórica do problema motivador, sem alegação de comportamento de CLI atual verificável -->

Medido em 2026-10-10: apagar `hooks.PreToolUse` do `.claude/settings.json`, ou trocar os dois
`trackfw guard` por `true`, deixava o `trackfw validate` byte a byte idêntico (169 warnings).
As regras anteriores (`credential_guard_hook_resolvable`, `credential_guard_script_integrity`,
`credential_guard_mode_downgrade`) verificam o SCRIPT e o MODO, mas não a FIAÇÃO — a entrada de
hook que chama o guard.

### A regra: comparação por tupla ancorada em `origin/main`

<!-- trackfw-contract: gate=internal/validator/validator_guard_wiring_test.go partial=o gate cobre os 4 tipos de adulteração (chave apagada, matcher apagado, matcher estreitado, comando neutralizado — incluindo echo sem sufixo), a chave de desligamento D7 (disableAllHooks para Claude e Copilot, settings.local.json, Kiro enabled:false, Gemini hooksConfig.enabled:false, Codex [features] hooks=false nas formas section/dotted-key/inline-table/comment), os controles de silêncio (nunca instalado, tuples idênticas com JSON reformatado, migração legítima A2, Codex config.toml não rastreado, Codex hooks=true), o caso A4 (sem trackfw.yaml em origin/main, regra ainda deriva o ref e compara), a falha fechada (2 branches não-standard fetched → violação), a sobrevivência ao lenient mode e ao baseline (com config.Reset()), e a ausência de origin/origin/ na mensagem; R-1: bypass por campo de metadados coberto por TestGuardWiringRemoved_GuardEmCampoDeMetadata_Claude_Dispara e TestGuardWiringRemoved_GuardEmCampoDeMetadata_Cursor_Dispara; R-2: entrada com type != "command" coberta por TestGuardWiringRemoved_TypeDiferenteDeCommand_Dispara (Claude, AmazonQ); Kiro D7 com guard em metadados coberto por TestGuardWiringRemoved_Kiro_EnabledFalse_EmMetadata_NaoDisparaD7; cobertura de layout coberta por TestGuardWiringHookLayout_CobreTodasAsEntradas; NÃO cobre Cursor/Windsurf/Amazon Q com fixtures próprios via D7 (mesma lógica de extração, sem prova per-artefato) -->

A regra `guard_wiring_removed` opera sobre a **população fechada de 8 arquivos de hook**
(`credentialGuardHookFiles`), comparando as tuplas `(arquivo, evento, matcher, guard-type)` entre
`origin/main` e o disco.

| Estado do âncora | Comportamento |
|---|---|
| Sem git / sem `origin` | Silêncio |
| `origin` presente, 0 refs fetched | Silêncio — âncora do sistema já emite warning |
| `origin` presente, refs fetched mas branch ambígua (≥2 branches, nenhuma `main`/`master`) | **Falha fechada** (violação) |
| Arquivo ausente em `origin/main` | Silêncio — "nunca instalado" |
| Arquivo presente em `origin/main` | Compara tuplas |

**Tupla presente em `origin/main` e ausente no disco** → violação nomeando arquivo, CLI, guard-type,
evento e matcher.

**Equivalência de comando (A2):** as três formas históricas do guard (D2-legacy, D11-legacy,
D11-revised) são equivalentes. O `trackfw update` produz D11-revised — migrações legítimas são
silenciosas.

**Cobertura de matcher (A2):** o matcher do disco cobre o de `origin/main` quando o conjunto de
alternativas `|` do disco contém o de `origin/main`. `Bash|PowerShell` cobre `Bash`; `Bash` não
cobre `Bash|PowerShell`. Matcher com metacaracteres → não cobre (conservativo).

### Extração estrutural por esquema de CLI (R-1, R-2 — ML-2C)

<!-- trackfw-contract: gate=internal/validator/validator_guard_wiring_test.go partial=TestGuardWiringRemoved_GuardEmCampoDeMetadata_Claude_Dispara (R-1 Nested), TestGuardWiringRemoved_GuardEmCampoDeMetadata_Cursor_Dispara (R-1 Flat), TestGuardWiringRemoved_TypeDiferenteDeCommand_Dispara/Claude e /AmazonQ (R-2 Nested), TestGuardWiringHookLayout_CobreTodasAsEntradas (cobertura do mapa) -->

A extração de comandos executáveis segue o **caminho estrutural exato** do CLI — não busca
recursiva de qualquer chave `"command"` no JSON (R-1: isso permitiria bypass colocando a string
do guard num campo de metadados não-executável como `metadata_guards.command` e substituindo o
campo executável por `echo bypassed`).

| CLI | Esquema | Caminho do executável | Função geradora |
|---|---|---|---|
| Claude Code | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `mergeClaudeHookArray` |
| Codex CLI | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `mergeClaudeHookArray` |
| Gemini CLI | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `mergeClaudeHookArray` |
| Amazon Q CLI | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `mergeClaudeHookArray` |
| GitHub Copilot CLI | `hookCmdSchemaFlat` | `entry["command"]` | `InjectCopilotHooks` |
| Cursor | `hookCmdSchemaFlat` | `entry["command"]` | `InjectCursorHooks` |
| Windsurf | `hookCmdSchemaFlat` | `entry["command"]` | `InjectWindsurfHooks` |
| Kiro | `hookCmdSchemaKiro` | `entry["action"]["command"]` | `InjectKiroHooks` |

#### Escopo global — `guardGlobalHookLayout` (D16, ML-1A REQ-2026-10-25)

<!-- trackfw-contract: gate=internal/validator/validator_guard_command_schema_test.go partial=TestGuardGlobalHookLayout_CobreTodasAsEntradas (cobertura do mapa global), TestGuardGlobalHookShLegacyWarnings_MarkerEmAutoModeEnvironment_SemAviso (AC3), TestGuardGlobalHookShLegacyWarnings_AutoModeComHookCorreto_SemAviso (AC5), TestGuardGlobalHookResolvable_CopilotGlobal_MarkerEmCwdNaoContaComoFiacao (Ameaça C), TestGuardGlobalHookResolvable_Windsurf_CurrentForm_ZeroViolation (Windsurf global forma canônica), TestGuardGlobalHookResolvable_Windsurf_MissingScript_EmitsViolation (Windsurf global script ausente) -->

As regras globais (`credential_guard_global_hook_resolvable`, `git_branch_guard_global_hook_resolvable`,
`credential_guard_global_hook_sh_legacy`) lêem os arquivos em `globalGuardConfigFiles` e usam
`guardGlobalHookLayout` para a mesma restrição D16: **só o campo executável do CLI conta**.

| CLI (escopo global) | Esquema | Caminho do executável | Nota |
|---|---|---|---|
| Claude Code | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `~/.claude/settings.json` |
| Codex CLI | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `~/.codex/hooks.json` |
| Gemini CLI | `hookCmdSchemaNested` | `entry["hooks"][i]["command"]` | `~/.gemini/settings.json` |
| Cursor | `hookCmdSchemaFlat` | `entry["command"]` | `~/.cursor/hooks.json` |
| GitHub Copilot CLI | `hookCmdSchemaFlatBash` | `entry["bash"]` | `~/.copilot/settings.json` — chave `"bash"`, não `"command"` |
| Windsurf | `hookCmdSchemaFlat` | `entry["command"]` | `~/.codeium/windsurf/hooks.json` |
| Kiro (credential) | `hookCmdSchemaKiro` | `entry["action"]["command"]` | `~/.kiro/hooks/trackfw-credential-guard.json` |
| Kiro (git-branch) | `hookCmdSchemaKiro` | `entry["action"]["command"]` | `~/.kiro/hooks/trackfw-git-branch-guard.json` |

**Diferença Copilot projeto × global:** projeto usa `hookCmdSchemaFlat` (chave `"command"`);
global usa `hookCmdSchemaFlatBash` (chave `"bash"`) porque o gerador global (`mergeCredentialGuardCopilotHooks`) sempre
escreve a chave `"bash"` conforme a especificação de hooks inline de `~/.copilot/settings.json`.

**R-2:** se o campo `"type"` estiver presente no objeto executável e seu valor for diferente de
`"command"`, a entrada não é executada pelo runtime → **não conta como fiação viva**.

- Nested: `entry["hooks"][i]["type"]` presente e `!= "command"` → item ignorado.
- Flat: `entry["type"]` presente e `!= "command"` → entrada ignorada.
- Kiro: `entry["action"]["type"]` presente e `!= "command"` → entrada ignorada.

**Fail-closed em arquivo não mapeado:** se `guardWiringParseTuples` for chamado com um caminho
não registrado em `guardWiringHookLayout`, a função retorna erro — zero tuplas extraídas seria
fail-open (violação suprimida silenciosamente).

### D7 — Chaves de desligamento de hooks são violação da mesma regra

<!-- trackfw-contract: gate=internal/validator/validator_guard_wiring_test.go partial=a cobertura D7 é provada por: TestGuardWiringRemoved_DisableAllHooks_Dispara (Claude disableAllHooks), TestGuardWiringRemoved_SettingsLocalDisableAll_Dispara (settings.local.json), TestGuardWiringRemoved_Kiro_EntryEnabled_False_Dispara (Kiro enabled:false), TestGuardWiringRemoved_Gemini_HooksConfigDisabled_Dispara (Gemini hooksConfig.enabled:false), TestGuardWiringRemoved_Copilot_DisableAllHooks_Dispara (Copilot disableAllHooks em .github/hooks/trackfw-attention.json), TestGuardWiringRemoved_Codex_Toml{Section,InlineTable,DottedKey,CommentInline}_Dispara (Codex config.toml 4 formas); o parser TOML usa tri-state (tomlHooksAbsent/tomlHooksTrue/tomlHooksDisabledOrUnknown): somente hooks=true conta como habilitado, qualquer outra menção em contexto [features] é falha fechada -->

| CLI | Arquivo | Chave |
|---|---|---|
| Claude Code | `.claude/settings.json` | `disableAllHooks: true` |
| Claude Code (local) | `.claude/settings.local.json` | `disableAllHooks: true` — verificado só no disco (não rastreado) |
| GitHub Copilot CLI | `.github/hooks/trackfw-attention.json` | `disableAllHooks: true` |
| Gemini CLI | `.gemini/settings.json` | `hooksConfig.enabled: false` |
| Kiro | `.kiro/hooks/trackfw-attention.json` | `"enabled": false` em entrada de guard |
| Codex CLI | `.codex/config.toml` | `[features] hooks = false`, `features.hooks = false`, `features = { hooks = false }` (inline table) — só se rastreado no git; qualquer forma que não seja `hooks = true` é tratada como desligado (falha fechada) |
| Windsurf, Amazon Q | — | nenhuma chave documentada |

Chave de desligamento ativa no disco e ausente/inativa em `origin/main` → violação da mesma regra
`guard_wiring_removed`, mesma severidade.

### Carve-outs: a regra é imune a lenient mode e a baseline

<!-- trackfw-contract: gate=internal/validator/validator_guard_wiring_test.go partial=TestGuardWiringRemoved_ViolaçaoSobreviveAoLenient prova os dois braços (lenient mode + SaveBaseline) via Validate() com fixture real; prova que a violação permanece em violations (não em warnings) com governance_mode:lenient + lenient_until futuro, e que SaveBaseline não suprime a violação depois -->

A regra entra em:
- `credentialGuardAnchoredRules` → baseline (`.trackfw-baseline.json`) não a suprime
- `lenientCarveoutRules` → `governance_mode: lenient` não a move para warnings

A violação é uma **contradição entre artefatos vivos** (`origin/main` × disco), não dívida histórica.

### Resíduos declarados

<!-- trackfw-contract: none reason=autodeclaração de limites, não alegação de comportamento verificável -->

- **R2 — Escopo global** (`~/.claude/settings.json` etc.): fora do git, sem âncora.
- **R3 — `.codex/config.toml` não rastreado** com `[features] hooks = false`.
- **R4 — `git remote remove origin`** (leva o âncora ao estado silencioso).
- **R5 — Adversário com permissão de merge em `main`**: fora do escopo (ADR-2026-08-12).
- **R7 — Windsurf e Amazon Q**: nenhuma chave de desligamento encontrada na documentação.

## Prazo em operações de rede — variáveis, padrões e caminhos de falha (REQ-2026-10-12, ADR-2026-10-12, ML-1B, issue #556)

<!-- trackfw-contract: gate=internal/netdeadline/netdeadline_test.go partial=TestDefaultNetworkTimeout,TestDefaultPushTimeout prova que os dois padrões (60 s e 30 min) são os valores compilados; qualquer alteração nos defaults quebra esses dois casos -->

Toda operação de rede do CLI Go carrega um prazo. Dois controles configuram os prazos:

| Variável | Padrão | Limite superior aceito | Tipo de operação coberta |
|---|---|---|---|
| `TRACKFW_NETWORK_TIMEOUT` | 60 s | 24 h | Leitura de metadados: `git fetch`, `git ls-remote`, `gh pr list`, `gh api` GET/leitura |
| `TRACKFW_PUSH_TIMEOUT` | 30 min | 24 h | Transferência de dados: `git push` |

Valores inválidos (zero, negativos, acima de 24 h, texto não parsável) emitem aviso em stderr e
usam o padrão — o prazo nunca é desligado.

### Detecção no chamador

<!-- trackfw-contract: gate=internal/commands/netfailpath_test.go partial=TestPush_FetchTimeout_WarningNamesTimeout_PushProceeds,TestRelease_LSRemoteTimeout_FailsClosed afirma que errors.Is(err, netdeadline.ErrTimeout) distingue estouro de prazo de erros genéricos nos dois caminhos de falha cobertos -->

```go
if errors.Is(err, netdeadline.ErrTimeout) { /* estouro nomeado */ }
```

`*netdeadline.TimeoutError` implementa `Is(ErrTimeout) bool`. A mensagem formatada segue o ADR D5:

```
git fetch timed out after 60s (TRACKFW_NETWORK_TIMEOUT)
```

### Caminho de falha por ponto de chamada

<!-- trackfw-contract: gate=internal/commands/netfailpath_test.go partial=TestPush_FetchTimeout_WarningNamesTimeout_PushProceeds,TestShip_FetchTimeout_WarningNamesTimeout,TestBranchPrune_FetchTimeout_WarningNamesTimeout_FieldsSet,TestRelease_FetchTimeout_MessageNamesTimeoutError,TestRelease_LSRemoteError_FailsClosed,TestRelease_LSRemoteTimeout_FailsClosed,TestRelease_TagObjectPostTimeout_UncertainState,TestRelease_RefPostTimeout_UncertainState,TestShip_DetectSquashMerges_GhTimeout_WarnsDegradation afirma o comportamento de cada linha da tabela: mensagem nomeia TRACKFW_NETWORK_TIMEOUT, falha-padrão não usa a mensagem de estouro, estado remoto incerto declarado nos POSTs -->

| Comando | Ponto | Falha-padrão (sem prazo) | Comportamento com estouro (ADR D1/D5) |
|---|---|---|---|
| `trackfw push` | `git fetch origin --prune` | aviso "offline or no remote"; push prossegue | aviso nomeia `TRACKFW_NETWORK_TIMEOUT`; push prossegue |
| `trackfw ship` | `git fetch origin --prune` | aviso "offline or no remote"; commit/push prosseguem | aviso nomeia `TRACKFW_NETWORK_TIMEOUT`; commit/push prosseguem |
| `trackfw branch prune` | `git fetch origin --prune` | aviso "offline, no remote, or fetch failed"; análise prossegue com dados possivelmente velhos | aviso nomeia `TRACKFW_NETWORK_TIMEOUT`; campos `fetchFailed`/`fetchTimedOut` ficam `true` internamente para uso pelo passo remoto (ROADMAP-2026-10-10) |
| `trackfw release tag` | `git fetch origin --prune` | falha fechada: `could not fetch origin` | falha fechada: mensagem nomeia `TRACKFW_NETWORK_TIMEOUT` (via `%s` sobre `err.Error()`) |
| `trackfw release tag` | `git ls-remote --tags` | **antes da correção ML-1B:** erro descartado, tag tratada como ausente | falha fechada: `could not confirm tag <tag> is absent from remote: <err>` (ADR D7/A5) |
| `trackfw release tag` | POST `git/tags` (criação do objeto) | `gh api failed creating the tag object` | `<TimeoutError> — remote state is uncertain: check if the tag was created on GitHub before running again` (ADR D7/A8) |
| `trackfw release tag` | POST `git/refs` (criação do ref) | `gh api failed creating the tag ref` | `<TimeoutError> — remote state is uncertain: check if the ref was created on GitHub before running again` (ADR D7/A8) |
| `trackfw ship` / `trackfw push` | `gh pr list` dentro de `detectPendingSquashMerges` | degradação silenciosa; heurística de conteúdo continua | aviso nomeia `TRACKFW_NETWORK_TIMEOUT`; heurística de conteúdo continua (ADR D7/A7) |

### `gh pr create` — sem prazo (por construção)

<!-- trackfw-contract: none reason=gh pr create não passa pelo executor runNetworkCmd; o prazo é aplicado pelo gh CLI internamente, fora do nosso controle -->

`gh pr create` não é envolvido pelo executor `runNetworkCmd` — ele é disparado pelo `os/exec` do
shell sem contexto de cancelamento do trackfw. O prazo `TRACKFW_NETWORK_TIMEOUT` não se aplica a
ele. Se o comando travar, o usuário deve interrompê-lo com Ctrl-C.

### Resíduos declarados

<!-- trackfw-contract: none reason=autodeclaração de limites; não são alegações de comportamento verificável -->

- **R1**: `git push` usa `TRACKFW_PUSH_TIMEOUT` (30 min); `TRACKFW_NETWORK_TIMEOUT` não o afeta.
- **R2**: `gh pr create` não tem prazo gerenciado pelo trackfw (ver acima).
- **R3**: valores acima de 24 h são rejeitados silenciosamente; o aviso vai para stderr, não stdout.

## Claude Code directory resolution — `ClaudeConfigDir`, `home_divergence_windows` (ADR-2026-10-14, REQ-2026-09-01, ML-1A/ML-1B/ML-1D)

<!-- trackfw-contract: gate=internal/agentconfig/agentconfig_test.go,internal/validator/validator_home_divergence_rule_test.go,internal/generators/update_harness_home_divergence_ml1b_test.go,internal/generators/update_harness_d5_notice_ml2d_test.go,internal/integrations/manager_claude_test.go partial=TestClaudeConfigDir_CLAUDE_CONFIG_DIR_Honoured,TestClaudeConfigDir_Default_JoinsHomeDotClaude,TestClaudeConfigDir_Windows_UsesUserprofile prove the three-step resolution order and CLAUDE_CONFIG_DIR root-placement; TestClaudeConfigDir_RelativeCLAUDE_CONFIG_DIR_ReturnsError,TestClaudeConfigDir_SpacesOnlyCLAUDE_CONFIG_DIR_FallsThrough prove R-1 (ML-2D): relative paths rejected, spaces treated as unset; TestHomeDivergenceWindows_Divergent,TestHomeDivergenceWindows_NoDivergence,TestHomeDivergenceWindows_NotWindows,TestHomeDivergenceWindows_CaseAndTrailingSlash prove the home_divergence_windows firing conditions (EqualFold + normHomePath); TestHomeDivergenceWindows_ClaudeConfigDir_MessageCitesDir proves R-4 (ML-2D): warning cites CLAUDE_CONFIG_DIR when set; TestHarnessD5InertRemainderReported,TestHarnessDisplayPathWithClaudeConfigDirOutsideHome prove D5 inert-remainder reporting and display-path; TestHarnessD5Notice_ClaudeConfigDir_ConditionalMessage,TestHarnessD5Notice_WindowsDivergence_UnconditionalMessage,TestHarnessD5Notice_RelativeCLAUDE_CONFIG_DIR_TargetFailed prove R-3/R-1 (ML-2D): conditional D5 message and A7-failure on relative path; TestManagerClaudeDir_WindowsDivergence_AgentLandsUnderCLAUDE_DIR,TestManagerClaudeDir_CLAUDE_CONFIG_DIR_AgentLandsAtRoot,TestManagerClaudeDir_NoDiv_PathIdentical prove that Manager.ClaudeDir routes global agents/skills to the correct directory; no script gate for the Windows-only runtime path (windows branch not exercised in macOS/Linux CI) -->

`agentconfig.ClaudeConfigDir` (`internal/agentconfig/agentconfig.go`, A1 of ADR-2026-10-14 D6)
resolves the directory that contains Claude Code's `settings.json`. Both the `update harness`
writer (`internal/generators/update.go`, `harnessCredentialGuardTargetClaude`,
`harnessGitBranchGuardTargetClaude`) and the `validate` auditor
(`internal/validator/validator_git_branch_guard.go`,
`internal/validator/validator_credential_guard.go`) call the same function — enforcing D3
(one resolver per CLI so writer and auditor always agree). The same function governs global
agents and skills: `Manager.ClaudeDir` (`internal/integrations/manager.go`) is set to
`agentconfig.ClaudeConfigDir` for `claude/global` plans
(`internal/commands/integrations_flags.go`, `internal/commands/init.go`,
`internal/generators/update.go`).

**Resolution order:**

1. **`CLAUDE_CONFIG_DIR`** — when set, non-empty, and **absolute** after `filepath.Clean`:
   returns `filepath.Clean(CLAUDE_CONFIG_DIR)`. `settings.json` lives at the **root** of this
   directory (no `.claude/` subdir) — measured on Windows ARM64 2026-10-14
   (`docs/portabilidade/2026-10-14-guard-global-home-userprofile-vm.md`, Passo 3.1).
   Cross-platform: applies on macOS, Linux, and Windows alike.
   **R-1 (ML-2D):** if the value is not absolute after `filepath.Clean` (e.g. `../evil`, `rel`),
   `ClaudeConfigDirWithSource` returns a named error → A7-finding in `validate`,
   `TargetFailed` in the `update harness`. Spaces-only is treated as "not set" (falls through
   to step 2/3).

2. **Windows OS home (`USERPROFILE`)** — when `CLAUDE_CONFIG_DIR` is absent and
   `GOOS == "windows"`: `os.UserHomeDir()` (reads `USERPROFILE`).
   `settings.json` lives at `<USERPROFILE>/.claude/settings.json`.
   Measured 2026-10-14 on Windows ARM64, Claude Code 2.1.299, three terminals
   (`docs/portabilidade/2026-10-14-guard-global-home-userprofile-vm.md`, Passo 3a, evidence 3a).

3. **`homedir.Dir()`** — on all other platforms: reads `HOME` first, falls back to
   `os.UserHomeDir()`. `settings.json` lives at `<homedir.Dir()>/.claude/settings.json`.

### `home_divergence_windows` — informative warning, never a violation

<!-- trackfw-contract: gate=internal/validator/validator_home_divergence_rule_test.go partial=TestHomeDivergenceWindows_Divergent proves one warning is emitted with HOME and USERPROFILE paths named; TestHomeDivergenceWindows_NoDivergence proves silence when HOME equals USERPROFILE; TestHomeDivergenceWindows_NotWindows proves silence outside Windows; TestHomeDivergenceWindows_CaseAndTrailingSlash proves that paths differing only in case or trailing slash do not trigger the rule; TestHomeDivergenceWindows_ClaudeConfigDir_MessageCitesDir (R-4 ML-2D) proves that the warning cites CLAUDE_CONFIG_DIR=%q when set and "OS home (measured)" when not -->

On Windows, when `HOME` is non-empty and differs from `os.UserHomeDir()` (`USERPROFILE`)
after `normHomePath` (replaces `\` with `/`, strips trailing slashes) followed by
`strings.EqualFold` (A3, ADR-2026-10-14), `trackfw validate` emits one informative warning.
The rule id is `home_divergence_windows`, severity `warning`, routed through
`applyRuleWarnOnly` (`internal/validator/validator.go`) — not promotable to violation, and
silenced only by `rules.home_divergence_windows: off`.

The single warning:

- names `HOME` and `USERPROFILE` (the OS home);
- names Claude Code as measured reading `USERPROFILE` (Passo 3a);
- names inferred CLIs (Gemini, Cursor, Copilot, Kiro) as continuing under `HOME`
  until measured (D2, ADR-2026-10-14); Codex is now measured (ML-4A4) and uses
  `CODEX_HOME` or `USERPROFILE` — it is **not** in this inferred list;
- names Windsurf as not measured (A8): the harness writes to
  `homedir.Dir()/.codeium/windsurf/hooks.json` (HOME first, via
  `harnessCredentialGuardTargetWindsurf`) while the auditor reads from
  `os.UserHomeDir()/.codeium/windsurf/hooks.json` (USERPROFILE, via
  `credentialGuardGlobalInstalledWindsurf`);
- appends the D5 inert-remainder notice inline when `HOME/.claude/settings.json` contains
  trackfw guard wiring.

When `HOME` equals `USERPROFILE` (the common case on native cmd.exe / PowerShell),
when `HOME` is empty, when `USERPROFILE` is absent (`os.UserHomeDir()` errors), or
outside Windows: the rule returns nil — silence.

### D5 — inert remainder is reported, never deleted

<!-- trackfw-contract: gate=internal/generators/update_harness_home_divergence_ml1b_test.go,internal/generators/update_harness_d5_notice_ml2d_test.go,internal/agentconfig/agentconfig_test.go,internal/validator/validator_home_divergence_rule_test.go partial=TestHarnessD5InertRemainderReported proves that TargetResult.Message names the inert path when HOME/.claude/settings.json contains guard wiring and claudeDir points elsewhere; TestHarnessDisplayPathWithClaudeConfigDirOutsideHome proves that claudeSettingsDisplayPath returns the absolute path (not ~/…) when the resolved dir is outside homedir.Dir(); TestHarnessD5Notice_ClaudeConfigDir_ConditionalMessage (R-3 ML-2D) proves that the D5 message is the conditional form (cites CLAUDE_CONFIG_DIR, omits "remove it by hand") when CLAUDE_CONFIG_DIR drove resolution without Windows divergence; TestHarnessD5Notice_WindowsDivergence_UnconditionalMessage proves the unconditional "remove it by hand" form when Windows HOME≠USERPROFILE divergence is present; TestHarnessD5Notice_RelativeCLAUDE_CONFIG_DIR_TargetFailed (R-1 ML-2D) proves that a relative CLAUDE_CONFIG_DIR produces TargetFailed; TestClaudeConfigDir_RelativeCLAUDE_CONFIG_DIR_ReturnsError proves the named error at the agentconfig level; TestClaudeConfigDir_SpacesOnlyCLAUDE_CONFIG_DIR_FallsThrough proves spaces-only treated as unset; TestHomeDivergenceWindows_ClaudeConfigDir_MessageCitesDir (R-4 ML-2D) proves that the home_divergence_windows warning cites CLAUDE_CONFIG_DIR=%q when set, and "OS home (measured)" when not set -->

When `HOME` ≠ `USERPROFILE` (Windows divergence) or `CLAUDE_CONFIG_DIR` is set, a guard
written under the old `HOME/.claude/settings.json` may no longer be active. The `update
harness` reports this via `withD5Notice` (`internal/generators/update.go`) and
`validateHomeDivergenceWindows` (`internal/validator/validator_home_divergence_rule.go`)
reports it inline.

**R-3 (ML-2D):** `withD5Notice` uses a conditional message when `CLAUDE_CONFIG_DIR` drove
resolution and there is no Windows HOME≠USERPROFILE divergence — the notice explains that
the file is inert *only* for Claude Code instances running with the same `CLAUDE_CONFIG_DIR`
and instructs the user **not** to delete it. With Windows divergence (regardless of
`CLAUDE_CONFIG_DIR`), the original "remove it by hand" message applies because `HOME/.claude`
is unconditionally inert in that context.

**R-1 (ML-2D):** `CLAUDE_CONFIG_DIR` set to a non-absolute path (e.g. `../evil`, `rel`) is
rejected by `ClaudeConfigDirWithSource` with a named error (A7-failure), producing
`TargetFailed` in the harness and a finding in `validate`.

**R-4 (ML-2D):** the `home_divergence_windows` warning now cites `CLAUDE_CONFIG_DIR=%q`
when the variable is set, rather than the fixed phrase "the OS home (measured)".

The old file is **never deleted** — it is the user's own configuration file.

### Codex CLI directory resolution — `CodexConfigDir` (ADR-2026-10-14, REQ-2026-11-15, ML-4A4)

<!-- trackfw-contract: gate=internal/agentconfig/agentconfig_test.go,internal/generators/update_test.go,internal/generators/update_harness_d5_notice_ml2d_test.go,internal/validator/validator_git_branch_guard_test.go,internal/validator/validator_home_divergence_rule_test.go,internal/commands/agents_skills_test.go,internal/commands/init_test.go partial=TestCodexConfigDir_CODEX_HOME_Honoured,TestCodexConfigDir_Default_JoinsHomeDotCodex,TestCodexConfigDir_Windows_UsesUserprofile prove the three-step resolution order and CODEX_HOME root-placement; TestCodexConfigDir_RelativeCODEX_HOME_ReturnsError proves R-1: relative paths rejected; TestOSCLIHomeResolver_WindowsBranch_Codex proves Windows uses USERPROFILE for Codex; TestCodexHooksDisplayPath_EmptyDir_FallsBack,TestCodexHooksDisplayPath_InHome_UsesRelative,TestCodexHooksDisplayPath_OutsideHome_UsesAbsolute (agentconfig_test.go) prove ML-4A4 R1: CodexHooksDisplayPath returns absolute path outside HOME, tilde form inside HOME; TestHarnessCodexTarget_CODEX_HOME_WritesAtRoot (update_test.go) proves D3 credential-guard write-side: harness writes to $CODEX_HOME/hooks.json root when CODEX_HOME is set; TestHarnessCodexGitBranchTarget_CODEX_HOME_WritesAtRoot (update_test.go) proves D3 git-branch-guard write-side: same guarantee for the git-branch writer; TestGuardGlobalHookResolvable_CodexCODEX_HOME_ReadsFromRoot (validator_git_branch_guard_test.go) proves D3 credential-guard audit-side: validator reads from $CODEX_HOME/hooks.json when CODEX_HOME is set; TestGuardGlobalHookResolvable_GitBranchCodexCODEX_HOME_ReadsFromRoot (validator_git_branch_guard_test.go) proves D3 git-branch-guard audit-side: same guarantee for the git-branch audit loop; TestGuardGlobalHookShLegacyWarnings_CodexCODEX_HOME_MessageNamesRealPath (validator_git_branch_guard_test.go) proves ML-4A4 R1 Sh loop: warning message names real CODEX_HOME path, not ~/.codex/hooks.json; TestGuardGlobalHookLegacyWarnings_CodexCODEX_HOME_AllLoopsNameRealPath (validator_git_branch_guard_test.go) proves ML-4A4 R5: all 5 audit loops (Sh/D2/D11/D11Rev/D18) name real CODEX_HOME path in warning message; TestInertCodexGuardPath_DifferentDirs_WithGuardMarker (agentconfig_test.go) proves ML-4A4 R2 arm: InertCodexGuardPath detects guard at HOME/.codex when codexDir differs; TestInertCodexGuardPath_SameDirs_NoNotice (agentconfig_test.go) proves ML-4A4 R2 counter-arm: equal paths suppress the D5 notice; TestHarnessD5NoticeCodex_CODEX_HOME_ConditionalMessage (update_harness_d5_notice_ml2d_test.go) proves ML-4A4 R2 integration arm: D5 message is conditional form (cites CODEX_HOME) when CODEX_HOME drives resolution without Windows divergence; TestHarnessD5NoticeCodex_SamePaths_NoMessage (update_harness_d5_notice_ml2d_test.go) proves ML-4A4 R2 integration counter-arm: no D5 notice when codexDir == HOME/.codex; TestHomeDivergenceWindows_CodexPhrase_NormalPath,TestHomeDivergenceWindows_CodexPhrase_ErrorPath (validator_home_divergence_rule_test.go) prove ML-4A4 R4: Codex phrase pinned in home_divergence_windows warning; TestHarnessCatalogTarget_CodexAgents_CODEX_HOME_WritesUnderCodexHome (update_test.go) proves ML-4A4 R6: codex-agents writes under $CODEX_HOME/agents/ when CODEX_HOME is set at the generators layer; skills at ~/.agents/skills/ are unaffected (source unverified — not changed, not tested here); TestInstallGlobalCodexRespectsCodexHome (agents_skills_test.go) proves ML-4A4 R6 at the commands layer: integrationsManager() CodexDir wiring makes `agents install --scope global --targets codex` write under $CODEX_HOME/agents/ and the auditor (list --global) reports the artifact as current+managed; TestInitGlobalCodexRespectsCodexHome (init_test.go) proves ML-4A4 R6 for the init path: installAITools (site 621) CodexDir wiring makes `trackfw init --ai-tools codex --scope global` write under $CODEX_HOME/agents/; TestInitPreCheckRejectsSymlinkInCodexHome (init_test.go) proves ML-4A4 R6 for the pre-check path: preCheckAIToolDestinations (site 125) CodexDir wiring makes a symlink at $CODEX_HOME abort executeScaffoldAndInstall before any project file is written; TestHarnessD5NoticeCodex_WindowsDivergence_RemoveItByHand (update_harness_d5_notice_ml2d_test.go) proves ML-4A5: on Windows with HOME≠USERPROFILE and no CODEX_HOME, withD5NoticeCodex fires the else-branch ("remove it by hand") and names the inert old path; TestHarnessD5NoticeCodex_GitBranch_CODEX_HOME_ConditionalMessage (update_harness_d5_notice_ml2d_test.go) proves ML-4A5: withD5NoticeCodex fires for harnessGitBranchGuardTargetCodex (not only harnessCredentialGuardTargetCodex) — D5 message is conditional form (cites CODEX_HOME) for the git-branch-guard target when CODEX_HOME drives resolution without Windows divergence -->

`agentconfig.CodexConfigDir` (`internal/agentconfig/agentconfig.go`, ML-4A4 of REQ-2026-11-15)
resolves the directory that Codex CLI reads its `hooks.json` from. Both the `update harness`
writer (`internal/generators/update.go`, `harnessCredentialGuardTargetCodex`,
`harnessGitBranchGuardTargetCodex`) and the `validate` auditor
(`internal/validator/validator_git_branch_guard.go`) call the same function — enforcing D3
(one resolver per CLI so writer and auditor always agree).

**Resolution order:**

1. **`CODEX_HOME`** — when set, non-empty, and **absolute** after `filepath.Clean`:
   returns `filepath.Clean(CODEX_HOME)`. `hooks.json` lives at the **root** of this
   directory (no `.codex/` subdir) — measured 2026-11-17 on Codex 0.169.0
   (`docs/portabilidade/2026-11-17-ml-4a-codex-flags-e-home-windows.md`, seção HOME).
   Cross-platform: applies on macOS, Linux, and Windows alike.
   **R-1:** if the value is not absolute after `filepath.Clean`, `CodexConfigDirWithSource`
   returns a named error → A7-finding in `validate`, `TargetFailed` in the `update harness`.

2. **Windows OS home** — when `CODEX_HOME` is absent and `GOOS == "windows"`:
   `os.UserHomeDir()` returns `USERPROFILE` (the env var that Windows sets from the same
   `FOLDERID_Profile` that Codex reads via its OS API). `hooks.json` lives at
   `<USERPROFILE>/.codex/hooks.json`.
   Measured 2026-11-17 — Codex uses `SHGetKnownFolderPath/FOLDERID_Profile` (same as Claude).
   **Residual:** if `USERPROFILE` is manually overridden to a path different from
   `FOLDERID_Profile`, trackfw writes to the overridden path while Codex reads the OS API
   path — the same gap that exists for Claude. Not measured in this ML.

3. **`homedir.Dir()`** — on all other platforms: reads `HOME` first, falls back to
   `os.UserHomeDir()`. `hooks.json` lives at `<homedir.Dir()>/.codex/hooks.json`.

### Residuals declared

<!-- trackfw-contract: none reason=self-declared limits; not verifiable-behaviour claims -->

- **Inferred CLIs** (Gemini, Cursor, Copilot, Kiro): home resolution unchanged
  (`homedir.Dir()`, HOME first) until each CLI is measured on Windows (D2, ADR-2026-10-14).
  Codex is now measured (ML-4A4, above) and removed from this list.
- **Windsurf**: not measured — harness writes under `homedir.Dir()` (HOME), auditor reads
  under `os.UserHomeDir()` (USERPROFILE); divergence is declared and named by
  `home_divergence_windows`, not resolved.

### `project_foreign_write_windows` — informative warning, never a violation

<!-- trackfw-contract: gate=internal/validator/validator_project_foreign_write_windows_test.go partial=TestProjectForeignWrite_ForeignWriteACE proves one warning is emitted when AU (S-1-5-11) has (OI)(CI) Modify on the project root, names the SID, and the explicit-ACE remedy includes /grant *<ownerSID>:(OI)(CI)(F) before /remove:g (D2.2); TestProjectForeignWrite_CleanDACL proves silence when only owner/SYSTEM/Administrators have ACEs; TestProjectForeignWrite_TrackfwDirForeignACE proves the .trackfw\ check fires independently and names the subdirectory; TestProjectForeignWrite_ReadOnlyACENoWarning proves that a read-only (RX, mask 0x1200a9) ACE for a foreign SID does not trigger the rule; TestProjectForeignWrite_DACLReadError proves D3: a non-existent or unreadable path emits a warning rather than nil; TestProjectForeignWrite_ContainerInheritOnlyACE (f) proves R-1: a CI|IO ACE granting FILE_ADD_SUBDIRECTORY to AU fires the rule; TestProjectForeignWrite_ForeignWriteACE_EachBit proves each D2 right in isolation triggers the rule (isolation assertion: stored mask ∩ d2WriteMask == target bit); TestProjectForeignWrite_InheritedACERemedy proves R-5: an inherited ACE (INHERITED_ACE flag) produces a warning with /inheritance:d, /grant *<ownerSID>:(OI)(CI)(F), and /remove:g in that order (D2.2); TestProjectForeignWrite_RemedyPreservesOwnerWrite/explicit proves D2.2: applying the printed explicit-ACE remedy to a fixture where only S-1-5-11 grants write access preserves the owner's write capability and removes S-1-5-11 from the DACL; TestProjectForeignWrite_RemedyPreservesOwnerWrite/inherited proves D2.2: applying the printed inherited-ACE remedy to the same fixture preserves the owner's write capability and removes S-1-5-11 from the DACL; no script gate for the Windows-only runtime path (windows branch not exercised in macOS/Linux CI) -->

On Windows, `trackfw validate` reads the DACL of the project root (`os.Getwd()`) and,
if present and not a reparse point (junction or symlink), `.trackfw\`. When any
`ACCESS_ALLOWED` ACE that (a) applies to the object itself (`INHERIT_ONLY_ACE` absent),
(b) is inheritable to files (`OBJECT_INHERIT_ACE` set), or (c) is inheritable to
containers (`CONTAINER_INHERIT_ACE` set) grants at least one of the D2 write-equivalent
rights to a SID outside the trusted set, an informative warning is emitted (R-1).

If `.trackfw\` is a reparse point, a warning is emitted and its DACL scan is skipped —
`GetNamedSecurityInfo` by name follows reparse points to their target, which is outside
the project's control.

The remedy message distinguishes ACE types (R-5): for explicit ACEs (no `INHERITED_ACE`
flag), the message cites `icacls "<dir>" /grant *<ownerSID>:(OI)(CI)(F) && icacls "<dir>" /remove:g *<SID>`;
for inherited ACEs (`INHERITED_ACE` flag set), it cites
`icacls "<dir>" /inheritance:d && icacls "<dir>" /grant *<ownerSID>:(OI)(CI)(F) && icacls "<dir>" /remove:g *<SID>`.
Both forms include `/grant *<ownerSID>:(OI)(CI)(F)` before `/remove:g` to preserve the
owner's write access when the only write-granting ACE is the one being removed (D2.2, #569).
D3 error messages (DACL unreadable, GetAce failure) carry their own suffix without ACL
remediation commands.

The rule id is `project_foreign_write_windows`, severity `warning`, routed through
`applyRuleWarnOnly` (`internal/validator/validator.go`) — not promotable to violation, and
silenced only by `rules.project_foreign_write_windows: off`.

**D2 write-equivalent rights** (`d2WriteMask` in
`internal/validator/validator_project_foreign_write_windows.go`):
`FILE_WRITE_DATA` (0x2), `FILE_APPEND_DATA` (0x4), `FILE_DELETE_CHILD` (0x40),
`DELETE` (0x10000), `WRITE_DAC` (0x40000), `WRITE_OWNER` (0x80000),
`GENERIC_WRITE` (0x40000000), `GENERIC_ALL` (0x10000000).

**Trusted SIDs** (never trigger the rule): current process token user,
`SYSTEM` (`S-1-5-18`), `Administrators` (`S-1-5-32-544`),
`CREATOR OWNER` (`S-1-3-0`), `OWNER RIGHTS` (`S-1-3-4`).

**D3:** any error reading or parsing the DACL (including a non-existent path) is
emitted as a warning — never silenced.

**Remedy message:** names the path, the foreign SIDs (with `LookupAccount` name when
available, SID string otherwise), and provides an `icacls` command appropriate to the
ACE type: explicit ACEs use `/grant *<ownerSID>:(OI)(CI)(F) && /remove:g *<SID>`;
inherited ACEs use `/inheritance:d && /grant *<ownerSID>:(OI)(CI)(F) && /remove:g *<SID>`.
Both forms include `/grant` before `/remove:g` to preserve the owner's write access (D2.2, #569).
D3 error messages do not carry ACL remediation.

**Declared limit (D1):** the trackfw does not write any DACL of its own. The rule only
reads. A project under `C:\` with `Authenticated Users:(I)(M)` will be warned; the user
decides whether to move the project or accept the risk (ADR-2026-10-16-no-windows-o-validate-avisa-...).

Outside Windows: the rule always returns nil (no-op; POSIX mode bits provide equivalent
protection).

### `windows_sh_missing` — informative warning, never a violation

<!-- trackfw-contract: gate=internal/validator/validator_windows_sh_missing_rule_test.go partial=TestWindowsShMissing_Warning_NamesArtifact proves one warning is emitted with the artifact path and the "sh not found in PATH" phrase when GOOS=windows, sh absent, and a .sh artifact is present; TestWindowsShMissing_ShPresent_Silent proves silence when sh is found in PATH; TestWindowsShMissing_NoArtifacts_BarrierWarning proves a barrier-gates warning is emitted even when no .sh artifacts exist (GOOS=windows, sh absent); TestWindowsShMissing_DarwinSilent proves the GOOS guard fires on darwin and linux regardless of sh presence; TestWindowsShMissing_GuardNeverCited proves guard scripts (credential, git-branch) are never listed even when present on disk; TestWindowsShMissing_AllArtifactsListed proves a single warning names all three present convenience artifacts (ML-4A2: git hook scripts excluded); TestWindowsShMissing_GitHookArtifactsNotListed proves that a fixture with only .husky/pre-commit, .husky/commit-msg and .lefthook/commit-msg/trackfw-req-check.sh produces the barrier-only variant and that none of those hook names appear in the message; counter-arm proves that adding scripts/trackfw-validate.sh makes the scripts list appear while hook names remain absent; TestWindowsShMissing_PublicWrapperUsesSeams proves the public validateWindowsShMissing respects CurrentGOOS and ShLookPathFn seams; TestWindowsShMissing_FiacaoValidateUnfiltered/ValidateUnfiltered proves the ValidateUnfiltered wiring site routes the warning to the caller; TestWindowsShMissing_FiacaoValidateUnfiltered/validateUnfilteredTagged proves the validateUnfilteredTagged wiring site routes the warning via the --json path; TestDoctorWindowsShMissing_FindingsEmitted proves runDoctor emits artifact findings and the barrier finding via the full doctor code path; no script gate for the Windows-only runtime path (windows branch not exercised in macOS/Linux CI — the "fires" case is Go unit tests only) -->

**REQ-IMP-9 (REQ-2026-11-15 ML-3D2).** On Windows, when `sh` is absent from PATH,
`trackfw validate` **always** emits a **warning** (never a violation). The rule fires
regardless of whether `.sh` convenience artifacts are present — `trackfw barrier`
invokes `sh -c` directly (barrier.go:311,1462) and also fails without `sh`.

The rule never fires on non-Windows hosts; on Windows CI (Git Bash provides `sh`) the
rule is also silent. The "fires" case is verified exclusively by Go unit tests via the
`CurrentGOOS` and `ShLookPathFn` package-level seams.

**Excluded artifacts (guards):** `scripts/trackfw-credential-guard.sh` and
`scripts/trackfw-git-branch-guard.sh` are **never** listed — they are delivered as
`trackfw guard <name>` Go subcommands and execute natively on Windows without `sh`
(REQ-IMP-5 / ADR-2026-10-14 AC4).

**Excluded artifacts (git hooks):** `.husky/pre-commit`, `.husky/commit-msg`, and
`.lefthook/commit-msg/trackfw-req-check.sh` are **never** listed — they are executed
by Git for Windows as git hooks. Git for Windows augments the PATH before spawning
every hook, adding `usr\bin` (where `sh.exe` lives). All child processes of the hook
— including the lefthook binary when `runner: sh` is configured — inherit this
augmented PATH and can find `sh` even when it is absent from the user's interactive
PATH. Measured on Git for Windows 2.55.0 ARM64 (2026-11-17,
`docs/portabilidade/2026-11-17-ml-4a-husky-sem-sh-no-path.md`).
This exclusion was added in ML-4A2 (REQ-2026-11-15).

**Covered artifacts:**
- `scripts/trackfw-attention-signal.sh`
- `scripts/trackfw-attention-cleanup.sh`
- `scripts/trackfw-validate.sh`

The rule id is `windows_sh_missing`, severity `warning`, routed through
`applyRuleWarnOnly` / `applyRuleWarnOnlyTagged` — it is never demotable to a violation;
silenced only by `rules.windows_sh_missing: off`.

**Warning message format — with artifacts present:**

```
windows_sh_missing: sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL)
to evaluate gates and run .sh convenience scripts; gates that use sh -c (trackfw barrier)
will not execute; the following scripts present in this project require sh to execute:
<comma-separated artifact list>
```

**Warning message format — no artifacts present (barrier-only):**

```
windows_sh_missing: sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL)
to evaluate gates; gates that use sh -c (trackfw barrier) will not execute
```

Both messages begin with `"sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL)"`,
aligned with barrier.go's `shMissingMsg`.

`trackfw doctor` emits one `DoctorFinding` with `FindingKind = "windows-sh-missing"` per
`.sh` artifact (with `Destination` = POSIX-slash relative path and `Remedy` =
`"sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL) to execute this script"`),
plus one barrier finding with `Destination = "PATH"` and `Remedy` =
`"sh not found in PATH — install a POSIX shell (e.g. Git Bash, WSL) to evaluate gates; gates that use sh -c (trackfw barrier) will not execute"`.


## Native board attention — ML-1H (2026-10-20)
<!-- trackfw-contract: gate=internal/commands/attention_test.go partial=Legacy corpus parity, registered command, bounded stdin, cwd config and contained writes/removes; real Windows agent runtime AC5-AC7 remains pending -->

`trackfw attention signal` and `trackfw attention cleanup` are native Go commands in all distribution channels. All six agent emitters use these exact strings, including Copilot's `command` field. No shell variables or script paths are emitted. Legacy wrappers delegate and return zero if the binary is unavailable or fails.

Signal reads JSON from stdin (maximum 1 MiB, absolute deadline 2 seconds); cleanup never reads stdin. Only `trackfw.yaml` in cwd is read, with a single valid YAML document and default `docs/roadmaps`. Invalid payload/config and I/O errors are silent no-op with exit 0. Unsafe paths and symlinks/junctions are refused with exit 0; filesystem containment refusals use the existing centralized pathguard stderr diagnostic. CLI usage errors retain the normal nonzero status. Unsafe paths are refused rather than redirected to the default.

The signal retains `tool`, `message`, `level=action_required`, and UTC `timestamp`. Message priority is question, command, then tool-name fallback, sliced to 300 Unicode runes before removing ASCII controls 0–31 as in the frozen valid legacy corpus. Cleanup removes only `.trackfw-attention.json`, preserving `.trackfw-credential-guard.json`. Shared hook files migrate exact bare/anchored forms while retaining custom commands and matcher/timeout metadata. Dedicated Kiro/Copilot files remain fully generated, as before.

The independent legacy shell corpus and checksums live in `internal/commands/testdata/attention-legacy/`; tests compare JSON semantics and normalize only timestamps. This contract does not establish execution by actual Windows agent events; AC5–AC7 require separate evidence.

## Regra `log_entries_dir_gitignored` (R1, REQ-2026-09-02 ML-3C)

<!-- trackfw-contract: gate=internal/validator/validator_log_entries_gitignored_test.go -->

`trackfw validate` emits a **warning** (rule `log_entries_dir_gitignored`, default severity `warning`, configurable via `rules:` in `trackfw.yaml`) when any of the following hypothetical paths would be covered by a `.gitignore` pattern:

| Path checked | Directory it protects |
|---|---|
| `<roadmap_dir>/.trackfw-log-entries/x.entry` | roadmap transition history |
| `<req_dir>/.trackfw-log-entries/x.entry` | REQ transition history |
| `docs/agents-working-context/x.md` | working-context entries |

When a pattern such as `*.entry`, `.*`, or `*-entries` covers these paths, entries written at runtime are excluded from git commits and are silently lost on clone.

**Detection mechanism:** `git check-ignore -q --no-index <hypothetical-path>` (exit 0 = ignored). The culprit pattern is fetched via `git check-ignore -v --no-index` and included in the warning message. Both invocations use a 3-second timeout and a clean GIT_* environment (see `validator_git_exec.go`).

**Silent conditions:** the rule is a no-op when git is absent or the CWD is not inside a git work-tree. Projects without a `.gitignore` never trigger this rule.

## `trackfw guard write-scope` — proteção de caminhos congelados e escopo por despacho (ADR-2026-10-23, ML-3A, ML-3B)

<!-- trackfw-contract: gate=internal/commands/guard_write_scope_test.go,internal/guard/writescope.go partial=guard_write_scope_test.go cobre os itens do contrato ML-3A (D3, subprocess) e ML-3B (D4, unit + subprocess) via binário real; writescope.go implementa o guard; NÃO há gate cross-runtime (v8: implementação única em Go; pré-v8: não existia gate comparando os 3 runtimes) -->

> REQ: `docs/req/REQ-2026-10-23-regras-de-escrita-dos-agentes-sao-aplicadas-pelo-harness-e-nao-pelo-texto-do-handoff.md`
> ADR: `docs/adr/ADR-2026-10-23-regras-de-escrita-dos-agentes-sao-aplicadas-pelo-harness-e-nao-pelo-texto-do-handoff.md`

`trackfw guard write-scope` é um PreToolUse hook que lê o payload das ferramentas `Write`, `Edit`, `MultiEdit` e `NotebookEdit` do Claude Code e nega escrita em caminhos congelados. No OpenCode, o plugin `trackfw-guard.js` invoca o mesmo guard (ver "Write-scope no OpenCode" abaixo). O projeto raiz é determinado pelo caminho do ALVO (não pelo cwd) para cobrir cenários de worktree.

**Linha de hook emitida pelo gerador (PS/POSIX — Claude Code only, §Z, sem forma cmd.exe):**

```
set ErrorActionPreference Continue -Force -WhatIf:0 -Confirm:0; set ConfirmPreference None -Force -WhatIf:0 -Confirm:0; set +eu; null=/dev/null; Set-StrictMode -Off 2>$null; emulate -R sh 2>$null; $LASTEXITCODE=2 2>$null; trackfw guard write-scope; LASTEXITCODE=$((2*!!$?)); $LASTEXITCODE=2*!!$LASTEXITCODE 2>$null; exit $LASTEXITCODE
```

**Matcher:** `Write|Edit|MultiEdit|NotebookEdit` (desde REQ-2026-11-24; o guard de credencial usa o mesmo matcher em PreToolUse e PostToolUse, e os dois comandos ficam no mesmo grupo) — lista exata, `|` é separador, NÃO uma regex. NUNCA usar `Edit.*` (vira regex JavaScript que casa tudo começando com "Edit").

**Exit codes:** 0 = allow; 2 = deny (bloqueio). Exit 1 = error (fail-open no Claude Code PreToolUse) — todos os erros internos do guard saem com 2 (fail-closed, D3-F).

**Caminhos congelados para todos os contextos** (quando o marker está presente):
- `docs/agents-working-context.md` — quando as primeiras 10 linhas contêm `<!-- trackfw:frozen -->`

**Caminhos congelados apenas para subagentes** (`agent_id` presente no payload — sempre mais restritivo):
- `docs/agents-working-context.md` — sempre, sem depender do marker
- `docs/agents-working-context/` — diretório de entradas por sessão; subagentes não podem escrever entradas de working-context (D1 independente de obediência — Decision 4, ML-4C)
- `trackfw.yaml` — impede extensão de caminhos congelados pelo subagente
- `.claude/settings.json`, `.claude/settings.local.json` — impede remoção do hook
- `.codex/hooks.json`, `.gemini/settings.json`, `.cursor/hooks.json`, `.windsurf/hooks.json`
- `.github/hooks/`, `.kiro/hooks/`, `.amazonq/cli-agents/`, `.trackfw/leases/`

**Extensão via `trackfw.yaml`** (item 6 do contrato):
```yaml
write_scope:
  frozen_paths:           # congelados para todos os contextos
    - docs/secret.md
  frozen_paths_subagent:  # congelados adicionalmente para subagentes
    - docs/internal/
```
YAML inválido → deny (fail-closed). Extensão adiciona entradas, nunca remove os defaults.

**Regra `write_scope_not_wired`** (`validate`):
Aviso (severidade default `warning`, nunca `error` até a próxima versão major) quando `.claude/settings.json` não tem o PreToolUse `Write|Edit|MultiEdit|NotebookEdit` com o comando canônico do write-scope. `trackfw init`/`trackfw update` instalam o hook automaticamente. Com o matcher anterior (`Write|Edit|NotebookEdit`) e um comando válido, a mensagem diz `has outdated matcher` e manda rodar `trackfw update`, em vez de "missing" (E4, ADR-2026-11-24 Emenda 1).

**Migração no `trackfw update`:** os matchers `Write|Edit` (guard de credencial, Pre e Post) e `Write|Edit|NotebookEdit` (write-scope) são renomeados para `Write|Edit|MultiEdit|NotebookEdit`. Já na primeira passada sobra exatamente uma ocorrência de cada comando de guard por evento. Um grupo que também tem um hook do usuário é preservado (padrão do `migrateGuardHookMatcher`, #528).

**Regra `write_scope_guard_hook_resolvable`** (`validate`):
Aviso de migração D18 (severidade default `warning`, sempre warning, nunca violation — roteado exclusivamente via `applyRuleWarnOnly`) quando `.claude/settings.json` tem um hook `Write|Edit|MultiEdit|NotebookEdit` com a forma legada D18 (`LegacyD18WriteScopePSPOSIX` em `guard_generations.go`) em vez da forma K atual. A chave é separada de `write_scope_not_wired` para que silenciar a ausência do hook não silencie também o aviso de migração, e para que ferramentas possam distinguir "hook ausente" de "hook presente mas desatualizado". A forma legada é aceita como hook ligado (não dispara `write_scope_not_wired`); apenas o aviso de migração é emitido. Rode `trackfw update` para migrar. Análogo a `credential_guard_hook_resolvable` / `git_branch_guard_hook_resolvable`, que cumprem o mesmo papel para os outros guards.

**Ordering constraint:** o hook em `.claude/settings.json` deve ser instalado APENAS quando o binário já tem `write-scope` disponível. Instalar o hook contra a versão anterior (que trata `write-scope` como subcomando desconhecido → exit 2 via guardError) nega todas as operações Write/Edit/MultiEdit/NotebookEdit na sessão.

**Write-scope no OpenCode (REQ-2026-11-24, ADR-2026-11-24 Emenda 1 E3/E5):** o plugin `trackfw-guard.js` chama `trackfw guard write-scope` depois do guard de credencial, para `write`, `edit`, `patch` e `apply_patch`.
- **Nomes de ferramenta:** `write` vira `Write` e `edit` vira `Edit`. Cada alvo de `patch`/`apply_patch` vira uma chamada `Write`, inclusive `Delete File`, `Move to`, `rename from/to` e `copy from/to`.
- **`git apply -pN`:** nos alvos de cabeçalho unificado ou git, cada sufixo com 1 a k componentes iniciais removidos também é verificado, re-enraizado no projeto. O primeiro deny bloqueia. Não há varredura de menções no texto livre.
- **Subagente no V2** (`setup`, OpenCode 2.x): a chamada é de subagente quando `ctx.session.get({sessionID})` devolve `parentID != null && fork == null`. O fork também grava `parentID`. O hook é async: uma promise rejeitada bloqueia a ferramenta (`Effect.tryPromise`).
- **Subagente no V1** (`server`, OpenCode 1.x): a chamada é de subagente quando `client.session.get` devolve `parentID != null`. O V1 não tem `fork`, então um fork é tratado como subagente (residual Rd-8, que falha fechado).
- **Payload de subagente:** leva `agent_id` = sessionID e, no V2, `agent_type` = `event.agent`.
- **Fail-closed:** se a consulta de sessão falhar ou voltar vazia, ou se o `client` estiver ausente, a chamada é tratada como subagente. Um `write`/`edit` de subagente sem campo de caminho é negado.
- **Gate:** `internal/opencodeplugin/opencodeplugin_jsruntime_test.go`, arms 34–66.

**D4 — Escopo por despacho (ML-3B/ML-3C, subagentes com `agent_id` presente):**

Quando `agent_id` está presente no payload (subagente) e `agent_type` é um slug válido (`^[A-Za-z0-9_-]{1,64}$`), o guard consulta o arquivo de lease em duas raízes (sem repetição): a raiz do projeto do **alvo** e a raiz do projeto do **cwd** do payload. Se `cwd` estiver ausente, for relativo ou não pertencer a nenhum projeto trackfw, só a raiz do alvo é usada. A D3 (caminhos congelados) sempre é aplicada antes; um caminho congelado é negado mesmo que apareça no `allow`.

**Formato do lease (v1):**
```json
{
  "version": 1,
  "agent_type": "apolo-tf",
  "allow": ["/abs/path/worktree/", "/abs/path/arquivo.go"],
  "expires": "2026-10-24T12:00:00Z"
}
```

- `version` — deve ser `1`; valor diferente → deny.
- `agent_type` — deve coincidir com o `agent_type` do payload; divergência → deny.
- `allow` — lista de caminhos absolutos. Terminado em `/` é prefixo de diretório estrito (o separador impede que `/a/b/` case `/a/bc`; a entrada `/x/` NÃO casa o arquivo `/x` — só o que está abaixo do diretório); os demais são arquivo exato. Qualquer caminho relativo na lista → deny. Decision 5 (ML-4C).
- `expires` — RFC 3339, obrigatório. Lease expirado → deny. Impede que uma permissão esquecida permaneça ativa indefinidamente.

**Comportamento por caso:**

| Situação | Resultado |
|---|---|
| Lease ausente em ambas as raízes | D3 apenas (sem D4) |
| `agent_type` fora do padrão de slug | D3 apenas |
| Sessão principal (`agent_id` ausente) | D3 apenas; lease ignorado |
| **Todo** lease encontrado autoriza o alvo | 0 (allow) — Decision 3 (ML-4C): todas as raízes devem concordar |
| Qualquer lease encontrado não autoriza o alvo | 2 (deny), com motivo nomeando o lease que negou |
| Lease inválido em qualquer raiz (expirado, versão errada, allow relativo) | 2 (deny) — validate-all-before-match |
| Lease ilegível, diretório ou JSON inválido | 2 (deny) — fail-closed (D4-C) |

**Ciclo de vida:** o arquiteto grava o lease antes do despacho e o apaga após o retorno do subagente. O arquivo `.trackfw/leases/` está na lista de congelados da D3 para subagentes (impede que o agente edite a própria permissão — D4-D).

**Busca em duas raízes (ML-3C / Decision 3 ML-4C):** o guard procura o lease em ambas as raízes (cwd e alvo). Se qualquer lease for inválido (expirado, versão errada, allow relativo etc.), a escrita é negada. Se nenhuma raiz tiver lease para o `agent_type`, só a D3 se aplica. O alvo precisa estar no `allow` de **todos** os leases válidos encontrados — não basta um. Isso impede que um projeto falso (cwd) com um lease permissivo (`allow: ["/private/"]`) sobreponha a permissão restrita do projeto do alvo (ataque 2E, Decision 3, ML-4C).

**`.gitignore`:** o `trackfw init` garante que `.trackfw/leases/` esteja ignorado no `.gitignore` do projeto. Os leases contêm caminhos absolutos da máquina do arquiteto e não devem ser versionados. O `trackfw init` também garante a regra `*/**/.claude/agent-memory/` — ver seção `stray-agent-memory` do `trackfw doctor` abaixo. **Negação respeitada:** se o `.gitignore` já tiver uma linha `!` cujo padrão (sem `!` e sem `/` final) termina em `.claude/agent-memory` **e não for ancorada na raiz**, o `trackfw init` trata isso como decisão do consumidor, não acrescenta a regra e exibe um aviso (`⚠ .gitignore: negation "…" respected — rule not added`). Formas ancoradas na raiz — `.claude/agent-memory` e `/.claude/agent-memory` — só desfazem o ignore do diretório de topo e são compatíveis com `*/**/.claude/agent-memory/`; não são tratadas como opt-out (issue #646, A-1).

**Resíduos declarados:**
- R6 (Wave 0): dois subagentes do mesmo `agent_type` em worktrees paralelos compartilham o mesmo lease — a instância menos privilegiada herda a permissão da mais privilegiada.
- Escrita fora de qualquer projeto trackfw (sem `trackfw.yaml` ancestral) não é bloqueada pela D4.
- Escrita por Bash (`echo >>`, `sed -i`, `cp`) escapa da D3 e da D4; só a D2 (`trackfw barrier ml_scope`) a detecta na auditoria de commit.

## Regra `credential_guard_presence_warning` — aviso de presença do guard nos 7 CLIs sem exigência de violation (D17, REQ-2026-10-25 #619; Antigravity adicionado em ML-3C, REQ-2026-11-17)

<!-- trackfw-contract: gate=internal/validator/validator_credential_guard_presence_warning_test.go,internal/validator/validator_guard_hook_concordance_external_test.go partial=os testes AC1 (par-por-par para os 6 CLIs), AC2 (roteamento para warnings via ValidateUnfiltered), AC4 (red-team PostToolUse e Kiro command-raiz) e AC5 (contagem da tabela de entradas) cobrem o comportamento especificado aqui; o Cenário 47 de check-gates-falsify.sh usa o gerador de fixture atualizado com os 3 pares modernos; NÃO há teste de integração via CLI (parity-rest) neste ML -->

> REQ: `docs/req/REQ-2026-10-25-validate-avisa-quando-o-arquivo-de-hook-de-projeto-nao-tem-o-credential-guard-nos-clis-sem-regra-de-presenca.md`
> ADR: `docs/adr/ADR-2026-10-04-o-guard-de-hook-e-um-subcomando-go-do-trackfw-e-a-linha-de-hook-e-a-mesma-string-em-todo-shell.md` (D17)
> Issue: #619

### O que a regra faz

<!-- trackfw-contract: none reason=comportamento coberto pela anotação de contrato da seção pai (## Regra credential_guard_presence_warning) acima — os gates AC1–AC5 em validator_credential_guard_presence_warning_test.go e validator_guard_hook_concordance_external_test.go provam cada afirmação desta subseção -->

`credential_guard_presence_warning` (severity default `warning`, never `error` — D17 decision by KG):

Para cada um dos 7 CLIs sem violation-grade (Claude Code, Codex CLI, Gemini CLI, Cursor, GitHub Copilot CLI, Kiro, **Antigravity**), quando o arquivo de hook de **projeto** **existir** no disco, verifica se o campo executável de cada par `(evento, matcher)` esperado contém o marcador do credential guard (`trackfw-credential-guard.sh` ou `trackfw guard credential`).

**Lista de entradas (`credentialGuardRequiredEntries` em `validator_credential_guard.go`):**

| CLI | Arquivo | Schema | Pares (hookEvent + matcher) |
|---|---|---|---|
| Claude Code | `.claude/settings.json` | schemaNested | PreToolUse+`Bash\|PowerShell`, PreToolUse+`Read`, PreToolUse+`Write\|Edit` |
| Codex CLI | `.codex/hooks.json` | schemaNested | PreToolUse+`Bash`, PreToolUse+`apply_patch` |
| Gemini CLI | `.gemini/settings.json` | schemaNested | BeforeTool+`run_shell_command`, BeforeTool+`read_file\|read_many_files`, BeforeTool+`write_file\|replace` |
| Cursor | `.cursor/hooks.json` | schemaFlat | `beforeShellExecution` (sem matcher), preToolUse+`Read`, preToolUse+`Write` |
| GitHub Copilot CLI | `.github/hooks/trackfw-attention.json` | schemaFlat | preToolUse+`bash`, preToolUse+`view`, preToolUse+`create\|edit` |
| Kiro | `.kiro/hooks/trackfw-attention.json` | schemaKiro | PreToolUse+`shell`, PreToolUse+`read`, PreToolUse+`write` |
| Antigravity | `.agents/hooks.json` | schemaAntigravity | PreToolUse+`run_command\|manage_task`, PreToolUse+`write_to_file\|replace_file_content\|multi_replace_file_content`, PreToolUse+`view_file` |

Windsurf e Amazon Q **permanecem com violation-grade** (`warnOnly=false` na mesma tabela).

**Mensagem de aviso (por par ausente):**
```
<arquivo> (<CLI>) is present but has no credential guard entry in event <evento>[<matcher>] — run `trackfw update` to add the credential guard wiring
```

**Comportamento de silêncio:** arquivo ausente → silêncio (guard global pode estar instalado). Arquivo presente mas JSON inválido → silêncio (já reportado por `credential_guard_hook_resolvable`).

**Ponto único:** `credentialGuardRequiredEntries` é a tabela compartilhada entre `validateCredentialGuardPresenceRequired` (violations, `warnOnly=false`) e `validateCredentialGuardPresenceWarnings` (warnings, `warnOnly=true`). AC5 pina os contadores: 2 violation-grade e 7 warning-grade (Antigravity adicionado em ML-3C, REQ-2026-11-17).

### O que ela NÃO cobre

<!-- trackfw-contract: none reason=autodeclaração de limites; não são alegações de comportamento verificável por gate — AC4 pina o guard em evento/campo errado; R5-anchor (silenciamento via rules:off) depende do estado do anchor e é descrito abaixo -->

- Guard em evento errado (ex.: `PostToolUse`) → aviso dispara (AC4 pina).
- Guard em campo errado do Kiro (`entry.command` sem `action.command`) → aviso dispara (AC4 pina).
- `rules: credential_guard_presence_warning: off` no `trackfw.yaml` — comportamento depende do anchor:
  - **Projeto sem anchor** (sem git, sem `origin`, ou sem `trackfw init` executado — `originAnchorNoGit` /
    `originAnchorNoRemote` / `originAnchorFileAbsent`): `ruleSeverity` cai para `diskRuleSeverity`, que retorna
    `"off"` → aviso silenciado. Medido em A4a do red-team (fixture sem git).
  - **Projeto com anchor** (`originAnchorOK` — git + `origin` presente): `ruleSeverity` retorna
    `stricter-of(origin_main_default, disk)`. Como `credential_guard_presence_warning` está ausente do
    `rules:` do `origin/main`, `mainSev = credentialGuardDefaultSeverity("credential_guard_presence_warning") = "warning"`.
    `stricter-of("warning", "off") = "warning"` → aviso **não é silenciado**. Mecanismo em
    `internal/validator/validator.go:287-296` (case `originAnchorOK` de `ruleSeverity`). Este é o comportamento
    da maioria dos projetos reais (que rodaram `trackfw init` e têm remote configurado).
- Não transforma o aviso em violation em nenhum CLI novo — essa decisão está reservada para uma próxima versão major.

## Regra `gemini_cli_legacy` — aviso de migração do Gemini CLI para o Antigravity (D7, ADR-2026-11-18, ML-3C)

<!-- trackfw-contract: gate=internal/validator/validator_guard_hook_concordance_external_test.go partial=TestGeminiCliLegacy_GeminiGuardNoAntigravity_Warns (arm warn), TestGeminiCliLegacy_NeitherPresent_Silent (arm silêncio), TestGeminiCliLegacy_BothPresent_Silent (arm silêncio), TestGeminiCliLegacy_GeminiNoGuard_Silent (arm silêncio), TestGeminiCliLegacy_StrictMode_StillWarning (arm always-warning) exercem cada braço; a regra é roteada via applyRuleWarnOnly (nunca applyRule), garantindo que escalação via trackfw.yaml não converte em violation -->

> REQ: `docs/req/REQ-2026-11-17-guard-de-credencial-no-google-antigravity-e-revisao-do-suporte-ao-gemini-cli.md`
> ADR: `docs/adr/ADR-2026-11-18-guard-de-credencial-e-de-git-branch-no-google-antigravity-e-gemini-cli-como-legado.md` (D7)

### O que a regra faz

<!-- trackfw-contract: none reason=comportamento coberto pela anotação de contrato da seção pai (## Regra gemini_cli_legacy) acima — os gates exercem os cinco braços via ValidateUnfiltered -->

`gemini_cli_legacy` (severity padrão `warning`, **nunca** `error` — D7, sempre via `applyRuleWarnOnly`):

Quando o projeto tem guard do Gemini CLI (`.gemini/settings.json` com marcador de credential guard) mas **nenhum** guard do Antigravity (`.agents/hooks.json` com marcador de credential guard), emite um warning:

```
Gemini CLI is legacy for individual accounts since 2026-06-18 (D7, ADR-2026-11-18): project has Gemini CLI guard (.gemini/settings.json) but no Antigravity guard (.agents/hooks.json); run `trackfw agents install --targets antigravity --scope project`
```

**Lógica de silêncio:**
- Gemini tem guard **e** Antigravity tem guard → silêncio.
- Gemini não tem guard (ausente ou ilegível) → silêncio (sem alvo, sem aviso).
- Nenhum tem guard → silêncio.

**Esta regra é ALWAYS warning.** `applyRuleWarnOnly` impede que `rules: gemini_cli_legacy: error` no `trackfw.yaml` converta o aviso em violation — testado em `TestGeminiCliLegacy_StrictMode_StillWarning`. O `doctor` repete o mesmo aviso via `ValidateGeminiCliLegacyWarningsForDoctor`.

**Implementação:** `internal/validator/validator_gemini_cli_legacy.go` (ML-3C, REQ-2026-11-17).
Wiring em `ValidateUnfiltered` e `ValidateTagged` em `internal/validator/validator.go`.
Severity default registrada em `defaultSeverities` como `"warning"` (linha ~264).

### O que ela NÃO cobre

<!-- trackfw-contract: none reason=autodeclaração de limites; nenhuma afirmação de comportamento verificável por gate -->

- Projetos que nunca tiveram guard do Gemini CLI nem do Antigravity — sem aviso (intencionalmente).
- Falha de leitura de arquivo → tratada como "ausente" → silêncio.
- Guard do Gemini CLI no escopo global (`~/.gemini/settings.json`) — só o escopo de projeto é verificado.

---

## Regra `antigravity_ide_global_guard` — aviso quando a IDE está instalada sem guard global (D8, ADR-2026-11-18, ML-4E)

<!-- trackfw-contract: gate=internal/validator/validator_antigravity_ide_global_guard_test.go partial=TestAntigravityIDEGlobalGuard_AllThreeConditions_Warns (arm warn), TestAntigravityIDEGlobalGuard_NoIDEDir_Silent (arm silêncio sem IDE), TestAntigravityIDEGlobalGuard_IDEDirIsFile_Silent (arm IDE como arquivo), TestAntigravityIDEGlobalGuard_GlobalGuardPresent_Silent (arm silêncio com global), TestAntigravityIDEGlobalGuard_NoProjectGuard_Silent (arm silêncio sem projeto), TestAntigravityIDEGlobalGuard_ValidateForTest_Warns (arm applyRuleWarnOnly), TestAntigravityIDEGlobalGuard_StrictMode_StillWarning (arm always-warning) exercem cada braço; a regra é roteada via applyRuleWarnOnly (nunca applyRule), garantindo que escalação via trackfw.yaml não converte em violation -->

> REQ: `docs/req/REQ-2026-11-17-guard-de-credencial-no-google-antigravity-e-revisao-do-suporte-ao-gemini-cli.md`
> ADR: `docs/adr/ADR-2026-11-18-guard-de-credencial-e-de-git-branch-no-google-antigravity-e-gemini-cli-como-legado.md` (D8)

### O que a regra faz

<!-- trackfw-contract: none reason=comportamento coberto pela anotação de contrato da seção pai (## Regra antigravity_ide_global_guard) acima — os gates exercem os sete braços via ValidateForTest e ValidateAntigravityIDEGlobalGuardWarningsWithForTest -->

`antigravity_ide_global_guard` (severity padrão `warning`, **nunca** `error` — D8, sempre via `applyRuleWarnOnly`):

Dispara quando **as três condições** valem:

1. O projeto tem guard de credencial em `.agents/hooks.json`.
2. A IDE está instalada: `<HomeFor(CLIAntigravity)>/.antigravity-ide` é diretório (medido no macOS 2.6.0 e 2.7.0; Windows não medido).
3. O `hooks.json` global (`~/.gemini/config/hooks.json`) **não** tem guard de credencial.

Mensagem emitida:

```
Antigravity IDE ignores the project hook .agents/hooks.json (measured on 2.6.0 and 2.7.0, ADR-2026-11-18 D8); only the global guard protects it — run `trackfw update harness --targets antigravity-credential-guard --install-missing` (<display-path>)
```

**Lógica de silêncio:**
- Projeto não tem guard → silêncio (condição 1 não atendida).
- IDE não instalada (`~/.antigravity-ide` ausente ou não-diretório) → silêncio.
- Global tem guard → silêncio (usuário já protegido).
- Home irresolvível → silêncio.

**Esta regra é ALWAYS warning.** `applyRuleWarnOnly` impede que `rules: antigravity_ide_global_guard: error` no `trackfw.yaml` converta o aviso em violation — testado em `TestAntigravityIDEGlobalGuard_StrictMode_StillWarning`. O `doctor` repete o mesmo aviso via `ValidateAntigravityIDEGlobalGuardWarningsForDoctor`. O `agents install` e o `init` imprimem o aviso em stderr quando o hook de projeto é gravado (D4, ADR-2026-11-21: em `agents install`, isso ocorre apenas com `--scope project`; install global não grava o hook no projeto e portanto não emite o aviso).

**Implementação:** `internal/validator/validator_antigravity_ide_global_guard.go` (ML-4E, REQ-2026-11-17).
Wiring em `ValidateUnfiltered` e `validateUnfilteredTagged` em `internal/validator/validator.go`.
Severity default registrada em `defaultSeverities` como `"warning"`.

### O que ela NÃO cobre

<!-- trackfw-contract: none reason=autodeclaração de limites; nenhuma afirmação de comportamento verificável por gate -->

- IDE do Antigravity no Windows — caminho `~/.antigravity-ide` não foi medido nessa plataforma.
- Projetos sem guard do Antigravity em `.agents/hooks.json` — sem aviso (condição 1 não atendida).
- Falha de leitura do global hooks.json → tratada como "ausente" → condição 3 atendida → warning emitido (conservador: prefere avisar).
- Guard do Antigravity no escopo global apenas (sem `.agents/hooks.json`) — sem aviso (a regra exige guard de projeto como pré-condição).
