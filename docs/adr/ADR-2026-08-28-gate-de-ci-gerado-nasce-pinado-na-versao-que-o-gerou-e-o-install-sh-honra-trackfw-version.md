---
status: Accepted
date: 2026-08-28
author: "trackfw_architect (Zeus)"
---

# ADR: Gate de CI gerado nasce pinado na versão que o gerou, e o `install.sh` honra `TRACKFW_VERSION`

> Date: 2026-08-28 | Status: Accepted

## Context

O workflow que o `trackfw init` gera instala a ferramenta assim:

```yaml
- name: Install trackfw
  run: |
    curl -sSfL https://github.com/kgsaran/trackfw/releases/latest/download/install.sh | sh
```

Duas propriedades desse trecho, ambas medidas:

**1. Não existe forma de pinar — nem para quem quer.** `scripts/install.sh:33-44` resolve a versão
por conta própria via `api.github.com/repos/${REPO}/releases/latest`, **ignorando de qual tag o
próprio script foi baixado**. Não há variável de ambiente, argumento posicional nem flag que aceite
uma versão. Trocar a URL de `releases/latest/download/` para `releases/download/v7.3.0/` não pina:
o script baixado da tag antiga continua consultando a API e instalando a release mais recente.

**2. O gate de governança é, portanto, não reprodutível por construção.** `trackfw validate` é
bloqueante de PR. Uma release nova com regra mais estrita passa a **reprovar PRs sem que nada no
repositório tenha mudado** — e o inverso também: um PR reprovado ontem passa hoje. O artefato que
deveria dar reprodutibilidade à entrega é ele próprio o ponto não reprodutível.

Isso já cobrou preço. Em 2026-08-27, no projeto cmdb, um `trackfw update` reescreveu
`.github/workflows/trackfw-gate.yml` e apagou o pin `TRACKFW_VERSION: "7.0.0"`, o
`timeout-minutes: 10` e o comentário que explicava por que o pin existia — trazendo de volta o
`install.sh | sh` sem pin. O usuário tinha resolvido o problema **saindo do caminho suportado**:
download direto do tarball, escrito à mão, fora de qualquer template. O `update` desfez.

A leitura errada desse incidente seria "o `update` não deveria sobrescrever". Mas o
`ADR-2026-08-27` já decidiu, e mantemos, que **a propriedade dos artefatos de scaffold é dada pelo
caminho** e que customização à mão não é suportada — o `update` sobrescrever é o comportamento
desenhado. O defeito não está no `update`. Está no **asset que ele reescreve**: se o template
gerado já fosse reprodutível, não haveria motivo para editar à mão, e não haveria o que desfazer.

A mesma linha não pinada aparece em `internal/generators/scaffold.go` (GitHub Actions e GitLab),
`npm/src/generators/init.js` (7 ocorrências, incluindo textos de CLAUDE.md) e
`pypi/trackfw/generators/init_gen.py` — nos três CLIs.

## Decision

**1. `scripts/install.sh` passa a honrar a variável de ambiente `TRACKFW_VERSION`.** Quando
definida e não vazia, é a versão instalada; quando ausente ou vazia, o script resolve a release mais
recente exatamente como hoje. **O comportamento padrão não muda** — nada quebra para quem não define
a variável.

**2. O valor é validado antes de compor qualquer URL**, contra `^v?[0-9]+\.[0-9]+\.[0-9]+$`. Um
valor fora desse formato aborta a instalação com mensagem explícita. `TRACKFW_VERSION` é
interpolada na URL de download; um workflow que a alimente a partir de entrada de PR não confiável
seria, sem essa validação, um caminho de injeção na etapa de instalação. A validação é requisito de
segurança, não higiene de formato.

**3. Os templates de CI gerados nascem pinados na versão do binário que os gerou**, e ganham
`timeout-minutes: 10`. `trackfw init` ou `trackfw update` rodando em 7.3.0 escreve
`TRACKFW_VERSION: "7.3.0"`. O bump do pin passa a ser um efeito de `trackfw update` — logo, um
**diff revisável no PR**, e não uma mudança silenciosa no dia da release alheia.

**4. Nada é registrado no `integrations-manifest.json`.** O `ADR-2026-08-27` fica inteiro de pé:
propriedade pelo caminho, sem migração, sem `unregistered-write` em massa.

**5. O template de CI deixa de ser byte-estável entre releases — e isso é aceito.** É a
consequência direta da decisão 3, e está detalhada abaixo.

## Consequences

**Positivas**
- O gate de governança passa a ser reprodutível de fábrica, sem exigir que o usuário saiba do
  problema. É a diferença entre um default correto e um default corrigível.
- Some o motivo para editar o workflow à mão — que é a causa real do incidente de 2026-08-27, e a
  única forma que existia de contornar o problema.
