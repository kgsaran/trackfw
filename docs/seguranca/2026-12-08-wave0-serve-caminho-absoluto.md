# Wave 0 — Threat Model: `trackfw serve` expõe caminho absoluto de ADR global

> Hades-tf · 2026-12-08 · REQ-2026-11-23 · Wave 0, ML-0A
> Binário testado: `trackfw 11.9.2` (branch `fix/trackfw-serve-expoe-caminho-absoluto-de-adr-global`)
> Todas as execuções com HOME isolado confirmado (ver Seção 2)
> Sobreviventes verificados com `pgrep -fl 'trackfw serve'` após cada run: zero

---

## Seção 1 — Enumeração de sítios que emitem caminho de arquivo ao cliente

### Metodologia de varredura

Grep de partida em `internal/serve/*.go`:
- `filepath.Abs` — zero ocorrências no pacote serve
- `ExpandHome` / `expandTilde` / `os.UserHomeDir` — zero ocorrências; expansão ocorre em `internal/config/config.go:ExpandPath`, chamada SOMENTE para `adr_dirs` (linhas 513–518)
- `adr_dirs` / `ADRDirs` — consultados em `api_chain.go` (scanChainDir) e `api_file.go` (buildAllowedDirs)
- `os.WriteFile`, `os.OpenFile`, `os.Create` em handlers (não-test) — zero ocorrências; nenhum handler grava no projeto
- `Header().Set` nos handlers — somente `Content-Type` e `Access-Control-Allow-Origin`; nenhuma response header carrega path de arquivo

### Lista fechada de sítios

#### S1 — `/api/chain` campo `nodes[].id` — VAZA (confirmado com canário)

Localização: `internal/serve/api_chain.go`, linha `nodeID := normalizeRefSeparator(path)`.

`path` vem de `filepath.WalkDir(root, ...)` onde `root` é uma entrada de `cfg.ADRDirs`. Depois que `config.ExpandPath` expande `~/global-adrs` → `/Users/kgsaran/global-adrs`, o `WalkDir` percorre o diretório absoluto e devolve caminhos absolutos — atribuídos diretamente a `nodeID` sem normalização posterior.

Para REQ e roadmap: `cfg.REQDir` e `cfg.RoadmapDir` não passam por `ExpandPath`. O WalkDir recebe caminho relativo e devolve caminhos relativos → sem exposição.

**Canário medido (Seção 2):** `nodes[1].id` = `/private/tmp/.../home/canary-adrs/ADR-global-canary.md`. String do HOME aparece no corpo da resposta, `home_in_body=1`.

#### S2 — `/api/chain` campo `edges[].from` — VAZA quando ADR global tem campo de vínculo

Localização: mesma função, `nodeID` usado como `edge.From`.

Quando uma ADR global contém `REQ:`, `ADR:` ou `roadmap:` em seu body, `scanChainDir` gera uma aresta com `From: nodeID`. Como `nodeID` é o caminho absoluto, `edges[].from` também expõe o HOME.

**Medido (Seção 2, run final, porta 14093):**

```
edges:
  from='/private/tmp/.../scratchpad/measure-final-r2fUs5/home/canary-adrs/ADR-global-canary.md'
  to='docs/req/REQ-test-0001.md'
```

#### S3 — `/api/chain` campo `edges[].to` — VAZA quando autor escreveu path absoluto no frontmatter

`edge.To` = `normalizeRefSeparator(val)` onde `val` é o valor literal do campo. `normalizeRefSeparator` só substitui `\` por `/`.

**Medido (Seção 2, run de edges, porta 14092):**

```
# REQ com path absoluto literal no body (ADR: /absolute/path/...)
edge.to = '/private/tmp/.../home/canary-adrs/ADR-global-canary.md'
matched_node = True  ← aresta desenhada em D3 hoje

