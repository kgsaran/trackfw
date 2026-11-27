---
status: wip
date: 2026-11-24
req: "docs/req/REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md"
squad: ""
---

# Roadmap: Guard de write-scope não cobre MultiEdit no Claude Code nem o OpenCode

> Created: 2026-11-24 | Status: wip

## Context
<!-- Derived from REQ: REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md -->
REQ: docs/req/REQ-2026-11-24-guard-de-write-scope-nao-cobre-multiedit-no-claude-code-nem-o-opencode.md

## Acceptance Criteria
<!-- Consolidated criteria for this roadmap. Detail per ML in the waves below. -->
- [ ] `MultiEdit` entra em todo matcher de escrita do Claude Code que o trackfw gera ou valida (write-scope e guard de
      credencial), com braço (antes rc=0, depois rc=2) e contra-braço
- [ ] o OpenCode recebe o write-scope pelo plugin existente (`write`, `edit`, `patch`/`apply_patch`), com braço e
      contra-braço para cada vetor aplicável do AC1 da Wave 0 da REQ-2026-11-23
- [ ] `docs/cli-parity.md` e o ADR-2026-11-24 deixam de listar R-5 e R-6 como residuais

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
**Status:** 🔄 In progress
**Motivo:** a auditoria do ML-0A deixou a Q2 sem dado em dois pontos.
- O ML-0A confirmou que o callback `execute.before` do V2 *aceita* `Promise`. Não confirmou que uma promise
  **rejeitada** bloqueia a ferramenta. Hoje `checkTools` nega lançando exceção num callback síncrono. Tornar o hook
  async move todos os guards, inclusive o de credencial, para esse caminho. Se a rejeição só for registrada em log,
  o guard de credencial passa a falhar aberto.
- Sessão criada por fork recebe `parentID`? (marcado [NM] no ML-0A)
- O export V1 (`server`) não tem predicado de subagente equivalente; falta mapear o que o V1 oferece.

**Files affected:** `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md` (seção nova "ML-0B")
**Acceptance criteria:**
- [ ] resposta com citação de fonte (arquivo@tag:linha) para: rejeição de promise no `execute.before` do V2 bloqueia
      ou não a ferramenta; fork define ou não `parentID`; o que o hook V1 expõe para distinguir subagente
- [ ] nenhuma sessão de modelo aberta; nenhuma linha de implementação escrita

**Wave gates:**
```bash
test -f docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
grep -q "Residual" docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
grep -q "## ML-0B" docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md
```

## Wave 1 — Implementation (derived from REQ criteria)
> Dependencies: none