- Atualizar a versão do gate vira um ato deliberado e auditável (`update` → diff → PR), no lugar de
  um efeito colateral da publicação de uma release nova.
- `TRACKFW_VERSION` serve a qualquer consumidor do `install.sh`, não só ao workflow gerado: Docker,
  devcontainer, provisionamento de máquina.

**Negativas e riscos aceitos**
- **O `doctor` passa a apontar `scaffold-divergent` no workflow a cada release**, em todo projeto,
  até que o `update` rode. Isso é ruído novo e recorrente. É aceito porque é literalmente a pergunta
  que o `ADR-2026-08-27` quis que o `doctor` respondesse — *"meu projeto está com os artefatos da
  versão que eu tenho instalada?"* — e aqui a resposta tem consequência real: o pin no CI está
  atrasado em relação ao binário local, o que significa que o gate local e o gate do PR rodam
  versões diferentes. O remédio impresso (`trackfw update`) resolve em um passo e converge.
- O template deixa de ser função só de `cfg` e passa a ser função de `(cfg, versão)`. Os doc-comments em
  `internal/generators/scaffold.go:1906` e `:1931` que declaram o builder cfg-independente precisam
  ser corrigidos: continuam cfg-independentes, mas não são mais version-independentes. (A redação
  original deste ADR apontava `scaffold_doctor.go:62`; a Wave 0 mediu e o comentário não está lá.) Um binário velho num projeto novo reporta
  divergência que é do binário — risco já registrado no `ADR-2026-08-27`, que esta decisão amplia.
- **O `update` do CLI Python não gerencia o alvo `ci-workflow`** (lacuna intencional e documentada em
  `pypi/trackfw/integrations/scaffold_doctor.py:25`). Projetos que só usam o CLI Python geram o
  workflow pinado no `init`, mas não recebem o bump automático depois. A lacuna não é fechada aqui;
  fica registrada como consequência conhecida.
- Um pin nunca atualizado envelhece em silêncio: o projeto fica preso a uma versão antiga do gate
  sem nada reclamar, a não ser o próprio `doctor`. Trocamos "quebra sozinho" por "congela sozinho" —
  e congelar é a falha mais segura das duas, além de ser a única visível no `doctor`.

## Alternatives Considered

**Pin vazio, opt-in** (`TRACKFW_VERSION: ""` com comentário ensinando a preencher). Mantém o
template byte-estável e não gera ruído novo no `doctor`. Rejeitada: o default continua não
reprodutível, e só quem já sabe do problema se protege. Corrige a *possibilidade* de pinar sem
corrigir o *comportamento padrão* — que é exatamente o estado em que o cmdb estava quando teve que
sair do caminho suportado.

**Fazer o `update` recusar sobrescrever workflow divergente** (com `--force` para forçar). Preserva
a customização à mão, mas contradiz o `ADR-2026-08-27` (customização de scaffold não é suportada,
propriedade é pelo caminho) e trata o sintoma: continuaria sendo necessário customizar, porque o
template continuaria errado.

**Registrar `.github/workflows/` no manifesto**, ganhando a classificação de três estados do
`doctor`. Rejeitada pelo mesmo motivo do `ADR-2026-08-27`: exige migração e faz todo projeto
existente reportar `unregistered-write` de uma vez.

**Publicar `install.sh` versionado por tag** (`releases/download/v7.3.0/install.sh`). Não funciona:
o script resolve a versão pela API de `latest` independentemente de onde foi baixado. Seria um pin
aparente — a pior categoria de controle, porque parece funcionar.

## Adendo — 2026-10-24 (issue #607): o gatilho do workflow gerado é configurável

**Contexto.** O `trackfw update` regenera os workflows gerados (`trackfw-gate.yml`, `.gitlab-ci-trackfw.yml` e o
`trackfw-validate.yml` do `discover --init`) sempre com o gatilho por PR/MR. Um consumidor (claraea/ea-cmdb) roda sem CI
por PR, por custo de Actions, e com os gates locais antes do PR. Cada `update` religa o workflow, e o scaffold doctor acusa
como divergente qualquer troca manual do gatilho.

**Decisão (KG, 2026-10-24).** Entra uma chave `ci_trigger` no `trackfw.yaml`, irmã de `ci`, porque `ci` já é escalar:
- `pull_request` é o padrão e mantém o comportamento atual byte a byte;
- `manual` gera o mesmo workflow só com disparo manual: `workflow_dispatch` no GitHub, `when: manual` no GitLab.

Os templates e o scaffold doctor consomem o mesmo valor, de modo que o workflow manual não é acusado como divergente. Um
valor desconhecido é erro de configuração, nunca uma volta silenciosa ao padrão.