# REQ com tilde no body (ADR: ~/canary-adrs/ADR-global-canary.md)
edge.to = '~/canary-adrs/ADR-global-canary.md'
matched_node = False  ← aresta descartada silenciosamente em D3 hoje (T-EDGE-BROKEN)
```

**Consequência para o fix:** quando `node.id` for normalizado para `~/...`, o `edge.to` absoluto literal deixará de casar → aresta desaparece (AC2 falha). O fix deve normalizar TAMBÉM `edge.to` para a mesma forma. Ver Seção 3.

#### S4 — `/api/board` campo `path` — SEGURO

`cfg.RoadmapDir` não passa por `ExpandPath`. Com valor relativo padrão (`docs/roadmaps`), o campo `path` é relativo.

**Canário medido:** `rc=200`, body contém `"file":"ROADMAP-test-0001.md"` — relativo, `home_in_body=0`.

#### S5 — `/api/metrics` campos — SEGURO por padrão

Medido: `rc=200`, body `{"lead_time_avg_days":0,...,"burndown":[]}` — `home_in_body=0` quando não há erro de leitura. Quando `translog.ReadAll` falha, o campo `log_error` aparece com texto que inclui `cfg.RoadmapDir` — com valor relativo padrão, nenhuma exposição de HOME.

Risco condicional: se o usuário escrever `roadmap_dir: /absolute/path`, o `log_error` poderia expor esse caminho. Fora do Negative Scope desta REQ.

#### S6 — `/api/file` parâmetro de requisição `path` — visível na URL, não no corpo

O corpo da resposta NUNCA contém o path. O `rawPath` aparece na URL do request (devtools, logs de proxy).

Detalhe crítico: quando o JS chama `/api/file?path=<id absoluto>`, o handler retorna 404 — não porque rejeita caminhos absolutos, mas porque `filepath.Join(workDir, absPath)` constrói um caminho quimérico inexistente em disco.

**Medido:** `/api/file?path=<abs>` → rc=404, body `not found`, `home_in_body=0`.

#### S7 — `/api/attention` — SEGURO

Medido: `rc=200`, body `{"active":false}`, `home_in_body=0`. Nenhum campo de filesystem path.

#### S8 — `static/app.js` sítios DOM — LIMPO para o fluxo normal

`extractTitleFromContent` retorna sempre o primeiro heading `# ...` ou, como fallback, `TrimSuffix(filepath.Base(path), ".md")` — ou seja, o filename sem extensão, NUNCA o caminho completo. Portanto `d.title` nunca cai no `d.id`.

Consequências:
- Label D3 `truncate(d.title || d.id, 28)`: mostra o título da ADR (ex.: `ADR Global Canary — CANA`), jamais o path absoluto.
- Tooltip SVG `${d.type}: ${d.title || d.id}`: mesmo — mostra o título.
- Drawer header: `path.split('/').pop()` → basename somente.
- Drawer error 403: `"File outside allowed directories: " + path` → nunca acionado para ADRs globais (recebem 404, não 403).
- Search haystack: `n.id` está em memória JS mas nunca renderizado no DOM.

**Correção em relação ao threat model original (T2 de 2026-11-23):** a afirmação "o painel mostra os nós com id = path absoluto" estava incorreta. A exposição existe no JSON retornado por `/api/chain` (devtools/network tab, `curl`, ferramentas de captura), mas o painel renderizado não exibe o path.

#### S9 — Logs de stderr — NÃO chega ao cliente

`log.Printf(...)` imprime no terminal, não na resposta.

#### S10 — HTML/CSS estáticos — LIMPOS para paths

Nenhuma referência a path de arquivo local. Medido: `/static/app.js` `home_in_body=0`. CDN Tailwind sem SRI — ver Seção 4.

### Critério de walkADRFilePaths

`validator.WalkADRFilePaths(adrDir string)` → critério D1 (ADR-2026-10-02): basename com prefixo `ADR-` (case-insensitive) e sufixo `.md`, arquivo regular ou symlink para arquivo regular (symlink de diretório e link quebrado não contam). Não enumera outros `.md`, não enumera arquivos não-markdown.

Este critério importa para a Seção 3: o `fileHandler` serve toda a subárvore, mas a varredura enumera apenas `ADR-*.md`. O fix deve fechar essa divergência.

### Resumo da lista fechada

