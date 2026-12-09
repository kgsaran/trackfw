# serve: a pasta pessoal tem duas fontes, e `adr_dirs: [~]` exige filtro no alvo do symlink

> Data: 2026-12-08 · REQ-2026-11-23 · ADR-2026-12-08 · ML-2C
> Fontes: `docs/qualidade/2026-12-08-revisao-serve-caminho-e-origem.md` (F6),
> `docs/seguranca/2026-12-08-red-team-serve-caminho-e-origem.md` (M-05)

## 1. Duas fontes para a pasta pessoal
- `config.ExpandPath` expande `~` com `homedir.Dir()` (go-homedir). No Windows, essa função lê o **`HOME`
  primeiro**.
- `os.UserHomeDir()` lê o **`USERPROFILE`** no Windows.
- No Git Bash, `HOME` e `USERPROFILE` podem ser diferentes. Se o código que **comprime** o caminho para `~` usar só uma
  das fontes, o caminho expandido pela outra não casa, e o home vaza de novo.
- **Regra:** quem comprime para `~` precisa aceitar as duas fontes, e o `EvalSymlinks` de cada uma, porque no macOS
  `/var` aponta para `/private/var`. Ver `productionHomes()` em `internal/serve/fileid.go`.
- No macOS e no Linux as duas fontes coincidem. O teste força a divergência por um seam (`osUserHomeDir`).

## 2. Contenção por raiz não basta quando a raiz é o home
- O `/api/file` exige que o alvo real do symlink fique **dentro do `adr_dir`**.
- Com `adr_dirs: [~]`, a raiz é o próprio home, e `ADR-x.md → ~/.ssh/id_rsa` passa na contenção.
- **Regra:** além da contenção, o alvo resolvido tem de ser um arquivo regular com nome `ADR-*.md`
  (`validator.IsADRFileName`).
- Um symlink entre dois ADRs continua funcionando.

## 3. A sonda do `serve` precisa de `exec`
`(cd P && exec env HOME=... trackfw serve ...) & PID=$!`

Sem o `exec`, o `$!` é o PID do subshell, e o `kill $PID` deixa o `serve` vivo. Medido em 2026-12-08: sobraram dois
processos.
