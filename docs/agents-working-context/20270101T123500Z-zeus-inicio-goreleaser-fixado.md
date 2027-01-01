## [Zeus / Claude Code] — 2027-01-01 — GoReleaser em versão exata (#724): início

- **Branch:** `fix/goreleaser-do-release-em-versao-exata`
- **REQ:** `docs/req/REQ-2027-01-01-goreleaser-do-release-em-versao-exata-testada-no-pr-e-com-aviso-de-versao-nova.md`
- **Decisão do KG (2027-01-01):** v2.20.6 no `.tool-versions`, release simulado no PR, aviso por issue e teste contra `latest`.
- **Medido:** `goreleaser check` sai com rc=2 na v2.20.6 por causa do `brews` obsoleto; o release simulado sai com rc=0.
- **Waves:** 0 (Hades), 1 (Ares, dois MLs em paralelo), 2 (Hades), 3 (fechamento).
- **Depois do merge:** executar o aviso à mão; ele deve abrir a issue da v2.20.7 (AC7).