| Sítio | Vaza HOME? | Confirmado com canário? |
|---|---|---|
| `/` | Não | ✅ medido (home_in_body=0) |
| `/static/app.js` | Não | ✅ medido (home_in_body=0) |
| `/api/chain` `nodes[].id` (ADR global) | Sim — absoluto | ✅ medido (home_in_body=1) |
| `/api/chain` `edges[].from` (ADR global com vínculo) | Sim — absoluto | ✅ medido (run final) |
| `/api/chain` `edges[].to` (default tilde) | Não — tilde preservado; matched=False | ✅ medido |
| `/api/chain` `edges[].to` (literal absoluto) | Sim; matched=True | ✅ medido |
| `/api/board` `path` | Não — relativo | ✅ medido |
| `/api/metrics` campos | Não por padrão | ✅ medido |
| `/api/file` corpo de resposta | Não | ✅ medido |
| `/api/attention` | Não | ✅ medido |
| Label/tooltip D3 | Não — d.title sempre disponível | leitura de código + fallback confirmado |
| Drawer error 403 | Sim — mas 403 nunca ocorre para ADR global | leitura de código |

**Lista declarada fechada.**

---

## Seção 2 — Medição com canário por endpoint

### Configuração do ambiente isolado

```
ISODIR  = $SCRAP/measure-final-r2fUs5/
HOME    = $ISODIR/home  (HOME_ISO)
USERPROFILE = $ISODIR/home
CODEX_HOME  = $ISODIR/home/.codex
XDG_CONFIG_HOME = $ISODIR/home/.config
Projeto = $HOME_ISO/work/proj     (dentro do HOME isolado — cenário realista)
ADR global = $HOME_ISO/canary-adrs/   (expandido por ~/canary-adrs)
```

`trackfw.yaml`:
```yaml
adr_dirs:
  - docs/adr
  - ~/canary-adrs
req_dir: docs/req
roadmap_dir: docs/roadmaps
```

Canário global: `ADR-global-canary.md` com título `ADR Global Canary — CANARY-GLOBAL-9xZ` e campo `REQ: docs/req/REQ-test-0001.md`.
Binário: `trackfw 11.9.2`; servido na porta 14093; processo morto no mesmo script após curls; `pgrep -fl 'trackfw serve'` vazio após run.

### Tabela de resultados por endpoint (rc + trecho de resposta)

| Endpoint | rc | HOME em resposta? | Trecho do body |
|---|---|---|---|
| `/` | 200 | Não (home_in_body=0) | HTML estático |
| `/static/app.js` | 200 | Não (home_in_body=0) | JS estático |
| `/api/board` | 200 | Não | `{"columns":{"abandoned":[],...,"wip":[{"file":"ROADMAP-test-0001.md","title":"Roadmap test 0001",...` |
| `/api/chain` | 200 | **Sim (home_in_body=1)** | `{"nodes":[{"id":"docs/adr/ADR-local-001.md",...},{"id":"/private/tmp/.../home/canary-adrs/ADR-global-canary.md","title":"ADR Global Canary — CANARY-GLOBAL-9xZ",...` |
| `/api/chain` edges | 200 | **Sim** | `"edges":[{"from":"/private/tmp/.../home/canary-adrs/ADR-global-canary.md","to":"docs/req/REQ-test-0001.md",...}]` |
| `/api/metrics` | 200 | Não | `{"lead_time_avg_days":0,...,"state_distribution":{"wip":1},"burndown":[]}` |
| `/api/attention` | 200 | Não | `{"active":false}` |
| `/api/file?path=docs%2Froadmaps%2Fwip%2FROADMAP-test-0001.md` | 200 | Não | `--- status: wip --- # Roadmap test 0001` |
| `/api/file` (sem parâmetro) | 400 | Não | `missing path parameter` |
| `/api/file?path=docs%2Fadr%2F..%2F..%2F..%2Fetc%2Fpasswd` | 403 | Não | `Forbidden` |
| `/api/file?path=<abs path ADR global>` | 404 | Não | `not found` |
| `/api/file?path=docs%2Fadr%2Fsecret.txt` | **200** | Não | `SECRET_CONTENT_12345` (prova do servable set — qualquer arquivo sob docs/adr/ é servível) |
| `/api/chain` com `Origin: evil.example.com` | 200 | **Sim** | `Access-Control-Allow-Origin: *` + body com HOME |

### Run de edges (porta 14092, Arm 1)

Projeto com `adr_dirs: [~/canary-adrs]` e dois REQs: um com path absoluto literal, um com tilde.

