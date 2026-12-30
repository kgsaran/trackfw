# A linha que o parser YAML informa não é a linha do `split("\n")`

- Data: 2026-12-30 · Origem: #720, red team ML-2A (B1, B3) e ML-2D (R1)
- Onde: `internal/generators/action_pins_test.go` (`scanActionUses`, `mappingValues`)

## Problema

O teste de pins usa o parser para achar cada `uses:` e a linha de origem para ler o comentário `# vX.Y.Z`, que o parser
descarta. O número da linha vem do parser, e o texto vem de `strings.Split(content, "\n")`. Quando os dois contam linhas de
forma diferente, o teste lê o comentário de outra linha e fica verde.

## Causa

- O `yaml.v3` conta CR isolado, U+0085, U+2028 e U+2029 como quebra de linha. O split não conta.
- O `yaml.v3` decodifica UTF-16 com BOM. O split divide os bytes crus, e caracteres escolhidos formam linhas ASCII falsas.
- Num nó de alias usado como **chave** (`*k : valor`), `Node.Value` é o nome da âncora, e não o texto da chave. Comparar
  `Content[i].Value == "uses"` sem resolver o alias esconde o `uses:`.

## Solução

Recusar antes de medir: conteúdo que não é UTF-8, com NUL ou com uma dessas quebras é violação. Resolver alias na chave e no
valor. Normalizar CRLF antes de tudo.

## Quando lembrar

Em qualquer verificador que combine parser YAML com leitura textual por número de linha.
