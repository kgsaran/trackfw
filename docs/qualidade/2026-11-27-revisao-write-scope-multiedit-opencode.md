# Revisão de Qualidade — ML-2B (REQ-2026-11-24)

> Revisor: hefesto-tf | Data: 2026-11-27  
> Escopo: commits ML-1A (`8cdc0850`), ML-1B (`6c1c41f6`), ML-1A2 (`094601b7`), ML-1C (`820fac17`)  
> Decisões: ADR-2026-11-24 Emenda 1, E1–E5

---

## 1. Reconciliação — Teste × Conclusão Declarada

Cada linha responde: o teste afirma o que declara afirmar?

### 1.1 `internal/guard/credential_multiedit_test.go`

| Teste | Conclusão declarada | Afirma? | Observação |
|---|---|---|---|
| `TestRunCredential_MultiEditNotebookEdit_BlockEquivalence` | Layer 1 escaneia o payload completo; para todos os quatro tipos de ferramenta sem campo shell, `shellCmd=""`; o `"> /dev/null"` no conteúdo de escrita não pode acionar a isenção efêmera; JWT → rc=2. Campo que carrega o sinal anotado por linha. | **Sim** | O teste afirma AC2 (equivalência de rc entre tipos de ferramenta). NÃO é braço para AC1 ("antes rc=0, depois rc=2"): a Layer 1 do credential guard escaneava payloads MultiEdit independentemente do `writeScopeWriteTools`, portanto o teste passa no código HEAD pré-ML-1A. Ele guarda contra uma futura adição de `shellCmd` não vazio para MultiEdit — e isso está documentado no cabeçalho do arquivo. |
| `TestRunCredential_MultiEditNotebookEdit_CleanAllow` | Layer 1 sem padrão detectado → rc=0 para todos os quatro tipos. | **Sim** | Contra-braço correto. Mesmo comportamento pré e pós-ML-1A. |

**Resultado 1.1:** 2 testes afirmam as conclusões declaradas. Nenhuma falha de reconciliação.

---

### 1.2 `internal/commands/guard_write_scope_test.go` (testes novos de ML-1A)

| Teste | Conclusão declarada | Afirma? | Observação |
|---|---|---|---|
| `TestGuardWriteScope_MultiEdit_FrozenPath_Deny` | "MultiEdit is now in `writeScopeWriteTools`; a subagent MultiEdit targeting a frozen path must be denied — if MultiEdit were absent from the map, this test would exit 0 instead of 2." | **Parcialmente** | O teste observa corretamente que rc muda de 0 para 2. No entanto, o alvo é `trackfw.yaml`, portanto a negação vem da regra D1 (`hasTrackfwYAMLComponent`, Step 5d, `writescope.go:179`), não de `frozenHit` (Step 10, `writescope.go:216`). Sem MultiEdit em `writeScopeWriteTools`, o guard retorna rc=0 no Step 4 — a asserção de transição é verdadeira. O problema é que a mesma transição rc=0→2 ocorreria para qualquer caminho com componente "trackfw.yaml", mesmo que `frozenHit` não existisse. O contra-braço `FreePath_Allow` mitiga o risco de over-block; a detecção da transição está correta. **Severidade: BAIXA** (ver achado B2). |
| `TestGuardWriteScope_MultiEdit_FreePath_Allow` | "MultiEdit on a non-frozen path must not be blocked — confirms the guard does not over-block; passes on HEAD only by wrong reason (MultiEdit not in map → trivial allow), passes after fix for the right reason (free path)." | **Sim** | Contra-braço correto. |
| `TestGuardWriteScope_NotebookRead_FrozenPath_Allow` | "only the exact tool names Write\|Edit\|MultiEdit\|NotebookEdit are matched; a similarly-named tool that is not in the set must pass through — confirms matching is by exact key, not substring." | **Sim** | Anti-over-block correto. Passa no HEAD. |
| `TestGuardWriteScope_Read_FrozenPath_Allow` | "only the exact tool names Write\|Edit\|MultiEdit\|NotebookEdit are matched; 'Read' is not in the set and must pass through — confirms the guard does not accidentally block read operations via prefix or substring match." | **Sim** | Anti-over-block correto. Passa no HEAD. O comentário na linha 824 cita "line ~118" para `TestGuardWriteScope_ReadTool_Allow`; o teste está na linha 120. |