```
=== NODES ===
'/private/tmp/.../home/canary-adrs/ADR-global-canary.md' -> 'ADR Global Canary — CANARY-GLOBAL-9xZ'

=== EDGES ===
# REQ-abs-edge.md (ADR: /absolute/path/...)
from = 'docs/req/REQ-abs-edge.md'
to   = '/private/tmp/.../home/canary-adrs/ADR-global-canary.md'
matched_node = True  ← aresta desenhada em D3

# REQ-tilde-edge.md (ADR: ~/canary-adrs/ADR-global-canary.md)
from = 'docs/req/REQ-tilde-edge.md'
to   = '~/canary-adrs/ADR-global-canary.md'
matched_node = False  ← aresta descartada silenciosamente (T-EDGE-BROKEN)
```

### Arm 2 — adr_dirs com caminho absoluto (sem tilde)

Medido na sessão anterior: `adr_dirs: [docs/adr, /absolute/path/to/canary-adrs]` → `nodes[1].id` = caminho absoluto. **Uma correção que apenas reverte expansão de `~` não fecha este caso.**

### Counter-arm — adr_dirs somente relativo

`adr_dirs: [docs/adr]` → CLEAN: zero ocorrências de `$HOME_ISO` em toda resposta.

---

## Seção 3 — Contrato do `id`

### Onde o `id` é consumido

| Consumidor | Campo | O que faz |
|---|---|---|
| `app.js:545` — click no nó D3 | `d.id` | `openDrawer(d.id)` → `GET /api/file?path=encodeURIComponent(d.id)` |
| `app.js:758` — click em linha de lista | `node.id` | `openDrawer(node.id)` |
| `app.js:589` — label D3 | `d.title \|\| d.id` | Exibe título (fallback: filename sem .md); nunca mostra abs path |
| `app.js:592` — tooltip SVG `<title>` | `d.title \|\| d.id` | Tooltip no hover; nunca mostra abs path |
| `app.js:704` — search haystack | `n.id` | Busca full-text em memória; não renderizado |
| `app.js:512` — `nodeById` | `n.id` | Lookup para resolver edges; chave do mapa |
| `d3.forceLink(.id(d => d.id))` | `d.id` | Liga edges a nós pela mesma chave |

### Restrição de projeto para o fix (servable set)

**A medição do `secret.txt` (rc=200) define a restrição mais importante.**

`fileHandler` tem critério de contenção por subárvore de diretório (`buildAllowedDirs`), mas nenhum filtro por extensão ou lista de nós enumerados. `docs/adr/secret.txt` → rc=200, `SECRET_CONTENT_12345` servido.

Já `walkADRFilePaths` enumera APENAS arquivos `ADR-*.md` — critério muito mais restrito que "todos os arquivos da subárvore". Com `adr_dirs: [~]`, adicionar `~` a `buildAllowedDirs` tornaria `~/.ssh/`, `~/.aws/`, etc. acessíveis cross-origin.

**Restrição:** o conjunto servível de `/api/file` para nós de ADR global DEVE ser um subconjunto dos arquivos retornados pela varredura de `scanChainDir`. O mecanismo correto: `fileHandler` chama `WalkADRFilePaths(cfg.ADRDirs[i])` para cada dir global no momento do request (derivado por requisição, não estado compartilhado), constrói o mapa `{id → realPath}` usando **a mesma função de id que `chainHandler`** (função compartilhada), olha o `path` do cliente como chave exata nesse mapa, e só então aplica `EvalSymlinks(realPath)` verificando contenção sob `EvalSymlinks(<adr root>)`.

Derivação por requisição (não estado global) é obrigatória para evitar: (a) data race entre `chainHandler` e `fileHandler`; (b) drawer retornando 404 após reinício do serve enquanto a página está aberta; (c) desincronização entre o estado construído na inicialização e o filesystem real.

**Constraint de symlink:** `walkADRFilePaths` enumera `ADR-X.md -> ~/.ssh/id_rsa` (symlink para arquivo regular dentro do global dir). O mapa deve ter `realPath = <o symlink no global dir, não o alvo>`, e a contenção final é `EvalSymlinks(symlink)` contra `EvalSymlinks(<global adr dir>)` — não contra HOME. Um check de prefixo HOME passa o symlink silenciosamente.

