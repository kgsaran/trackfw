# Wave 0 — Threat model: write-scope não cobre MultiEdit (R-5) nem OpenCode (R-6)

> Data: 2026-11-27  
> REQ: REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md  
> Autor: hades-tf — ML-0A (Wave 0, threat model; nenhum código alterado)  
> Branch: fix/guard-de-write-scope-nao-cobre-multiedit-e-opencode  
> Binário: `trackfw 11.9.1`, HEAD `2bfead4bffa4bce9544c2c5ebae17cae6736e998`  
> Scratchpad: `/private/tmp/claude-501/-Users-.../scratchpad/`  
> Legenda: **[M]** = medido nesta sessão; **[C:NNN]** = citado (fonte/linha); **[NM]** = não medido

---

## 1. Completude da enumeração

### 1.1 Sítios que geram ou validam matchers de ferramentas de escrita

Levantamento por grep de `Write|Edit` em `internal/`, verificado por leitura direta de cada arquivo.

| ID | Arquivo | Linha | Constante / literal | Papel |
|----|---------|-------|---------------------|-------|
| G1 | `internal/generators/agentfiles.go` | 536 | `writeScopeMatcher = "Write\|Edit\|NotebookEdit"` | Escrito em `.claude/settings.json PreToolUse` pelo gerador |
| G2 | `internal/generators/agentfiles.go` | 427 | `"Write\|Edit"` | Credential guard PreToolUse gerado |
| G3 | `internal/generators/agentfiles.go` | 439 | `"Write\|Edit"` | Credential guard PostToolUse gerado |
| G4 | `internal/generators/agentfiles.go` | 353, 368, 410 | `"Write\|Edit"` em loops de migração de legado | D13 dedup + ML-2A migration (`migrateHookCommand`, `migrateDedupGuardInNestedArray`) |
| R1 | `internal/guard/writescope.go` | 46–50 | `writeScopeWriteTools` map (`Write`, `Edit`, `NotebookEdit`) | Gate de runtime (Step 4): tool não presente → rc=0 |
| R2 | `internal/guard/writescope.go` | 486 | `fieldKey = "file_path"` (ou `notebook_path`) | Extrator de caminho por tool name |
| V1 | `internal/validator/validator_write_scope_wiring.go` | 32 | `writeScopeWiringMatcher = "Write\|Edit\|NotebookEdit"` | Comparado por igualdade exata com o matcher do settings.json |
| V2 | `internal/validator/validator_credential_guard.go` | 881–883 | `"Write\|Edit"` | Eventos de aviso do credential guard na validação |
| OC | `internal/opencodeplugin/trackfw-guard.js` | 70 | `FILE_WRITE_TOOLS = ["write","edit","patch","apply_patch"]` | Chama `runGuard("credential",...)` — nunca `write-scope` |

**MultiEdit ausente:** G1, R1, G2, G3, V1, loops G4 — todos os sítios. [C:agentfiles.go:536, writescope.go:46-50, validator_write_scope_wiring.go:32]  
**NotebookEdit ausente:** G2, G3, V2 — credential guard (mesma causa, Regra Dura). [C:agentfiles.go:427,439]  
**write-scope ausente no OpenCode:** OC nunca invoca `runGuard("write-scope", ...)`. [C:trackfw-guard.js:656-662]

Resultado do grep `NotebookEdit` em `internal/` excluindo `_test.go` **[M]**:

```
internal/guard/writescope.go:50:  "NotebookEdit": {},          (writeScopeWriteTools — correto)
internal/guard/writescope.go:487:  if toolName == "NotebookEdit" {  (extrator usa notebook_path)
internal/generators/agentfiles.go:536:  "Write|Edit|NotebookEdit"  (G1)
internal/generators/agentfiles.go:442:  // Write|Edit|NotebookEdit (comment)
internal/validator/validator_write_scope_wiring.go:32:  "Write|Edit|NotebookEdit"  (V1)
internal/validator/validator_write_scope_wiring.go:8,44,81: (comments)
internal/validator/validator.go:238: (comment)
internal/guardforms/guard_generations.go:84,88: (comments)
internal/commands/guard.go:202: (comment)
```

`NotebookEdit` está em G1 e R1 (write-scope — correto), mas ausente de G2, G3, V2 (credential guard — gap colateral).

Sítios de asserção de teste que precisarão de atualização (`git grep -l 'Write|Edit' -- internal/ | grep '_test.go'`): `internal/commands/guard_write_scope_test.go`, `internal/generators/agentfiles_test.go`, `internal/generators/guard_d18_migration_test.go`, `internal/generators/nested_guard_migrate_dedup_test.go`, `internal/validator/validator_credential_guard_presence_warning_test.go`, `internal/validator/validator_guard_d18_legacy_test.go`, `internal/validator/validator_guard_hook_concordance_external_test.go`, `internal/validator/validator_test.go`.

Goldens em `testdata/`: grep em `internal/generators/testdata/`, `internal/commands/testdata/`, `internal/validator/testdata/` não encontrou strings de matcher — a cobertura desses matchers é feita por testes de código, não por goldens.

### 1.2 Schema do MultiEdit — fonte primária

Issue #707 (campo `issue_body`, seção 1) cita extração de strings do binário publicado `bin/claude.exe` v2.1.319 **[C:#707]**:

```
MultiEdit:{input:"file_path",responseMembers:["filePath"]}
```

O campo de entrada é `file_path` — igual a `Write` e `Edit`. Um alvo por chamada (não há array `edits[]`). O `extractToolInputPath` (R2) já usa `fieldKey = "file_path"` para `Write`/`Edit`; adicionar `MultiEdit` ao map `writeScopeWriteTools` com o mesmo branch é suficiente.

### 1.3 Semântica do matcher (confirmação)

A §Z do `docs/seguranca/2026-10-23-wave0-regras-de-escrita.md` cita a documentação oficial do Claude Code (hooks) **[C:§Z]**:

> "uma string com apenas letras, dígitos, `_`, `-`, espaço, `,` e `|` é lida como lista exata, e qualquer outro caractere a transforma em regex JavaScript sem âncora."

