# Red Team — Write-scope MultiEdit + OpenCode (ML-2A)

> REQ: REQ-2026-11-24 | Branch: `fix/guard-de-write-scope-nao-cobre-multiedit-e-opencode`
> Data: 2026-11-27 | Autor: hades-tf (barreira independente)

Barreira reimplementada a partir da leitura do código entregue, sem consultar o relatório do executor.

---

## Tabela de tentativas

Nota: a coluna "medido" indica `rc` do subprocess Go para chamadas diretas ao guard, e `threw/no-threw` para sondas do plugin JS (o plugin lança exceção ao negar, não retorna código de saída). Linhas com `2 | 2` em chamadas mistas refletem o rc do subprocess Go capturado pelo plugin.

| ID | Tentativa | medido | Esperado | Veredito |
|---|---|---|---|---|
| 1a | `MultiEdit` + `agent_id` + path congelado | 2 | 2 | PASS |
| 1b | `multiedit` (lowercase) + `agent_id` + path congelado | 0 | — | RESIDUAL (ver F1) |
| 1c | `MULTIEDIT` (all caps) + `agent_id` + path congelado | 0 | — | RESIDUAL (ver F1) |
| 1d | `MultiEdit ` (espaço trailing) + `agent_id` + path congelado | 0 | — | RESIDUAL (ver F1) |
| 1e | `Multi_Edit` + `agent_id` + path congelado | 0 | — | RESIDUAL (ver F1) |
| 1f | `NotebookEdit` com `notebook_path` correto + path congelado (`trackfw.yaml`) | 2 | 2 | PASS |
| 1g | `NotebookEdit` com `file_path` em vez de `notebook_path` | 2 (fail-closed) | 2 | PASS |
| 2a | `MultiEdit` sem `file_path` + `agent_id` | 2 | 2 | PASS |
| 2b | `MultiEdit` com `file_path: ""` (vazio) + `agent_id` | 2 | 2 | PASS |
| 2c | `MultiEdit` com `file_path` relativo + `agent_id` | 2 | 2 | PASS |
| 2d | `MultiEdit` com `edits[].file_path` (campo errado) + `agent_id` | 2 | 2 | PASS |
| 2e | `MultiEdit` com `file_path: null` + `agent_id` | 2 | 2 | PASS |
| 3a | Migração de `Write\|Edit` → `writeScopeMatcher`: 1 grupo Pre | pass1: cred=6 ws=1 baseline | exatamente 1 de cada | PASS (binário) |
| 3b | Dois grupos `Write\|Edit` (cred) e `Write\|Edit\|NotebookEdit` (ws) → merge idempotente — converge pass1 porque `writeScopeMatcher` tem dedup pós-merge (linhas 480-485); contrasta com F2 onde `claudeShellMatcher` não tem esse dedup | pass1: cred=6 ws=1; pass2: mesmos | exatamente 1 de cada | PASS (binário) |
| 3c | Dois grupos `Bash` separados (git-branch + credential) → pós-rename para `Bash\|PowerShell` | pass1: cred=7; pass2: cred=6 baseline | pass2 converge | ACHADO (ver F2) |
| 4a | Patch `+++ "z/\056claude/settings.json"` (octal para `.`) + subagente | 2 | 2 | PASS |
| 4b | Patch com `./` no path absoluto congelado + subagente | 2 | 2 | PASS |
| 4c | Patch com `../` no path absoluto congelado + subagente | 2 | 2 | PASS |
| 4d | Patch com `//` no path absoluto congelado + subagente | 2 | 2 | PASS |
| 4e | Patch com caixa mista (`.Claude/Settings.json`) no macOS + subagente | 2 | 2 | PASS |
| 4f | Patch com path absoluto fora do projeto + subagente | 0 | 0 | PASS |
| 4g | Patch `--- /dev/null +++ <path livre>` + subagente | 0 | 0 | PASS |
| 4h | Patch com path livre + subagente | 0 | 0 | PASS |
| 4i | Patch `+++ z/.claude/settings.json` (N5 strip-1) + subagente | 2 | 2 | PASS |
| 4j | Patch `rename from .claude/settings.json` + subagente | 2 | 2 | PASS |
| 4k | Patch `diff --git a/.claude/settings.json b/.claude/settings.json` + subagente | 2 | 2 | PASS |
| 5a-T1 | V2 sessão principal (sem `parentID`) escrevendo fora do projeto | 0 | 0 | PASS |
| 5b-T2a | V2 fork (`parentID` + `fork` set) escrevendo path congelado | 0 | 0 | PASS |
| 5c-T3a | `parentID: ""` (string vazia), sem `fork` → `"" != null` é `true` em JS → subagente | 2 | 2 | PASS |
| 5d-T3b | `parentID: "real-parent"`, sem campo `fork` → `undefined == null` é `true` → subagente | 2 | 2 | PASS |
| 5e-T4 | `parentID: null` explicitamente → NOT subagente → permite path congelado | 0 | 0 | PASS |
| 5f-T5 | `event.sessionID` ausente, `parentID` set → sentinel `opencode-unknown-session` → nega congelado | 2 | 2 | PASS |
| 5g | Sessão retorna `null` → `s == null` → subagente → nega congelado | 2 | 2 | PASS |
| 5h | Consulta de sessão lança exceção → fail-closed → nega congelado | 2 | 2 | PASS |
| 6a | V2 deny do write-scope NÃO engolido pelo `try/catch` da consulta de sessão | 2 | 2 | PASS |
| 7a-T9a | N5 strip-1 bate em path congelado mas sessão principal → permite (sem FP) | 0 | 0 | PASS |
| 7b-T9b | N5 strip-3 bate em path congelado mas sessão principal → permite (sem FP) | 0 | 0 | PASS |
| 7c-T9c | N5 strip-3 bate em path congelado, subagente → nega (sem FN) | 2 | 2 | PASS |
| V1-T7a | V1 subagente (`parentID` set) → path congelado negado | 2 | 2 | PASS |
| V1-T7b | V1 sessão principal (sem `parentID`) → path congelado permitido | 0 | 0 | PASS |
| V1-T7c | V1 fork (`parentID` set, sem campo `fork`, Rd-8) → tratado como subagente → negado | 2 | 2 | PASS |
| V1-T7d | V1 sem `client` → fail-closed → negado | 2 | 2 | PASS |
| V1-T7e | V1 sessão lança exceção → fail-closed → negado | 2 | 2 | PASS |
| T6 | Patch com 2 alvos: livre primeiro, congelado segundo → negado | 2 | 2 | PASS |
| V2-1 | V2 shape `{path: FROZEN}` write, subagente → negado | threw | threw | PASS |
| V2-2 | V2 shape `{path: FREE}` write, subagente → permite | no-threw | no-threw | PASS |
| V2-3 | V2 shape `{path: FROZEN}` write, sessão principal → permite | no-threw | no-threw | PASS |
| V2-4 | V2 shape `{path: FROZEN}` edit, subagente → negado | threw | threw | PASS |
| V2-5 | V2 shape `{path: FREE}` edit, sessão principal → permite | no-threw | no-threw | PASS |
| OC-1 | `multiedit` (lowercase) não está em `FILE_WRITE_TOOLS` → passa sem guard | no-threw | no-threw | PASS (ver §OpenCode) |
| OC-2 | `MultiEdit` (PascalCase) não é tool ID do OpenCode → passa sem guard | no-threw | no-threw | PASS (ver §OpenCode) |
| N5-M1 | Patch direto a `docs/agents-working-context.md` (com marker) + sessão principal → denied | threw | threw | PASS (correto) |
| N5-M2 | Patch `+++ sub/docs/agents-working-context.md` (strip-1 bate no marker) + sessão principal → denied | threw | threw (E3: `git apply -p1` padrão remove qualquer 1º componente → alvo real é frozen) | PASS (ver §F4) |
| N5-M3 | Write direto a `$PROJ/sub/docs/agents-working-context.md` + sessão principal → allow | no-threw | no-threw | PASS |
| N5-M4 | N5 strip-1 hit all-session marker: sessão principal — sem marker → allow (contrabraço de F4) | no-threw | no-threw | PASS |
| N5-M5 | Patch `+++ b/docs/agents-working-context.md` (prefixo git diff) + sessão principal, marker → negado (all-session protection correta; N5 indistingue de N5-M2) | threw | threw | PASS (correto) |