### O que quebra com cada opção

#### Opção (a) — id = `~/path/relativo/ao/home` ← **RECOMENDADA (satisfaz AC1 literalmente)**

AC1 diz: "ADR global aparece como `~/...` ou pelo basename, decisão registrada em ADR". Esta opção satisfaz a primeira forma.

Função de id (compartilhada entre `chainHandler` e `fileHandler`):
- Recebe o **lexical** `path` de `filepath.WalkDir` — nunca resolve o arquivo.
- Se o path, em forma de slash unificado, tem como prefixo `HOME` ou `filepath.ToSlash(filepath.EvalSymlinks(HOME))` (qualquer dos dois, case-insensitive no Windows), substitui esse prefixo por `~`.
- Para caminhos fora de HOME (Arm 2: `/opt/shared-adrs/ADR-X.md`): permanecem absolutos — ver R6.

| Aspecto | Resultado |
|---|---|
| Edge-to vs node-id (tilde em frontmatter) | ✅ Fecha: `edge.to = ~/...` casa com `node.id = ~/...` |
| Edge-to com caminho absoluto literal | ❌ Quebra sem fix adicional: `edge.to = /abs/...` não casa mais com `node.id = ~/...` → aresta desaparece; fix deve também normalizar `edge.to` |
| Basename collision | ✅ Sem colisão: `docs/adr/ADR-X.md` ≠ `~/global/ADR-X.md` |
| `/api/file?path=~/...` | Requer derivação por requisição (ver acima) em `fileHandler`; NÃO adicionar dir global a `buildAllowedDirs` |
| Restrição do servable set | Satisfeita pela derivação por requisição; filtro de extensão simples (`.md`) não é suficiente |
| macOS EvalSymlinks | `t.TempDir()` retorna `/var/...` que resolve para `/private/var/...`; comparar sem EvalSymlinks falha o canário na metade dos casos; comparar AMBAS as formas |
| Arm 2 (abs sem tilde, fora de HOME) | ⚠️ `/opt/shared-adrs/ADR-X.md` permanece absoluto no `node.id` — fora do escopo do AC1 ("caminho absoluto do HOME"); ver R6 |

**Restrições obrigatórias para (a) — devem estar no mesmo ML:**

1. `api_chain.go:scanChainDir`: antes de atribuir `nodeID`, aplicar a função de id compartilhada (compressão lexical do prefixo HOME, sem EvalSymlinks no path).
2. Normalizar TAMBÉM `edge.To` para a mesma forma: `edge.to` com caminho absoluto literal com prefixo HOME → comprimido para `~/...`, garantindo que a aresta continue casando com `node.id`.
3. `api_file.go:fileHandler`: NÃO acrescentar dirs globais a `buildAllowedDirs`. Derivar por requisição o mapa `{id → realPath}` via `WalkADRFilePaths(cfg.ADRDirs[i])` + mesma função de id; chave exata; `EvalSymlinks(realPath)` contra `EvalSymlinks(<adr root>)`.
4. Windows: comparar prefixo de HOME com `strings.EqualFold` contra `filepath.ToSlash(USERPROFILE)` e `filepath.ToSlash(filepath.EvalSymlinks(USERPROFILE))`. O CI de Windows existe (`windows-census.yml`, `windows-probe.yml`). O canário do CI deve decodificar o JSON e verificar os campos `id`/`from`/`to` individualmente — grep raw no body não detecta `C:/Users/...` porque o JSON pode ter `C:\\Users\\...` antes da normalização.

Sem o ponto 3, clicar num nó de ADR global no painel continuaria gerando 404 (AC2 falha). Sem o ponto 2, `edge.to` absolutos literais param de casar (aresta desaparece). Implementação parcial de qualquer dos quatro abre novo vetor ou falha AC2.

#### Opção (b) — id = basename

| Aspecto | Resultado |
|---|---|
| Colisão local/global | ❌ Dois nós com basename `ADR-global-canary.md`; D3 silenciosamente funde |
| `/api/file?path=ADR-global-canary.md` | ❌ Ambíguo: `filepath.Join(workDir, "ADR-global-canary.md")` → arquivo local somente |

#### Opção (c) — id opaco resolvido no servidor