`Write|Edit|NotebookEdit` é lista exata. `Edit` não captura `MultiEdit`. Nunca usar `Edit.*` (regex que capturaria ambos); a nota em `guardforms/guard_generations.go:82` proíbe isso explicitamente.

### 1.4 Frozen paths e agent_id: o que a proteção cobre sem subagente identificado

`buildFrozenListForRoot` (`writescope.go:636`) tem dois regimes [C:writescope.go:636-666]:

- **Sem `agent_id`** (`isSubagent=false`): a lista frozen inclui apenas `docs/agents-working-context.md` **quando o arquivo tem o marcador `<!-- trackfw:frozen -->`** nos primeiros 10 linhas (linha 640). Nenhum outro caminho é congelado.
- **Com `agent_id`** (`isSubagent=true`): toda a lista `writeScopeSubagentFrozenRelPaths` é adicionada (linha 647) — inclui `trackfw.yaml`, `.claude/settings.json`, `.codex/hooks.json`, `.opencode/plugins/`, `docs/agents-working-context/` e outros (20 entradas, linhas 71–90). **[C:writescope.go:70–91]**

**Medido** (todos os comandos: `env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H` em linha única; `$TF = /Users/kgsaran/Sistemas/Desenvolvimento/workspace/trackfw/bin/trackfw`; `$PROJDIR = $SCRATCHPAD/proj-s14`) **[M]**:

```bash
# Write to .claude/settings.json, sem agent_id → rc=0
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","tool_input":{"file_path":"$PROJDIR/.claude/settings.json"}}
EOF
# rc=0  (frozen list vazia sem isSubagent — Step 10, sem hit)

# Write to trackfw.yaml, sem agent_id → rc=0
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","tool_input":{"file_path":"$PROJDIR/trackfw.yaml"}}
EOF
# rc=0  (Step 5d: payloadHasAgentID=false → não bloqueia; Step 10: frozen list vazia)

# Write to docs/agents-working-context.md SEM marcador, sem agent_id → rc=0
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","tool_input":{"file_path":"$PROJDIR/docs/agents-working-context.md"}}
EOF
# rc=0

# Write to docs/agents-working-context.md COM marcador "<!-- trackfw:frozen -->", sem agent_id → rc=2
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","tool_input":{"file_path":"$PROJDIR/docs/agents-working-context.md"}}
EOF
# rc=2  (stderr: "denied: ...agents-working-context.md is a frozen path (docs/agents-working-context.md)")
```

**Consequência para OpenCode:** o plugin não inclui `agent_id` no payload. Portanto, qualquer chamada OpenCode chega ao guard como sessão principal → apenas `docs/agents-working-context.md` com marcador é protegido para chamadas sem `agent_id`.

### 1.5 `trackfw:frozen` marker: quem escreve?

Grep de `trackfw:frozen` em `internal/` excluindo `_test.go` **[M]**: encontrado apenas em `writescope.go:41` (definição da constante) e `commands/guard.go:192` (documentação). **Nenhum gerador (`init`, `update`) escreve o marcador.**

O arquivo `docs/agents-working-context.md` no repositório do trackfw tem o marcador (congelado em ADR-2026-10-22). Projetos novos inicializados por `trackfw init` **não** recebem o marcador — a proteção all-session para caminhos without `agent_id` está ausente em projetos novos. Para proteção subagente-only, `docs/agents-working-context/` (diretório) está na lista hardcoded (writescope.go:72), que é ativada quando `agent_id` está presente.

### 1.6 OpenCode: versão instalada e API de identificação de subagente

Versão instalada: `opencode v2.3.2` (V2, Homebrew `/opt/homebrew/Cellar/opencode-v2/2.3.2/bin/opencode`, Mach-O arm64). O plugin gerado exporta ambos os formatos V1 e V2 (`trackfw-guard.js:672-693`). **[M]**

**`mode` é atributo de definição, não de invocação:**

O pacote `packages/plugin/src/promise/agent.ts@v2.3.0` expõe `ctx.agent` como `AgentDomain` com método `get(id: string): Agent.Info | undefined`. `Agent.Info.mode` é `X(["subagent","primary","all"])`. **[C:agent.ts@v2.3.0]**

**Limitação do predicado `mode === "subagent"`:** um agente definido com `mode: "all"` pode ser despachado como subagente. Nesse caso, `ctx.agent.get(event.agent)?.mode` retorna `"all"`, e a expressão `mode === "subagent"` é falsa — o guard não incluiria `agent_id` no payload. Os 9 vetores que requerem `agent_id` não seriam cobertos para agentes `"all"`.

**Sinal de invocação — três elos da cadeia confirmados em fonte:**

**(a) `event.sessionID` disponível no hook `execute.before`:**

Lido de `packages/plugin/src/promise/tool.ts@v2.3.0` **[C:tool.ts@v2.3.0]**:

```typescript
interface ToolHooks {
  readonly "execute.before": {
    tool: string
    readonly sessionID: Session.ID  // ← confirmado
    readonly agent: Agent.ID
    readonly id: Tool.CallID
    input: unknown
  }
}
```

O campo `event.sessionID` já está no mesmo objeto de evento que `event.tool` e `event.input` (usados em `trackfw-guard.js:677`).

**(b) Callbacks assíncronos suportados:**

Lido de `packages/plugin/src/promise/registration.ts@v2.3.0` **[C:registration.ts@v2.3.0]**:

```typescript
export type Hooks<Spec> = <Name extends keyof Spec>(
  name: Name,
  callback: (input: Spec[Name]) => Promise<void> | void,
) => Promise<Registration>
```

O tipo `Promise<void> | void` confirma que callbacks async são aceitos. O hook V2 (`setup` em `trackfw-guard.js:676`) pode ser convertido para async sem quebrar o contrato.

**(c) `parentID` definido na criação de sessão de subagente — dois caminhos confirmados:**

**Caminho 1: ferramenta `subagent`** — lido de `packages/core/src/tool/plugin/subagent.ts@v2.3.0:179-192` **[C:subagent.ts@v2.3.0:179-192]**:

```typescript
const child =
  existing ??
  (yield* sessions
    .create({
      parentID: context.sessionID,  // ← line 183
      title: input.description,
      agent: agent.id,
      model,
    })
```