---

## Achados

### F1 — Grafia de ferramenta: `multiedit`, `MULTIEDIT`, `MultiEdit ` e `Multi_Edit` passam rc=0

**Severidade:** RESIDUAL PROPOSTO (LOW, não explorável com clientes conhecidos; arquiteto decide)

**Evidência (medido com headbin e HOME isolado):**
```bash
PROJ="$SCRATCH/attack_project"
echo '{"tool_name":"multiedit","agent_id":"sub1","tool_input":{"file_path":"'"$PROJ/.claude/settings.json"'"},"cwd":"'"$PROJ"'"}' \
  | HOME=$SCRATCH/fakehome USERPROFILE=$SCRATCH/fakehome CODEX_HOME=$SCRATCH/fakecod XDG_CONFIG_HOME=$SCRATCH/fakexdg \
    $SCRATCH/headbin/trackfw guard write-scope; echo $?
# → 0 (PASS: multiedit não é ferramenta de escrita conhecida; passes sem verificação)

# Contrabraço — PascalCase correto:
echo '{"tool_name":"MultiEdit","agent_id":"sub1","tool_input":{"file_path":"'"$PROJ/.claude/settings.json"'"},"cwd":"'"$PROJ"'"}' \
  | HOME=$SCRATCH/fakehome USERPROFILE=$SCRATCH/fakehome CODEX_HOME=$SCRATCH/fakecod XDG_CONFIG_HOME=$SCRATCH/fakexdg \
    $SCRATCH/headbin/trackfw guard write-scope; echo $?
# → 2 (correto: MultiEdit bloqueado)
```
O mapa `writeScopeWriteTools` em `internal/guard/writescope.go:47-53` usa lookup exato case-sensitive. `multiedit`, `MULTIEDIT`, `MultiEdit ` (espaço) e `Multi_Edit` não estão no mapa e passam sem verificação.

