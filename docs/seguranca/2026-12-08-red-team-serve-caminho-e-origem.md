# Red Team — trackfw serve: caminho e origem (ML-2A)

> Data: 2026-12-08 | REQ: REQ-2026-11-23 | Branch: `fix/trackfw-serve-expoe-caminho-absoluto-de-adr-global`
> Revisor: hades-tf | Binário fixado: `a2f5881d` (build pré-mutação do ML-2B)

## Método

Barreira independente: reimplementei os ataques a partir da leitura do código entregue
(`git show HEAD:internal/serve/{serve,fileid,api_chain,api_file}.go`) e do ADR.
Não li relatórios do executor (hefesto-tf) antes de terminar os ataques.

**Fixture**: diretório temporário isolado, `HOME` isolado, serve em portas 14200–14205.
**Binário**: `/scratchpad/pinned-w2/trackfw` (build do commit a2f5881d).

---

## Tabela de tentativas

### A — Host guard (D4)

| # | Comando / vetor | Esperado | Obtido | Notas |
|---|----------------|----------|--------|-------|
| A-1 | `Host: LOCALHOST:14200` (maiúsculo) | 200 | **200** | EqualFold aceita |
| A-2 | `Host: Localhost:14200` (misto) | 200 | **200** | EqualFold aceita |
| A-3 | `Host: localhost.:14200` (ponto final) | 403 | **403** | "localhost." ≠ "localhost" |
| A-4 | `Host: [::1%25eth0]:14200` (IPv6 com zona) | 403 | **403** | Go `net.ParseIP` rejeita zone IDs |
| A-5 | `Host: 0x7f.0.0.1:14200` (hex IP) | 403 | **403** | ParseIP não parseia hex |
| A-6 | `Host: 2130706433:14200` (decimal IP) | 403 | **403** | ParseIP não parseia decimal |
| A-7 | `curl -H "Host:"` (sem valor) | 403 | **400** | Go HTTP/1.1 rejeita antes do handler; `Host: ` vazio via nc → 403 (guard roda) |
| A-7b | nc `Host: ` (valor vazio) | 403 | **403** | hostGuard roda, vê ""; 403 |
| A-8 | `Host: localhost:9999` (porta diferente) | 200 | **200** | SplitHostPort extrai "localhost" |
| A-9 | `Host: localhost.evil.example:14200` | 403 | **403** | Subdomínio bloqueado |
| A-10 | `Host: localhost:14200` + `X-Forwarded-Host: evil.example` | 200 | **200** | XFH ignorado, Host válido |
| A-11 | `Host: evil.example` + `X-Forwarded-Host: localhost` | 403 | **403** | r.Host=evil → bloqueado |
| A-12 | nc: `GET http://evil.example/api/chain HTTP/1.1\r\nHost: 127.0.0.1` | 403 | **403** | Go: r.Host = host do request-URI |
| A-13 | nc: `GET http://localhost:14200/ HTTP/1.1\r\nHost: evil.com` | 200 | **200** | r.Host = "localhost:14200" → passa |
| A-14 | nc: `GET /api/chain HTTP/1.0` (sem Host) | 403 | **403** | r.Host = "" → bloqueado |

### B — Ausência de CORS (D3)

| # | Vetor | Cabeçalho esperado | Obtido |
|---|-------|--------------------|--------|
| B-1 | GET `/api/chain` com `Origin: evil.example` | Sem `Access-Control-Allow-Origin` | **AUSENTE** |
| B-2 | OPTIONS preflight com `Origin` e `Access-Control-Request-Method: GET` | Sem ACAO | **AUSENTE** |
| B-3 | GET `/api/file?path=../etc/hosts` (403) com `Origin` | Sem ACAO | **AUSENTE** |
| B-4 | GET `/api/nosuchpath` (404) com `Origin` | Sem ACAO | **AUSENTE** |

### C — `/api/file` com caminhos `~` (D2)

| # | `path=` | Esperado | Obtido | Notas |
|---|---------|----------|--------|-------|
| C-1 | `~/global-adrs/ADR-2026-01-01-global.md` (válido) | 200 + canário | **200** canário presente | D2 enumera e serve |
| C-2 | `~user/secret` (não `~/`) | 403 | **403** | fileHandler normal; não em allowedDirs |
| C-3 | `~/` (bare) | 404 | **404** | serveGlobalADR; sem ID correspondente |
| C-4 | `~/./global-adrs/ADR-X.md` (ponto) | 404 | **404** | Match exato; `~/./ != ~/` |
| C-5 | `~/global-adrs/../../../etc/hosts` (traversal) | 404 | **404** | Match exato requerido |
| C-6 | `%2e%2e/etc/hosts` (URL-encoded `..`) | 403 | **403** | fileHandler; fora de allowedDirs |
| C-7 | `~\global-adrs\ADR-X.md` (barra invertida) | 403 | **403** | Não começa com `~/`; fora de allowedDirs |
| C-8 | `~/global-adrs/ADR%002026-01-01` (NUL via %00) | 404 | **404** | Nenhum ID com NUL |
| C-9 | `~/global-adrs/ADR-2026-01-02-link-outside.md` (symlink → /etc/hosts) | 404 | **404** | EvalSymlinks: target fora de adrDir |
| C-10 | `~/global-adrs/ADR-2026-01-03-intra-ssh.md` (symlink intra-home → .ssh, fora de global-adrs) | 404 | **404** | EvalSymlinks: target fora de global-adrs |
| C-11 | `~/.ssh/id_rsa` | 404 | **404** | WalkADRFilePaths não enumera .ssh; sem ID |
| C-12 | `~/global-adrs/notes.txt` (sem prefixo ADR-) | 404 | **404** | WalkADRFilePaths exige prefixo ADR- |
| C-13 | `<absoluto>/global-adrs/ADR-X.md` | 404 | **404** | filepath.Join re-enraíza sob workDir em Go |