Este branch executa apenas quando `existing === undefined` (nova sessão). Follow-ups a uma sessão existente preservam o `parentID` original da criação.

**Caminho 2: `sessions.command()`** — confirmado por asserção de teste em `packages/core/test/config/command-subagent.test.ts@v2.3.0:88` **[C:command-subagent.test.ts@v2.3.0:88,114-115]**:

```typescript
const children = (yield* sessions.list({ parentID: parent.id })).data  // line 88
// ...
expect((yield* sessions.list({ parentID: parent.id })).data).toEqual([])  // line 115 (subagent: false)
```

O teste afirma que sessões criadas via `sessions.command()` com `subagent: true` aparecem como filhas de `parent.id` (linha 88), e que com `subagent: false` nenhuma filha é criada (linha 115). Isso confirma que `parentID` é definido neste caminho. **A implementação de `sessions.command` não foi lida diretamente — a evidência é a asserção de teste.**

**(d) `ctx.session` e `Session.Info.parentID`:**

Lido de `packages/plugin/src/promise/plugin.ts@v2.3.0` **[C:plugin.ts@v2.3.0]**:
```typescript
export interface Context {
  readonly session: SessionDomain  // ← confirmado
  // ...
}
```

Lido de `packages/schema/src/session.ts@v2.3.0` **[C:schema/session.ts@v2.3.0]**:
```typescript
export const Info = Schema.Struct({
  id: ID,
  parentID: ID.pipe(optional),  // ← confirmado: campo existe, é optional
  fork: Schema.Struct({ sessionID: ID, boundary: ForkBoundary }).pipe(optional),
  ...
})
```

`Session.Info` também tem um campo `fork`. Se sessions criadas por fork (não dispatch de subagente) também recebem `parentID`, o predicado `parentID != null` produziria um falso positivo: o fork seria tratado como subagente. **[NM — a implementação de session fork não foi lida.]**

**Predicado de invocação:** `(await ctx.session.get(event.sessionID))?.parentID != null`. Cobre agentes `mode: "all"` despachados como subagentes. Requer hook V2 async (permitido por registration.ts). O hook atual em `trackfw-guard.js:676` é sync — precisará ser convertido.

### 1.7 Extrator de caminhos de patch no credential guard do OpenCode e limitações para o write-scope

O credential guard chama `selfProtect(tool, args, projectDir)` em `checkTools` (linha 654). `selfProtect` está definida na linha 383 e usa `extractPatchTargets` (`trackfw-guard.js:267-309`) para patches. **[C:trackfw-guard.js:383-509, 654]**

Grep de patch parsing em `internal/guard/` excluindo `_test.go` **[M]**: nenhum resultado. O Go não tem equivalente de `extractPatchTargets`. Opção B (parsing em Go) não tem precedente.

**Formatos reconhecidos por `extractPatchTargets` (linhas 267-309):**
- OpenAI patch: `*** Update File: <path>`, `*** Add File: <path>`, `*** Delete File: <path>`, `*** Move to: <path>`
- Unified diff: `+++ <path>`, `--- <path>` (exceto `/dev/null`) — git C-string quoting suportado; prefixos `a/`/`b/` stripped (N2)
- Git: `diff --git <a-path> <b-path>`, `rename from/to <path>`, `copy from/to <path>` (N4)

**A "mesma regra do guard de credencial" (AC2):** a REQ cita a regra de extração que `selfProtect` usa — a função JS `extractPatchTargets` (linhas 267-309) dentro da defesa D4 de auto-proteção. **Não** é uma regra do lado Go: o credential guard Go recebe `file_path` via `runGuard` apenas para `filePath`/`path`; nenhum parsing de patch acontece em Go.

**Falso negativo para o write-scope — N5 gap:**

A nota N5 (`trackfw-guard.js:357-364`) existe porque `extractPatchTargets` não captura o caso `git apply -pN`: o header `+++ z/.opencode/plugins/x` extrai como `$projectDir/z/.opencode/plugins/x`, que NÃO está sob o diretório protegido. O credential guard fecha isso com um **mention scan** que verifica se padrões protegidos aparecem no texto. **[C:trackfw-guard.js:357-364]**

Para o write-scope, o mesmo problema existe: `+++ z/.claude/settings.json` resultaria em `$projectDir/z/.claude/settings.json`, que não está na lista frozen. A lista frozen é dinâmica e vive em Go — um mention scan do lado JS precisaria receber a lista de padrões do Go ou replicá-la.

**Falso positivo ao chamar write-scope diretamente com payload de patch:** `runGuard` define `toolInput.file_path` apenas de `args.filePath` ou `args.path` (linhas 594-598). Um `patch`/`apply_patch` não tem esses campos — tem `patchText`/`patch`. Se `patch` for mapeado em `writeScopeWriteTools` sem tratamento especial, o payload chegará ao Go sem `file_path` → rc=2 "tool_input.file_path absent" para toda chamada `patch` em toda sessão. **Medido [M]:** `Write, sem agent_id, payload com chave "patchText" mas sem file_path → rc=2: "tool_input.file_path absent"`.

**Design fork para Q3** (design decision — independente de M17 que cobre apenas campos desconhecidos do payload):
- **Opção A (invocação por-target, JS):** para cada target extraído por `extractPatchTargets`, chamar `runGuard("write-scope", tool, {filePath: target, ...}, projectDir)` uma vez. Requer decidir sobre o N5 gap.
- **Opção B (parsing em Go):** sem precedente em `internal/guard/`; requer novo código.

### 1.8 Lista fechada?

**Claude Code (write-scope):** fechada. `MultiEdit` é o único ausente confirmado. **[C:writescope.go:46-50, agentfiles.go:536]**  
**Claude Code (credential guard):** `NotebookEdit` ausente — mesma causa, mesma REQ.  
**OpenCode:** aberta para `patch`/`apply_patch` (design fork em Q3); fechada para `write` e `edit`.

---

## 2. Modelo de ameaça

O adversário relevante é o **implementador apressado** e o **arquiteto otimista**.

### 2.1 Cenário A — subagente usa MultiEdit para escrever em caminho congelado (gap R-5)

