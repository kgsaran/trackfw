# Revisão de qualidade: actions fixadas por SHA (ML-2B, #720)

- Data: 2026-12-30. Autor: hefesto-tf.
- Alvo: `git diff d3a9deba..550a53c6 -- internal scripts .github docs/cli-parity.md`.
- REQ: `docs/req/REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md`.
- Fora do escopo: segurança do pin (red team do Hades, em `docs/seguranca/`).

## Veredito

**Não há achado bloqueante.** AC1 a AC7 estão atendidos, e o fluxo documentado de atualização chega
ao verde. Há quatro recomendações; a principal é o custo de atualizar um pin.

## Achados

| ID | Classe | Achado |
|---|---|---|
| R1 | recomendado | Um bump de pin exige edição mecânica em 7 arquivos; uma normalização reduz a 1 |
| R2 | recomendado | As mensagens de falha não dizem qual arquivo editar |
| R3 | recomendado | O passo 3 do `docs/cli-parity.md` pede uma regeneração desnecessária e não diz como recapturar |
| R4 | recomendado | Quatro comentários ficaram obsoletos, e uma mensagem cita o AC6 de outra REQ |
| O1 | observação | Ramo inalcançável em `check_pinned_action` |
| O2 | observação | As asserções negativas `@v7` ficam vazias depois de um bump de major |
| O3 | observação | YAML inválido e documento vazio nunca são exercitados em `scanActionUses` |
| O4 | observação | O Dependabot sem `groups` abre PRs que conflitam nos mesmos hashes |
| O5 | observação | O marcador `gate=` só verifica a existência dos caminhos |
| O6 | observação | O script mistura mensagens em inglês e em português |

### R1. Custo de atualizar um pin

Medido num clone, trocando o SHA e o comentário do `actions/checkout`.

| Passo | Edição | Resultado |
|---|---|---|
| 1 | só os workflows (31 linhas, o que o Dependabot faz) | vermelho: 2 testes, 62 linhas "differs from the actionPins table" e o dump dos dois workflows gerenciados (saída de 1299 linhas) |
| 2 | + `action_pins.go` | vermelho: 4 goldens, `ProducerHashesUnchanged`, `StaleFixture...UpdateFixes`, `BuildDiscover..._Templates` |
| 3 | + 4 goldens e 2 literais | vermelho: os 4 hashes |
| 4 | + os 4 hashes copiados do `got:` | verde; `check-ci-workflow-pin-parity.sh` com 28 cenários OK |

Total manual, medido no pacote `./internal/generators/` e no script de paridade (não no `make quality`
inteiro): **11 linhas em 7 arquivos**, em três rodadas de teste.

- `action_pins.go`: 1 linha.
- `testdata/ci-trigger/{gate,discover}-{producer,consumer}.golden`: 1 linha em cada um dos 4.
- `consumer_install_test.go`: o literal da linha 541 e os 4 hashes.
- `scaffold_doctor_test.go`: 1 literal.

Para o `actions/setup-go` são 9 linhas em 6 arquivos. Esse número vem do grep dos literais, não de
uma simulação separada.

**Os literais não acrescentam proteção.** A cadeia já está fechada:

- `RepositoryWorkflowsAreCoupled` liga a tabela aos workflows.
- `GeneratedTemplatesUsePinnedForm` e `TemplatesFollowTheTable` ligam os templates à tabela.
- Os goldens travam o texto inteiro.

Os literais de SHA são copiados da própria saída, então não são verificação independente.

Os `producerHash` têm um valor que os goldens não têm: são a única comparação byte a byte das
variantes `manual` de produtor. Por isso **não devem ser removidos**, e sim tornados independentes
do pin.

**Correção sugerida**, validada em protótipo no clone:

1. Em `internal/generators/ci_trigger_test.go:35-36`, `versionNormalise` passa a normalizar também
   os pins:

```go
for action := range actionPins {
	s = strings.ReplaceAll(s, actionRef(action), "PIN("+action+")")
}
return strings.ReplaceAll(s, version.Version, "TRACKFW_VERSION_PLACEHOLDER")
```

2. Nos 4 goldens, trocar `actions/<x>@<sha> # vX.Y.Z` por `PIN(actions/<x>)`.
3. Em `consumer_install_test.go:257`, usar `producerHash(versionNormalise(c.content))` e repinar os
   4 hashes uma vez.
4. Trocar os literais (`consumer_install_test.go:541`, `scaffold_doctor_test.go:391-392`,
   `ci_workflow_version_pin_test.go:301`) por `"uses: " + actionRef("actions/...") + "\n"`.

Resultado medido com o protótipo, depois de um bump dos dois pins **só nos workflows e na tabela**:
o pacote `./internal/generators/` inteiro fica verde. Contra-braço: trocar `timeout-minutes: 10` por
`11` em `scaffold.go` continua reprovando 7 testes, entre eles goldens e `ProducerHashesUnchanged`.

