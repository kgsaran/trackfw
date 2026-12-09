---
status: done
date: 2026-11-23
req: "docs/req/REQ-2026-11-23-trackfw-serve-expoe-caminho-absoluto-de-adr-global-no-api-chain.md"
squad: "hades-tf, apolo-tf, hefesto-tf"
---

# Roadmap: trackfw serve expõe caminho absoluto de ADR global no /api/chain

> Created: 2026-11-23 | Status: done

## Context
REQ: docs/req/REQ-2026-11-23-trackfw-serve-expoe-caminho-absoluto-de-adr-global-no-api-chain.md

O achado T2 de `docs/seguranca/2026-11-23-wave0-site-novo-threat-model.md` mostrou o problema com canário e `HOME`
isolado.
- **O defeito:** com uma entrada `~/...` em `adr_dirs`, o `/api/chain` devolve no campo `id` dos nós o caminho
  absoluto do ADR global. Uma captura do painel publica o usuário e o home.
- **O que não tem o defeito:** o `/api/board` usa só o basename.
- **Endpoints do serve a varrer:** `/api/board`, `/api/chain`, `/api/file`, `/api/metrics` e `/api/attention`.
- **CDN sem SRI (T3 e residual do mesmo threat model):** a REQ manda a varredura medir se a causa é a mesma. Se não
  for, a REQ própria sai com a diferença de mecanismo escrita.
- **Issues abertas:** a varredura de 2026-12-08 não achou nenhuma.

## Acceptance Criteria
- [x] nenhuma resposta de `/api/*` do `trackfw serve` contém caminho absoluto do home, com braço e contra-braço medidos
      com canário
- [x] o painel de cadeia continua resolvendo os vínculos entre ADR, REQ e roadmap, inclusive para ADR global
- [x] varredura dos demais endpoints e saídas do `serve` pelo mesmo mecanismo, com a lista fechada
- [x] `make quality` rc=0 e CI verde

## Status Legend
⬜ Pending · 🔄 In progress · ✅ Done · ❌ Blocked

## Wave 0 — Threat Model
> Dependencies: none. Blocks all implementation.

### ML-0A — Threat model (hades-tf)
**Status:** ✅ Done
**Files affected:** `docs/seguranca/2026-12-08-wave0-serve-caminho-absoluto.md` (novo)
**Actions:**
1. **Enumeração.** Liste todo sítio do `serve` que emite caminho de arquivo para o cliente:
   - os 5 handlers `/api/*`;
   - mensagens de erro HTTP e corpos de 4xx/5xx;
   - campos `id`, `path`, `href` e `file` do JSON;
   - o HTML e o JS estáticos (`internal/serve/static`) que montam URL com esse valor, por exemplo o
     `/api/file?path=...` chamado a partir de um nó do chain;
   - logs que o serve escreve em arquivo do projeto, como `metrics_log`.

   Grep de partida: `filepath.Abs`, `ExpandHome`/`expandTilde`, `os.UserHomeDir` e `adr_dirs` em `internal/serve` e no
   que ele importa. Declare a lista fechada ou nomeie o que falta.
2. **Medição com canário,** no binário da branch, com `HOME`, `USERPROFILE`, `CODEX_HOME` e `XDG_CONFIG_HOME`
   isolados e `cd "$(mktemp -d)" && ...` na **mesma linha** do binário.
   - Projeto em `mktemp -d` com `adr_dirs` contendo `~/canary-adrs`. Rode `serve` numa porta livre e baixe cada
     endpoint.
   - Procure o valor do `HOME` isolado em cada resposta, e também nas de erro (`/api/file` com caminho inválido).
   - O processo do serve termina no mesmo comando (`kill`). Não pode ficar processo vivo.
3. **Contrato do id.** Mostre onde o `id` do nó é consumido: o JS do painel e o `/api/file`. Diga o que quebra com
   cada opção:
   - (a) `~/...`;
   - (b) só o basename;
   - (c) um id opaco, com o caminho resolvido no servidor.

   Inclua a colisão de basename entre o ADR global e o local.
4. **CDN sem SRI.** Mesma causa ou outra? Responda pelo teste da triagem: "se eu corrigir a causa do T2, o SRI fecha?".
   Escreva a diferença de mecanismo.
5. **Ameaças, alvos de falsificação nas duas direções, e residual declarado.**

**Proibido:** escrever código de produto; `~/.claude`, `~/.codex`, `~/.trackfw`, `~/.gemini` e `~/.config/opencode`;
`trackfw init`/`update` fora de `mktemp -d`; qualquer escrita git; editar o roadmap; rodar o barrier.