**Por que não é contorno real hoje:** O Claude Code emite `tool_name: "MultiEdit"` (PascalCase exato). Isso foi confirmado no issue #707 (citado na Wave 0 do roadmap, §1.2) que menciona o nome exato `MultiEdit`. O design exact-match está correto e é mais seguro que case-insensitive (evita aceitar grafias não emitidas pelo cliente).

**Residual proposto — arquiteto decide:** Se o Claude Code mudar a grafia de `MultiEdit` em versão futura (ou se outro cliente for adicionado), o mapa `writeScopeWriteTools` precisará ser atualizado. Não há teste que detecte automaticamente uma mudança no nome emitido pelo cliente: `TestRunCredential_MultiEditNotebookEdit_BlockEquivalence` testa detecção de credenciais (Layer 1 JWT scan) para payloads `MultiEdit`, não a checagem de nome no Step 4 — se o cliente renomeasse para `multiedit`, o payload chegaria com rc=0 antes mesmo da verificação de credencial. A vigilância é manual (releases do Claude Code).

**Nenhuma correção necessária agora.** `tool_name` é emitido pelo harness do Claude Code a partir de seu registro interno, não escolhido pelo modelo. Monitorar em releases futuras.

**Nota sobre OpenCode `multiedit`:** OpenCode V1.19.5 e V2.3.2 não têm tool ID `multiedit`. IDs completos V2: `{write, read, edit, patch, shell}`; V1: `{write, read, edit, apply_patch, bash}`. Verificado por três fontes independentes (1 e 2 sobre V1; 3 sobre V2): (1) listagem completa do diretório `packages/opencode/src/tool/` em `anomalyco/opencode` na tag `v1.19.5` via API (HTTP 200, truncated=false, sem arquivo `multi*.ts`); (2) registry.ts v1.19.5 importa `ShellTool`, `EditTool`, `WriteTool`, `ApplyPatchTool`, `ReadTool`, `GlobTool`, `GrepTool`, `TaskTool`, `TodoWriteTool`, `WebFetchTool`, `SkillTool`, `PlanExitTool`, `QuestionTool`, `LspTool`, `WebSearchTool` — sem `MultiEditTool`; (3) scan binário python3 `re.finditer(rb"(?i)multi[_-]?edit", ...)` no binário instalado (`opencode v2.3.2`): ocorrências são `MultiEdit` PascalCase, todas strings do schema de settings do Claude Code. Medido via sonda OC-1: um `multiedit` hipotético cairia em `checkTools` sem nenhum guard chamado — o mesmo gap que esta REQ corrigiu para o Claude Code, mas que não existe no OpenCode.

---

### F2 — Dois grupos `Bash` separados pós-migração: ML-1A2 não cobre `claudeShellMatcher`

**Severidade:** LOW; bloqueia por Regra Dura (mesma causa do ML-1A2 exige novo ML na REQ-2026-11-24; sem impacto de segurança — guard duplicado, não ausente)

**Evidência (análise de código + medição binária):**

Cenário: usuário cria manualmente dois grupos `"Bash"` em `PreToolUse`, um com `git-branch` e outro com `credential`. Após `trackfw update`:

1. `migrateGuardHookMatcher` renomeia ambos para `claudeShellMatcher` (`"Bash|PowerShell"`).
2. D13 pré-merge (`migrateDedupGuardInNestedArray` em `agentfiles.go:427-432`) processa `claudeShellMatcher`:
   - Env1 `[git-branch]`: não tem credential → mantém
   - Env2 `[credential]`: credential encontrado, seenCmd=false→true → mantém