| Aspecto | Resultado |
|---|---|
| Colisão | ✅ Sem colisão |
| Edge-to vs node-id | Requer normalização de `edge.To` para o id opaco ao emitir a resposta |
| `/api/file?id=opaco` | Requer mudança de API (`?path=` → `?id=` ou suportar os dois); mapa id-opaco→realPath em memória de sessão |
| Restrição do servable set | ✅ Satisfeita por construção |
| Vazamento de HOME | ✅ Zero em qualquer resposta |
| Arm 2 (abs sem tilde) | ✅ Coberto por construção |
| **FP: index shift** | ❌ Arquivo adicionado ao dir global entre o request `/api/chain` e o click → drawer abre ADR errada |
| AC1 | ⚠️ Requer emenda do AC1 ("ou id opaco resolvido no servidor") — decisão do arquiteto |

(c) é arquiteturalmente superior para R6 e evita os pitfalls de compressão de HOME. Recomendada como evolução futura via REQ própria se AC1 for emendado.

---

## Seção 4 — CDN sem SRI: mesma causa ou outra?

### Estado atual do SRI (pós-PR #99, 2026-08-01)

Contagem de atributos `integrity=` em `internal/serve/static/index.html`: **4** (4 de 5 scripts CDN).

| Script CDN | SRI presente? | Observação |
|---|---|---|
| `cdn.tailwindcss.com` | Não — intencional | Comentário no HTML: "URL não-versionada (JIT em runtime), HTTP/2 302 — sem integrity de propósito" |
| `cdn.jsdelivr.net/npm/marked@12.0.0` | Sim | `sha384-NNQgBjj...` |
| `cdn.jsdelivr.net/npm/chart.js@4.4.4` | Sim | `sha384-NrKB...` |
| `cdn.jsdelivr.net/npm/d3@7.9.0` | Sim | `sha384-CjloA8y...` |
| `cdn.jsdelivr.net/npm/dompurify@3.4.12` | Sim | `sha384-piCcpDd...` |

**Correção em relação ao threat model original:** a REQ-2026-11-23 cita "carrega bibliotecas de CDN sem SRI" como motivação. Essa afirmação estava 4/5 errada no momento em que foi escrita (2026-11-23), pois PR #99 (2026-08-01) já havia adicionado SRI a 4 scripts. O problema real remanescente é somente Tailwind, que por design não pode ter hash fixo enquanto usa a URL JIT não-versionada.

### Teste de triagem: "se eu corrigir a causa do T2, o SRI fecha?"

**Causa do T2 (node.id absoluto):** `api_chain.go` atribui o caminho absoluto de `filepath.WalkDir` a `nodeID`. Mecanismo: server-side Go, `internal/serve/api_chain.go`.

**Causa do gap SRI Tailwind:** ausência do atributo `integrity=` na tag `<script src="https://cdn.tailwindcss.com">` em `internal/serve/static/index.html`. Mecanismo: client-side HTML estático, decisão de design sobre URL não-versionada.

**Resposta:** Não — são mecanismos completamente independentes em arquivos diferentes. Corrigir `api_chain.go` não toca `index.html`.

**Interação de impacto, não de causa:** um Tailwind comprometido por substituição silenciosa na CDN poderia chamar `fetch('http://localhost:4080/api/chain')` e ler os paths. Corrigir T2 reduziria o valor do dado lido (paths normalizados, sem HOME), mas não impediria a injeção do script. As duas causas são distintas; o gap SRI fica como residual declarado.

---

## Seção 5 — Ameaças, alvos de falsificação e Residual Declarado

### 5.1 — Ameaças

#### T-PATH-1 — JSON do `/api/chain` expõe home em devtools ou logs (MÉDIO)

**Adversário:** usuário que copia o output de `curl /api/chain` para uma issue ou log, desenvolvedor que captura o tráfego, CI/CD que registra respostas de health-check.

**Como:** `nodes[].id` e `edges[].from` contêm o caminho absoluto (ex.: `/Users/kgsaran/global-adrs/ADR-X.md`). O JSON bruto está visível no devtools network tab, em qualquer `curl` ao endpoint, e em ferramentas de captura de tráfego HTTP. O painel renderizado NÃO exibe o path (d.title sempre populado, ver S8).

