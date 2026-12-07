# Geradores: o merge de hook só anexa no primeiro envelope; o dedup tem que vir depois

> Data: 2026-12-07 · REQ-2026-11-24 (#707) · ML-1A2, ML-2C
> Fontes: `docs/seguranca/2026-11-27-red-team-write-scope-multiedit-opencode.md` (F2),
> `docs/qualidade/2026-11-27-revisao-write-scope-multiedit-opencode.md` (M2)

## O sintoma
O `.claude/settings.json` sai do **primeiro** `trackfw update` com o mesmo guard em dois grupos de mesmo matcher. O
segundo `update` converge. Não abre brecha, porque o guard fica duplicado e não ausente. Mas a primeira passada não é
idempotente.

## A causa
`mergeClaudeHookArray(arr, matcher, cmd)` procura o **primeiro** envelope com o matcher e anexa o comando nele, sem
olhar os envelopes seguintes de mesmo matcher.

Dois grupos com o mesmo matcher aparecem por renomeação de matcher:
- `Bash` → `Bash|PowerShell`;
- `Write|Edit` e `Write|Edit|NotebookEdit` → `Write|Edit|MultiEdit|NotebookEdit`.

Também aparecem por edição manual. Exemplo: o grupo 1 tem git-branch e o grupo 2 tem credential. O merge anexa
credential no grupo 1, e agora há dois.

O dedup D13 (`migrateDedupGuardInNestedArray`) rodava só **antes** dos merges. Por isso não via o duplicado que o
próprio merge criava.

## A correção
`deduplicateGuardEnvelopes(hooks)` em `internal/generators/agentfiles.go` roda **depois do último**
`mergeClaudeHookArray`. Ela cobre todo par (matcher, guard) que o gerador emite: shell × credential e git-branch,
`Read` × credential, escrita × credential e write-scope, em Pre e Post.

## 🔴 Para quem mexer aqui
- Guard ou matcher novo no gerador → acrescente o par em `deduplicateGuardEnvelopes`. Não basta o dedup pré-merge.
- O ML-1A2 corrigiu só o par de escrita, e o red team achou o mesmo defeito no par shell. Corrigir um par só deixa os
  outros vivos.
- Teste de regressão: `TestInjectClaudeHooks_Separate*` afirma o resultado depois de **uma** chamada, com dois
  grupos separados e nas duas ordens.