**Acceptance criteria:**
- [x] as cinco seções respondidas com evidência medida ou citada
- [x] o canário aparece medido em cada endpoint, com o rc e o trecho da resposta
- [x] nenhuma linha de implementação escrita

**Auditoria (zeus):**
- **Vazamento:** está só no `/api/chain`, em `nodes[].id` e `edges[].from`, e em `edges[].to` quando o frontmatter tem
  caminho absoluto literal. Tirar só o `~` não basta: o caminho absoluto sem `~` também vaza.
- **SRI:** a causa é outra, medida e conferida. São 4 de 5 scripts com `integrity=`. Só o Tailwind fica sem, de propósito,
  porque a URL é JIT sem versão. Isso não entra nesta REQ.
- **CORS `*` (R1/R4):** conferido em `api_board.go:269`, aplicado nos 5 handlers. O painel usa `fetch` relativo, de
  mesma origem, então não depende disso. Não há validação do cabeçalho `Host` por requisição: o `isValidHost` valida
  só o `--host` do bind. A decisão de escopo está com o KG.
- **Correção de premissa do handoff:** o `serve` do Go não abre navegador e não tem `--no-open`.

**Wave gates:**
```bash
test -f docs/seguranca/2026-12-08-wave0-serve-caminho-absoluto.md
grep -q "Residual" docs/seguranca/2026-12-08-wave0-serve-caminho-absoluto.md
```

## Wave 1 — Implementação
> Dependencies: Wave 0 auditada. Decisão: docs/adr/ADR-2026-12-08-trackfw-serve-nao-expoe-o-home-nem-responde-a-outra-origem-id-de-adr-global-com-til-sem-cors-e-host-validado.md.
> ML-1A e ML-1B são sequenciais, porque os dois editam `internal/serve/api_chain.go` e `internal/serve/api_file.go`.

### ML-1A — Sem CORS e `Host` validado (apolo-tf)
**Status:** ✅ Done
**Decisão:** ADR-2026-12-08, D3 e D4.
**Files affected:**
- `internal/serve/serve.go`, `internal/serve/api_board.go`, `internal/serve/api_chain.go`, `internal/serve/api_file.go`,
  `internal/serve/api_metrics.go` e `internal/serve/api_attention.go`;
- testes novos em `internal/serve/serve_host_test.go`;
- testes existentes em `internal/serve/*_test.go` que afirmem o cabeçalho CORS. Liste no relatório cada um que tocar.

**Actions:**
1. Remover `setCORSHeaders` e todas as chamadas.
2. Envolver o mux de `Start` num middleware que valida `r.Host`:
   - tirar a porta com `net.SplitHostPort`, ou o host inteiro se não houver porta;
   - tirar os colchetes de IPv6;
   - aceitar se for literal IP (`net.ParseIP`), `localhost`, ou `strings.EqualFold` com o `--host` do bind;
   - qualquer outro valor recebe 403 com o corpo fixo `forbidden host\n`, sem eco do valor.
   - Extraia o middleware numa função testável, por exemplo `hostGuard(bindHost string, next http.Handler)`.
3. Nenhuma outra mudança de comportamento.

**Acceptance criteria:**
- [x] teste: `Host: evil.example:4080` → 403 em `/`, `/static/app.js` e nos 5 `/api/*`
- [x] contra-braço: `localhost:4080`, `127.0.0.1:4080`, `[::1]:4080` e o `--host` explícito (ex.: `meu-host.lan`) → 200 em
      `/api/board`
- [x] teste: nenhuma resposta de `/api/*` tem `Access-Control-Allow-Origin`
- [x] braço de mordida: sem o middleware, o teste do `evil.example` reprova (medido e revertido)
- [x] todo teste novo declara no relatório, em uma frase, a conclusão que afirma

**Auditoria (zeus):**
- Li o diff. `newMux` e `newHandler` foram extraídos, e `Start` serve o handler já com o guard.
- Sonda no binário, com o projeto em scratch e `HOME` isolado:
  - `Host: evil.example` → 403;
  - `localhost` e `127.0.0.1` → 200;
  - 0 cabeçalhos `Access-Control-*`.
- Teste de mordida relatado pelo executor: sem o guard, os 7 subtestes reprovam.

