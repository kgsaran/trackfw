# Revisão de Qualidade — serve: caminho e origem

> ML-2B · REQ-2026-11-23 · 2026-12-08 · hefesto-tf  
> Branch: `fix/trackfw-serve-expoe-caminho-absoluto-de-adr-global`  
> HEAD: a2f5881d (revisado), commits ML-1A e ML-1B

## Veredito

**Aprovar com achados.** Nenhuma mutação obrigatória sobreviveu. Dois surviventes extras (F5, F6) são discriminadores faltantes: `localhost.evil.example` e compressão de `edges[].from` para o nó ADR global. Achado F9 é novo ML na mesma REQ (Windows, homedir divergence, MÉDIO). F1–F8 são MÉDIO por reconciliação incorreta, subdiscriminação ou manutenção. F10–F12 são BAIXO.

---

## Checklist de pré-trabalho

| Item | Resultado |
|---|---|
| `go test -count=1 ./internal/serve/` baseline | `ok` rc=0 |
| `trackfw validate > /tmp/val.txt 2>&1; echo rc=$?` | rc=0 — 180 warnings, nenhuma violação nesta branch |
| `config.Load` absolutiza dirs relativos? | Não. `grep 'filepath.Abs\|Getwd' internal/config/config.go` retorna vazio. `req_dir`, `roadmap_dir` e `adr_dirs` relativos são mantidos literais; apenas `~` é expandido via `ExpandPath`. Nós locais (REQ, roadmap, ADR local) têm id relativo — não entram em `chainFileID` como caminho com prefixo de HOME. |
| `git diff --stat -- internal/` ao final | vazio — `internal/` limpo |

---

## Tabela de Reconciliação (Regra Dura)