**Resultado 1.2:** 3 de 4 testes afirmam plenamente. 1 parcial (`MultiEdit_FrozenPath_Deny`).

---

### 1.3 `internal/generators/agentfiles_test.go` (testes novos de ML-1A/ML-1A2)

| Teste | Conclusão declarada | Afirma? | Observação |
|---|---|---|---|
| `TestInjectClaudeHooks_MigratesE1E2OldMatchers` | "credential count=1 affirms: E2 migration did not duplicate credential. write-scope count=1 affirms: E1 migration did not duplicate write-scope." | **Sim** | Contagens assertadas. Confirmado por mutação (e). |
| `TestInjectClaudeHooks_E1E2SeparateGroups_NoDuplicate` | "write-scope count=1 affirms that after E1 rename produces two `writeScopeMatcher` envelopes, the post-merge D13 collapses the duplicate introduced by `mergeClaudeHookArray` co-locating write-scope in the first envelope. This test must fail on the code before the ML-1A2 fix (write-scope count is 2)." | **Sim** | Confirmado por mutação (e): 3 testes deste grupo reprovam sem o D13. |
| `TestInjectClaudeHooks_E1E2SeparateGroups_Idempotent` | "idempotence affirms that the post-merge D13 passes (ML-1A2 fix) eliminate the second `writeScopeMatcher` envelope on the first run, so the second run has nothing left to collapse. Without the fix the second run differs from the first because it collapses what the first left behind." | **Sim** | Confirmado por mutação (e). |
| `TestInjectClaudeHooks_E1E2SeparateGroupsInvertedOrder_NoDuplicate` | "credential count=1 affirms that the post-merge D13 collapses the credential duplicate that arises when write-scope is in the first renamed envelope and `mergeClaudeHookArray` appends credential there while credential was already in the second envelope." | **Sim** | Confirmado por mutação (e). |
| `TestInjectClaudeHooks_E1E2UserCommandPreservedAfterMigration` | "affirms that `migrateGuardHookMatcher`'s mixed-envelope path is not broken by the ML-1A2 post-merge D13 passes." | **Sim** | Passa antes e depois da correção. Mutação (e) mantém este teste passando — correto. |

**Resultado 1.3:** 5 de 5 testes afirmam plenamente.

---

### 1.4 `internal/validator/validator_guard_d18_legacy_test.go`

| Teste | Conclusão declarada | Afirma? | Observação |
|---|---|---|---|
| `TestE4_OldMatcherEmitsDesatualizadoMessage` | Quando `writeScopeHookLegacyMatcher` é detectado, `validateWriteScopeWiring` deve emitir mensagem "matcher desatualizado" e não "ausente". | **Sim** | Verifica comportamento E4. A mutação (g) não afeta este teste porque E4 detecta matchers antigos (`Write|Edit|NotebookEdit`), não o novo matcher. |

**Resultado 1.4:** 1 de 1 afirma plenamente.

---

### 1.5 `internal/opencodeplugin/opencodeplugin_jsruntime_test.go` (arms 34–66)

33 arms (34 a 66, inclusive). Todos passam sem SKIP em macOS com node v26.13.1. Cada arm carrega um comentário `// Conclusion:` que foi confrontado com as seções de medição correspondentes no roadmap e no código.

