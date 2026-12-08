---
status: wip
date: 2026-11-23
req: "docs/req/REQ-2026-11-23-trackfw-serve-expoe-caminho-absoluto-de-adr-global-no-api-chain.md"
squad: "hades-tf, apolo-tf, hefesto-tf"
---

# Roadmap: trackfw serve expõe caminho absoluto de ADR global no /api/chain

> Created: 2026-11-23 | Status: wip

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
- [ ] nenhuma resposta de `/api/*` do `trackfw serve` contém caminho absoluto do home, com braço e contra-braço medidos
      com canário
- [ ] o painel de cadeia continua resolvendo os vínculos entre ADR, REQ e roadmap, inclusive para ADR global
- [ ] varredura dos demais endpoints e saídas do `serve` pelo mesmo mecanismo, com a lista fechada
- [ ] `make quality` rc=0 e CI verde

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
> Dependencies: Wave 0 auditada e ADR com a decisão do id. O detalhe dos MLs é escrito depois da Wave 0.

## Wave 2 — Revisão independente
> Dependencies: Wave 1. Red team (hades-tf) e revisão de qualidade (hefesto-tf).

## Wave 3 — Gate final
> Dependencies: Wave 2, com achados corrigidos ou declarados. `make quality` com a máquina ociosa e CI verde.
