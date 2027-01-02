# Wave 0 — GoReleaser 2.20.6 para 2.20.7 (issue #730)

> 2027-01-02 · hades-tf · ML-0A. Só a troca de versão; o mecanismo está em `2027-01-01-wave0-goreleaser-fixado.md`.
> Nada do GoReleaser foi executado. Nenhuma linha de implementação escrita.
## 1. Enumeração

`git grep -n -E "2\.20\.(6|7)|goreleaser"` e `git grep -l -E "2\.20\.(6|7)"`.

- Único valor operativo: `.tool-versions:1`, lido por `release.yml` e `quality.yml` (job `goreleaser-snapshot`) via
  `version-file`, e por `scripts/goreleaser-update-notice.py` (`read_pinned`).
- `goreleaser_pin_test.go:534-554` e o autoteste do script (`:259-383`) usam `2.20.6`/`2.20.7` como dados próprios. O
  teste lê o arquivo real só para validar a forma `X.Y.Z`.
- `check-goreleaser-snapshot.sh` tira a versão de `dist/metadata.json` e confere os checksums do próprio `dist`: não há
  hash fixado, então mudança de bytes do `tar.gz` não reprova.
- Restante: documentos de governança e uma nota do vault (exemplo histórico). Lista fechada: só `.tool-versions` muda.

## 2. Procedência

| Verificação | Resultado |
|---|---|
| `gh api .../releases/tags/v2.20.7` | `immutable: true`, não é draft nem pré-release, publicada 2026-12-22, autor `github-actions[bot]`; é a `latest` |
| Tag | anotada `b9c385fe`, assinatura `verified: true`, aponta para o commit `e30a3e02f04f0ee596546ab8b78932ee714721b7` |
| `sha256` de `goreleaser_Linux_x86_64.tar.gz` | `64e922d54505a8ac65e01b8d494833092c28310c49f4601a41a9d5bc7cda8553`: igual ao `checksums.txt` e ao digest da API |
| `gh release verify` e `verify-asset` (tarball, `checksums.txt`) | rc=0 |
| `gh attestation verify` no tarball | rc=0, SLSA provenance v1, SAN `release.yml@refs/tags/v2.20.7`, commit `e30a3e02`, runner do GitHub |
| `gh attestation verify` no `checksums.txt` | 404: sem proveniência SLSA; tem só o bundle cosign, **não verificado** (sem `cosign`; instalar está fora do escopo) |
| `gh api repos/goreleaser/goreleaser/security-advisories` | nenhum advisory alcança a 2.20.7; o mais recente (GHSA-5gw7-cgm7-rvfg) afeta até a 2.20.5 |

A base global (`gh api advisories?affects=...`) devolveu vazio também para a 2.20.5, que é afetada: **não serve de
evidência**; vale a lista do repositório.

## 3. Diferença v2.20.6..v2.20.7

`gh api .../compare`: 35 commits, todos com assinatura verificada, 130 arquivos.

| Nosso uso | Mudança | Efeito aqui |
|---|---|---|
| `archives` | `archive.go`: grava binários em ordem estável | nenhum: um binário por pacote |
| `checksum` | `checksums.go`: `O_EXCL` só em checksum dividido (`splitChecksum`) | nenhum: usamos arquivo único |
| `brews` | `brew.go`: escapa `#$` e `#@`; templates com `<<~'EOS'` em `caveats` | nenhum: descrição sem `#`, sem `caveats` |
| `git` | `getURL` usa `git.RemoteURL` (`LC_ALL=C`) | mesmo resultado com `origin` presente |
| `release`, `extra_files` | nenhum arquivo dessas pastas no diff | nenhum |
| `builds` | `buildtarget/target.go`: só `mipsel`/`mips64el` | nenhum |
| `go.mod` | Go 1.27.5 e bumps; no nosso caminho, `klauspost/compress` 1.20.5→1.21.0 e `pgzip` 1.3.0→1.3.1 | bytes do `tar.gz` podem mudar; o binário do trackfw usa o Go do nosso `go.mod` |

**E-mail de autor (commit `9296dd1c`, #7432): não aparece nas notas** (a frase da REQ só vale para `use: github`):

- A mudança está em `internal/client/github.go` (`Changelog`), alcançada só por `use: github` (`changelog.go:367-381`).
- Sem `use:`, roda `gitChangeloger`; o formato padrão é `{{ .SHA }} {{ .Message }}` (`changelog.go:55-66`).
- `decode()` (`changelog.go:571-595`) carrega o e-mail no `Item`, como antes, mas o formato não o referencia.
- `grep` no tarball da tag não acha outro sítio que atribua `Changelog.Use` ou `Changelog.Format`.
- `changelog.go` não está no diff. As notas publicadas v11.9.1–v11.9.3 não têm e-mail.

## 4. Falsificação nos dois sentidos

Medido em cópia por `git archive` no scratchpad.

| Sabotagem ou caso | Quem pega | Resultado |
|---|---|---|
| `latest` | `go test -run GoReleaser` | reprova |
| `2.20.99` (inexistente) | teste Go **passa**; no PR, só o download da action barraria (o aviso é semanal e não é gate de PR) | `--dry-run` rc=1 ("ausente da lista"); download **não medido** |
| `2.20.5` (rebaixamento) | teste Go **passa** | ver resíduo |
| linha não trocada (`2.20.6`) | só o `grep -qx` do gate do ML-1A | ver abaixo |
| troca correta `2.20.7` (falso positivo) | teste Go `ok`; autoteste 28/28; `--dry-run` rc=0 | não é rejeitada |

**O critério "o `--dry-run` não anuncia a v2.20.7" não discrimina.** Antes da troca ele já não anuncia ("v2.20.7 ja tem
issue do github-actions[bot]"). Aceitar na Wave 1 só a saída `nenhuma versao estavel acima de v2.20.7`.

## Resíduo declarado

- **Rebaixamento ou revert é silencioso (baixo).** Para `2.20.6`, a issue #730, mesmo fechada, suprime o aviso da
  2.20.7 (`state=all`). Para `<= 2.20.5`, versão coberta por advisory, o teste Go passa (medido) e o release simulado deve passar (inferido). Depende de PR revisado. Os
  documentos de 2027-01-01 não declaram este caso.
- O CI não confere atestação nem `immutable` ao baixar; a medição acima vale porque a release é imutável.
- Não medido: assinatura cosign; execução da 2.20.7 e os 6 pacotes (AC3, evidência da Wave 2); publicação real
  (release, tap, changelog), que só a tag exercita.
- A diferença foi lida nos pontos que usamos e nas dependências declaradas, não no código das dependências.

## Veredito
**Liberar a Wave 1**: trocar só a linha do `.tool-versions`. Nenhum achado bloqueante.