### ML-1B — id de ADR global com `~` e drawer seguro (apolo-tf)
**Status:** ✅ Done
**Dependencies:** ML-1A auditado.
**Decisão:** ADR-2026-12-08, D1 e D2.
**Files affected:**
- `internal/serve/api_chain.go` e `internal/serve/api_file.go`;
- um arquivo novo para a função de id compartilhada, se for mais claro: `internal/serve/fileid.go`;
- testes em `internal/serve/api_chain_test.go`, `internal/serve/api_file_test.go` e `internal/serve/fileid_test.go`;
- `docs/cli-parity.md`: seção "Outra origem e caminho do home" (zeus).

**Actions:**
1. A função de id recebe o caminho léxico do `WalkDir` e o home, nas duas formas: `UserHomeDir` e `EvalSymlinks`.
   - Em forma `/`, o prefixo do home vira `~`.
   - No Windows a comparação usa `EqualFold`.
   - Caminho de projeto continua relativo, como hoje.
   - O home deve ser injetável no teste. Não leia o `HOME` real da máquina dentro do teste.
2. `scanChainDir` aplica a função a `nodes[].id`, `edges[].from` e `edges[].to`. O `edges[].to` absoluto, ou com `~`,
   casa o nó.
3. Ramo novo no `fileHandler`, para o `path` que começa com `~/`:
   - enumerar `WalkADRFilePaths` de cada `adr_dirs` global, por requisição;
   - montar `{id → caminho}` com a mesma função e exigir chave exata;
   - `EvalSymlinks(caminho)` contido em `EvalSymlinks(raiz)`;
   - se não casar, 404 com o corpo atual.
   - Os diretórios globais não entram em `buildAllowedDirs`.

**Acceptance criteria:**
- [x] canário com `HOME` em `t.TempDir()`: nenhum campo `id`, `from` ou `to` do `/api/chain` contém o home, nas duas
      formas. A verificação decodifica o JSON e não faz grep no texto cru
- [x] contra-braço: o ADR global aparece como `~/...`, e a aresta REQ→ADR global existe, tanto com o vínculo escrito com
      `~` quanto com o caminho absoluto
- [x] `/api/file?path=~/<id enumerado>` → 200 com o conteúdo
- [x] `/api/file?path=~/<arquivo não ADR do mesmo dir>` → 404
- [x] `/api/file?path=~/<ADR-x.md symlink para fora>` → 404, quando o sistema permitir symlink
- [x] braço de mordida: sem a compressão, o canário reprova (medido e revertido)
- [x] todo teste novo declara no relatório, em uma frase, a conclusão que afirma

**Auditoria (zeus):**
- **Sonda A/B,** com o mesmo canário (`HOME` isolado, `adr_dirs` com `~/canary-adrs`, REQs com vínculo `~` e
  absoluto), rodada no binário da `origin/main` e no da branch:
  - **main:** 3 campos vazam o home. O vínculo escrito com `~` aponta para um id que não existe, então a aresta se
    perde. O `/api/file` do ADR global responde 403.
  - **branch:** 0 vazamentos. O id é `~/canary-adrs/...`, e as duas arestas casam o nó. O `/api/file` do ADR responde
    200 com o conteúdo; `notes.txt`, o symlink para `/etc/hosts` e `~/../etc/hosts` respondem 404.
- Essa sonda é a prova de mordida do canário. O teste `TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress` não
  morde o handler, só chama a função com `homes=nil`. Encaminhado à revisão de qualidade (ML-2B).
- Executor declarou: `check-ref-separator-portability.sh`, `check-adr-enumeration-single-point.sh` e
  `check-serve-api-file-security.sh` rc=0.

**Wave gates:**
```bash
go build ./...
go vet ./...
go test ./internal/serve/ ./internal/commands/
go test ./internal/integrations/ ./internal/winskips/ ./internal/pathguard/
```

## Wave 2 — Revisão independente
> Dependencies: Wave 1 completa.
> ML-2A e ML-2B escrevem arquivos distintos e rodam em paralelo. O red team mede um binário fixado, copiado antes do
> despacho, porque as mutações do ML-2B alteram a árvore.