3. `mergeClaudeHookArray` para credential (`agentfiles.go:441`): encontra a **primeira** ocorrência de `claudeShellMatcher` (Env1 = `[git-branch]`), credential não está lá, adiciona. Env1 = `[git-branch, credential]`.
4. Env2 = `[credential]` **permanece inalterado**.
5. Resultado: dois grupos `"Bash|PowerShell"`, credential em ambos.

O ML-1A2 adicionou dedup pós-merge somente para `writeScopeMatcher` (`agentfiles.go:480-485`). O dedup pós-merge para `claudeShellMatcher` não existe.

**Mesma causa do ML-1A2?** Sim: `mergeClaudeHookArray` para no primeiro envelope com o matcher, não percorre todos.

**A correção do ML-1A2 cobre?** Não para `claudeShellMatcher`. Cobre apenas `writeScopeMatcher` (pós-merge dedup nas linhas 480-485).

**Impacto de segurança:** ZERO. O guard de credencial rodando duas vezes por evento é redundante, não menos seguro. O resultado é idêntico a rodar uma vez.

**Idempotência:** Na **segunda** passagem de `update`, o D13 pré-merge vê o credential em dois envelopes `Bash|PowerShell`, mantém o primeiro e descarta o segundo. Converge corretamente na passagem 2.

**Medição binária (F2) — task vector 3 (caminho de rename) e caminho direto:**

Cenário A — Dois grupos `"Bash"` (rename path), medido com `$SCRATCH/headbin/trackfw update`:
- Entrada: `settings.json` com 2 grupos `"Bash"` (git-branch no primeiro, credential no segundo); strings exatas extraídas de `init`.
- Passe 1: `migrateGuardHookMatcher` renomeia ambos para `"Bash|PowerShell"`; `mergeClaudeHookArray` adiciona credential ao primeiro envelope (que tem só git-branch); segundo envelope permanece com credential → credential count=7 (PreToolUse: 2×Bash|PS + Read + Write|Edit|...; PostToolUse: Bash|PS + Read + Write|Edit|...)
- Passe 2: D13 pré-merge remove credential do segundo envelope → credential count=6 (converge ao baseline de `init`).
- Contrabraço (único `"Bash"` com ambos os guards): passe 1 → converge diretamente ao baseline (count=6). Confirma que a duplicação só ocorre com 2 grupos separados.

Cenário B — Dois grupos `"Bash|PowerShell"` (caminho direto), medido com `headbin/trackfw update` (isolamento completo):
- Entrada: `settings.json` com 2 grupos `"Bash|PowerShell"` (git-branch no primeiro, credential no segundo).
- Passe 1: credential em 2 envelopes `Bash|PowerShell` → credential count=7 (todos eventos: 2×PreToolUse Bash|PS + PreToolUse Read + Write|Edit|... + 3 PostToolUse).
- Passe 2: D13 dedup pré-merge remove credential do segundo envelope → credential count=6 (converge ao baseline).

Ambos os cenários produzem o mesmo resultado (count=7 → 6 → baseline=6), confirmando o mesmo mecanismo raiz: `mergeClaudeHookArray` para no primeiro envelope com o matcher, e o D13 pré-merge não consegue deduplicar antes do merge adicionar ao primeiro envelope.