| Arm | Conclusão declarada (resumo) | Afirma? |
|---|---|---|
| arm34 | Sessão subagente (parentID set, fork absent) → `agent_id` → `.claude/settings.json` em `writeScopeSubagentFrozenRelPaths` → denied → exit 1. | **Sim** |
| arm35 | Sessão subagente → `src/main.go` (não congelado) → allow → exit 0. | **Sim** |
| arm36 | Sessão principal (parentID absent → `isSubagent=false`) → allow → exit 0. | **Sim** |
| arm37 | Fork session (parentID + fork set) → `isSubagent=false` → allow → exit 0. Predicate `s.fork==null` descarta forks. | **Sim** (capturado por mutação (b)) |
| arm38 | `session.get` lança → fail-closed define `agent_id` → caminho congelado → denied. | **Sim** (capturado por mutação (f)) |
| arm39 | `session.get` lança → fail-closed → `src/main.go` não congelado → allow. | **Sim** |
| arm40 | Subagente usa ferramenta `edit` → mapeamento PascalCase → `tool_name:"Edit"` → `.claude/settings.json` → denied. | **Sim** |
| arm41 | Patch com dois alvos `*** Update File` — primeiro livre, segundo congelado — deve negar no segundo. 3 chamadas capturadas. | **Sim** (capturado por mutações (c) e (d)) |
| arm42 | Patch `*** Delete File: .claude/settings.json` → negado. | **Sim** |
| arm43 | Unified diff `"+++ z/.claude/settings.json"` → N5 strip `z/` → `.claude/settings.json` → negado. 2 chamadas capturadas. | **Sim** (capturado por mutação (c); passa com mutação (d) por design: 3 componentes) |
| arm44 | Patch com dois alvos livres → allow → exit 0. | **Sim** |
| arm45 | Payload de write-scope enviado pelo plugin contém `agent_id`, `tool_name:"Write"`, `agent_type`, `hook_source:"opencode"` corretos. | **Sim** |
| arm46 | V1 server com `client.session.get()` retornando `parentID` set → `isSubagent=true` → denied. | **Sim** |
| arm47 | V1 sem `parentID` → `isSubagent=false` → allow. | **Sim** |
| arm48 | V1 `session.get` lança → fail-closed → `agent_id` set → denied. | **Sim** |
| arm49 | V1 `session.get` resolve `{data:undefined,error:{msg:"not found"}}` → `!!res.error=true` → `isSubagent=true` → denied. | **Sim** |
| arm50 | V1 loader não injeta client (undefined) → fail-closed → denied. | **Sim** |
| arm51 | V1 Session não tem campo `fork` (Rd-8: `fork===parentID` em V1); fork session → parentID set → `isSubagent=true` → denied. | **Sim** |
| arm52 | `session.get` lança E `event.sessionID` está vazio → sentinel `"opencode-unknown-session"` → denied. | **Sim** (capturado por mutação (f)) |
| arm53 | Loop N5 atingindo `parts.length` (k-1 strips) impede o bypass com `"+++ z/notes.txt"` quando `notes.txt` é congelado. 2 chamadas capturadas. | **Sim** (capturado por mutações (c) e (d)) |
| arm54 | `"+++ src/notes/readme.md"` com project dir padrão → loop N5 novo gera 3 candidatos, nenhum congelado → allow. 3 chamadas. | **Sim** (capturado por mutação (c)) |
| arm55 | Patch `"*** Update File: src/free.go" + "*** Move to: .claude/settings.json"` → `Move to` frozen → denied. 3 chamadas. | **Sim** (capturado por mutação (c)) |
| arm56 | Patch git diff-format `"rename from .claude/settings.json"` → frozen → denied. | **Sim** |
| arm57 | Subagente sem campos `filePath`/`path` → fail-closed ("write target path absent") → denied. | **Sim** |
| arm58 | Sessão principal sem `filePath`/`path` → `agentID==null` → pass. | **Sim** |
| arm59 | V957 — Write em `trackfw.yaml` → Step 5d D1 component check → denied. | **Sim** |
| arm60 | V958 — Write em `<proj>/trackfw.yaml/x` → path contém componente "trackfw.yaml" → D1 → denied. | **Sim** |
| arm61 | V960 — Write em `TRACKFW.YAML` → D1 usa EqualFold → denied. | **Sim** |
| arm62 | V961 — fixture com `TRACKFW.YAML` (uppercase) no project dir; skip em filesystem case-sensitive. | **Sim** (arm salta em Linux CI — risco aceito, documentado) |
| arm63 | V963 — `trackfw.yaml` é um diretório; write em `settings.json` → `ErrNotRegularFile` → denied. | **Sim** |
| arm64 | V965 — `trackfw.yaml` é symlink para yaml real; write em `settings.json` → frozen → denied. | **Sim** |
| arm65 | V966 — sem project dir (sem `trackfw.yaml` em ancestral); write em `trackfw.yaml` → D1 → denied. | **Sim** |
| arm66 | V962 — fixture nested-root: projeto externo sem frozen paths próprios; write em `settings.json` do projeto interno → denied. | **Sim** |