### ML-2A — Red team (hades-tf)
**Status:** ✅ Done
**Files affected:** `docs/seguranca/2026-12-08-red-team-serve-caminho-e-origem.md` (novo)
**Acceptance criteria:**
- [x] tentativas de contorno medidas no binário fixado, com rc por tentativa:
  - `Host`: grafias (caixa, ponto final `localhost.`, IPv6 com zona `%`, `0x7f.1`, decimal `2130706433`, vazio, sem
    porta, porta diferente, `localhost.evil.example`, `evil.example` com `X-Forwarded-Host`, absolute-form
    `GET http://evil/ HTTP/1.1`);
  - CORS: preflight `OPTIONS`;
  - `/api/file` com `~`: `~user/`, `~//`, `~/./`, `%2e%2e`, barra invertida, NUL, caixa diferente no macOS, symlink
    de diretório no meio do caminho, ADR global que é symlink para um ADR legítimo de outro `adr_dir`;
  - id: home com barra final, home como symlink, `adr_dir` igual ao próprio home (`~`), home vazio no ambiente;
  - colisão entre o id `~/...` e um caminho local de projeto que comece com `~`.
- [x] todo achado tem severidade e correção proposta, ou é residual declarado com o motivo

**Auditoria (zeus):** aprovado com ressalvas, com mais de 35 vetores e D1 a D4 íntegras.
- **M-05 (MÉDIO):** com `adr_dirs: [~]`, um `ADR-x.md` no home que seja symlink para `~/.ssh/id_rsa` passa, porque a
  contenção usa o próprio home como raiz. O Hades propôs residual. Recusei: o defeito é conhecido, a correção é barata
  e entra no ML-2C (o alvo resolvido também precisa ser `ADR-*.md` regular).

### ML-2B — Revisão de qualidade (hefesto-tf)
**Status:** ✅ Done
**Files affected:** `docs/qualidade/2026-12-08-revisao-serve-caminho-e-origem.md` (novo)
**Acceptance criteria:**
- [x] cada teste novo do ML-1A e do ML-1B confrontado com a frase de reconciliação do relatório, inclusive
      `TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress`, que a auditoria marcou como suspeito de ser decorativo
- [x] mutação manual dos pontos de decisão, revertida no fim; cada uma reprova ao menos um teste:
  - tirar o `hostGuard`;
  - aceitar prefixo de host;
  - tirar a compressão em `edges[].to`;
  - tirar a contenção `EvalSymlinks`;
  - aceitar arquivo não enumerado no ramo `~/`

**Auditoria (zeus):** aprovado com achados. As 5 mutações obrigatórias morreram. Duas extras sobreviveram:
- M2b: `HasPrefix("localhost")`;
- M7: `From` sem compressão.

O F6 foi conferido no código. `ExpandPath` usa `homedir.Dir()`, que lê o `HOME` primeiro no Windows. `productionHomes`
usa `os.UserHomeDir()`, que lê o `USERPROFILE`. A causa é a mesma desta REQ e entra no ML-2C.

### ML-2C — Corretivo da Wave 2 (apolo-tf)
**Status:** ✅ Done
**Origem:** M-05 do ML-2A; F1 a F12 do ML-2B.
**Files affected:**
- `internal/serve/fileid.go` e `internal/serve/api_file.go`;
- `internal/serve/api_chain_test.go`, `internal/serve/api_file_test.go`, `internal/serve/fileid_test.go` e
  `internal/serve/serve_host_test.go`;
- `internal/serve/api_chain.go` (F9 e F10);
- `internal/serve/api_board.go`: só `gofmt` na struct `boardItem`, sem mudança de comportamento.

**Actions:**
1. **F6:** `productionHomes` também inclui `homedir.Dir()`, o mesmo de `config.ExpandPath`, com a forma `EvalSymlinks`,
   sem repetição. Teste com `HOME != USERPROFILE`, a mesma divergência do Git Bash no Windows. Se o `homedir` usar
   cache, use `homedir.Reset()` ou `DisableCache` no teste e explique.
2. **M-05:** no ramo `~/`, o alvo resolvido por `EvalSymlinks` precisa ser um arquivo regular cujo basename casa
   `ADR-*.md`, além da contenção atual. Teste com `adr_dirs: [~]` e `ADR-escape.md` apontando para `~/.ssh/id_rsa`,
   que deve dar 404. Contra-braço: um symlink `ADR-a.md` apontando para `ADR-b.md`, no mesmo dir, dá 200.
3. **F1:** remover `TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress` ou trocar por uma mordida no handler.
4. **F2:** o `EdgeStillResolvesWithPortableReference` fica independente de `TMPDIR` dentro de `HOME`, com um home falso
   fora do projeto.
5. **F3/F7-M7:** a fixture do canário ganha um vínculo saindo do ADR global, para o `edges[].from` do nó global ser
   afirmado.