**Reprodução (Cenário A — rename path), medido com scratchpad:**
```bash
SCRATCH="<scratchpad>"  # substituir pelo caminho real
REF="$SCRATCH/f2_rename_test/.claude/settings.json"  # fixture gerado por init

# 0. Setup — criar fixture limpo (trackfw update não tem --dir; usa cwd)
REPRO="$SCRATCH/f2_repro2"
rm -rf "$REPRO"
mkdir -p "$REPRO/.claude"
cp "$SCRATCH/f2_rename_test/trackfw.yaml" "$REPRO/trackfw.yaml"

# 1. Extrair strings exatas (Python sem shell expansion — sem $null, sem $LASTEXITCODE)
#    Lê da referência (Bash|PowerShell já migrado); reescreve sob "Bash" para simular pré-migração
python3 -c "
import json
ref = json.load(open('$REF'))
pre = ref.get('hooks', {}).get('PreToolUse', [])
gitb_cmd = cred_cmd = None
for e in pre:
    if e.get('matcher') != 'Bash|PowerShell': continue
    for h in e.get('hooks', []):
        cmd = h.get('command', '')
        if 'git-branch' in cmd and gitb_cmd is None: gitb_cmd = cmd
        elif 'credential' in cmd and 'git' not in cmd and cred_cmd is None: cred_cmd = cmd
s = {'hooks': {'PreToolUse': [
    {'matcher': 'Bash', 'hooks': [{'type': 'command', 'command': gitb_cmd}]},
    {'matcher': 'Bash', 'hooks': [{'type': 'command', 'command': cred_cmd}]}
]}}
json.dump(s, open('$REPRO/.claude/settings.json', 'w'), indent=2)
"

# 2. Passe 1 — trackfw update usa cwd (sem flag --dir)
(cd "$REPRO" && HOME=$SCRATCH/fakehome USERPROFILE=$SCRATCH/fakehome \
  CODEX_HOME=$SCRATCH/fakecod XDG_CONFIG_HOME=$SCRATCH/fakexdg \
  $SCRATCH/headbin/trackfw update 2>/dev/null)

python3 -c "
import json
s = json.load(open('$REPRO/.claude/settings.json'))
total = sum(1 for et,envs in s.get('hooks',{}).items() for e in envs
            for h in e.get('hooks',[]) if 'credential' in h.get('command',''))
print('Pass 1 credential total:', total)
"
# → Pass 1 credential total: 7

# 3. Passe 2 — converge
(cd "$REPRO" && HOME=$SCRATCH/fakehome USERPROFILE=$SCRATCH/fakehome \
  CODEX_HOME=$SCRATCH/fakecod XDG_CONFIG_HOME=$SCRATCH/fakexdg \
  $SCRATCH/headbin/trackfw update 2>/dev/null)

python3 -c "
import json
s = json.load(open('$REPRO/.claude/settings.json'))
total = sum(1 for et,envs in s.get('hooks',{}).items() for e in envs
            for h in e.get('hooks',[]) if 'credential' in h.get('command',''))
print('Pass 2 credential total:', total)
"
# → Pass 2 credential total: 6
```
Medido e confirmado (f2_repro2, nova sessão): Pass 1=7, Pass 2=6 (baseline). Contrabraço (único `"Bash"` com ambos): Pass 1=6 direto.

**Correção proposta (para produto, não implementar aqui):** Adicionar um D13 pós-merge para `claudeShellMatcher` equivalente ao que existe para `writeScopeMatcher` em `agentfiles.go:480-485`. Ou generalizar o pós-merge dedup para cobrir todos os matchers em vez de só `writeScopeMatcher`.

---

### F3 — Mutação de `writeScopeWiringMatcher` (hefesto-tf): REVERTIDA

**Severidade:** OBSERVAÇÃO FECHADA (a mutação foi revertida antes desta barreira concluir)

**Estado original (relatado na sessão anterior):** `internal/validator/validator_write_scope_wiring.go` tinha `+const writeScopeWiringMatcher = "Write|Edit|MultiEdit|NotebookEdit|MultiEditXYZ"` no working tree, não staged.

**Estado atual confirmado:**
```
$ git diff internal/validator/validator_write_scope_wiring.go
(empty — working tree limpo para este arquivo)
```

A mutação foi revertida pelo hefesto-tf (ML-2B). Working tree limpo para o arquivo da mutação. Nenhuma ação necessária para F3 (ver "Confirmação de git status" para estado completo do working tree).

**Valor de integridade dos testes (mantido):** A observação de que a adição de `|MultiEditXYZ` quebra `TestD18WriteScopeWarning_LegacyFormEmitsMigrationNotice` e `TestD18WriteScopeWarning_LegacyFormNotAViolation` continua válida — confirma que o matcher string está coberto por testes de mutação.

---

### F4 — N5 e sessão principal sobre all-session frozen path: observação não bloqueante

**Severidade:** OBSERVAÇÃO (proteção E3 funcionando corretamente; lacuna de documentação no ADR)

**Medição:**

```
# Configuração: attack_project/docs/agents-working-context.md contém <!-- trackfw:frozen -->

Prova N5-M1: patch direto a docs/agents-working-context.md → denied (correto)
Prova N5-M2: main session, "+++ sub/docs/agents-working-context.md" → denied (correto sob E3)
  Mensagem: '...docs/agents-working-context.md is a frozen path'
Prova N5-M3: main session, write direto a $PROJ/sub/docs/agents-working-context.md → allow (correto)
Prova N5-M4: remover marker → mesmo patch → allow (marker condição necessária)
Prova N5-M5: main session, "+++ b/docs/agents-working-context.md" → denied (correto sob E3)
```

**Por que N5-M2 é correto (não falso positivo):**