**Resultado 1.5:** 33 de 33 arms afirmam plenamente.

---

## 2. Teste de Mutação

Todas as mutações foram aplicadas, testadas e revertidas. `git diff --stat` confirmado vazio após cada reversão. Repositório na baseline após esta seção.

| Mutação | Descrição da alteração | Pacotes testados | Testes que reprovaram | Sobreviveu? |
|---|---|---|---|---|
| **(a)** Remove `"MultiEdit": {}` de `writeScopeWriteTools` (`internal/guard/writescope.go`) | MultiEdit deixa de ser interceptado | `./internal/commands/` (narrowed: `-run 'TestGuardWriteScope_MultiEdit_FrozenPath_Deny'`); `./internal/opencodeplugin/` (`-run 'TestOpenCodePlugin'`) | `TestGuardWriteScope_MultiEdit_FrozenPath_Deny`. Nenhum arm JS reprova — confirmado empiricamente. | **Não** |
| **(b)** Remove `&& s.fork == null` do predicate V2 (`trackfw-guard.js:843`) | Forks passam a ser tratados como subagentes | `./internal/opencodeplugin/` | arm37 | **Não** |
| **(c)** `checkWriteScopeForPatch` processa apenas `allTargets[0]` (`trackfw-guard.js`) | Alvos adicionais de patch não verificados | `./internal/opencodeplugin/` | arm41, arm43, arm53, arm54, arm55 | **Não** |
| **(d)** Loop N5: `n < parts.length - 1` ao invés de `n < parts.length` (`trackfw-guard.js`) | Último componente não stripped; bypass com 2 componentes | `./internal/opencodeplugin/` | arm41, arm53, arm54. arm43 passa: 3 componentes, loop ainda roda. | **Não** |
| **(e)** Remove as 3 passagens D13 pós-merge de `migrateDedupGuardInNestedArray` (`internal/generators/agentfiles.go:468–485`) | Duplos de write-scope e credential não colapsados após migração E1/E2 | `./internal/generators/` | `TestInjectClaudeHooks_E1E2SeparateGroups_NoDuplicate`, `_Idempotent`, `InvertedOrder_NoDuplicate` | **Não** |
| **(f)** `agentID = null` no catch do V2 (`trackfw-guard.js:848`) | Fail-closed para de propagar `agent_id` | `./internal/opencodeplugin/` | arm38, arm52. arm39 passa: caminho livre. | **Não** |
| **(g)** `writeScopeWiringMatcher` → `"Write|Edit|MultiEdit|NotebookEdit|MultiEditXYZ"` sem alterar gerador (`internal/validator/validator_write_scope_wiring.go:37`) | Validador diverge do gerador | `./internal/validator/` (`-run 'TestValidate_Clean'`) | `TestValidate_Clean` | **Não** |

**Nota sobre mutação (a) e os arms JS:** todos os arms 34–66 usam ferramentas `write`/`edit` do OpenCode, que mapeiam para `"Write"`/`"Edit"` PascalCase — nenhum arm emite `"MultiEdit"` como `tool_name`. O TestMain invoca `guard.RunWriteScope` em processo (sem spawn), portanto mutations em `writescope.go` chegam ao runtime JS; mesmo assim, nenhum arm reprova porque nenhum usa `"MultiEdit"`. Medido com `go test -count=1 -run 'TestOpenCodePlugin' ./internal/opencodeplugin/` com mutação (a) ativa → `ok`.

