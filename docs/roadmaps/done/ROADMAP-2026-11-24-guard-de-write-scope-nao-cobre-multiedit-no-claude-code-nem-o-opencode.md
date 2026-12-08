---
status: done
date: 2026-11-24
req: "docs/req/REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md"
squad: ""
---

# Roadmap: Guard de write-scope não cobre MultiEdit no Claude Code nem o OpenCode

> Created: 2026-11-24 | Status: done

## Context
<!-- Derived from REQ: REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md -->
REQ: docs/req/REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md

## Acceptance Criteria
<!-- Consolidated criteria for this roadmap. Detail per ML in the waves below. -->
- [x] `MultiEdit` entra em todo matcher de escrita do Claude Code que o trackfw gera ou valida (write-scope e guard de
      credencial), com braço (antes rc=0, depois rc=2) e contra-braço
- [x] o OpenCode recebe o write-scope pelo plugin existente (`write`, `edit`, `patch`/`apply_patch`), com braço e
      contra-braço para cada vetor aplicável do AC1 da Wave 0 da REQ-2026-11-23
- [x] `docs/cli-parity.md` e o ADR-2026-11-24 deixam de listar R-5 e R-6 como residuais

## Status Legend
⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked

## Wave 0 — Threat Model
> Dependencies: none. Blocks all implementation.

### ML-0A — Threat model (hades-tf)
**Status:** ✅ Done
**Files affected:** `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md` (novo)
**Fontes:**
- REQ-2026-11-24;
- ADR-2026-11-24 (R-5, R-6) e ADR-2026-10-23 (write-scope);
- issue #707: `MultiEdit` vivo na camada de permissão da 2.1.319, mas não oferecido ao modelo; o controle negativo
  `NotebookRead`;
- PR #528: o matcher `Bash` não cobria `PowerShell`.

**Actions:**
1. **Enumeração.** Listar todo sítio que gera ou valida um matcher de ferramenta de escrita do Claude Code: geradores,
   validadores, `guardforms`, o `tool_name` aceito pelo guard e os goldens.
   - Grep de partida: `Write|Edit` em `internal/`, que aparece também no guard de credencial (Pre/PostToolUse).
   - Para o OpenCode, mapear o plugin (`internal/opencodeplugin/`, `internal/generators/opencode_plugin.go`,
     `internal/validator/validator_opencode_plugin.go`): os nomes de ferramenta que ele intercepta hoje, o formato do
     payload de `write`/`edit`/`patch`/`apply_patch`, e como o guard de credencial extrai caminhos do patch.
   - Declarar a lista fechada ou nomear o que falta.
2. **Ameaças.** Quem esvazia a cobertura sem quebrar regra escrita. Por exemplo:
   - nome de ferramenta novo ou com outra grafia;
   - matcher regex contra lista exata;
   - um patch com vários arquivos, ou com caminho de rename/delete;
   - um plugin do OpenCode desativado ou sobrescrito;
   - o validador aceitar um matcher sem `MultiEdit`.
3. **Alvos de falsificação nas duas direções, por sítio:**
   - o que quebra se `MultiEdit` sumir;
   - o que quebra se o matcher ficar largo demais (bloqueia leitura);
   - no OpenCode, o que quebra se o guard não vir o caminho de um patch, e o que quebra se bloquear patch fora do
     escopo legítimo.
4. **Residual declarado.**

**Restrição de medição:**
- Medir o binário local em scratch, com `HOME`, `USERPROFILE`, `CODEX_HOME` e `XDG_CONFIG_HOME` isolados na mesma
  linha.
- O OpenCode está instalado (`/opt/homebrew/bin/opencode`). Pode ler o pacote e a fonte dele, e rodar comandos que
  não chamam modelo. Nenhuma sessão com modelo (o KG não quer custo de teste). Payloads vêm da fonte, do pacote ou da
  documentação pública, com a origem declarada.

**Acceptance criteria:**
- [x] as quatro seções respondidas com evidência medida ou citada, não com afirmação de uma linha
- [x] nenhuma linha de implementação escrita