6. **F4:** o traversal discrimina: um `ADR-secret.md` canário fora do `adr_dir` global, buscado com
   `~/canary-adrs/../ADR-secret.md`, dá 404 sem o canário no corpo.
7. **F5:** `localhost.evil.example:4080` entra como `Host` bloqueado.
8. **F7:** braço de mordida do teste de CORS: com o cabeçalho reposto, ele reprova. Medir e reverter.
9. **F8 a F12:**
   - `setFakeHome` vira um helper único;
   - nome da função de id: `fileIDForClient` ou equivalente;
   - a ordem de composição do `nodeID` e do `edges[].to` fica consistente;
   - teste para o ramo `!filepath.IsAbs`;
   - um caso da tabela com diferença de caixa, ou o comentário corrigido.

**Proibido:** fora de `internal/serve/`; `static/`; `docs/`, `.claude/` e `vault/`; escrita git; `make quality` e
`go test ./...`.

**Acceptance criteria:**
- [x] a mutação M2b (`HasPrefix("localhost")`) e a M7 (`From` sem compressão) passam a reprovar algum teste (medido e
      revertido)
- [x] M-05 dá 404 e o contra-braço dá 200
- [x] o teste do F6 reprova sem `homedir.Dir()` em `productionHomes` (medido e revertido)
- [x] `HOME=<x> TMPDIR=<x>/tmp go test ./internal/serve/` verde
- [x] todo teste novo declara no relatório, em uma frase, a conclusão que afirma

**Auditoria (zeus):**
- Diff lido. `go test ./internal/serve/` deu rc=0.
- As cinco mordidas relatadas têm a saída de FAIL citada: M2b, M7, F6, M-05 e F7.
- O `api_board.go` não estava no relatório. Conferi o diff: é só `gofmt`.
- Pendência que vira o ML-2D: `isADRBasename` copia `validator.isADRFileName`, e as duas podem divergir. É o mesmo
  padrão do M1 da REQ-2026-11-24.

### ML-2D — Predicado de nome de ADR com fonte única (apolo-tf)
**Status:** ✅ Done
**Files affected:**
- `internal/validator/validator.go`: exportar `IsADRFileName`, atualizando os usos internos;
- `internal/validator/` em qualquer outro arquivo que chame `isADRFileName`;
- `internal/serve/api_file.go`: remover `isADRBasename` e usar `validator.IsADRFileName`.
- `internal/serve/api_file_test.go`, `internal/validator/validator_adr_prefix_test.go` e
  `internal/commands/adr_prefix_e2e_test.go`: só comentários com o nome novo (os dois últimos editados pelo zeus).

**Acceptance criteria:**
- [x] `grep -rn 'func isADRBasename\|func isADRFileName' internal/` sai vazio
- [x] `go test ./internal/serve/ ./internal/validator/` verde

**Auditoria (zeus):**
- Quatro comentários ainda citavam `isADRFileName`. Corrigi os quatro: são só comentários, sem efeito em runtime.
- `grep isADRFileName\|isADRBasename internal/` sai vazio, e nenhum script fixa o nome antigo.
- `go test ./internal/serve/ ./internal/validator/` deu rc=0.
- O `gofmt -l` de `validator.go` já acusava na `origin/main`, então não é efeito desta branch.

**Wave gates:**
```bash
test -f docs/seguranca/2026-12-08-red-team-serve-caminho-e-origem.md
test -f docs/qualidade/2026-12-08-revisao-serve-caminho-e-origem.md
go build ./...
go vet ./...
go test ./internal/serve/ ./internal/commands/
go test ./internal/integrations/ ./internal/winskips/ ./internal/pathguard/
```

## Wave 3 — Gate final
> Dependencies: Wave 2, com achados corrigidos ou declarados.

### ML-3A — `make quality` e CI (zeus)
**Status:** ✅ Done
**Files affected:**
- `vault/notes/serve-home-tem-duas-fontes-e-adr-dir-no-home-exige-filtro-de-alvo-2026-12-08.md` (novo) e `vault/notes/index.md`;
- `docs/agents-working-context/20261208T220000Z-zeus-fim-serve-home-e-outra-origem.md` (novo).

**Acceptance criteria:**
- [x] `make quality` rc=0 com a máquina ociosa, lendo o log inteiro (3304 linhas; falsify 365 OK / 0 FAIL)
- [x] CI verde no PR #717, inclusive `windows-full-suites` (24/24)

**Wave gates:**
```bash
go build ./...
./bin/trackfw validate
```
