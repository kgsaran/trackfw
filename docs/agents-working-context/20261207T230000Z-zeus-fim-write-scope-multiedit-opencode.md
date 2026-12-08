# Zeus — fim: write-scope e guard de credencial cobrem MultiEdit; write-scope no OpenCode (REQ-2026-11-24, #707)

- **Agente:** zeus-tf (trackfw_architect)
- **Branch:** fix/guard-de-write-scope-nao-cobre-multiedit-e-opencode · **PR:** #713 (rascunho, CI 24/24 verde)
- **Entregue:**
  - `MultiEdit` no write-scope e no guard de credencial do Claude Code. A fonte única do matcher é
    `guardforms.WriteScopeMatcher`.
  - Migração pelo `update`, sem guard duplicado já na 1ª passada: `deduplicateGuardEnvelopes` cobre todos os pares.
  - Mensagem "outdated matcher" no validador.
  - Write-scope no plugin do OpenCode:
    - por alvo de patch, com N5;
    - predicado de subagente no V2 e no V1;
    - falha fechado.
- **Waves:**
  - Wave 0: modelo de ameaças.
  - Wave 1: implementação.
  - Wave 2: red team e qualidade, que geraram o corretivo ML-2C.
  - Wave 3: `make quality` rc=0, e o ML-3B corrigiu a asserção do arm43 no Windows.
- **Residual declarado:** Rd-F1, grafias alternativas de `MultiEdit`.
- **Incidente:** o Hades rodou um `trackfw update` na raiz do repo, porque um `cd` de uma chamada anterior não
  persistiu. Os três arquivos de regras foram restaurados com a confirmação do KG, e a lição foi para a memória do
  zeus.
- **Vault:** `generators-merge-de-hook-so-anexa-no-primeiro-envelope-2026-12-07`.
- **Pendente:**
  - o KG tira o PR #713 do rascunho e faz o merge;
  - depois do merge, PR de fechamento: REQ Done, roadmap em `done/`, issue #707. O texto do comentário passa pelo KG
    antes.