**Nota sobre mutação (d) e arm43:** o alvo é `"+++ z/.claude/settings.json"` com 3 componentes de path relativo. Com o bound antigo `n < parts.length - 1 = 2`, o loop ainda roda em n=1 e gera `.claude/settings.json`, que é congelado. arm43 passa por design; a regressão real de 2 componentes é exposta por arm53 (`"+++ z/notes.txt"`).

---

## 3. Achados de Manutenção

### ALTO

Nenhum.

---

### MÉDIO

#### M1 — Três definições independentes da string do matcher, sem constante exportada compartilhada

**Localização:**
- `internal/generators/agentfiles.go:579` — `writeScopeMatcher = "Write|Edit|MultiEdit|NotebookEdit"` (não exportada)
- `internal/validator/validator_write_scope_wiring.go:37` — `writeScopeWiringMatcher = "Write|Edit|MultiEdit|NotebookEdit"` (não exportada)
- `internal/validator/validator_credential_guard.go:884` — literal hardcoded (nem constante)

**Comportamento observado:** mutações independentes em cada um dos três locais foram medidas com `TestValidate_Clean`:
- Mutação em `validator_write_scope_wiring.go:37` → `TestValidate_Clean` REPROVA (mutação g).
- Mutação em `validator_credential_guard.go:884` → `TestValidate_Clean` REPROVA (medido nesta revisão).
- O gerador (`agentfiles.go:579`) não foi mutado de forma isolada, mas `TestValidate_Clean` valida contra o `settings.json` real do repositório, gerado por aquela constante — logo a cobertura é transitiva.

**Risco residual:** nenhuma verificação em tempo de compilação. Uma alteração no matcher (ex.: adição de `NotebookEdit2`) exige tocar 3 locais em 2 pacotes. `TestValidate_Clean` captura divergências após o fato, mas somente se o `settings.json` do repositório for regenerado antes do teste.

**Correção proposta:** exportar `WriteScopeMatcherE1E2 = "Write|Edit|MultiEdit|NotebookEdit"` do pacote `guardforms` (já importado por ambos os pacotes) e substituir as três ocorrências por referência a essa constante.

---

#### M2 — Passagens D13 em `InjectClaudeHooks` com contrato de ordem frágil

**Localização:** `internal/generators/agentfiles.go:468–485`

**Comportamento observado:** o D13 pós-merge corre após `mergeClaudeHookArray` mas antes do retorno de `InjectClaudeHooks`. Isso é necessário porque `mergeClaudeHookArray` co-localiza os dois guards no primeiro envelope renomeado, criando o duplo que D13 precisa colapsar. Se a ordem entre as chamadas a `mergeClaudeHookArray` e as passagens D13 for invertida, o bug reaparece silenciosamente — sem erro de compilação e sem falha óbvia até que um usuário com a fixture legada faça upgrade.

**Correção proposta:** extrair a lógica de "post-merge dedup" para uma função nomeada (`deduplicateGuardEnvelopes`) com um comentário explícito afirmando que ela deve rodar depois de qualquer `mergeClaudeHookArray`. Isso torna a dependência de ordem visível para o mantenedor.

---

### BAIXO

#### B1 — Comentários stale em `guard_write_scope_test.go` (pré-E1 matcher)

**Localização:**
- Linha 109: `// Asserts: contract item 2 — tool_name outside Write|Edit|NotebookEdit → allow.`
- Linha 119: `// Asserts: contract item 2 — tool_name outside Write|Edit|NotebookEdit → allow.`
- Linha 824: `// Unlike TestGuardWriteScope_ReadTool_Allow (line ~118, ...)` — o teste está na linha 120.

**Risco:** um mantenedor que leia o comentário pode concluir que `MultiEdit` foi intencionalmente excluído do contrato (pre-E1). Os dois comentários de contrato (linhas 109 e 119) omitem `MultiEdit`.