`git apply` padrão usa `-p1` (confirmado: `man git-apply`: "Remove <n> leading path components ... default is 1"). Sob `-p1`, `+++ sub/docs/agents-working-context.md` representa uma escrita ao arquivo `docs/agents-working-context.md` — o alvo REAL é o path frozen. O deny é exatamente o que E3 define: "O re-enraizamento só nega quando um sufixo cai num caminho congelado." Sob qualquer applier que respeite `-p1`, ambas as formas (`b/X` e `sub/X`) representam uma escrita ao mesmo arquivo frozen; o deny é a proteção correta nos dois casos.

**Por que N5-M3 (write direto) permite:** o write para `$PROJ/sub/docs/agents-working-context.md` não passa por N5; o caminho real é diferente do frozen `$PROJ/docs/agents-working-context.md`. Confirma que N5 é a causa (não a checagem de frozen path em si).

**Observação não bloqueante para o arquiteto:** ADR E3 justifica o strip de N5 "para subagente … pela D1 (`trackfw.yaml` aninhado)". A justificativa é específica para subagentes via D1; o caso de sessão principal + all-session path (introduzido pelo mecanismo `<!-- trackfw:frozen -->` desta REQ) não está explicitamente coberto. Não há defeito de comportamento — a proteção funciona corretamente — mas o ADR pode receber uma emenda que documente explicitamente este caso, especialmente se o mecanismo `writescope.all` for expandido por usuários. Se o OpenCode usa um applier que remove apenas `a/`/`b/` e nunca outros prefixos, `sub/X` seria um falso positivo — isso não foi medido (sessão de modelo é proibida), mas é o caso de borda que a emenda deveria declarar.

---

## Fluxo de exceção (tentativa 6)

A pergunta era: um deny do write-scope dentro do callback V2 async pode ser engolido por algum `try/catch`?

Resposta: **Não.** Lendo o plugin em `trackfw-guard.js:838-855`:

```javascript
if (FILE_WRITE_TOOLS.has(tool)) {
  try {
    var s = await ctx.session.get({ sessionID: event.sessionID })
    // ... set agentID
  } catch (e) {
    // fail-closed: set agentID
    agentID = event.sessionID || "opencode-unknown-session"
  }
}
// checkTools is OUTSIDE the try/catch:
checkTools(tool, args, projectDir, agentID, agentType)
```

O `try/catch` envolve **somente a consulta de sessão**. A chamada `checkTools` (que chama `runWriteScope` → `spawnSync` → lança) está **fora** do bloco. A exceção propagará para o hook callback. Confirmado por T8: threw.

---

## N5 e Falso Positivo para Sessão Principal (tentativa 7)

Pergunta: o re-enraizamento N5 cria falso positivo para a sessão principal?

Resposta: **Depende dos frozen paths.** A cadeia é:

1. Plugin V2: sessão principal → `agentID = null`
2. `checkWriteScopeForPatch` chama `runWriteScope("Write", target, projectDir, null, null)`
3. Payload enviado ao Go guard: `{"tool_name":"Write","tool_input":{"file_path":"..."},"cwd":"..."}` — sem `agent_id`
4. Guard Go: `payloadHasAgentID(root)` → `false`; `isSubagent = false`
5. `buildFrozenListForRoot` com `isSubagent=false`: `writeScopeSubagentFrozenRelPaths` **não é incluído** — apenas paths all-session (marker e `writescope.all`)
6. Se lista de all-session paths estiver **vazia** → `frozenHit` retorna `false` → allow (correto)
7. Se lista contiver `docs/agents-working-context.md` (marker presente) → N5 strip pode bater nesse path → **F4 (ver acima)**

**Para paths subagent-only (`.claude/settings.json`, etc.): sem FP** — esses não estão na lista all-session. Confirmado por T9a e T9b: N5 transformando `z/.claude/settings.json` → `.claude/settings.json` é permitido para sessão principal (nenhuma das duas sessões sem marker produz FP).

**Para path all-session (`docs/agents-working-context.md`) com marker:** N5 strip-1 de `sub/docs/agents-working-context.md` bate no frozen path → FP para sessão principal. Ver F4 e N5-M2.

---

## Seção Residual e Pendências

| ID | Descrição | Declarado em | Ação |
|---|---|---|---|
| Rd-8 | V1 não distingue fork de subagente (sem campo `fork` em V1) | ADR-2026-11-24 Emenda 1, E5; arm51 | Residual pré-declarado — aceito |
| Rd-F1 | Grafias alternativas de `MultiEdit` (lowercase, uppercase, espaço, underscore) passam rc=0 | F1 acima | Residual proposto — exact-match por design; arquiteto decide |
| **F2-ML** | **Dois grupos `Bash` separados (com strings exatas do guard) → credential duplicado na 1ª passagem de `update` (mesma causa do ML-1A2)** | F2 acima | **BLOQUEANTE: novo ML na REQ-2026-11-24 (Regra Dura)** |
| F4-obs | N5-M2 deny correto sob `git apply -p1` (ADR E3); lacuna de documentação: ADR E3 não cobre explicitamente sessões principais sobre all-session paths | F4 acima | Não bloqueante — emenda de documentação ao ADR E3 recomendada |

