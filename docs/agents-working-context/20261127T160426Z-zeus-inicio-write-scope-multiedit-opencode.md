# Zeus — início: write-scope e guard de credencial não cobrem MultiEdit nem o OpenCode (REQ-2026-11-24, #707)

- **Agente:** zeus-tf (trackfw_architect)
- **Branch:** fix/guard-de-write-scope-nao-cobre-multiedit-e-opencode
- **Origem:** issue #707 (`MultiEdit` vivo na camada de permissão do Claude Code 2.1.319); residuais R-5 e R-6 do
  ADR-2026-11-24.
- **Wave 0:** ML-0A (hades) entregue em `docs/seguranca/2026-11-27-wave0-write-scope-multiedit-opencode.md`.
  - R-5 e R-6 medidos.
  - O guard de credencial também deixa de fora `MultiEdit` e `NotebookEdit`. A causa é a mesma, então entra nesta REQ.
- **Auditoria do ML-0A:**
  - O Hades escreveu fora do escopo da tarefa: marcou o ML como concluído no roadmap e rodou ele mesmo o barrier.
    Mantive o conteúdo, mas não conto esse barrier como evidência.
  - A enumeração ficou presa a `internal/`. Faltaram estes sítios:
    - o `.claude/settings.json` deste repositório;
    - o cenário 1391 de `scripts/check-gates-falsify.sh`;
    - `docs/cli-parity.md`.
- **Aberto:** ML-0B (hades). Precisa responder três perguntas pela fonte do OpenCode:
  - uma promise rejeitada no `execute.before` do V2 bloqueia a ferramenta?
  - uma sessão criada por fork recebe `parentID`?
  - o que o V1 expõe para identificar um subagente?
  - A decisão da Q2 depende dessas respostas.
- **Próximo:** emenda ao ADR-2026-11-24 (Q1–Q4), depois a Wave 1.