### D — Compressão de ID em `/api/chain` (D1)

| # | Verificação | Esperado | Obtido |
|---|-------------|----------|--------|
| D-1 | Home path em algum `nodes[].id` ou `edges[].from/to` | 0 vazamentos | **0** |
| D-2 | Nós com ID `~/...` (ADR global comprimido) | ≥ 1 | **3** (os 3 ADRs do global-adrs) |

### E — Casos de borda de ID

| # | Cenário | Esperado | Obtido | Notas |
|---|---------|----------|--------|-------|
| E-1 | `HOME=/tmp/x/home/` (trailing slash) | ADR global servido | **200** | chainFileID strips trailing slash |
| E-2 | `HOME` é um symlink | ADR global servido; sem leak | **200**; 0 leaks | productionHomes retorna ambas as formas |
| E-3a | `adr_dirs: [~/]` — ADR na raiz do home | 200 | **200** | home inteiro como raiz do adr_dir |
| E-3b | `adr_dirs: [~/]` — symlink intra-home `ADR-escape.md → .ssh/id_rsa` | BLOQUEADO | **200 + conteúdo SSH** | **FINDING M-05** (ver abaixo) |
| E-3c | `adr_dirs: [~/]` — symlink fora do home `ADR-etc.md → /etc/hosts` | 404 | **404** | EvalSymlinks bloqueia corretamente |
| E-4a | `adr_dirs` absoluto fora do home | ID absoluto no chain | **confirmado** | Residual declarado no ADR |
| E-4b | Requisição com rawPath absoluto | 404 | **404** | filepath.Join re-enraíza em Go |
| E-5 | `HOME=""` (vazio) | ADR global ausente do chain (funcional) | **confirmado** | Não é problema de segurança |

### F — Verificação CSRF (métodos HTTP)

| # | Vetor | Resultado |
|---|-------|-----------|
| F-1 | POST `/api/chain` | 200; retorna JSON (endpoint read-only) |
| F-2 | DELETE `/api/chain` | 200; retorna JSON |
| F-3 | POST `/api/attention` | 200; retorna JSON |

Todos os endpoints são somente leitura. Nenhum escreve no disco. Não há vetor CSRF com efeito de escrita.

### G — Colisões de caminho

| # | Cenário | Resultado |
|---|---------|-----------|
| G-1 | Projeto com diretório literalmente chamado `~` | Requisição `~/ADR.md` vai para serveGlobalADR → 404 (FP funcional, não segurança) |
| G-3 | Requisição `~/ADR-tilde-name.md` para arquivo local em `P/~/ADR.md` | 404 — serveGlobalADR não encontra (funcional, não segurança) |
| G-4 | REQ com campo `adr:` apontando para caminho absoluto de ADR global | edge.To comprimido para `~/...` — sem leak do home |

---

## Achados

### M-05 — `adr_dirs: [~/]` permite intra-home symlink escalation

**Severidade**: MÉDIO

**Vetor de acesso**: Configuração explícita do usuário; acesso restrito à mesma máquina por D4.

**Descrição**:
Quando o usuário configura `adr_dirs: [~/]` (home como raiz do ADR dir), o `serveGlobalADR` usa
`EvalSymlinks(adrDir)` = home como raiz de contenção. Um arquivo com nome `ADR-*.md` dentro do
home que seja um symlink para qualquer outro arquivo **também dentro do home** (e.g.,
`.ssh/id_rsa`) passa o teste de contenção porque o alvo físico ainda é subárvore da raiz.

```
Fixture:
  $H/ADR-home-escape.md → $H/.ssh/id_rsa

GET /api/file?path=~/ADR-home-escape.md
  serveGlobalADR:
    lexPath = $H/ADR-home-escape.md
    id      = ~/ADR-home-escape.md → casa
    realRoot = EvalSymlinks($H)        = /private/tmp/.../home
    realPath = EvalSymlinks(lexPath)   = /private/tmp/.../home/.ssh/id_rsa
    filePathAllowed(realPath, [realRoot]) → TRUE (id_rsa está dentro de home)
  → rc=200, conteúdo de .ssh/id_rsa retornado
```

**Medição**: rc=200, `grep -c "secret-ssh-key-content"` = 1.