**Rejeitada:** preservar o bloco `on:` existente quando diverge do template. É implícito, e um `on:` editado à mão para
pior (sem gatilho nenhum, por exemplo) passaria sem aviso.

- **Wave 0 (2026-10-24, `docs/seguranca/2026-10-24-wave0-ci-trigger.md` §Z):** os templates nunca interpolam o valor. São
  dois templates pré-escritos por `switch`, para fechar a injeção de YAML. No GitLab, `manual` é
  `rules: - if: '$CI_PIPELINE_SOURCE == "web"'`. Com `manual`, o `validate` avisa que o gate de PR não roda sozinho. Valor
  não escalar em chave escalar passa a ser violation para toda chave, por ser a mesma causa.

## Adendo — 2026-12-30 (issue #720): as actions dos workflows gerados e deste repositório são fixadas por SHA

**Contexto.** Os templates de `trackfw-gate.yml` e `trackfw-validate.yml` (`internal/generators/scaffold.go` e
`scaffold_doctor.go`) emitem `actions/checkout@v7` e `actions/setup-go@v7`, que são tags mutáveis. Um consumidor (o CMDB)
fixa os 59 `uses:` externos por SHA e reprova no pre-push qualquer `uses:` sem SHA. Cada `trackfw update` desfaz a fixação
nos dois arquivos gerenciados. Os workflows deste repositório também usam tag: são 86 `uses:` de 10 actions distintas, um
deles por branch (`pypa/gh-action-pypi-publish@release/v1`).

**Decisão (KG, 2026-12-30).**
- **D1.** Todo `uses:` externo, nos templates gerados e em `.github/workflows/*.yml` deste repositório, tem a forma
  `owner/repo@<sha de 40 hex> # vX.Y.Z`. O SHA é o commit para o qual a tag resolve, e o comentário traz a tag exata, não a
  major.
- **D2.** Os templates leem os pins de uma tabela única em Go. Nenhum template escreve um SHA literal.
- **D3.** A atualização é forçada, não lembrada:
  - um `.github/dependabot.yml` (`package-ecosystem: github-actions`) atualiza os workflows deste repositório;
  - um teste Go reprova quando um pin da tabela difere do pin da mesma action em `.github/workflows/`, ou quando um `uses:`
    externo deste repositório não está fixado por SHA. Por isso o PR do Dependabot fica vermelho até alguém atualizar a
    tabela.
  - Medido em 2026-12-30: o `trackfw doctor` não serve para isso, porque não é gate de CI e já acusa o `trackfw-gate.yml`
    deste repositório como `scaffold-divergent`.
- **D4.** A regra do adendo de 2026-10-24 continua valendo: o `update` não preserva uma referência `uses:` editada à mão. A
  opção 2 da issue foi rejeitada, porque contradiz o ADR-2026-08-27 (a propriedade dos arquivos é dada pelo caminho) e
  porque o defeito está no template.

**Consequência.** Depois do upgrade, o doctor acusa como `scaffold-divergent` o consumidor que ainda tiver `@v7` em disco.
O `trackfw update` corrige isso, e a nota de release precisa avisar.

**Rejeitada:**
- Um passo manual no protocolo de release para conferir os SHAs: depende de memória, e é a classe de controle que este
  projeto já pagou para abandonar.
- Pin por major (`@v7`) com allowlist no gate do consumidor: transfere o risco para o consumidor.

**Complemento após o red team (2026-12-30, `docs/seguranca/2026-12-30-redteam-actions-por-sha.md`).**
- **`docker://`** só fica isento com digest (`@sha256:<64 hex>`). Por tag é referência mutável, e o teste reprova.
- **Action local (`./`)** só é aceita quando aponta para `./.github/workflows/`, que o teste lê. Uma composite action local
  reprova até o teste passar a ler o `action.yml` dela. Hoje não existe nenhuma.
- **Resíduo aceito:**
  - o teste confere forma e coerência, não a autenticidade do SHA; num PR do Dependabot, isso é da revisão humana;
  - o `goreleaser-action` está fixado, mas baixa o GoReleaser `version: latest` (tratado na #724, `ADR-2027-01-01-goreleaser-do-release-em-versao-exata`);
  - o `pypa/gh-action-pypi-publish` executa uma imagem por tag de registry;
  - os passos `run:` que instalam ferramentas sem versão fixa, exceto os do `release.yml` (complemento de 2026-12-31).

**Complemento de 2026-12-31 (KG): os `pip install` do `release.yml` também são fixados.** Eles leem
`.github/requirements/release.txt`, com versão exata e hash, por `--require-hashes` e `--only-binary :all:`. O pacote `build`
sai, porque o release não o usa. O Dependabot (`pip`) atualiza o arquivo. O job `package-smoke` instala por ele em todo PR,
porque os jobs de publicação só rodam com tag, e um hash errado só apareceria no meio de um release.
