## [Zeus / Claude Code] — 2026-12-31 — REQ-2026-12-30, actions por SHA (#720): concluída

- **Entregue (PR #725, `be4087b5`):** templates e workflows deste repositório com `uses:` por SHA; tabela única em
  `internal/generators/action_pins.go`; `pip install` do `release.yml` por versão e hash; Dependabot para `github-actions` e `pip`.
- **Como atualizar um pin:** `docs/cli-parity.md`, seção "Actions fixadas por SHA". O PR do Dependabot para `checkout` ou
  `setup-go` fica vermelho até a tabela ser atualizada.
- **Para a nota de release:** o doctor acusa `scaffold-divergent` em quem ainda tem `@v7`, até rodar `trackfw update`.
- **Pendente:** #724 (GoReleaser em `version: latest`), de preferência antes da próxima tag. Os passos de publicação do
  `release.yml` só rodam com tag e ainda não foram exercitados com esta mudança.
