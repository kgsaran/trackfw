## [Zeus / Claude Code] — 2027-01-01 — REQ-2027-01-01, GoReleaser em versão exata (#724): concluída

- **Entregue (PR #729, `aeaeb30c`):** `.tool-versions` fixa o GoReleaser 2.20.6; job `goreleaser-snapshot` no `quality.yml`, no
  `needs` do `parity`; workflow semanal "GoReleaser update notice"; teste `internal/generators/goreleaser_pin_test.go`.
- **Como subir a versão:** PR que altere só o `.tool-versions` (`docs/cli-parity.md`).
- **Achado do CI:** o GNU tar recusa pacote com bytes a mais e o bsdtar aceita. O script confere o checksum antes de extrair.
- **Pendente:** #730 (v2.20.7 disponível), aberta pelo próprio aviso. A publicação só roda com tag e ainda não foi exercitada
  com as mudanças de #720 e #724.