### ML-0B — Semântica do hook async e `parentID` de fork no OpenCode (hades-tf)
**Status:** ✅ Done
**Motivo:** a auditoria do ML-0A deixou a Q2 sem dado em dois pontos.
- O ML-0A confirmou que o callback `execute.before` do V2 *aceita* `Promise`. Não confirmou que uma promise
  **rejeitada** bloqueia a ferramenta. Hoje `checkTools` nega lançando exceção num callback síncrono. Tornar o hook
  async move todos os guards, inclusive o de credencial, para esse caminho. Se a rejeição só for registrada em log,
  o guard de credencial passa a falhar aberto.
- Sessão criada por fork recebe `parentID`? (marcado [NM] no ML-0A)
- O export V1 (`server`) não tem predicado de subagente equivalente; falta mapear o que o V1 oferece.

**Files affected:** `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md` (seção nova "ML-0B")
**Acceptance criteria:**
- [x] resposta com citação de fonte (arquivo@tag:linha) para: rejeição de promise no `execute.before` do V2 bloqueia
      ou não a ferramenta; fork define ou não `parentID`; o que o hook V1 expõe para distinguir subagente
- [x] nenhuma sessão de modelo aberta; nenhuma linha de implementação escrita
**Auditoria:** as respostas do V2 e do fork têm citação e foram aceitas. Já a leitura do V1 como "hipotético" foi
recusada: o OpenCode 1.x segue publicado e o plugin o suporta. A decisão está na E5 do ADR, e o ML-1B a confirma.

**Wave gates:**
```bash
test -f docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
grep -q "Residual" docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
grep -q "## ML-0B" docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
```

## Wave 1 — Implementation
> Dependencies: Wave 0 auditada (ML-0A e ML-0B). ML-1A e ML-1B tocam arquivos disjuntos e rodam em paralelo.
> O ML-1C, do arquiteto, roda depois deles, porque depende do binário com os dois MLs.

### ML-1A — Claude Code: `MultiEdit` e `NotebookEdit` nos matchers de escrita (apolo-tf)
**Status:** ✅ Done
**Decisão:** ADR-2026-11-24, Emenda 1, itens E1, E2 e E4.
**Files affected:**
- `internal/guard/writescope.go`: o mapa `writeScopeWriteTools` recebe `"MultiEdit"`. Atualizar o comentário da
  linha 44. Em `extractToolInputPath`, `MultiEdit` usa `file_path`.