| Teste | Frase declarada | Veredito |
|---|---|---|
| `TestHostGuard_ForbiddenHostBlocksAllPaths` | D4 bloqueia Host não-IP/não-localhost/não-bind em todos os caminhos | CONFIRMADA — mutação M1 (remove guard) mata todos os 7 sub-testes |
| `TestHostGuard_AllowedHostsReach200OnBoard` | hosts legítimos passam | CONFIRMADA — não morta por nenhuma mutação |
| `TestHostGuard_NoPrefixMatch` | sem casamento por prefixo | PARCIAL — confirma o caso do bindHost; não confirma o caso do `localhost`. Ver F5 |
| `TestHostGuard_NoCORSHeaderOnAPIEndpoints` | D3 — nenhuma resposta de /api/* tem Access-Control-Allow-Origin | CONFIRMADA |
| `TestHostGuard_BiteArm_MuxAloneDoesNotBlockEvilHost` | proteção está no guard, não no mux | CONFIRMADA como teste de integridade estrutural |
| `TestChainFileID_Table` | chainFileID garante que nenhum caminho absoluto sob o home seja emitido | CONFIRMADA — 13 casos cobrem as propriedades fundamentais |
| `TestChainHandler_GlobalADR_HomeNotInJSON` | nodes[].id e edges[].from/to nunca expõem o home | PARCIAL — `edges[].from` para o nó ADR global nunca gera cobertura (ADR global sem campos de vínculo → nenhuma aresta parte dele). Ver F6 |
| `TestChainHandler_GlobalADR_TildeNodeAndEdgePresent/link_form=absolute` | aresta casa após compressão com vínculo absoluto | CONFIRMADA — M3 mata o sub-teste |
| `TestChainHandler_GlobalADR_TildeNodeAndEdgePresent/link_form=tilde` | aresta casa com vínculo já em ~/ | CONFIRMADA |
| `TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress` | sem homes, chainFileID retorna caminho absoluto inalterado | DECORATIVO — ver F1 |
| `TestFileHandler_GlobalADR_TildePathServed` | D2 enumera e serve quando id casa | CONFIRMADA — M6 (productionHomes retorna nil) mata o teste; a mutação M5 fiel (fallback não-enumerado) NÃO mata |
| `TestFileHandler_GlobalADR_NonADRFilename404` | apenas ADR-*.md são servidos; outros ficam em 404 | CONFIRMADA — M5 fiel (fallback direto) mata o teste: `notes.txt` é servido com 200 |
| `TestFileHandler_GlobalADR_TildeTraversal404` | enumeração por requisição rejeita traversal inerentemente | SUBDISCRIMINADA — ver F4 |
| `TestFileHandler_GlobalADR_SymlinkOutsideADRDir404` | contenção EvalSymlinks bloqueia symlink cujo destino físico está fora do adrDir | CONFIRMADA — M4 (remove EvalSymlinks) mata o teste |

---

## Tabela de Mutações

| # | Ponto de decisão alterado | Arquivo | Testes mortos | Sobreviveu? |
|---|---|---|---|---|
| M1 | remove `hostGuard` de `newHandler` | `serve.go:194` | `ForbiddenHostBlocksAllPaths` (7 sub-testes), `NoPrefixMatch` | NÃO |
| M2 | `EqualFold(host, bindHost)` → `HasPrefix(ToLower, ToLower(bindHost))` | `serve.go:128` | `NoPrefixMatch` | NÃO |
| M2b | `EqualFold(host, "localhost")` → `HasPrefix(ToLower, "localhost")` | `serve.go:127` | — | **SOBREVIVEU** (ver F5) |
| M3 | remove `val = chainFileID(val, homes)` antes de `edges[].to` | `api_chain.go:201` | `HomeNotInJSON`, `TildeNodeAndEdgePresent/link_form=absolute` | NÃO |
| M4 | remove bloco `EvalSymlinks` em `serveGlobalADR` | `api_file.go:182` | `SymlinkOutsideADRDir404` | NÃO |
| M5¹ | adicionar fallback não-enumerado em `serveGlobalADR` (após o loop, loop intacto) | `api_file.go:210` | `NonADRFilename404` | NÃO |
| M6 | `productionHomes()` retorna nil imediatamente | `fileid.go:68` | `HomeNotInJSON`, `TildeNodeAndEdgePresent` (ambos), `TildePathServed` | NÃO (mas `BiteArm_NilHomes` PASSA — ver F1) |
| M7 | `From: rawID` não comprimido em todos os edges | `api_chain.go:190,205` | — | **SOBREVIVEU** (ver F6) |

¹ M5 fiel: mantém o loop de enumeração completo com o bloco EvalSymlinks; adiciona fallback *após* o loop que serve por join direto. `TildePathServed` e `SymlinkOutsideADRDir404` passam (legítimo e symlink-intra-loop funcionam); `NonADRFilename404` falha (notes.txt serve via fallback).

---

## Achados

### F1 — MÉDIO: `TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress` é decorativo

**Localização:** `internal/serve/api_chain_test.go:589-601`

**Evidência — M6:** com `productionHomes()` retornando nil, `HomeNotInJSON`, `TildeNodeAndEdgePresent/link_form=absolute`, `TildeNodeAndEdgePresent/link_form=tilde` e `TildePathServed` reprovam. `BiteArm_NilHomesDoNotCompress` PASSA. Isso prova que o teste não detecta a regressão mais crítica de D1: `productionHomes()` retornando nil e o handler vazando.

O teste chama `chainFileID(absPath, nil)` diretamente e é subconjunto de dois casos de `TestChainFileID_Table` ("nil homes" e "prefix match"). O comentário refere um "helper scanChainDir" — `scanChainDir` existe em `api_chain.go:90`, mas o teste não o usa.

**Correção proposta:** ou deletar o teste (duplicata da tabela) ou substituir por um que chame `scanChainDir(cfg, globalADRDir, "adr", nil)` e verifique que `node.ID` contém o home — provando que a ausência de homes no handler vaza.

---

### F2 — MÉDIO: `TestChainHandler_EdgeStillResolvesWithPortableReference` falha quando TMPDIR está sob HOME

**Localização:** `internal/serve/api_chain_test.go:88-135`

**Evidência — teste hermético:**
```
HOME=$SCRATCH/h TMPDIR=$SCRATCH/h/tmp go test -count=1 -v \
  -run TestChainHandler_EdgeStillResolvesWithPortableReference ./internal/serve/
# → FAIL: api_chain_test.go:133:
#   edges: [{From:~/tmp/TestChain... To:~/tmp/TestChain...}]
```

O teste compara `e.To == cleanRef` (caminho absoluto). Após D1, se `t.TempDir()` está sob `HOME`, `edge.To` fica `~/tmp/...` e a comparação falha. Em macOS com TMPDIR padrão (`/var/folders/...`) o teste passa. Em Windows com TEMP sob USERPROFILE pode falhar.

**Correção proposta:** usar `setFakeHome(t, t.TempDir())` apontando para um dir completamente fora da base do projeto, ou comparar com a forma comprimida.

---

### F3 — MÉDIO: `edges[].from` para o nó ADR global não é coberto por nenhum teste (estático + M7)

**Localização:** `internal/serve/api_chain_test.go:473-490` (estático); `api_chain.go:190,205` (M7)

**Evidência — M7:** mutação `From: rawID` (caminho absoluto para todos os edges) SOBREVIVEU todos os 5 testes de GlobalADR com rc=0. Estático: o ADR global na fixture do `HomeNotInJSON` não tem campos de vínculo → nenhuma aresta parte dele → `edge.From` para esse nó nunca entra no loop de verificação.

**Consequência:** uma regressão que deixasse de comprimir `From` para nós ADR globais não seria detectada.

**Correção proposta:** acrescentar ao ADR global da fixture um campo de vínculo (p.ex., `adr: /algum/caminho.md`), gerando uma aresta com `From = globalADRNodeID`, e verificar que `e.From` não contém o home.

---

### F4 — MÉDIO: `TestFileHandler_GlobalADR_TildeTraversal404` não discrimina implementação vulnerável

**Localização:** `internal/serve/api_file_test.go:315-337`

**Análise:** a request é `~/../etc/passwd`. A enumeração por `WalkADRFilePaths(globalADRDir)` não produz nenhum id igual a `~/../etc/passwd`, então o loop retorna sem match. O fallback do M5 fiel não entra (o prefix `~/canary-adrs/` não é prefixo de `~/../etc/passwd`). O teste passa pelo mecanismo correto — mas a sentença "enumeração por requisição rejeita traversal inerentemente" não é discriminada: um mutante que descarta a enumeração também retornaria 404 para `~/../etc/passwd` porque o join produz um caminho inexistente no tempdir.

O caso de traversal intra-subdir (`~/canary-adrs/../ADR-secret.md`) é o único que discrimina: com um canário em `homeDir/ADR-secret.md` e GET `~/canary-adrs/../ADR-secret.md`, a mutação M5 fiel serviria o canário (prefix match em `~/canary-adrs/`, join → `canary-adrs/../ADR-secret.md` = `homeDir/ADR-secret.md`). O teste atual não cobre esse caso.

**Correção proposta (não medida):** criar `homeDir/ADR-secret.md` com conteúdo canário, fazer GET `~/canary-adrs/../ADR-secret.md`, e verificar 404 sem o canário no corpo.

---

### F5 — MÉDIO (survivente M2b): `localhost.evil.example` não é bloqueado por nenhum teste

**Localização:** `internal/serve/serve.go:127`

**Evidência — M2b:** mutação `EqualFold(host, "localhost")` → `HasPrefix(ToLower(host), "localhost")` SOBREVIVEU todos os testes: rc=0, todos os 5 `TestHostGuard_*` passam.

**Análise:** `TestHostGuard_NoPrefixMatch` cobre apenas `meu-host.lan.evil.example` (caso do bindHost). Nenhum teste usa `localhost.evil.example:4080` como Host com `bindHost = "localhost"`. Vetor real: atacante registra `localhost.evil.example → 127.0.0.1`; uma página em `localhost.evil.example:4080` passa o prefix check e alcança o `serve`.

**Correção proposta:** acrescentar `{"localhost.evil.example:4080", "localhost", http.StatusForbidden}` a um novo sub-teste de `TestHostGuard_NoPrefixMatch` ou criar `TestHostGuard_LocalhostPrefixBlocked`.

---

### F6 — MÉDIO (novo ML): divergência entre `homedir.Dir()` e `os.UserHomeDir()` em Windows com `HOME != USERPROFILE`

**Localização:** `internal/serve/fileid.go:68` (`productionHomes`) vs `internal/config/config.go:1065` (`ExpandPath`)

**Evidência:**
- `ExpandPath` chama `internal/homedir.Dir()` que retorna `$HOME` se definido, senão `os.UserHomeDir()`. Fonte: `internal/homedir/homedir.go:32`.
- `productionHomes` chama `os.UserHomeDir()` que no Windows retorna `%USERPROFILE%`. Fonte: `go env GOROOT/src/os/file.go`.
- No Unix/macOS: `os.UserHomeDir()` retorna `$HOME` → ambas as fontes coincidem. **Sem divergência em produção no macOS de KG.**
- No Windows com Git Bash onde `HOME != USERPROFILE`: `ExpandPath("~/global")` → `HOME/global`; `productionHomes()` → `[USERPROFILE, ...]`. O prefixo não casa → `chainFileID` não comprime → `nodes[].id` vaza `HOME/global/ADR-X.md` em vez de `~/...`.

**Hades:** não mediu este vetor (todos os testes isolaram `HOME` manualmente, equivalente à configuração padrão onde `HOME == USERPROFILE`).

**Consequência:** AC1 violado em Windows com `HOME` não padrão. Mesmo mecanismo desta REQ, novo ML.

**Correção proposta:** `productionHomes` deveria incluir também `homedir.Dir()` output (e seu `EvalSymlinks`) além de `os.UserHomeDir()`, ou usar `homedir.Dir()` como fonte única, eliminando a divergência.

---

### F7 — MÉDIO: `TestHostGuard_NoCORSHeaderOnAPIEndpoints` não tem braço de mordida medido

**Localização:** `internal/serve/serve_host_test.go:151-177`

O teste verifica a ausência do header mas não tem um braço de mordida que adicione o header e verifique que ele aparece. O relatório do ML-1A declarou "braço de mordida" com base na reversão temporária de `newHandler` — mas essa reversão testa o guard, não o CORS. O CORS é testado apenas na direção "ausente". Baixo risco em prática (a remoção de `setCORSHeaders` está visível no diff), mas a reconciliação declarou "medido e revertido" para o braço de mordida do CORS que não foi.

---

### F8 — BAIXO: `setFakeHome` duplicada inline em 4 testes de `api_file_test.go`

**Localização:** `api_file_test.go:248`, `285`, `321`, `347`

O helper `setFakeHome(t, dir)` existe em `api_chain_test.go:395`. Os 4 testes reproduzem o padrão `t.Setenv("HOME", dir)` + `runtime.GOOS == "windows"` inline. Como o pacote é o mesmo (`serve`), o helper pode ser chamado diretamente.

---

### F9 — BAIXO: nome `chainFileID` enganoso para função compartilhada com `/api/file`

**Localização:** `internal/serve/fileid.go:23`

Chamada em `api_chain.go:136,201` e em `api_file.go:175`. `compressHomePath` ou `fileID` seria mais preciso.

---

### F10 — BAIXO: ordem de composição assimétrica entre `nodeID` e `edges[].to`

**Localização:** `api_chain.go:132-136` vs `api_chain.go:199-202`

`nodeID`: `normalizeRefSeparator(path)` → `chainFileID(result, homes)`  
`edges[].to`: `chainFileID(val, homes)` (reassignment) → `normalizeRefSeparator(result)`  

As funções comutam para caminhos reais, mas a assimetria é uma armadilha de manutenção. Ordem consistente: normalizar separador primeiro, comprimir depois.

---

### F11 — BAIXO: ramo `!filepath.IsAbs(adrDir)` em `serveGlobalADR` sem cobertura

**Localização:** `api_file.go:170`

`buildCfgWithGlobalADR` passa um caminho absoluto como "dir local". Nenhum teste exerce o `continue`. A guarda é redundante (correto mas defensivo).

---

### F12 — BAIXO: comentário da tabela Windows overclaims na `TestChainFileID_Table`

**Localização:** `internal/serve/fileid_test.go:91-98`

Comentário: "EqualFold branch is exercised on Windows CI runners." Nenhum caso tem diferença de caixa entre home e path — a branch `ToLower` não é exercida por nenhum caso da tabela em nenhuma plataforma. O único caso Windows-relevante usa caixa idêntica nos dois lados.

---

## Achados descartados

- `productionHomes()` lida por requisição (não cacheada): correto por contrato D2 — testes com `t.Setenv` dependem disso.
- `buildAllowedDirs` juntando `workDir + absolutePath` para dirs globais: inócuo porque paths `~/` entram em `serveGlobalADR` antes de `buildAllowedDirs` ser chamada. `config.Load` não absolutiza.
- `TestHostGuard_BiteArm_MuxAloneDoesNotBlockEvilHost` usando `newMux` diretamente: intencional e correto.

---

## Estado final

```
$ git status --porcelain
 M .claude/agent-memory/hades-tf/MEMORY.md           # ML-2A (hades-tf — não tocar)
 M .claude/agent-memory/hefesto-tf/MEMORY.md          # este ML
?? .claude/agent-memory/hades-tf/project_serve_m05_adrdir_home_intra_symlink.md  # ML-2A
?? .claude/agent-memory/hefesto-tf/feedback_mutation_fixture_design.md            # este ML
?? docs/qualidade/2026-12-08-revisao-serve-caminho-e-origem.md                   # este ML
?? docs/seguranca/2026-12-08-red-team-serve-caminho-e-origem.md                  # ML-2A
```

`internal/` limpo — zero diffs. Todas as 8 mutações revertidas com `Edit` antes da próxima. `go test -count=1 ./internal/serve/` finaliza com `ok` rc=0 no baseline, após cada reversão e ao final da sessão.