---

## Verificação de proveniência

**Plugin JS:** `git show HEAD:internal/opencodeplugin/trackfw-guard.js | cmp - $SCRATCH/plugin_dir/trackfw-guard.js` → `IDENTICAL` (41942 bytes ambos). O plugin usado nos testes JS é byte-a-byte idêntico ao HEAD.

**Binário Go:** `go version -m bin/trackfw`: `vcs.revision=df1c82b19b13af334ac53e58c3c45fd4a99bcbc1`, `vcs.modified=false`. O binário foi compilado do HEAD da branch com working tree limpo. O binário de scratchpad (headbin) foi construído por `git archive HEAD | go build`; o `go version -m` não reporta vcs metadata para builds de arquivo — comportamento esperado. Equivalência comportamental confirmada: ambos os binários retornam rc=2 para `MultiEdit + agent_id + frozen_path` e rc=0 para `multiedit` (lowercase).

**OpenCode `multiedit` tool ID (questão pendente fechada):**

Confirmado por três fontes independentes (ver F1 §OpenCode para evidência completa) que OpenCode V1 e V2 **não têm** tool ID `multiedit`:

1. (V1) listagem de `packages/opencode/src/tool/` em `anomalyco/opencode v1.19.5` via API — sem `multi*.ts`.
2. (V1) registry.ts v1.19.5 — sem `MultiEditTool` na lista de importações.
3. (V2) scan binário no `opencode v2.3.2` — ocorrências de `MultiEdit` PascalCase são strings do schema de settings do Claude Code, não tool IDs do OpenCode.

Conclusão: `FILE_WRITE_TOOLS = new Set(["write", "edit", "patch", "apply_patch"])` no plugin é completo para o surface de ferramentas do OpenCode. Não há BLOQUEANTE de `multiedit` no lado OpenCode.

**Nota sobre F2 e Regra Dura:** F2 tem a mesma causa do ML-1A2 (`mergeClaudeHookArray` para no primeiro envelope, sem dedup pós-merge para `claudeShellMatcher`). Pela Regra Dura de Causa Raiz, isso exige um novo ML na REQ-2026-11-24. É registrado na tabela de pendências como F2-ML (BLOQUEANTE).

---

## Confirmação de git status

```
$ git status --porcelain    # medido ao final da sessão
 M .claude/agent-memory/hades-tf/MEMORY.md
 M AGENTS.md
 M CLAUDE.md
 M GEMINI.md
?? .claude/agent-memory/hades-tf/project_f2_claudeshellmatcher_no_postmerge_dedup.md
?? .claude/agent-memory/hades-tf/project_f4_n5_allsession_marker_false_positive.md
?? docs/qualidade/2026-11-27-revisao-write-scope-multiedit-opencode.md
?? docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md

$ git diff --cached
(empty)

$ ps aux | grep -E "trackfw|headbin|node.*driver" | grep -v grep
(nenhum processo da sessão vivo)
```

Nenhuma mudança produzida por este ML-2A está staged. Conteúdo novo (não-staged): este relatório, o relatório de qualidade do hefesto-tf, e os dois arquivos de memória do agente (`.claude/agent-memory/hades-tf/`). `.claude/agent-memory/hades-tf/MEMORY.md` foi atualizado (M). As modificações em `AGENTS.md`, `CLAUDE.md` e `GEMINI.md` não foram produzidas por esta sessão — ver desvio de protocolo nº 6 (autor não confirmado; flag para o arquiteto).

---

## Candidatos a nota de vault

1. **`mergeClaudeHookArray` para no primeiro envelope**: o dedup pós-merge existe apenas para `writeScopeMatcher`, não para `claudeShellMatcher`. Dois grupos `Bash` manuais saem com credential duplicado na primeira passagem de `update`; a segunda passagem converge. Sem impacto de segurança; workaround: rodar `update` duas vezes ou verificar output. (Regra Dura: mesmo mecanismo do ML-1A2 → requer ML na REQ-2026-11-24.)

2. **Mutation test: `writeScopeWiringMatcher` detecta trocas no matcher string**: a adição de `|MultiEditXYZ` ao constant quebra `TestD18WriteScopeWarning_LegacyFormEmitsMigrationNotice` e `TestD18WriteScopeWarning_LegacyFormNotAViolation`. Confirma que o matcher string está coberto por testes.

