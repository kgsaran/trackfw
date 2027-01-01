---
status: Accepted
date: 2027-01-01
author: "zeus-tf"
---

# ADR: GoReleaser do release em versão exata, testada no PR e com aviso de versão nova

> Date: 2027-01-01 | Status: Accepted

## Context
Issue #724. O `release.yml` roda o GoReleaser com `version: latest`. A `goreleaser/goreleaser-action` está fixada por SHA desde o
#720, mas ela só baixa e executa o programa. Cada tag usa a versão estável mais nova do momento, sem mudança no nosso código e
sem revisão. O job tem `contents: write` e o token do Homebrew, e os binários que ele gera vão para o npm e o PyPI sem
recompilação.

Medido:
- A última release nossa (2026-12-10) usou a v2.20.6. A v2.20.7 saiu em 2026-12-22.
- As releases do GoReleaser são imutáveis no GitHub (`immutable: true`).
- A action aceita `version-file` só para um `.tool-versions`. O `version-file` vence o `version` sem avisar. A primeira linha
  `goreleaser` vale, e um texto que não seja semver (`latest`, `nightly`, `~> v2`) é aceito.
- A action confere o `checksums.txt` da mesma release. Se não consegue baixá-lo, avisa e executa assim mesmo. Sem `cosign` no
  `PATH`, a assinatura não é conferida.
- Com a v2.20.6, sem token nenhum: `goreleaser release --snapshot --clean` sai com rc=0 e gera 6 pacotes, `checksums.txt` e a
  fórmula do Homebrew. O `goreleaser check` sai com **rc=2**, porque a chave `brews` está obsoleta.

## Decision
Aprovada pelo KG em 2027-01-01.

- **D1. Versão exata, num lugar só.** `.tool-versions` na raiz, com `goreleaser 2.20.6`. Todo passo com a `goreleaser-action` usa
  `version-file: .tool-versions` e não declara `version`.
- **D2. Teste no PR.** Um job do `quality.yml` roda `release --snapshot --clean` pela mesma action e pelo mesmo arquivo, e confere
  os pacotes gerados. O job entra no `needs` do `parity`, que já é obrigatório. Assim nenhuma configuração do GitHub muda.
- **D3. Sem `goreleaser check`.** Ele reprova hoje por causa do `brews`. O release simulado lê a mesma configuração e reprova se a
  chave deixar de existir. Ignorar o rc do `check` criaria um gate que nunca reprova.
- **D4. Aviso de versão nova.** Um workflow semanal abre uma issue quando há uma versão estável mais nova que a fixada, publicada
  há pelo menos 7 dias. A espera dá tempo para uma versão defeituosa ou comprometida ser retirada. Pré-release e nightly não
  contam. Não se abre uma segunda issue para a mesma versão. Só contam
  as issues abertas pelo próprio workflow: o repositório é público, e uma issue de terceiro não pode calar o aviso.
- **D5. Gate.** Um teste Go reprova `latest`, faixa, versão ausente ou duplicada, e um passo da action fora da forma do D1.

## Consequences
- Uma versão nova do GoReleaser só entra por um PR que altera o `.tool-versions` e passa pelo release simulado.
- Alguém ainda abre o PR: com o `GITHUB_TOKEN`, um PR aberto por workflow não dispara o CI.
- **Resíduo aceito:**
  - a publicação em si (GitHub, Homebrew) continua sem teste antes da tag. O release simulado também não confere os
    `extra_files`; por isso o teste Go confere que os arquivos existem;
  - o `cosign` não é instalado, então a confiança é na imutabilidade da release e no `checksums.txt`;
  - o GitHub desliga workflows agendados de repositório público depois de 60 dias sem atividade;
  - a chave `brews` está obsoleta; migrar muda a instalação pelo Homebrew e é outro trabalho.

## Alternatives Considered
- **O workflow abrir o PR sozinho:** o CI não rodaria nele, ou exigiria outra credencial.
- **Renovate:** um segundo robô ao lado do Dependabot, só para uma ferramenta.
- **Módulo Go auxiliar para o Dependabot:** a versão do manifesto teria de ser mantida igual à do workflow.
- **Passo manual no protocolo de release:** depende de memória e avisa na pior hora.