**Prova:** canário medido — `nodes[1].id` contém HOME com rc=200, `home_in_body=1`.

#### T-PATH-2 — Leitura remota via CORS wildcard (ALTO)

**Adversário:** página web visitada pelo usuário enquanto `trackfw serve` está rodando na porta padrão 4080.

**Como:** todos os `/api/*` retornam `Access-Control-Allow-Origin: *`. Um script em qualquer origem pode fazer `fetch('http://localhost:4080/api/chain')` e obter o JSON completo — sem interação do usuário além de visitar o site enquanto o serve está rodando. O loopback-only default restringe o endpoint à máquina local, mas requests originados do browser local (a origem do ataque) alcançam localhost normalmente.

**Medido:** `Origin: evil.example.com` → `Access-Control-Allow-Origin: *` com body contendo HOME.

**Mecanismo composto:** T2 (node.id absoluto em `api_chain.go`) + CORS-* (`api_board.go:setCORSHeaders`). São causas independentes: corrigir T2 reduz o valor do dado exfiltrado (paths sem HOME), mas não elimina a leitura remota. Ver Residual R1.

Nota: Private Network Access / Local Network Access blocking do browser não medido; severidade assume ausência de bloqueio LNA no browser.

#### T-PATH-3 — `/api/file` URL expõe path no request (BAIXO)

**Adversário:** proxy, log de acesso HTTP, devtools compartilhados.

**Como:** quando o usuário clica numa ADR global no painel, o JS emite `GET /api/file?path=<abs path>`. O path absoluto aparece na URL da requisição. O corpo da resposta é genérico (`not found`), sem o path.

#### T-FUNCIONAL — Drawer de ADR global sempre mostra erro 404 (MÉDIO — impacto de usabilidade)

**Como:** o JS faz `GET /api/file?path=<id absoluto>`. `fileHandler` computa `filepath.Join(workDir, absPath)` = caminho quimérico → 404. O conteúdo de ADRs globais não pode ser visualizado no drawer.

#### T-CDN-TAILWIND — Substituição silenciosa do Tailwind CDN (MÉDIO)

**Como:** Tailwind JIT sem SRI executa no contexto da página e pode ler `_chainData` em memória e exfiltrar via CORS-*. Pré-condição: comprometimento da CDN ou MITM na rede local.

#### T-EDGE-BROKEN — Edge-to `~/...` não casa com node.id absoluto (BAIXO)

**Como:** `edge.to = ~/canary-adrs/ADR-X.md` (literal do frontmatter) ≠ `node.id = /abs/path/ADR-X.md` → D3 `.filter(l => l.source && l.target)` descarta a aresta silenciosamente. Vínculo ADR→REQ invisível no painel. Medido: `matched_node=False`.

### 5.2 — Alvos de falsificação por sítio

#### Falso negativo — gate não pega a exposição

| Sítio | Como sabotagem entra | Gate que deveria pegar |
|---|---|---|
| S1 `nodes[].id` | ADR global em `adr_dirs` (tilde ou absoluto) | Nenhum gate hoje; canário confirma |
| S2 `edges[].from` | ADR global com campo de vínculo | Nenhum gate hoje |
| Fix com tilde-only, não HOME prefix + EvalSymlinks | `t.TempDir()` retorna `/var/...` que resolve para `/private/var/...`; prefixo sem EvalSymlinks não casa | Canário com `adr_dirs: [/private/var/.../canary]` (EvalSymlinks form) + assert `home_in_body=0` |
| Fix incompleto (apenas node.id, não edge.to) | REQ com `ADR: /abs/path/to/X.md` no body | Teste que verifique `edge.to` normalizado; `matched_node=True` após fix deve ser via tilde, não absoluto |
| Fix de api/file com `buildAllowedDirs` sem derivação por requisição | `~/.ssh/id_rsa` via `ADR-key.md -> ~/.ssh/id_rsa` symlink no global dir | secret.txt rc=200 no CI contra a nova allowlist; e teste de symlink |
| Windows: grep raw body para `C:\Users` | JSON tem `C:\\Users` antes de normalização | Decodificar JSON e verificar cada campo `id`/`from`/`to` individualmente |