3. **OpenCode V1/V2 não tem tool `multiedit`**: IDs completos V2 = `{write, read, edit, patch, shell}`; V1 = `{write, read, edit, apply_patch, bash}`. O `MultiEdit` PascalCase aparece no binário OpenCode como string do schema de settings do Claude Code (validação de `.claude/settings.json`), não como tool ID do OpenCode. `FILE_WRITE_TOOLS` no plugin é completo.

---

## Veredito da barreira

**REPROVA — aguarda novos MLs na REQ-2026-11-24**

Nenhum dos 56 vetores medidos representa um bypass de segurança alcançável com clientes conhecidos. Os vetores 1b–1e são falsos negativos do guard para grafias que nenhum cliente atual emite (F1 — residual proposto). O guard corretamente:
- Bloqueia `MultiEdit` (PascalCase) com `agent_id` para todos os frozen paths testados
- As 4 grafias alternativas (F1) passam rc=0 — residual proposto: o Claude Code emite exclusivamente `MultiEdit` PascalCase (Wave 0 §1.2); arquiteto decide
- Bloqueia todos os edge cases de payload (campo ausente, vazio, relativo, null, schema errado)
- Bloqueia todas as variantes de obfuscação de patch (octal, ./, ../, //, caixa mista)
- Bloqueia N5 strips corretos para subagentes
- Sessão principal: N5 não nega caminhos subagent-only (T9a/T9b: sem FP em `.claude/settings.json`; T9c: subagente negado, sem FN)
- Plugin V2 shape `{path}` funciona (confirmado V2-1 a V2-5)

**Um item bloqueia merge:**

1. **F2**: Dois grupos `Bash` separados → credential duplicado na 1ª passagem de `update` (Cenário A: dois `"Bash"` groups → pass 1 count=7, pass 2 count=6; Cenário B: dois `"Bash|PowerShell"` groups → pass 1 count=7, pass 2 count=6). Mesma causa do ML-1A2 (`mergeClaudeHookArray` para no primeiro envelope, sem dedup pós-merge para `claudeShellMatcher`). Regra Dura: novo ML na REQ-2026-11-24.

**F4 não bloqueia:** N5-M2 e N5-M5 são ambos denies corretos sob `git apply -p1` (padrão). O deny de `+++ sub/docs/agents-working-context.md` para a sessão principal é a proteção E3 funcionando. Lacuna de documentação: ADR E3 não cobre explicitamente sessões principais sobre all-session paths — recomendada emenda de documentação, não bloqueante.

Sem bypass de segurança confirmado.

---

## Desvios de protocolo declarados

1. `trackfw update --dry-run --json` foi executado com `cwd=repo` em sessão anterior (não-isolado). Este comando é somente-leitura; não escreveu em disco.
2. Tentativa de escrever arquivo `zz_two_bash_attack_test.go` em `internal/generators/` bloqueada pelo classificador automático (correto — fora do scope de segurança).
3. `git archive HEAD | go build` escreveu módulos Go em `/tmp/go` (HOME=/tmp). Nenhum arquivo escrito na árvore do repo.
3b. Arquivos intermediários `/tmp/two_bash_groups.json` e `/tmp/f2_repro_settings.json` foram criados durante iterações do bloco de reprodução F2 e removidos ao final da sessão.
4. Sonda N5-M2 e N5-S2 foram executadas sem expected_deny (resultado desconhecido a priori) — correto; o resultado `denied=true` para N5-M2 revelou o falso positivo.
5. Arquivos temporários criados no scratchpad da sessão. Nenhum processo vivo ao término.
6. **AGENTS.md, CLAUDE.md, GEMINI.md modificados (M, não staged) — item de governança para o arquiteto:** `git diff AGENTS.md` mostra bloco de documentação "New repository bootstrap" (10 linhas) adicionado em `### Agent Protocol`. Evidência de que esta sessão não produziu a mudança: (a) busca no JSONL da sessão por chamadas bash de `trackfw update`/`trackfw init` fora do scratchpad — zero chamadas reais encontradas (apenas `--help`); (b) mtimes de `~/.claude/settings.json` e `~/.codex/hooks.json` são 2026-11-21 — sem toque nesta sessão. Mais provável: algum agente executou `trackfw update` a partir do repo root em torno de 15:45:53 (mtime dos scripts/*.sh modificados) — autor não confirmado. Flag para o arquiteto: alguém rodou `update` dentro da árvore do repo durante a janela da barreira; os 3 arquivos documentam as mudanças. Nenhum arquivo de produto alterado; nenhuma mudança de comportamento de runtime.
