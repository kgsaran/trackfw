# GoReleaser no CI: `.tool-versions`, release simulado e `gh api --paginate`

> Data: 2027-01-01 | Issue #724, Waves 0 a 2

**`.tool-versions` lido pela `goreleaser-action` (v7.3.0):**
- `version-file` vence `version` sem avisar, e é resolvido a partir do `workdir`.
- Vale a primeira linha `goreleaser`. Qualquer texto é aceito (`latest`, `nightly`, faixa).
- O `trim()` do JavaScript remove o BOM (U+FEFF), e o `strings.Fields` do Go não. Com `<BOM>goreleaser latest` na primeira linha e
  `goreleaser 2.20.6` na segunda, a action usa `latest` e um verificador ingênuo em Go lê só a linha boa. O teste recusa
  qualquer byte fora de ASCII imprimível.

**Release simulado (`release --snapshot --clean`):**
- Sai com rc=0 mesmo sem os arquivos de `extra_files` (`install.sh`, `install.ps1`). Um teste Go confere que eles existem.
- `goreleaser check` sai com rc=2 por causa da chave `brews` obsoleta, com a configuração válida.
- `.config/goreleaser.yaml` vence `.goreleaser.yaml`.

**`actions/setup-go`:** `go-version` vence `go-version-file`.

**`gh api --paginate --slurp` (2.108.0):** erro HTTP ou conexão cortada no meio dá rc=1. Página 200 vazia, truncada ou com
objeto no lugar da lista dá **rc=0**. É preciso conferir o JSON, não só o rc.

**Relacionada:** [[linha-do-parser-yaml-nao-e-a-linha-do-split-2026-12-30]]