#### Falso positivo — fix quebra funcionalidade legítima

| Superfície | Risco | Como detectar |
|---|---|---|
| (a): normalize `~/` sem derivação em api/file | Drawer de ADRs globais continua com 404 | AC2: "painel continua resolvendo vínculos de ADR global" — testar drawer em ADR global |
| (a): `buildAllowedDirs` com dir global, sem derivação | Subárvore global completa servível | secret.txt rc=200 no CI contra a nova allowlist |
| (a): compress sem `EvalSymlinks` comparando HOME e realpath | macOS: `/var/...` ≠ `/private/var/...` → prefixo não casa; nodeID quimérico | Canário com dir via symlink de sistema |
| (c): index-based id muda com filesystem | drawer abre ADR errada após adição de arquivo entre GET /api/chain e click | Testar click depois de criar novo arquivo no dir global |

### 5.3 — Residual Declarado

| Residual | Risco | Decisão |
|---|---|---|
| **R1 — `Access-Control-Allow-Origin: *` em todos `/api/*`** | ALTO — vetor de leitura remota por script de página visitada (T-PATH-2). M-04 (2026-09-11, `docs/qualidade/2026-09-11-auditoria-hades-codex-dos-fontes.md` linhas 82–95) discutiu CORS no contexto de "serve exposto em rede" e "quando `--host` não é loopback". O loopback drive-by (browser local → localhost:4080) não foi coberto por M-04. A recomendação já existente (linha 95) menciona "restringir CORS à origem do próprio servidor ou removê-lo quando não for necessário". Mecanismo: `api_board.go:setCORSHeaders`. | Aceito nesta REQ. Causa completamente independente de T2. O painel é same-origin e não precisa de ACAO para funcionar. Abrir REQ específica para CORS/autenticação de `serve` com referência a M-04. R4-local (servable set para dirs locais sem filtro de extensão) compartilha o mesmo vetor de exfiltração cross-origin e deve entrar na mesma REQ de CORS. |
| **R2 — Tailwind sem SRI** | MÉDIO — sem hash, substituição silenciosa na CDN é indetectável. | Aceito: a URL JIT Tailwind é por design não-versionada (comentário no HTML). Fechar exigiria migrar para build versionada. Separar em REQ própria. |
| **R3 — `log_error` em `/api/metrics` com `roadmap_dir` absoluto** | BAIXO — apenas se o usuário escrever caminho absoluto em `roadmap_dir`. | Aceito. Fora do Negative Scope desta REQ. |
| **R4 — `/api/file` servable set = subárvore completa para dirs locais (pré-existente)** | MÉDIO — `secret.txt` servido com rc=200 hoje, sem filtro de extensão. Cross-origin via CORS-*. | Pré-existente para dirs locais. Para dirs globais, o fix de Wave 1 DEVE usar derivação por requisição. R4-local vai para a REQ de CORS (R1) por compartilhar o mesmo vetor. |
| **R5 — Drawer error 403 mostraria `path` completo se acionado** | BAIXO — 403 não ocorre no fluxo atual para ADRs globais (recebem 404). | Aceito por ora. Revisar se `/api/file` for estendido para incluir dirs globais. |
| **R6 — Arm 2: abs path fora de HOME (`/opt/shared-adrs`) não coberto pelo AC1** | BAIXO — AC1 diz "caminho absoluto do HOME"; paths fora de HOME permanecem absolutos com fix (a). | Aceito como out-of-scope desta REQ. Opção (c) cobre por construção. Se usuário tiver `adr_dirs` não-HOME, ampliar AC1 ou tratar em REQ própria. |
| **R7 — Windows: normalização de prefixo HOME deve usar EqualFold e ToSlash** | MÉDIO — `normalizeRefSeparator` produz `C:/Users/...`; compressão de HOME prefix sem `strings.EqualFold` e `filepath.ToSlash` falha em Windows case-insensitive e backslash. CI de Windows existe (`windows-census.yml`, `windows-probe.yml`). | Não aceito como residual: o CI de Windows já existe e este vetor deve ser coberto pelo mesmo ML. Registrado na ponto 4 das restrições de (a). Canário: decodificar JSON, verificar cada campo id/from/to — grep raw falha porque JSON escapa `\`. |