**Pré-condições**:
1. Usuário configura `adr_dirs: [~/]` ou `adr_dirs: [~]`.
2. Existe (ou é plantado pelo usuário) um arquivo `ADR-*.md` no home que é symlink
   para um arquivo sensível dentro do mesmo home.
3. O atacante consegue enviar requisições para `localhost:PORT` — possível se houver outro
   serviço local (D4 não bloqueia `Host: localhost`).
4. Sem CORS (D3), o browser bloqueia leitura da resposta por same-origin policy (origem diferente
   = porta diferente). O vetor de leitura efetivo exige que o atacante também controle outra
   página de mesma origem (`localhost:PORT`) ou use um canal fora do browser.

**Avaliação de risco**: A contenção de `adr_dirs: [~/]` ao home está correta por construção — o
usuário solicitou que o home inteiro fosse tratado como ADR dir. O que falta é documentar que
intra-home symlinks com prefixo ADR- ficam servíveis, e recomendar não usar `~/` ou `~` como
`adr_dirs` em ambientes com arquivos sensíveis no home.

**Correção proposta**: Declarar como residual no ADR, com aviso na documentação de `adr_dirs`:
"Configurar o home como adr_dir (`~/`) faz o serve servir qualquer arquivo nomeado `ADR-*.md`
no home, incluindo targets de symlinks dentro do home. Recomenda-se usar um subdiretório
dedicado."

**Este finding NÃO bloqueia o merge** — requer `adr_dirs: [~/]` (escolha deliberada do usuário)
e ainda depende de D3+D4 para o vetor remoto ser explorado.

---

### Observação A-7 — Host vazio retorna 400 do parser Go, não 403 do hostGuard

**Severidade**: LOW / informativo

`curl -H "Host:"` suprime o cabeçalho inteiro; o parser HTTP/1.1 do Go retorna
400 `missing required Host header` antes de o hostGuard rodar.
Quando o valor vazio é enviado explicitamente (`Host: ` via nc), o hostGuard roda e retorna 403.
Ambos negam acesso. Não é vulnerabilidade.

---

### Residual confirmado — ADR fora do home tem ID absoluto e não é servível pelo drawer

**Severidade**: N/A (declarado no ADR)

Com `adr_dirs` apontando para diretório fora do home (e.g., `/opt/shared-adrs`), o ID emitido
em `nodes[].id` é o caminho absoluto. Requisição `/api/file?path=/opt/shared-adrs/ADR-X.md` é
re-enraizada em `workDir` pelo `filepath.Join` do Go, resultando em 404.
O drawer não abre esses ADRs. O ADR declara explicitamente: "um ADR global fora do home continua
com o caminho absoluto no id."

---

### Observação funcional — Projeto com diretório literalmente `~`

**Severidade**: N/A (funcional, não segurança)

Se o projeto tem um diretório chamado literalmente `~` com arquivos `ADR-*.md` dentro, esses
arquivos não são servíveis pelo `/api/file` via caminho `~/...` (vai para `serveGlobalADR` que
não os encontra) nem diretamente (não são local ADRs configurados). É um falso negativo funcional,
não um problema de segurança.

---

### Observação funcional — Sem restrição de método HTTP nos endpoints

**Severidade**: N/A

Go mux aceita qualquer método HTTP (POST, DELETE, etc.) nos endpoints `/api/*`. Todos retornam
o mesmo JSON de leitura que GET retornaria. Como nenhum endpoint escreve estado no disco, não
existe vetor CSRF. Se um endpoint de escrita for adicionado no futuro, esta observação se torna
relevante.

---

## Conformidade com o ADR

| Decisão | Controle | Verificado | Resultado |
|---------|----------|-----------|-----------|
| D1 — ID comprimido para `~/...` | chainFileID + homes | Sim | Nenhum leak do home em nodes/edges |
| D2 — ADR global só por ID enumerado | serveGlobalADR, WalkADRFilePaths | Sim | Enumeração correta; symlinks fora do adrDir bloqueados |
| D3 — Sem CORS | Ausência de `Access-Control-Allow-Origin` | Sim | Ausente em todas as respostas (200, 400, 403, 404, OPTIONS) |
| D4 — Host validado | hostGuard | Sim | Todas as 14 variantes testadas; zone IDs, hex/decimal IPs, subdomain tricks, absolute-form bloqueados |

---

## Veredito

**APROVA COM RESSALVAS**

Os controles D1, D2, D3 e D4 funcionam conforme o ADR para todos os vetores nomeados no ML-2A.

**Ressalva única (M-05)**: `adr_dirs: [~/]` permite que intra-home symlinks com prefixo ADR-
sejam servidos. Não bloqueia o merge, pois requer configuração deliberada. Correção: declarar
como residual no ADR com aviso de uso.

**Arquiteto (zeus-tf)**: adicionar ao ADR a seção "Residual adicional confirmado pelo red team" com
o texto proposto no M-05.

---

## Anexo — Verificação de processos sobreviventes

```
pgrep -fl "trackfw serve" (após todos os testes) = vazio
```

Nenhum processo de serve ficou vivo ao final dos testes.
