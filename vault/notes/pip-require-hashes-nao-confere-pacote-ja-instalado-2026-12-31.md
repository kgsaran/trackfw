# pip: `--require-hashes` não confere o hash de um pacote já instalado

> Data: 2026-12-31 | Issue #720, ML-3B e ML-3C

**Sintoma:** `pip install --require-hashes -r arquivo.txt` com hash errado sai com rc=0.

**Causa:** se a versão pedida já está no ambiente, o pip responde `Requirement already satisfied` e não baixa nada. Sem
download não há hash para conferir. Medido com pip 26.2.2 em Python 3.12.

**Correção:** `--force-reinstall`. Com ele, o mesmo hash errado dá rc=1 (`THESE PACKAGES DO NOT MATCH THE HASHES`).

**Outra armadilha do mesmo trabalho:** o pip quebra linhas do arquivo de requisitos também em `0x1C`, `0x1D` e `0x1E`, e
obedece a um cookie `coding:`. Um verificador que só divide por `\n` pode ler comentário onde o pip lê um requisito. O teste
`internal/generators/release_python_deps_test.go` recusa esses caracteres em vez de interpretá-los.

**Relacionada:** [[linha-do-parser-yaml-nao-e-a-linha-do-split-2026-12-30]]