Nenhum cenário de falsificação ancora nas linhas que a correção reescreve:
`grep -rnE "producerHash|versionNormalise|TRACKFW_VERSION_PLACEHOLDER|ci-trigger/|consumer_install_test|scaffold_doctor_test|ci_workflow_version_pin_test|ci_trigger_test" scripts Makefile .github`
(excluído `scripts/testdata`) não devolve nada. O `make quality` com o protótipo não foi rodado.

### R2. Mensagens de falha

- A primeira falha diz "differs from the actionPins table", mas não diz que a tabela está em
  `internal/generators/action_pins.go`. A linha se repete 62 vezes.
- `ManagedWorkflowsEqualProducerTemplate` despeja os dois arquivos inteiros. É consequência da
  tabela desatualizada e desaparece quando ela é corrigida.
- Os goldens dizem só `content mismatch`.
- O hash diz `hash changed (AC6 violation)`. O AC6 é o de uma REQ antiga; o AC6 da REQ atual é outro.

Só o comentário do `.github/dependabot.yml` aponta o arquivo, e ele não aparece na saída do teste.

**Correção sugerida** em `action_pins_test.go:205-207`:

```go
violations := checkActionPins(files, actionPins)
for _, v := range violations {
	t.Error(v)
}
if len(violations) > 0 {
	t.Log(`to update a pin, edit internal/generators/action_pins.go; see docs/cli-parity.md, "Actions fixadas por SHA"`)
}
```

### R3. Passo a passo do `docs/cli-parity.md`

A ordem funciona (tabela, depois goldens, depois hashes). Há duas imprecisões.

- "Regenerar `trackfw-gate.yml` e `trackfw-validate.yml`" é desnecessário num PR do Dependabot, que
  já edita os dois. No passo 2 da simulação, `ManagedWorkflowsEqualProducerTemplate` passou só com a
  tabela atualizada. Também não há comando para essa regeneração.
- "Recapturar os goldens" não tem comando: não existe flag `-update`, a edição é manual.

**Texto sugerido para o passo 3**, se R1 for adotado: "No mesmo PR, atualizar a linha da action em
`internal/generators/action_pins.go`. Se o PR não tiver editado os workflows gerenciados (mudança de
pin feita à mão), editar também os dois." Sem R1, nomear os arquivos da lista acima e retirar a
regeneração do caminho Dependabot.

### R4. Textos obsoletos

`bash scripts/check-unguarded-capture-rc.sh`, que varre o script de paridade, passa num clone (rc 0).
A linha 88 é só comentário desatualizado, não quebra de gate.

Precisam mudar, porque descrevem o estado atual:

| Onde | Hoje | Correção |
|---|---|---|
| `scripts/check-unguarded-capture-rc.sh:88` | "dois `rv=$(grep …) \|\| true`" no script de paridade, que não tem mais nenhum `rv=$(` | retirar a linha "Sítios reais" ou citar `check_pinned_action`, registrando que a guarda agora fica dentro do `$( )` |
| `.github/workflows/quality.yml:536` | "`actions/checkout@v7` sem 'with:'" | "`actions/checkout` sem `with:`" |
| `scripts/check-roadmap-barrier-contract.sh:360` | "`actions/checkout@v7` usa `fetch-depth: 1`" | "`actions/checkout` usa `fetch-depth: 1` por padrão" |
| `internal/generators/consumer_install_test.go:25` | "matches the pre-fix golden (Apêndice A)" | "matches the pinned values" (o comentário da função já foi corrigido; o do cabeçalho não) |

Opcional: `internal/opencodeplugin/opencodeplugin_jsruntime_test.go:14` cita "setup-node@v7 (line
169)". A major continua certa; a forma e o número da linha envelhecem.

São registro histórico ou fixture, e não devem mudar:

- `consumer_install_test.go:283-308`: fixtures do consumidor antigo, travadas por SHA-256.
- `scripts/check-ci-workflow-binary-provenance.py:395-528`: YAML sintético de autoteste. O gate não
  olha a referência da action; rodei e ele continua com rc 0.
- ADRs, `docs/portabilidade/`, `vault/notes/`, `.claude/agent-memory/` e roadmaps.

### Observações

- **O1.** Em `scripts/check-ci-workflow-pin-parity.sh:212`, o `if [ -z "$majors" ]` é inalcançável,
  como o próprio comentário acima dele afirma (`strict == total > 0`). Pode sair.
- **O2.** `consumer_install_test.go:545`, `scaffold_doctor_test.go:403` e
  `ci_workflow_version_pin_test.go:304` procuram `@v7`. Com o v8 elas nunca reprovam. A proteção real
  está em `scanActionUses`. A regex `uses:\s*\S+@v` em `action_pins_test.go:319` cobre qualquer
  major, mas repete o que o scanner já faz.
