# OpenCode: como saber se a chamada vem de subagente (V2, fork e V1)

> Data: 2026-11-27 · REQ-2026-11-24 (#707) · ML-0A e ML-0B da Wave 0
> Fonte: `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md`, seções 1.6 e ML-0B

## O problema
O write-scope congela a maior parte dos caminhos só para subagente. O critério é ter `agent_id` no payload. O plugin
do OpenCode não manda `agent_id`. Sem ele, cada chamada vira sessão principal, e o congelamento quase inteiro some.

## O que a fonte do OpenCode v2.3.2 mostra
- **`mode` não serve.** Ele é atributo de *definição*. Um agente com `mode: "all"` pode ser despachado como subagente.
- **O sinal é a sessão**, e a cadeia tem três elos:
  - `execute.before` recebe `event.sessionID`;
  - `ctx.session.get(id)` devolve `Session.Info`;
  - a ferramenta `subagent` cria a sessão filha com `parentID`.
- **O fork também grava `parentID`** (`core/src/session.ts:379-382`). Por isso `parentID != null` sozinho confunde
  fork com subagente. Só o fork tem o campo `fork`.
  - **Predicado V2:** `parentID != null && fork == null`.
- **Hook async é seguro no V2.**
  - O adaptador envolve o callback em `Effect.tryPromise` (`plugin/src/promise/adapter.ts:693-699`).
  - Uma promise rejeitada bloqueia a ferramenta, como o throw síncrono.
- **O loader do V2 ignora o export `server`** (`core/src/plugin/module.ts:81-93`).

## 🔴 Armadilha
O "`server` é código morto" vale **só sob o V2**. O OpenCode 1.x continua publicado (`opencode-ai`, 1.19.x), e o
plugin do trackfw atende os dois formatos (`docs/portabilidade/2026-11-19-opencode-contrato-de-plugin.md`).
- No V1, `SessionV1.Info` tem `parentID` e não tem `fork`. Fork e subagente são indistinguíveis.
- O ML-0B tratou o V1 como hipotético. Não é.

Ligações: ADR-2026-11-24 Emenda 1 (E5) · [[opencode-write-scope-lowercase-e-credential-write-edit-2026-11-19]]