**Correção proposta:** atualizar as duas linhas para `Write|Edit|MultiEdit|NotebookEdit` e corrigir "line ~118" para "line 120".

---

#### B2 — `TestGuardWriteScope_MultiEdit_FrozenPath_Deny` não discrimina o mecanismo de negação

**Localização:** `internal/commands/guard_write_scope_test.go:721`

**Comportamento observado:** o alvo é `trackfw.yaml`. A negação rc=2 no código corrigido ocorre via D1 (`hasTrackfwYAMLComponent`, Step 5d, `writescope.go:179`), produzindo stderr `"trackfw guard write-scope: denied: %q targets a trackfw.yaml component (D1)"`. A asserção do teste é apenas `rc == 2 && stderr != ""` — não discrimina D1 de `frozenHit`.

**Risco estreito:** um refator futuro que alterasse o D1 sem passar pelo `writeScopeWriteTools` check poderia fazer o teste passar com motivo errado.

**Correção proposta:** adicionar um segundo braço com alvo `.claude/settings.json` (linha 76 de `writeScopeSubagentFrozenRelPaths`, congelado via Step 10 `frozenHit`) e asserção `strings.Contains(stderr, "is a frozen path")` (stderr confirmado na linha 217 de `writescope.go`: `"trackfw guard write-scope: denied: %q is a frozen path (%s)"`). O braço `trackfw.yaml` pode ser mantido como cobertura de D1.

---

### INFO

#### I1 — `realpathOrParent` loop (linha 116, `trackfw-guard.js`) vs loop N5 (linha 667): mecanismos distintos

O loop em `realpathOrParent` (`for (var len = parts.length - 1; len >= 1; len--)`) percorre os prefixos do path de baixo para cima procurando o ancestral existente mais profundo para resolução de symlink. Começa em `parts.length - 1` porque o path completo já foi tentado e falhou antes do loop. O bound é correto.

O loop N5 em `checkWriteScopeForPatch` (`for (var n = 1; n < parts.length; n++)`) faz stripping dos `n` componentes iniciais do path do alvo para neutralizar `git apply -pN`. São dois mecanismos sem relação.

Nenhuma ação necessária.

#### I2 — Payload mínimo de `runWriteScope` vs payload completo de `runGuard`

`runWriteScope` envia `tool_input: { file_path: filePath }` (mínimo). `runGuard` espalha o `args` completo em `toolInput` e adiciona `file_path`. Para ferramentas de escrita, o credential guard recebe `filePath`/`path` além do `file_path` resolvido; o write-scope guard recebe apenas `file_path`. Isso é intencional por design. Nenhuma ação necessária.

---

## 4. Resumo Executivo

| Dimensão | Resultado |
|---|---|
| Itens reconciliados (testes 1.1–1.4 + arms 1.5) | 45 |
| Afirmam plenamente a conclusão declarada | 44 |
| Afirmação parcial (mecanismo impreciso, conclusão correta) | 1 (`MultiEdit_FrozenPath_Deny`) |
| Mutações testadas | 7 |
| Mutações que não sobreviveram | 7/7 |
| Achados de manutenção | 2 médios, 2 baixos, 2 info |

**Veredito: APROVADO COM RESSALVAS**

As sete mutações são capturadas. O único teste com reconciliação parcial (`MultiEdit_FrozenPath_Deny`) detecta a transição correta mas via D1 em vez de `frozenHit`; o contra-braço `FreePath_Allow` limita o risco. Os dois achados médios (constante triplicada M1, ordem de passagens D13 M2) são riscos de manutenção, não defeitos em produção. Nenhum dos achados bloqueia o merge da Wave 1.

**Itens para o implementador:**
- M1: exportar `WriteScopeMatcherE1E2` de `guardforms` e eliminar as três cópias.
- M2: extrair `deduplicateGuardEnvelopes` com comentário de dependência de ordem.
- B1: corrigir matcher nos dois comentários stale e o número de linha.
- B2: adicionar braço `.claude/settings.json` em `MultiEdit_FrozenPath_Deny` com asserção `"is a frozen path"`.