- **O3.** Cobertura medida movendo o scanner para um arquivo não-teste no clone. Ficam sem execução:
  YAML inválido, documento vazio, `jobs` que não é mapa, `steps` que não é lista, `mappingValues` em
  não-mapa e os erros de I/O do loader. São ramos defensivos. Vale um caso de YAML inválido em
  `CheckerRejects`, porque é o único desses que transforma entrada ruim em violação.
- **O4.** `checkout` e `setup-go` chegam em PRs separados e ambos mudam os hashes e goldens de
  produtor. O segundo conflita depois do merge do primeiro. R1 elimina o conflito nos testes; um
  `groups` no `dependabot.yml` é a alternativa.
- **O5.** Ver a pergunta 9.
- **O6.** As mensagens novas são em inglês e as demais do script em português. Nenhum outro gate casa
  com as antigas: `git grep "pin não encontrado\|é inferior ao mínimo"` em `scripts`, `internal`,
  `.github` e `Makefile` não devolve nada.

## Respostas

Perguntas 2 e 3 estão em R1, R3 e R2. A 7 está em "Complexidade", O1 e O6 (bash 3.2 medido no AC6).
A 8 está em R4.

### 1. AC a AC

| AC | Estado | Como verifiquei |
|---|---|---|
| AC1 | atendido | `TestActionPins_GeneratedTemplatesUsePinnedForm` (`action_pins_test.go:297`), 8 variantes |
| AC2 | atendido | grep de 40 hex em `scaffold.go` e `scaffold_doctor.go` sem resultado (rc 1); 6 chamadas a `actionRef` |
| AC3 | atendido | `gh api repos/<a>/commits/<tag>` igual ao SHA nas 10 actions; 86 `uses:` |
| AC4 | atendido | `RepositoryWorkflowsAreCoupled` e `CheckerRejects` (três casos com contra-braço); o passo 1 da simulação reprovou de verdade |
| AC5 | atendido | `.github/dependabot.yml`, `github-actions`, `/` |
| AC6 | atendido | script com rc 0 e 28 cenários, também em `/bin/bash` 3.2.57; cenários 7a e 7b; nenhum `t.Skip` acrescentado no diff |
| AC7 | atendido | `ManagedWorkflowsEqualProducerTemplate` (compara depois de normalizar CRLF); `trackfw doctor` compilado da branch, num clone: `0 scaffold-divergent` |

O `doctor` acusa `scaffold-workflow-duplicated` e `gemini-cli-legacy`. Nenhum dos dois é deste diff.

### 4. Complexidade

`scanActionUses` e `checkActionPins` são proporcionais. A combinação de parser YAML (decide o que é
`uses:`) com a linha de origem (lê o comentário, que o parser descarta) é a menor forma que atende o
AC4 sem contar comentários e blocos `run:`. Os ramos sem execução estão em O3. Em bash,
`check_pinned_action` é legível e funciona em 3.2; o único ramo morto é O1.

### 5. Testes

Não achei teste decorativo nem com nome que contradiga o que afirma; as redundâncias estão em O2.

`TemplatesFollowTheTable` troca a variável global `actionPins`, e **não há corrida**: o teste é
sequencial, e um teste `t.Parallel()` de topo só roda depois que os sequenciais terminam. Os
subtestes paralelos do pacote terminam antes de o pai retornar. `go test -race` em
`TestActionPins|TestAgentConventions` passou; não rodei `-race` no pacote inteiro.

### 6. `actionRef` com panic

É coerente com o repositório: `internal/identity/preset.go:218-228`,
`internal/commands/identity_wizard.go:217` e `internal/opencodeplugin/opencodeplugin.go:75` usam
panic para invariante de programação. É o primeiro em `internal/generators`. Não é alcançável por
entrada do usuário. Os templates são montados em tempo de chamada, não na inicialização do pacote
(`TemplatesFollowTheTable` troca a tabela e a saída acompanha), então um pin ausente só atinge o
comando que gera workflow. As 6 chamadas de produção passam literais (`scaffold.go:1759,1792,1815` e
`scaffold_doctor.go:113,131,155`).

### 9. `gate=` com dois caminhos

O checker **aceita e verifica os dois**: separa por vírgula e testa `os.path.isfile` em cada um.
Falsificado numa cópia do documento, trocando o segundo caminho por um inexistente: reprovou com
`gate nomeado não existe no disco: internal/generators/nao_existe_test.go`. Ele verifica só a
existência; não executa o gate nem confere a cobertura. O arquivo Go roda pelo `go test`.

## Método e limites

- Mutações e simulações em clones sob
  `/private/tmp/claude-501/s/812279271747/scratchpad/quality/`.
- Desvio da regra de medição: rodei o pacote `./internal/generators/` **inteiro**, sem `-run`, nos
  clones (cerca de 100 a 135 s por rodada), para descobrir tudo o que fica vermelho num bump. Não
  rodei `./...` nem `make`.
- Não medi: um PR real do Dependabot (inclusive se ele reescreve o comentário de versão como o
  simulado), o CI remoto, o Windows, o `make quality` e o AC8.