- `internal/generators/agentfiles.go`:
  - `writeScopeMatcher` (linha 536) passa a `"Write|Edit|MultiEdit|NotebookEdit"`;
  - o matcher do guard de credencial em Pre (427) e Post (439) passa ao mesmo valor;
  - os loops de dedup e legado (353, 368, 410) passam a reconhecer o matcher antigo e o novo;
  - migração de matcher no padrão de `migrateGuardHookMatcher` (#528): credencial `Write|Edit` → novo, e write-scope
    `Write|Edit|NotebookEdit` → novo, em Pre e Post.
- `internal/validator/validator_write_scope_wiring.go`:
  - `writeScopeWiringMatcher` passa ao novo valor;
  - com o matcher antigo e o comando canônico, a mensagem do `write_scope_not_wired` diz que o matcher está
    desatualizado e manda rodar `trackfw update`, sem dizer "ausente". Severidade inalterada.
- `internal/validator/validator_credential_guard.go`: o evento obrigatório `Write|Edit` (linha 883) passa ao novo
  valor.
- Só comentários: `internal/guardforms/guard_generations.go` (84, 88) e `internal/commands/guard.go` (202).
- Testes que afirmam o valor antigo:
  - `internal/commands/guard_write_scope_test.go`;
  - `internal/generators/agentfiles_test.go`;
  - `internal/generators/guard_d18_migration_test.go`;
  - `internal/generators/nested_guard_migrate_dedup_test.go`;
  - `internal/validator/validator_credential_guard_presence_warning_test.go`;
  - `internal/validator/validator_guard_d18_legacy_test.go`;
  - `internal/validator/validator_guard_hook_concordance_external_test.go`;
  - `internal/validator/validator_test.go`;
  - mais os testes novos, entre eles `internal/guard/credential_multiedit_test.go` (corretivo da auditoria).
- `scripts/check-gates-falsify.sh`: o fixture `s47_write_claude_guard_hook` (linha 1391) passa ao novo matcher.

**Proibido:**
- `internal/pathguard/testdata/corpus-pre-fix/`, que é um fixture congelado;
- `.claude/settings.json` deste repositório, que é do ML-1C;
- `docs/`;
- `internal/opencodeplugin/` e `internal/generators/opencode_plugin*.go`, que são do ML-1B.

**Acceptance criteria:**
- [x] Write-scope, braço: `tool_name=MultiEdit` com `agent_id` e `file_path` congelado dá rc=2 (hoje dá rc=0).
  - Contra-braço 1: `MultiEdit` com `agent_id` e caminho livre dá rc=0.
  - Contra-braço 2: `NotebookRead` e `Read` com `agent_id` e caminho congelado dão rc=0.
- [x] Guard de credencial: para cada caso existente de `Write` que o guard nega, o equivalente `MultiEdit` dá o mesmo
      rc, e o equivalente `NotebookEdit` também.
  - Schema `MultiEdit`: `file_path` + `edits[{old_string,new_string,replace_all}]`, com o sinal em
    `edits[0].new_string`.
  - Schema `NotebookEdit`: `notebook_path` + `new_source`.
  - O teste declara o campo que carregou o sinal.
- [x] Gerador:
  - um projeto novo recebe só o matcher novo (credencial em Pre e Post, write-scope em Pre);
  - um `settings.json` com os matchers antigos sai do `update` com exatamente uma entrada por guard e evento, e zero
    com matcher antigo.
- [x] Validador:
  - matcher novo dá 0 findings de write-scope e de presença de credencial;
  - matcher antigo do write-scope dá `write_scope_not_wired` com o texto de desatualizado (E4).
- [x] Todo teste novo declara no relatório, em uma frase, a conclusão que afirma.
- [x] `make parity-rest` rc=0, porque o script mudou.

### ML-1B — OpenCode: write-scope pelo plugin (apolo-tf)
**Status:** ✅ Done
**Decisão:** ADR-2026-11-24, Emenda 1, itens E3 e E5.
**Files affected:**
- `internal/opencodeplugin/trackfw-guard.js`;
- testes em `internal/opencodeplugin/opencodeplugin_test.go`, `internal/opencodeplugin/opencodeplugin_jsruntime_test.go`
  e `internal/guard/opencode_test.go`;
- `internal/generators/opencode_plugin_test.go` e `internal/validator/validator_opencode_plugin_test.go`, só se
  afirmarem o conteúdo antigo do plugin. Liste no relatório cada um que tocar.

**Actions:**
1. Em `checkTools`, o ramo `FILE_WRITE_TOOLS` chama `runGuard("write-scope", ...)` depois do `credential`.
   - `write` vira `tool_name: "Write"` e `edit` vira `tool_name: "Edit"`.
   - O `file_path` absoluto sai de `filePath`/`path`, pela normalização que `runGuard` já faz.
2. `patch` e `apply_patch` fazem uma chamada `write-scope` com `tool_name: "Write"` para cada alvo de
   `extractPatchTargets`: `Add`, `Update`, `Delete`, `Move to`, `+++`/`---`, `diff --git`, `rename from/to` e
   `copy from/to`.
   - Para alvos de cabeçalho unificado ou git, verifique também cada sufixo com 1 a k componentes iniciais removidos,
     re-enraizado em `projectDir` (N5).
   - O primeiro deny lança a exceção.
   - A varredura de menções no texto livre **não** entra no write-scope.
3. O hook V2 (`setup`) passa a async. O predicado de subagente é:
   `s = await ctx.session.get(event.sessionID); sub = s == null || (s.parentID != null && s.fork == null)`.
   - Se a consulta lançar exceção, `sub = true` (fail-closed).
   - Com `sub` verdadeiro, o payload leva `agent_id: event.sessionID` e `agent_type: event.agent`.
   - Confirme a forma exata de `ctx.session.get` na fonte `anomalyco/opencode@v2.3.2`
     (`packages/plugin/src/promise/plugin.ts`) e cite no relatório.
4. Hook V1 (`server`): confirme na fonte `v1.19.5` (`packages/plugin/src/index.ts`) se `PluginInput` expõe
   `client.session.get` e com qual assinatura.
   - Se expõe: o predicado é `parentID != null`, com o mesmo fail-closed (residual Rd-8: fork vira subagente).
   - Se não expõe: o V1 segue sem `agent_id` (Rd-8b), e o relatório diz isso.
5. A ordem é `selfProtect`, depois `credential`, depois `write-scope`. Nenhum comportamento existente do guard de
   credencial muda.

**Proibido:**
- os arquivos do ML-1A: `internal/guard/writescope.go`, `internal/generators/agentfiles.go` e `internal/validator/*`
  fora de `validator_opencode_plugin*`;
- `scripts/`, `docs/`, `.claude/` e `~/.config/opencode`;
- sessão de modelo do OpenCode.

**Acceptance criteria:**
- [x] Runtime JS (`opencodeplugin_jsruntime_test.go`), por ferramenta, com braço e contra-braço:
  - subagente (`parentID`, sem `fork`) em `.claude/settings.json`: `write` e `edit` são negados;
  - sessão principal (sem `parentID`): permitido;
  - fork de sessão principal (`parentID` com `fork`, só V2): permitido;
  - subagente em caminho livre: permitido;
  - consulta de sessão que lança exceção: nega em caminho congelado e permite em caminho livre.
- [x] Patch de subagente:
  - com dois alvos e o congelado na 2ª posição: negado;
  - `Delete File`, `Move to` ou `rename from` em caminho congelado: negado;
  - `+++ z/.claude/settings.json`: negado;
  - patch só com caminhos livres: permitido.
- [x] Os vetores V957–V966 do AC1 da REQ-2026-11-23 que se aplicam são exercitados pelo plugin em contexto de
      subagente, com o mesmo rc medido no ML-0A §3 para o payload do Claude Code.
- [x] Os testes existentes do guard de credencial e do `selfProtect` continuam verdes, sem editar nenhuma asserção.
- [x] Todo teste novo declara no relatório, em uma frase, a conclusão que afirma.
**Auditoria:**
- **Primeira entrega reprovada** por três defeitos, todos corrigidos e com teste no corretivo:
  - o sufixo N5 parava antes do último componente;
  - faltavam os casos de `Move to` e `rename from`, e também os vetores V957–V966;
  - `write`/`edit` de subagente sem caminho falhava aberto.
- **Mutação do laço N5:** voltar o laço à forma antiga reprova os arms 41, 53 e 54.
- **Vetores pelo plugin:** V957, V958, V960, V961, V962, V963, V965 e V966 deram rc=2, como no payload do Claude Code.
  Ficaram fora, com o motivo:
  - V959 [C], porque não é cenário de plugin;
  - V964 (FIFO), porque exige arquivo `!windows` e entrada em `.github/windows-skips.json`. A cobertura do Go está em
    `TestD3_FIFONamedTrackfwYAML_DenyWithoutHanging`.
- **Residual Rd-8 (V1):** fork é tratado como subagente. Fica documentado pelo arm51.
- **Quebra de escopo:** o executor editou `.github/windows-skips.json` e depois reverteu. A árvore auditada só mexe em
  `internal/opencodeplugin/`.

### ML-1A2 — Write-scope duplicado na primeira migração (apolo-tf)
**Status:** ✅ Done
**Motivo:** a auditoria do ML-1C rodou `trackfw update` numa cópia do `.claude/settings.json` deste repositório. Na
primeira passada, o PreToolUse saiu com dois grupos `Write|Edit|MultiEdit|NotebookEdit` e o write-scope em ambos.
- A segunda passada colapsa a duplicata.
- O teste do ML-1A só checava presença, não contagem.
- Viola o critério "exatamente uma entrada por guard e evento" (Cenário D).

**Files affected:** `internal/generators/agentfiles.go`; `internal/generators/agentfiles_test.go`
**Acceptance criteria:**
- [x] depois de um `update` sobre a forma pré-fix deste repositório: credential Pre = 1, credential Post = 1,
      write-scope Pre = 1, e nenhum matcher antigo
- [x] a segunda passada produz o mesmo JSON da primeira; a ordem invertida dos grupos dá o mesmo resultado; hook de
      usuário no mesmo envelope é preservado
- [x] o teste de contagem reprova no código do commit do ML-1A
**Auditoria:**
- **Causa:** `mergeClaudeHookArray` só olha o primeiro envelope com o matcher. O dedup D13 roda antes do merge.
- **Correção:** um dedup D13 depois do último merge.
- **Reprodução pelo arquiteto, com o binário novo:** um grupo PreToolUse `[credential, write-scope]` e um PostToolUse
  `[credential]`. A segunda passada sai byte-idêntica, e o validate não traz aviso de write-scope nem de credencial.
  Os testes de contagem reprovavam no commit do ML-1A.

### ML-1C — Artefatos do próprio repositório e contrato (zeus)
**Status:** ✅ Done
**Dependencies:** ML-1A e ML-1B auditados.
**Files affected:**
- `.claude/settings.json` deste repositório: matchers novos, iguais à saída do gerador;
- `docs/cli-parity.md`: matcher do write-scope e do guard de credencial, cobertura do OpenCode; R-5 e R-6 deixam de
  ser residuais;
- ADR-2026-11-24, seção Consequences: os itens `MultiEdit` e OpenCode passam a apontar para a Emenda 1.

**Acceptance criteria:**
- [x] `./bin/trackfw validate` neste repositório sai sem `write_scope_not_wired` e sem aviso de presença do guard de
      credencial
- [x] `docs/cli-parity.md` não lista R-5 nem R-6 como residual aberto
**Evidência:**
- **`.claude/settings.json`:** é a saída byte a byte de `trackfw update`, gerada numa cópia isolada. Duas passadas
  saíram idênticas.
- **`validate --json`:** nenhum item de `write_scope`, `credential_guard` ou `guard_wiring`.
- **`cli-parity.md`:** recebeu o matcher novo, a migração, a mensagem E4 e a seção "Write-scope no OpenCode".
- **ADR:** os itens OpenCode e `MultiEdit` da seção Consequences foram riscados e apontam para a Emenda 1.

**Wave gates:**
```bash
go build ./...
go vet ./...
go test ./internal/guard/ ./internal/generators/ ./internal/validator/ ./internal/opencodeplugin/ ./internal/commands/ ./internal/guardforms/
go test ./internal/integrations/ ./internal/winskips/ ./internal/pathguard/
```

## Wave 2 — Revisão independente
> Dependencies: Wave 1 completa. ML-2A e ML-2B escrevem arquivos distintos e rodam em paralelo.

### ML-2A — Red team (hades-tf)
**Status:** ✅ Done
**Files affected:** `docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md` (novo)
**Acceptance criteria:**
- [x] tentativas de contorno medidas no binário da branch, com rc por tentativa:
  - grafia de ferramenta;
  - payload `MultiEdit` sem `file_path`;
  - matcher duplicado depois do `update`;
  - patch com alvo ofuscado (aspas git, octal, `./`, `..`, caixa);
  - sessão sem `parentID` escrevendo fora;
  - fork no V2.
- [x] todo achado tem severidade e correção proposta, ou é residual declarado com o motivo

**Auditoria:** veredito REPROVA por F2. Foram 56 vetores medidos, sem bypass de segurança.
- **F2:** dois grupos `Bash` separados deixam o guard de credencial duplicado na 1ª passada do `update`. A causa é a
  mesma do ML-1A2: `mergeClaudeHookArray` para no primeiro envelope, e o dedup pós-merge só cobre
  `writeScopeMatcher`. Confirmei no código (`agentfiles.go`, bloco pós-merge). O ML-2C corrige.
- **F1 (grafias `multiedit`, `MULTIEDIT`...):** residual declarado, Rd-F1. O matcher do Claude Code é lista exata
  por nome de ferramenta, então uma grafia que nenhum cliente emite nem dispara o hook. O lookup exato segue o mesmo
  contrato de `Write`, `Edit` e `NotebookEdit`.
- **F4:** o deny de N5 na sessão principal para caminho congelado em todas as sessões é correto sob `-p1`. Lacuna de
  redação na E3 do ADR, fechada por nota na E3.
- **F3:** a mutação do Hefesto foi revertida, sem efeito.
- **Desvio:** o desvio 6 do relatório atribui a "algum agente" um `trackfw update` rodado na raiz do repo. Pelo
  transcript, foi o próprio Hades, às 18:45:53Z. O `cd` para o scratchpad não persiste entre chamadas, e a 2ª
  passada do cenário F2 rodou com cwd na raiz.
  - Efeitos: `AGENTS.md`, `CLAUDE.md` e `GEMINI.md` ganharam o bloco de bootstrap da main (56aec825), fora do escopo;
    `settings.json` e `scripts/` foram reescritos idênticos; `HOME` estava isolado.
  - Os três arquivos não entram em commit desta REQ.
  - A contagem "passe 2 = 6" do F2 não vale como medição. O ML-2C mede a convergência na 1ª passada.

### ML-2B — Revisão de qualidade (hefesto-tf)
**Status:** ✅ Done
**Files affected:** `docs/qualidade/2026-11-27-revisao-write-scope-multiedit-opencode.md` (novo)
**Acceptance criteria:**
- [x] cada teste novo do ML-1A e do ML-1B confrontado com a frase de reconciliação do relatório
- [x] mutação manual dos pontos de decisão; cada uma reprova ao menos um teste:
  - tirar `MultiEdit` do mapa;
  - tirar `&& fork == null`;
  - parar no primeiro alvo do patch.

**Auditoria:** aprovado com ressalvas. 44 de 45 testes reconciliam, e as 7 de 7 mutações foram mortas. Os achados M1,
M2, B1 e B2 entram no ML-2C, porque defeito conhecido se corrige agora.

### ML-2C — Corretivo: dedup pós-merge para todo par (matcher, guard) e achados de qualidade (apolo-tf)
**Status:** ✅ Done
**Origem:** F2 do ML-2A; M1, M2, B1 e B2 do ML-2B.
**Files affected:**
- `internal/guardforms/guard_generations.go`: constante exportada `WriteScopeMatcher = "Write|Edit|MultiEdit|NotebookEdit"`;
- `internal/generators/agentfiles.go`;
- `internal/validator/validator_write_scope_wiring.go` e `internal/validator/validator_credential_guard.go`;
- `internal/generators/agentfiles_test.go`;
- `internal/commands/guard_write_scope_test.go`.

**Actions:**
1. **M1:** `writeScopeMatcher` (gerador), `writeScopeWiringMatcher` (validador) e o literal de
   `validator_credential_guard.go` passam a referenciar `guardforms.WriteScopeMatcher`. Nenhum literal
   `"Write|Edit|MultiEdit|NotebookEdit"` sobra em código Go fora de `guardforms` e de `_test.go`.
2. **F2 + M2:** extrair `deduplicateGuardEnvelopes(hooks)`, que roda **depois do último** `mergeClaudeHookArray` e
   aplica `migrateDedupGuardInNestedArray` a cada par emitido pelo gerador:
   - PreToolUse: `claudeShellMatcher` com credential e git-branch; `"Read"` com credential; `writeScopeMatcher` com
     credential e write-scope;
   - PostToolUse: `claudeShellMatcher`, `"Read"` e `writeScopeMatcher` com credential.
   - O bloco ML-1A2 atual é substituído pela chamada.
   - Comentário na função: precisa rodar depois de qualquer `mergeClaudeHookArray`, porque o merge só anexa no
     primeiro envelope com o matcher.
3. **B1:** em `guard_write_scope_test.go`, os comentários das linhas ~109 e ~119 passam a citar
   `Write|Edit|MultiEdit|NotebookEdit`, e a referência "line ~118" (~824) é corrigida.
4. **B2:** acrescentar ao teste `MultiEdit` de caminho congelado um braço com alvo `.claude/settings.json` que
   afirme `strings.Contains(stderr, "is a frozen path")`. O braço `trackfw.yaml` fica como cobertura da D1.

**Proibido:** `internal/opencodeplugin/`, `scripts/`, `docs/`, `.claude/`, `AGENTS.md`, `CLAUDE.md` e `GEMINI.md`.
Também `trackfw update`/`init` fora de `t.TempDir()`.

**Acceptance criteria:**
- [x] teste novo com dois grupos `Bash` separados (credential num, git-branch no outro), nas duas ordens, e com dois
      grupos `Bash|PowerShell` separados: depois de **uma** chamada de `InjectClaudeHooks` há exatamente 1 credential e
      1 git-branch no PreToolUse shell e 1 credential no PostToolUse shell; uma 2ª chamada deixa o arquivo idêntico
      byte a byte
- [x] contra-braço: com o dedup pós-merge desligado, o teste novo reprova (medido e relatado; mutação revertida)
- [x] o mesmo cenário para dois grupos `Read` separados
- [x] os testes ML-1A2 existentes passam sem editar asserção
- [x] braço B2 afirma `"is a frozen path"`
- [x] `grep -rn '"Write|Edit|MultiEdit|NotebookEdit"' internal --include=*.go | grep -v _test.go` só mostra
      `internal/guardforms/`
- [x] todo teste novo declara no relatório, em uma frase, a conclusão que afirma

**Auditoria:**
- Diff lido nos 6 arquivos. `deduplicateGuardEnvelopes` cobre os 8 pares e roda depois do último merge.
- `go build`/`go vet` rc=0.
- Os 5 testes novos e o braço B2 passam pelo nome exato:
  - `TestInjectClaudeHooks_SeparateBashGroups_NoDuplicate`;
  - `_SeparateBashGroupsInverted_NoDuplicate`;
  - `_SeparateBashGroups_Idempotent` (`bytes.Equal` na 2ª chamada);
  - `_SeparateClaudeShellGroups_NoDuplicate`;
  - `_SeparateReadGroups_NoDuplicate`;
  - `TestGuardWriteScope_MultiEdit_FrozenPath_Deny`, que afirma `"is a frozen path"`.
- Contra-braço relatado pelo executor: sem a chamada, os 3 `SeparateBash*` e os testes ML-1A2 reprovam.

**Wave gates:**
```bash
test -f docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md
test -f docs/qualidade/2026-11-27-revisao-write-scope-multiedit-opencode.md
go build ./...
go vet ./...
go test ./internal/guard/ ./internal/generators/ ./internal/validator/ ./internal/commands/ ./internal/guardforms/
go test ./internal/integrations/ ./internal/winskips/ ./internal/pathguard/
```

## Wave 3 — Gate final
> Dependencies: Wave 2 completa, achados corrigidos ou declarados.

### ML-3A — `make quality` e CI (zeus)
**Status:** ✅ Done
**Files affected:**
- `vault/notes/generators-merge-de-hook-so-anexa-no-primeiro-envelope-2026-12-07.md` (novo) e `vault/notes/index.md`;
- `docs/agents-working-context/20261207T230000Z-zeus-fim-write-scope-multiedit-opencode.md` (novo).
**Acceptance criteria:**
- [x] `make quality` rc=0 com a máquina ociosa, lendo o log inteiro (3304 linhas; falsify 365 OK / 0 FAIL)
- [x] CI verde no PR, inclusive `windows-full-suites`. PR #713: 24/24 em `589d08bc`. A 1ª rodada reprovou no arm43, corrigido no ML-3B

### ML-3B — Corretivo: asserção do arm43 no Windows (apolo-tf)
**Status:** ✅ Done
**Origem:** PR #713, run 47936688933, `windows-full-suites`, que acusou falha nova `TestOpenCodePlugin_JSRuntime`.
- O braço `arm43_wscope_patch_n5_stripped` procura `.claude\settings.json` no **texto cru** da linha JSON capturada.
- No JSON a barra invertida vem escapada (`\\`), então a busca falha.
- O produto está certo: deny, rc≠0, 2 linhas capturadas. O defeito é da asserção.

**Files affected:** `internal/opencodeplugin/opencodeplugin_jsruntime_test.go`

**Actions:**
1. Fazer o parse JSON da linha capturada e comparar `filepath.ToSlash(tool_input.file_path)` por sufixo
   `/.claude/settings.json`.
2. Varrer os demais braços (34–66) que comparam caminho no texto cru da captura e aplicar a mesma correção.
3. Não mudar o produto.

**Acceptance criteria:**
- [x] nenhum braço compara caminho com `filepath.Separator` no texto JSON cru (só o arm43 fazia isso; o arm53 e o arm55 já decodificavam o JSON)
- [x] `go test ./internal/opencodeplugin/` verde no macOS. Prova de que a asserção morde: com o sufixo `/.claude/OUTRO.json`, o arm43 reprova
- [x] `windows-full-suites` verde no PR (`589d08bc`)

**Wave gates:**
```bash
go build ./...
./bin/trackfw validate
go test ./internal/opencodeplugin/
```