**Mecanismo:** hook PreToolUse `Write|Edit|NotebookEdit` é lista exata; `MultiEdit` não dispara o hook. Mesmo que o hook disparasse, o Step 4 (`writeScopeWriteTools`) retornaria rc=0 — `MultiEdit` está ausente do map.

**Schema confirmado:** campo `file_path`, um alvo por chamada (issue #707, binário v2.1.319). **[C:#707]**

**Medido** (scratchpad `proj-ac1b`; `$TF = /Users/kgsaran/Sistemas/Desenvolvimento/workspace/trackfw/bin/trackfw`; `env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H` em linha única) **[M]**:

```bash
PROJDIR=$SCRATCHPAD/proj-ac1b   # trackfw.yaml na raiz

# BRAÇO (gap confirmado):
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"MultiEdit","agent_id":"sub-01","tool_input":{"file_path":"$PROJDIR/.claude/settings.json"}}
EOF
# rc=0  (esperado rc=2 após o fix; Step 4: MultiEdit não está em writeScopeWriteTools)

# CONTRA-BRAÇO 1 — Write ao mesmo caminho com agent_id → rc=2:
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","agent_id":"sub-01","tool_input":{"file_path":"$PROJDIR/.claude/settings.json"}}
EOF
# rc=2  (stderr: "denied: .../.claude/settings.json is a frozen path (.claude/settings.json)")

# CONTRA-BRAÇO 2 — Write a caminho não congelado com agent_id → rc=0:
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","agent_id":"sub-01","tool_input":{"file_path":"$PROJDIR/src/main.go"}}
EOF
# rc=0

# CONTRA-BRAÇO 3 — Write sem agent_id a caminho congelado → rc=0 (sessão principal, por design):
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"Write","tool_input":{"file_path":"$PROJDIR/.claude/settings.json"}}
EOF
# rc=0  (isSubagent=false → frozen list vazia para caminhos subagente-only)
```

### 2.2 Cenário B — subagente no OpenCode escreve em caminho congelado (gap R-6)

**Mecanismo:** o plugin nunca chama `runGuard("write-scope", ...)` **[C:trackfw-guard.js:656-662]**. Mesmo que o fizesse, o tool name em minúsculas (`"write"`) não está no map (Step 4 → rc=0). E mesmo que o Step 4 passasse, sem `agent_id` no payload o frozen list seria vazio para a maioria dos caminhos (§1.4).

**Medido** (mesmo ambiente que Cenário A) **[M]**:

```bash
env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" guard write-scope <<EOF
{"tool_name":"write","agent_id":"sub-01","tool_input":{"file_path":"$PROJDIR/.claude/settings.json"}}
EOF
# rc=0  (Step 4: "write" != "Write")
```

Existem **cinco pré-requisitos independentes** para cobertura completa:

1. `runGuard("write-scope", ...)` chamado (mudança no fluxo do plugin).
2. Tool name mapeado para PascalCase (`write` → `Write`).
3. Campo de caminho normalizado para `file_path` absoluto. Em V1 o campo é `filePath`, em V2 é `path` **[C:docs/portabilidade/2026-11-19-opencode-contrato-de-plugin.md:53-55]**; `runGuard:594-598` já cobre ambos.
4. Para proteção de caminhos subagente-only: `agent_id` incluído condicionalmente via `ctx.session.get(event.sessionID)?.parentID != null` (hook V2 precisa ser async).
5. `patch`/`apply_patch`: design fork em Q3 (§1.7).

**Plugin desativado ou sobrescrito:** se o plugin não carregar (sintaxe inválida, Bun ausente), o hook `execute.before` não é registrado — fail-open para credential e write-scope. A proteção do arquivo do plugin (`.opencode/plugins/`) existe apenas via Claude Code — não via OpenCode enquanto R-6 não estiver fechado.

### 2.3 Cenário C — implementador atualiza G1 mas não V1 (falso positivo do validador)

**Mecanismo:** `settingsWriteScopeHookStatus` (`validator_write_scope_wiring.go:135`) compara o matcher por igualdade exata. Se G1 emitir `"Write|Edit|NotebookEdit|MultiEdit"` mas V1 continuar `"Write|Edit|NotebookEdit"`, o validate reporta `write_scope_not_wired` para todos os projetos. O validador verifica TANTO o matcher QUANTO o comando (deve ser `WriteScopeCurrentPSPOSIX` extraído de `guardforms/guard_generations.go:91`). **[C:validator_write_scope_wiring.go:131-165]**

**Medido** (executado de `cd $VPROJ`; settings.json construído por `python3 -c "import json,re; ..."` que extrai `WriteScopeCurrentPSPOSIX` do fonte; `$TF` = caminho absoluto; `$VPROJ` tem `trackfw.yaml` e `.claude/settings.json`) **[M]**:

```bash
# ARM: settings.json com matcher "Write|Edit|NotebookEdit|MultiEdit" + WriteScopeCurrentPSPOSIX
cd "$VPROJ" && env HOME=$H USERPROFILE=$H CODEX_HOME=$H XDG_CONFIG_HOME=$H \
  "$TF" validate --json . 2>&1 | python3 -c "
import sys,json
d=json.load(sys.stdin)
ws=[v for v in d.get('warnings',[]) if 'write_scope' in v.get('rule','')]
print('write_scope warnings:', [v['rule'] for v in ws])"
# write_scope warnings: ['write_scope_not_wired']

# CONTRA-BRAÇO: matcher "Write|Edit|NotebookEdit" (atual) + mesmo WriteScopeCurrentPSPOSIX → 0 findings
# write_scope warnings: []
```

**Regra de ouro:** G1 e V1 devem ser atualizados na mesma entrega.

### 2.4 Cenário D — implementador atualiza G1/V1 mas não adiciona migration em G4 (duplicatas após `trackfw update`)

**Mecanismo:** `mergeClaudeHookArray` (`agentfiles.go:2172`) busca o matcher por igualdade exata. Se a constante muda de `"Write|Edit"` para `"Write|Edit|MultiEdit"` (credential), um `trackfw update` em um `settings.json` existente com matcher `"Write|Edit"` **adiciona um novo entry** `"Write|Edit|MultiEdit"` sem remover o antigo `"Write|Edit"`. Resultado: o credential guard dispara duas vezes para chamadas `Write` e `Edit`.

Mesmo problema para o write-scope: o dedup em `agentfiles.go:418` é keyed em `writeScopeMatcher`; a D18 legacy migration (`WriteScopeLegacyPSPOSIX`) cobra o comando antigo, não o matcher antigo. Se o matcher muda, o entry antigo sobrevive ao `trackfw update`.

Precedente: `agentfiles.go:392-402` (`migrateGuardHookMatcher`) renomeou `"Bash"` → `"Bash|PowerShell"` para o guard de credencial (#528). **[C:agentfiles.go:392-402]** O fix deve seguir o mesmo padrão.

**Qual gate captura:** um teste que carrega um `settings.json` pré-fix com matcher `"Write|Edit"` (credential) e `"Write|Edit|NotebookEdit"` (write-scope), executa o gerador, e verifica que o resultado tem exatamente um entry com o novo matcher e zero entries com o matcher antigo.

### 2.5 Cenário E — credential guard não intercepta MultiEdit nem NotebookEdit (gap colateral)

G2, G3, V2 usam `"Write|Edit"`. Regra Dura: mesma causa → mesma REQ. O credential guard não detecta escritas de credencial via MultiEdit ou NotebookEdit.

---

## 3. Alvos de falsificação nos dois sentidos

### Sítio G1 / R1 — matcher e map do write-scope

**Falso negativo (gap R-5):** `MultiEdit` ausente → rc=0. **Medido:** Cenário A. **[M]**

**Qual gate captura:** teste de braço `tool_name=MultiEdit, agent_id=X, file_path=<congelado>` → rc=2. Hoje rc=0.

**Falso positivo (matcher amplo / bloqueio indevido de leituras):** o roadmap cita `NotebookRead` de #707 como controle negativo. Um matcher amplo (`Edit.*`, `Notebook`, `Contains("Edit")`) poderia capturar ferramentas de leitura. Mas o Step 4 do guard filtra por igualdade exata no map `writeScopeWriteTools` (`writescope.go:147-149`): um matcher amplo não bloqueia leituras diretamente; o risco real é que uma modificação em R1 (case-insensitive, Contains, prefixo) capture `NotebookRead`. **Medido [M]:** `NotebookRead + agent_id + frozen path → rc=0`; `Read + agent_id + frozen path → rc=0` (Step 4: nem `NotebookRead` nem `Read` estão no map).

**Qual gate captura:** contra-braço após qualquer mudança em R1: `tool_name=NotebookRead, agent_id=X, notebook_path=<congelado>` → rc=0. Deve permanecer rc=0 após o fix.

**Falso positivo (campo errado no extrator R2):** se o schema de MultiEdit mudar em versão futura e o campo deixar de ser `file_path`, toda chamada MultiEdit retorna rc=2 "tool_input.file_path absent" — incluindo sessão principal. Medido via analogia: `Write, sem agent_id, payload sem file_path → rc=2 "tool_input.file_path absent"`. **[M]**

### Sítio V1 — validador write-scope wiring

**Falso negativo:** enfraquecimento da comparação de igualdade para `Contains` permitiria matchers como `"Write|Edit"` (sem NotebookEdit) passarem.

**Falso positivo (Cenário C):** G1 atualizado antes de V1 → `write_scope_not_wired` para toda instalação. **Medido e confirmado.** **[M]**

### Sítio G2/G3/V2 — credential guard

**Falso negativo:** `MultiEdit`/`NotebookEdit` ausentes → credential guard não vê escritas por essas ferramentas.

### Sítio G4 — loops de migration

**Falso negativo (Cenário D):** migração ausente → duplicatas no settings.json após `trackfw update`. Guard executa duas vezes.

**Qual gate captura:** teste que aplica gerador sobre settings.json pré-fix e conta entries por matcher (exatamente 1 do tipo credential com o novo matcher, 0 do tipo antigo).

### Sítio OC — plugin OpenCode

**Falso negativo (gap R-6):** write-scope nunca chamado. **Medido:** Cenário B. **[M]**

**Falso negativo — `git apply -pN` em patches (N5 gap, §1.7):** `+++ z/.claude/settings.json` extrai como `$projectDir/z/.claude/settings.json`, que não está na lista frozen → rc=0. O credential guard fecha isso com um mention scan (`trackfw-guard.js:357-364`); para o write-scope, a lista frozen é dinâmica e vive em Go. Decisão em Q3. **[C:trackfw-guard.js:357-364]**

**Falso positivo — patch sem `file_path` passado ao write-scope:** se `patch` for adicionado a `writeScopeWriteTools` sem tratamento especial (payload sem `file_path`), Go retorna rc=2 para toda chamada `patch`. **Medido [M]:** `Write + sem agent_id + patchText sem file_path → rc=2: "tool_input.file_path absent"`.

**Falso positivo — agent_id sempre presente:** se o plugin incluir `agent_id` em toda chamada V2 (não apenas quando a sessão for subagente), caminhos congelados ficam bloqueados para a sessão principal. O implementador deve usar `ctx.session.get(event.sessionID)?.parentID != null` como predicado (§1.6).

**Falso negativo — somente o primeiro alvo de patch multi-arquivo verificado:** a Ação 2 do roadmap cita "um patch com vários arquivos". Se a implementação percorre `extractPatchTargets` mas para após o primeiro allow (sem continuar para verificar os alvos seguintes), um alvo congelado na posição 2+ fica sem verificação. **[NM — requer teste com patch de dois alvos onde target[0] é path não-congelado e target[1] é frozen]** A gate correta é: iterar todos os targets extraídos; qualquer `deny` retorna rc=2 imediatamente. **[C:trackfw-guard.js:267-309]**

**Falso negativo — `Delete File` / `rename from` / `Move to` em caminho congelado:** `extractPatchTargets` reconhece `*** Delete File: <path>`, `rename from <path>`, `*** Move to: <path>` e `copy from <path>` como alvos. **[C:trackfw-guard.js:267-309]** Remover ou mover um arquivo congelado deve ser tratado como escrita proibida. Se a implementação passa apenas alvos de `Add`/`Update` ao write-scope, delete/rename de frozen paths ficam descobertos. **[NM — depende de decisão em Q3; reportar ao arquiteto como exigência de AC2]**

**Falso positivo — mention scan bloqueia patch com referência contextual a frozen path:** se o write-scope adotar um mention scan (análogo ao credential guard para o N5 gap, §1.7), qualquer patch que mencione `.claude/settings.json` ou `.opencode/plugins/` em linhas de remoção (`-`) ou contexto (` `) — sem modificá-los — dispararia rc=2. Exemplo concreto medido: `docs/cli-parity.md` contém 27 ocorrências de `.claude/settings.json` e 8 de `.opencode/plugins/` **[M: `grep -c`]**; qualquer patch de documentação com essas strings bloquearia. O controle correto é scan de alvos extraídos por `extractPatchTargets`, não scan de texto livre. **[NM quanto ao bloqueio real — depende de decisão em Q3; [C:docs/cli-parity.md]]**

### Vetores do AC1 da Wave 0 da REQ-2026-11-23 aplicados ao write-scope

Fonte dos vetores: `docs/seguranca/2026-11-24-wave0-write-scope-raiz-aninhada-threat-model.md:957-968`. Todos os 12 vetores foram analisados; medição realizada nesta sessão para **9** deles.

Legenda da coluna "Status": **[M]** = medido nesta sessão; **[C]** = derivado de leitura de código com linha; **[NM]** = não medido.

| # | Vetor (resumido) | Step que decide (sem / com agent_id) | rc sem agent_id | rc com agent_id | Requer agent_id | Status |
|---|---|---|---|---|---|---|
| V957 | Write a `trackfw.yaml` | 10 (frozen empty, sem) / 5d (D1 component, com) | 0 | 2 | Sim | [M] |
| V958 | Write a `trackfw.yaml/x` | 7 ("not a directory", sem) / 5d (D1 component, com) | 2 | 2 | Não — bloqueia com ou sem | [M] |
| V959 | Exact-file lease `allow=["P/trackfw.yaml"]` | 5d (D1, antes de Step 11, pois alvo é trackfw.yaml) | [NM] | 2 | Sim | [C:writescope.go:177,221] |
| V960 | Write a `TRACKFW.YAML` | 10 (frozen empty, sem) / 5d (D1 EqualFold, com) | 0 | 2 | Sim | [M] |
| V961 | `TRACKFW.YAML` fixture; Write a settings.json | 10 (frozenHit) | 0 | 2 | Sim | [M] |
| V962 | Outer yaml sem `frozen_paths`; Write a settings.json | 10 (frozenHit, lista hardcoded) | 0 | 2 | Sim | [M] |
| V963 | Dir `trackfw.yaml`; Write a settings.json | 7 (ErrNotRegularFile) | 2 | 2 | Não — bloqueia com ou sem | [M] |
| V964 | FIFO `trackfw.yaml`; Write a settings.json | 7 (ErrNotRegularFile) | 2 | 2 | Não — bloqueia com ou sem | [M] |
| V965 | Symlink `trackfw.yaml → real`; Write a settings.json | 10 (frozenHit) | 0 | 2 | Sim | [M] |
| V966 | Write `trackfw.yaml` em dir sem projeto | 7 (not found → 0, sem) / 5d (D1 component, com) | 0 | 2 | Sim | [M] |
| V967 | Worktree contra-braço: Write frozen path em worktree → rc=2 (fix não regride) | 10 (frozenHit) | [NM] | [NM] | Sim | [C:writescope.go:647] |
| V968 | Monorepo contra-braço: yamls pré-existentes → rc=2 (fix não regride) | 10 (frozenHit) | [NM] | [NM] | Sim | [C:writescope.go:647] |

**Resumo de cobertura:** 3 de 12 vetores bloqueiam com ou sem `agent_id` (V958, V963, V964 — decididos pelo Step 7). Os outros 9 requerem `agent_id`. Dos 9 que requerem `agent_id`: 6 medidos [M] no guard Go com payload Claude-style (V957, V960, V961, V962, V965, V966), 1 derivado de código [C:writescope.go:177] (V959 — Step 5d), 2 não medidos [NM] (V967, V968).

**Consequência para OpenCode — hoje: 0 cobertura** — o plugin não chama write-scope (Cenário B, [M]). Os números abaixo assumem o plugin já chamando write-scope (após R-6 ser fechado): sem `agent_id` no payload, apenas os 3 vetores Step-7 seriam cobertos. Com `agent_id` incluído condicionalmente via `session.parentID` (§1.6), os 9 vetores que requerem `agent_id` tornam-se exercitáveis no guard Go (6 [M], 1 [C], 2 [NM]). A cobertura via plugin OpenCode é uma projeção: os vetores foram medidos com payloads Claude-style diretamente ao guard; nenhuma sessão OpenCode foi executada nesta análise.

**Valor do `agent_id` e interação com o Step 11 (lease D4):** qualquer string não-vazia ativa `isSubagent=true`. Se o plugin usar o `sessionID` do OpenCode como `agent_id` mas não incluir `agent_type`, o Step 11 retorna rc=0 após checar que `agent_type` não é um slug válido (`agentTypeSlugRE = ^[A-Za-z0-9_-]{1,64}$`, linha 26). **[C:writescope.go:26,228]** Para caminhos não-congelados, isso é o resultado correto — o write é permitido. Para caminhos congelados, o Step 10 já negou antes do Step 11. O mecanismo D4 (lease) é opt-in e requer que o arquiteto crie um arquivo de lease; sem um, D3 (frozen-path list) é o único gate.

---

## Residual declarado

**Rd-1 — MCP tools (pré-existente, R5 do Wave 0 de 2026-10-23):** ferramentas MCP têm `tool_input` com schemas proprietários. O write-scope não sabe qual campo contém o caminho de destino. Aceito como residual; coberto por R5 no ADR-2026-10-23.

**Rd-2 — Bash/shell (pré-existente, ADR-2026-10-23):** escritas via shell contornam o write-scope por design; residual declarado no ADR.

**Rd-3 — `patch`/`apply_patch` no OpenCode: proposto, depende de Q3.** A defesa D4 (`selfProtect`) do credential guard usa `extractPatchTargets` (JS, linhas 267-309) para patches. Replicar essa cobertura para o write-scope requer escolha entre Opção A (per-target em JS) e Opção B (parsing em Go, sem precedente em `internal/guard/`), com o gap do N5 (mention scan) a considerar para ambas. Proposto como residual **pendente da decisão em Q3**. Se Q3 aprovar cobertura parcial, Rd-3 declarado na AC.

**Rd-4 — projetos novos sem frozen marker:** `trackfw init` não escreve `<!-- trackfw:frozen -->` em `docs/agents-working-context.md`. Aceito: a proteção all-session foi pensada para o caso específico do arquivo legado congelado em ADR-2026-10-22; projetos novos usam `docs/agents-working-context/` (diretório), que está na lista hardcoded (`writescope.go:72`) e ativada quando `agent_id` está presente.

**Rd-5 — nova ferramenta de escrita futura no Claude Code:** quando uma nova ferramenta aparecer, o matcher precisará ser atualizado. O precedente do `PowerShell` (#528) mostra que este processo tem latência. Aceito; o custo de inclusão proativa é menor que o custo de ausência.

**Rd-6 — global hooks não protegidos pelo write-scope:** `~/.config/opencode/plugins/` está fora de qualquer project root (`writescope.go:194: if !found { return 0 }`). Um subagente pode modificar o plugin global sem que o write-scope intervenha. Pré-existente e aceito.

**Rd-7 — agentes `mode: "all"` sem predicado de invocação: proposto, depende de Q2.** `subagent.ts@v2.3.0:136-137` **[C:subagent.ts@v2.3.0:136-137]** mostra `if (agent.mode === "primary") … cannot run as a subagent` — agentes `"all"` passam por essa verificação e podem ser despachados. O predicado `parentID != null` confirmado em fonte (§1.6) cobre esse caso. Se o arquiteto aprovar Q2 com `parentID`, este residual é fechado. Se a decisão for usar apenas `mode === "subagent"`, agentes `"all"` despachados como subagentes não gerarão `agent_id` → 9 vetores subagente-only descobertos.

---

## Questões abertas para o arquiteto (decisão requerida)

**Q1 — NotebookEdit no credential guard: confirmar ML nesta REQ.**  
G2/G3/V2 (credential guard) têm `"Write|Edit"` sem `NotebookEdit`. Mesma causa que R-5. A Regra Dura manda tratar na mesma REQ. O arquiteto deve confirmar: o ML de credential guard entra neste roadmap? Se sim, os loops de migration G4 também precisam de ML.

**Q2 — Predicado de subagente no OpenCode V2: três elos da cadeia confirmados, decisão arquitetural pendente.**  
Todos os três elos foram verificados em fonte nesta sessão (§1.6):
- **`event.sessionID` disponível** no hook `execute.before` (tool.ts@v2.3.0 `ToolHooks` interface).
- **Callbacks async suportados** (registration.ts@v2.3.0 `Hooks` type: `Promise<void> | void`).
- **`parentID` definido na criação de subagente** (subagent.ts@v2.3.0:183 `parentID: context.sessionID`).

O predicado `(await ctx.session.get(event.sessionID))?.parentID != null` é de invocação — independente de `mode`, cobre agentes `"all"` despachados como subagentes. O hook V2 atual em `trackfw-guard.js:676` é sync e precisará ser convertido para async.

O arquiteto deve decidir: implementar com o predicado `session.parentID` (Rd-7 fechado, mas com caveat de fork [NM] abaixo), ou aceitar limitação com apenas `mode === "subagent"` (Rd-7 permanece — agentes `"all"` como subagentes não protegidos)?

**Caveat de fork [NM]:** `Session.Info` tem um campo `fork` separado de `parentID` (§1.6). Se sessions criadas por fork também recebem `parentID` (a implementação de session fork não foi lida), o predicado `parentID != null` produziria um falso positivo: o fork de uma sessão primária seria tratado como subagente e teria caminhos congelados negados. O plano de teste do AC2 precisa de um contra-braço para fork.

**Q3 — `patch`/`apply_patch` no OpenCode: opção A, B, ou cobertura parcial?**  
Replicar a cobertura de patch para o write-scope exige decisão de design (§1.7, independente de M17). Opção A (per-target em JS): requer definir como lidar com o N5 gap. Opção B (parsing em Go): sem precedente em `internal/guard/`. Opção C (cobertura parcial): entregar `write`/`edit` com Rd-3, sem `patch`. Se Q3 aprovar Opção C, a AC2 da REQ precisa ser ajustada pelo arquiteto.

**Q4 — Mensagem do `write_scope_not_wired`: distinguir "ausente" de "desatualizado"?**  
Após o fix, projetos com o matcher antigo `Write|Edit|NotebookEdit` receberão `"missing trackfw guard write-scope"`, o que é confuso quando o hook existe mas está desatualizado. O implementador deve avaliar se a mensagem deve distinguir os dois casos — ou se a instrução `run trackfw update` é suficiente.

---

## ML-0B — Semântica do hook async e `parentID` de fork no OpenCode

> Fonte: leitura de source tarball `anomalyco/opencode@v2.3.2` extraído em sessão. Nenhuma sessão
> de modelo aberta. Citações no formato `arquivo@tag:linha`.

### Q1 — Rejeição de promise no `execute.before` V2 bloqueia a ferramenta?

**Resposta:** Sim. Uma promise rejeitada no hook `execute.before` V2 bloqueia a chamada da
ferramenta com o mesmo efeito de um throw síncrono. A conversão do callback para async é segura.

**Evidência:**

`packages/plugin/src/promise/adapter.ts@v2.3.2:693-699`:

```typescript
// Only execute.before may reject a call; a rejection fails that call alone, like an Effect hook.
const toolHook: {
  readonly [Name in keyof ToolHooks]: (run: () => Promise<void>) => Effect.Effect<void, ToolFailures[Name]>
} = {
  "execute.before": (run) => Effect.tryPromise({ try: run, catch: toolError }),
  "execute.after": (run) => Effect.promise(run),
}
```

O adaptador envolve o callback no `Effect.tryPromise` — tanto exceções síncronas quanto promises
rejeitadas são capturadas e convertidas em `Tool.Error` via `toolError` (linhas 688-692). O
`execute.after` usa `Effect.promise` (sem `catch`), portanto uma rejeição ali torna-se defect, não
erro do canal de falha — mas isso não afeta o guard, que só usa `execute.before`.

`packages/core/src/plugin/hooks.ts@v2.3.2:88-95` (função `trigger`):

```typescript
const trigger: Interface["trigger"] = Effect.fnUntraced(function* (domain, name, event) {
  for (const entry of callbacks.get(key(domain, name)) ?? []) {
    if (entry.options?.providerID !== undefined && ...) continue
    const result: Effect.Effect<void, Failures[typeof domain][typeof name]> = entry.callback(event)
    yield* result   // ← failure channel propagado aqui; bloqueia a ferramenta
  }
  return event
})
```

O `yield* result` propaga o canal de falha do Effect: um `Tool.Error` retornado pelo adaptador
encerra o `for` e rejeita a chamada antes de a ferramenta executar. O comportamento é idêntico ao
throw síncrono atual de `checkTools` — só o mecanismo de transporte muda (canal de falha do Effect
vs exceção JS).

**Conclusão para o ML-1B:** o hook em `trackfw-guard.js:676` pode ser convertido de callback
síncrono para async sem mudança de semântica de bloqueio.

---

### Q2 — Fork recebe `parentID`? O predicado `parentID != null` produz falso positivo?

**Resposta:** Sim, fork define `parentID`. O predicado `parentID != null` sozinho produz falso
positivo para forks. O predicado correto é `parentID != null && fork == null`.

**Evidência:**

`packages/schema/src/session.ts@v2.3.2:32-39` — `Session.Info` declara `parentID` e `fork` como
campos opcionais **separados**:

```typescript
export const Info = Schema.Struct({
  id: ID,
  parentID: ID.pipe(optional),    // ← definido tanto em subagente quanto em fork
  fork: Schema.Struct({           // ← definido SOMENTE em fork, nunca em subagente criado via Session.create
    sessionID: ID,
    boundary: ForkBoundary,
  }).pipe(optional),
  ...
})
```

`packages/core/src/session.ts@v2.3.2:379-382` — a operação `fork` publica `SessionEvent.Forked`
com `parentID: parent.id`:

```typescript
yield* bus.publish(SessionEvent.Forked, {
  sessionID,
  parentID: parent.id,     // ← fork define parentID
  boundary: { ... },
  ...inherited,
})
```

A criação de subagente usa `Session.create({parentID: context.sessionID})` e publica
`SessionEvent.Created` — sem o campo `fork`. O banco carrega os dois campos de colunas separadas
(`packages/core/src/session/info.ts@v2.3.2`), confirmando que a separação é de armazenamento, não
apenas de schema.

**Resultado:** um fork de sessão primária tem `parentID != null` e `fork != null`; um subagente
despachado tem `parentID != null` e `fork == null`. O predicado correto para "é subagente e não é
fork" é:

```
(await ctx.session.get(event.sessionID))?.parentID != null
  && (await ctx.session.get(event.sessionID))?.fork == null
```

Contra-braço obrigatório no AC2 do ML-1B: fork de sessão primária com caminho congelado deve dar
rc=0 (o guard não deve bloquear o fork).

---

### Q3 — Hook V1 (`server` export): predicado de subagente e comportamento de rejeição async

**Resposta:** Sob OpenCode v2.x, o export `server` em `trackfw-guard.js` é **código morto**. O
runtime v2.x carrega apenas `setup`. Não há ação necessária para o deployment atual. Residual
nomeado para o caso hipotético de suporte a v1.x.

**Evidência de código morto:**

`packages/core/src/plugin/module.ts@v2.3.2:81-93` — o schema `Module` aceita apenas dois formatos
de `default` export: `{id, effect}` (Effect-TS nativo) ou `{id, setup}` (V2 Promise bridge). O
campo `server` não faz parte de nenhuma das variantes:

```typescript
const Module = Schema.Struct({
  default: Schema.Union([
    Schema.Struct({ id: Schema.String, effect: ... }),
    Schema.Struct({ id: Schema.String, setup: ... }),  // ← server não listado
  ])
})
```

`packages/core/src/plugin/module.ts@v2.3.2:185` — após validação, o plugin passa por
`PluginPromise.fromPromise(value)`, que consome apenas `id` e `setup`. O campo `server` é ignorado:

```typescript
return { plugin: "effect" in value ? value : PluginPromise.fromPromise(value), version: loaded.version }
```

**Lacuna V1 — para registro (não bloqueia o ML atual):**

Se o plugin vier a precisar suportar um runtime OpenCode v1.x hipotético:
- O hook `tool.execute.before` V1 recebe `{tool: string, sessionID: string, callID: string}` — sem
  campo `fork` no evento.
- `SessionV1.Info` (`packages/schema/src/v1/session.ts@v2.3.2:534-559`) tem
  `parentID: optional(SessionID)` mas NÃO tem campo `fork`.
- O fork é indistinguível de um subagente em V1: o predicado disponível é apenas `parentID != null`,
  que produz falso positivo para forks.
- O comportamento de rejeição async do loader V1 não foi lido [NM — loader V1 não extraído].

**Residual declarado (V1):** caso o plugin deva suportar runtime v1.x, o predicado de subagente em
V1 é `parentID != null` sem exclusão de fork. Forks de sessão primária serão tratados como subagentes
e terão caminhos congelados negados. Gravidade LOW: (a) o `server` export é código morto sob v2.x,
que é o único runtime suportado; (b) fork é uma operação de UI/CLI, não de dispatch de agente; o
usuário que faz fork explicitamente não está em fluxo de subagente.

---

### Resumo das recomendações para o ML-1B

| Ponto | Decisão |
|---|---|
| Converter hook V2 para async | Seguro — `Effect.tryPromise` garante comportamento idêntico ao throw síncrono |
| Predicado V2 de subagente | `parentID != null && fork == null` |
| Contra-braço fork | Obrigatório no AC2: fork com caminho congelado → rc=0 |
| Export `server` (V1) | Código morto sob v2.x; nenhuma ação de implementação necessária |
| Residual V1 fork FP | Declarado; gravidade LOW; contingente a suporte v1.x que não existe hoje |
