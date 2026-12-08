---
status: Accepted
date: 2026-12-08
author: "zeus-tf (escopo de CORS/Host decidido pelo KG em 2026-12-08)"
---

# ADR: trackfw serve nao expoe o home nem responde a outra origem: id de ADR global com til, sem CORS e Host validado

> Date: 2026-12-08 | Status: Accepted

## Context

Wave 0 da REQ-2026-11-23 (`docs/seguranca/2026-12-08-wave0-serve-caminho-absoluto.md`), medida com canário e `HOME`
isolado.

- **Caminho absoluto:** o `/api/chain` devolve o caminho absoluto do ADR global em `nodes[].id`, em `edges[].from` e,
  quando o frontmatter cita caminho absoluto, em `edges[].to`.
  - Os demais endpoints e o JS não vazam.
  - O drawer de ADR global responde 404: o `/api/file` só serve as subárvores de `buildAllowedDirs`.
  - O `/api/file` serve **qualquer** arquivo dessas subárvores, por exemplo `docs/adr/secret.txt`, que deu rc=200.
- **Outra origem:** os 5 handlers mandam `Access-Control-Allow-Origin: *` (`setCORSHeaders`, `api_board.go:269`). E
  nada valida o cabeçalho `Host` por requisição: o `IsValidHost` valida só o `--host` do bind.
  - Com o `serve` rodando, qualquer página aberta no navegador lê `/api/*` de `localhost:4080`.
  - Sem o CORS, o DNS rebinding ainda consegue: um domínio do atacante passa a resolver para 127.0.0.1 e vira mesma
    origem.
  - O painel usa só `fetch` relativo, de mesma origem.
- **CDN sem SRI:** a causa é outra, medida na Wave 0. São 4 de 5 scripts com `integrity=`. O Tailwind fica sem, de
  propósito: a URL é JIT, sem versão. Isso fica fora deste ADR.

## Decision

**D1 — id de arquivo emitido pelo serve: caminho do home comprimido para `~`.**
- Uma função única, compartilhada pelo `/api/chain` e pelo `/api/file`, recebe o caminho **léxico** do `WalkDir`, sem
  resolver o arquivo.
- Se o caminho, em forma `/`, começa pelo home, troca esse prefixo por `~`.
  - O home vale nas duas formas: `os.UserHomeDir()` e `EvalSymlinks` dele.
  - No Windows a comparação ignora caixa (`EqualFold`) e é feita sobre `ToSlash`.
- Vale para `nodes[].id`, `edges[].from` e `edges[].to`, para a aresta continuar casando com o nó.
- Caminho de projeto continua relativo, como hoje.

**D2 — `/api/file` serve ADR global só pelo id enumerado.**
- Os diretórios globais **não** entram em `buildAllowedDirs`.
- A cada requisição, o handler enumera `WalkADRFilePaths` de cada `adr_dirs` global e monta `{id → caminho}` com a
  função da D1.
- O `path` do cliente precisa casar uma chave exata do mapa.
- Por fim, `EvalSymlinks(caminho)` tem de ficar contido em `EvalSymlinks(<raiz do adr_dir>)`. Isso nega o symlink
  `ADR-x.md → ~/.ssh/id_rsa`.
- Não há estado global, porque o mapa é derivado por requisição.

**D3 — sem CORS.** O `setCORSHeaders` e o `Access-Control-Allow-Origin: *` saem de todos os handlers. O painel é de
mesma origem.

**D4 — cabeçalho `Host` validado em toda requisição, inclusive `/` e `/static/`.**
- O host do cabeçalho, sem a porta, é aceito em três casos:
  - um literal IP, v4 ou v6;
  - `localhost`;
  - igual ao `--host` do bind, sem diferenciar caixa.
- Qualquer outro nome recebe 403 com corpo fixo, sem eco do `Host`.
- O DNS rebinding depende de um nome controlado pelo atacante, e esse nome cai no 403.
- O `--host` explícito de exposição na rede continua funcionando pelo IP ou pelo próprio nome.

## Consequences

- O print do painel de cadeia não mostra mais usuário nem home. O drawer de ADR global passa a abrir.
- Uma página de terceiro não lê mais o `serve` nem por CORS nem por rebinding.
- Quem acessava o `serve` por um nome de DNS diferente do `--host`, por exemplo um alias de `/etc/hosts`, recebe 403 e
  precisa passar esse nome em `--host`.
- **Residual:** um ADR global fora do home (ex.: `/opt/shared-adrs`) continua com o caminho absoluto no id. O caminho
  não identifica usuário, e o AC1 fala do home.
- **Residual:** o `/api/file` continua servindo qualquer arquivo das subárvores locais de `buildAllowedDirs`. Com a
  D3 e a D4, só a própria máquina, pela mesma origem, alcança esse conteúdo, e o dono já pode ler esses arquivos.

## Alternatives Considered

- **(b) basename como id:** rejeitada. Um ADR global e um local com o mesmo nome colidem, o D3.js funde os dois nós, e
  o `/api/file` fica ambíguo.
- **(c) id opaco resolvido no servidor:** rejeitada agora.
  - Exigiria mudar a API (`?id=`) e emendar o AC1.
  - Tem falso positivo de deslocamento de índice: um ADR adicionado entre o `GET` e o clique faz o drawer abrir o
    arquivo errado.
  - A D1 com a D2 cobre o AC1 sem mudar a API.
- **Pôr os diretórios globais em `buildAllowedDirs`:** rejeitada. Com `adr_dirs: [~]`, o home inteiro ficaria
  servível.
- **Restringir CORS a uma origem em vez de remover:** rejeitada. Não existe origem legítima além da própria, e
  restringir não fecha o rebinding.
- **CORS e Host em REQ própria:** rejeitada pelo KG em 2026-12-08. O defeito é conhecido e está no mesmo `serve`, e a
  D2 só é segura com a D3 e a D4.
