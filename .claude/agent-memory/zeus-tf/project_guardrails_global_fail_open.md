---
name: guardrails-global-fail-open
description: ~/.claude/hooks/pretooluse-guardrails.sh devolvia permissionDecision "block" (inválido) e nunca bloqueou nada até 2026-12-22; agora deny/ask valem de verdade
metadata:
  type: project
---

O hook global `~/.claude/hooks/pretooluse-guardrails.sh` (do KG, não do trackfw) emitia
`permissionDecision: "block"`. Valores válidos: allow|deny|ask|defer. Saída inválida = erro de hook
= comando passa (fail-open). Corrigido em 2026-12-22: irreversíveis → `deny`; redirect absoluto e
sudo → `ask`, com exceção para `/tmp/claude-*`, `/private/tmp/claude-*` e `/dev/null`.

**Why:** o KG viu "Hook JSON output validation failed" num `trackfw push > /private/tmp/...` e
perguntou se o trackfw tinha introduzido; não — o trackfw não gera nem toca esse arquivo.

**How to apply:** o casamento é por texto do comando inteiro. Comando que só *contém* a string
(ex.: caso de teste com `git push --force`, `rm -rf`) é negado — ponha esses textos num script
em arquivo. Erro "Hook JSON output validation failed" → olhe primeiro os hooks globais em
`~/.claude/settings.json`, não o trackfw. Backup do original no scratchpad da sessão de 12-22.
