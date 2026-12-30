# Wave 0 — Threat Model: actions fixadas por SHA nos workflows gerados

**Data:** 2026-12-30 | **Hades:** Segurança | **REQ:** REQ-2026-12-30-o-update-reverte-actions-fixadas-por-sha-nos-workflows-gerados-e-os-templates-emitem-tag-mutavel.md  
**ADR:** ADR-2026-08-28 (adendo D1–D4)

---

## §1 — Enumeração completada

### Lista da REQ vs. achados

A REQ lista 5 sítios de emissão: `scaffold.go:1759,1792,1815` e
`scaffold_doctor.go:113,131`. A varredura encontrou um sítio adicional:

| Sítio | Conteúdo | Na REQ? |
|---|---|---|
| `scaffold.go:1759` | `uses: actions/checkout@v7` | sim |
| `scaffold.go:1763` | comentário YAML: `actions/checkout@v7 on pull_request` | sim (citado como "comentário") |
| `scaffold.go:1792` | `uses: actions/setup-go@v7` | sim |
| `scaffold.go:1815` | `uses: actions/checkout@v7` (ramo consumidor) | sim |
| `scaffold_doctor.go:113` | `uses: actions/checkout@v7` (produtor) | sim |
| `scaffold_doctor.go:131` | `uses: actions/setup-go@v7` (produtor) | sim |
| **`scaffold_doctor.go:155`** | `uses: actions/checkout@v7` (consumidor) | **NÃO — sítio faltando na REQ** |

**A REQ enumera 5 sítios de emissão. Existem 6.** O sítio `scaffold_doctor.go:155` é o
ramo consumidor (`isProducer=false`) do template `buildDiscoverGitHubActionsWorkflowContentPR`.

### Cobertura por função de verificação

| Função | Arquivo | Linha | Verifica forma SHA? |
|---|---|---|---|
| `check_action_pins` | `scripts/check-ci-workflow-pin-parity.sh` | ~196 | NÃO — grep `@v` |
| `check_checkout_pin` | `scripts/check-ci-workflow-pin-parity.sh` | ~219 | NÃO — grep `@v` |
| Cenário 7 (falsificação) | `scripts/check-ci-workflow-pin-parity.sh` | 374 | NÃO — sem guarda `cmp -s` |
| Asserção `actions/setup-go@v7` | `ci_workflow_version_pin_test.go` | 301–302 | NÃO — afirma `@v7` |
| Asserção AC4 `@v7` (produtor e consumidor) | `scaffold_doctor_test.go` | 391–398 | NÃO — afirma `@v7` |
| Fixtures YAML de entrada (golden) | `consumer_install_test.go` | 282–283, 306–307 | NÃO — fixtures com `@v7`, SHA256 pinado nas linhas 266 e 293 |

As asserções nos testes `ci_workflow_version_pin_test.go` e `scaffold_doctor_test.go` são
alvos de atualização no ML-1B (AC6). Os fixtures em `consumer_install_test.go` são dados de
entrada para o teste de consumidor "obsoleto em disco" — seu sha256 está pinado nas linhas 266 e 293;
atualizá-los requer re-pinar o hash, não só mudar o texto.

### Fora do escopo (não afetado por este REQ)

| Arquivo | Referência | Motivo da exclusão |
|---|---|---|
| `scripts/check-ci-workflow-binary-provenance.py` | `actions/checkout@v4`, `actions/setup-go@v7` | Fixtures de teste para o verificador de proveniência; intencionalmente no formato antigo |
| `scripts/check-roadmap-barrier-contract.sh:360` | Comentário `# actions/checkout@v7 usa fetch-depth: 1` | Prosa, não YAML emitido |
| `scripts/check-shim-byte-identity.sh`, `check-install-restriction.sh` | Mensagens de erro legíveis por humano | Não são `uses:` vivos |
| `internal/validator/` | Sem referência a `GitHubActionsWorkflowPath` | O `validate` não inspeciona arquivos de workflow |
| `docs/cli-parity.md` | URLs `kiro.dev/docs/hooks/actions/` e "actions/setup-python cria alias" | Prosa, não YAML emitido |

### Variantes manuais (ci_trigger: manual)

As funções `buildGitHubActionsWorkflowContentWithTrigger` (`scaffold.go:1826`) e
`BuildDiscoverGitHubActionsWorkflowContentWithTrigger` (`scaffold_doctor.go:70`) derivam a
variante `manual` do template PR via `strings.Replace` sobre o bloco `on:` — não são literais
separados. Os `uses:` são herdados do template PR. Medido: o replace não toca nenhuma linha de `uses:`.

### A lista está fechada?

Sim, com um item faltando declarado acima: `scaffold_doctor.go:155`. O `validate` não emite
nem verifica `uses:`; `check-ci-workflow-binary-provenance.py` está fora do escopo; nenhum
`.tmpl`, `.md` nem arquivo de skill emite `uses: actions/` que chegue a um workflow vivo.

---

## §2 — Modelo de ameaça

O adversário aqui é o implementador em pressa e o arquiteto otimista.

### T1 (ALTA) — SHA consistente mas errado: AC4 aprova dois lados igualmente incorretos

**Mecanismo.** AC4 exige que o pin na tabela Go coincida com o pin em `.github/workflows/`.
Se o implementador escreve um SHA correto no formato mas errado no valor — por exemplo, um
commit de um fork, um commit antigo da action, ou o SHA do objeto-tag em vez do commit que ele
aponta — AC4 passa porque os dois lados concordam. Nenhum gate proposto verifica que o SHA é
o commit para o qual a tag oficial resolve.

**Medição concreta.**
```
gh api repos/actions/checkout/git/ref/tags/v7.0.1 \
  --jq '.object | {type,sha}'
# → {"sha":"3d3c42e5aac5ba805825da76410c181273ba90b1","type":"commit"}
```

A tag `v7` é lightweight (type=commit); não requer deref. Para tags anotadas (type=tag), um
segundo passo é necessário:
```
gh api repos/<owner>/<repo>/git/tags/<tag-object-sha> --jq '.object.sha'
```

O teste do ML de 2026-10-30 (`pypa/gh-action-pypi-publish`) confirmou que a tag v1.9.0 é
anotada: `gh api repos/pypa/gh-action-pypi-publish/git/tags/4bb033805d9e19112... --jq '.object|{type,sha}'`
retornou `{"sha":"ec4db0b4...","type":"commit"}`. Todos os outros 9 `uses:` deste repositório
têm tags lightweight (type=commit medido individualmente).

**Lacuna declarada em AC4.** Um step de CI que chame `gh api` para cada tupla
(action, sha, tag) no momento do PR fecha esta janela. Sem ele, a única defesa é o cuidado do
implementador no momento de preencher a tabela. Ver §4 (resíduo R1) e §Z (item 2).

### T2 (ALTA) — Cenário 7 de falsificação sem guarda de no-op

**Mecanismo.** `scripts/check-ci-workflow-pin-parity.sh:374-379` (cenário 7) falsifica o
template de consumidor do discover com:
```bash
sed -i.bak "s|actions/checkout@v7|actions/checkout@v4|" "$FALS/dv-consumer-action-regression.yml"
```
Após o fix, a linha no template será `uses: actions/checkout@3d3c42e5... # v7.0.1`, não `@v7`.
O `sed` torna-se um no-op. Sem guarda `cmp -s`, `assert_check_fails` falha porque o check
passa: o arquivo não-modificado não contém a regressão. A saída seria
`"esperava falha ... mas o check passou silenciosamente"` — ou seja, o próprio cenário de
falsificação reprovaria, não o defeito que ele deveria detectar.

**Contraprova por inspeção.** Os cenários 5 (linha 357) e 8 (linha 390) têm guarda `cmp -s`
explícita com mensagem "sed foi no-op"; o cenário 7 (linha 374) não tem. Medido por leitura
direta de `scripts/check-ci-workflow-pin-parity.sh`.

**Consequência.** O ML-1B deve: (a) atualizar o `sed` do cenário 7 para modificar um SHA (ex.:
trocar os 10 primeiros chars por zeros), e (b) adicionar guarda `cmp -s`.

### T3 (MÉDIA) — `check_action_pins` e `check_checkout_pin` passam com forma `@v` mas reprovam SHA

**Mecanismo.** As duas funções usam `grep -m1 "uses: ${action}@v"`. Após o fix, o template
emitirá `uses: actions/checkout@3d3c42e5...` — sem `@v`. O `grep` retorna vazio, `rv` fica
vazio, e a função devolve `"pin não encontrado"`. Resultado: `make quality` falha no step de
paridade de pinos mesmo com templates corretos.

**Consequência.** Janela entre "ML-1B entrega templates" e "ML-1B atualiza o script":
`make quality` fica vermelho. O ML-1B deve atualizar os dois em um único commit. Ver §Z item 8.

### T4 (MÉDIA) — Fixtures golden de `consumer_install_test.go` têm SHA256 pinado

**Mecanismo.** `consumer_install_test.go:282-283,306-307` são literais YAML com `@v7` que
servem como dados de ENTRADA para os testes de consumidor "desatualizado em disco". Eles não
são asserções sobre a saída do gerador — são o "arquivo que estava no disco antes do upgrade".
Seus sha256 estão pinados nas linhas 266 e 293 (`aadf2cb1...` e `bf7942d2...`).

AC6 diz "os testes que afirmavam `@v7` passam a afirmar a forma nova". Aplicado a esses
fixtures, isso significa re-pinar os sha256. Se o ML-1B trocar os fixtures de entrada para SHA
form, os testes deixam de provar que o `update` corrige um consumidor legado (aquele que ainda
tem `@v7`). O correto é manter os fixtures de entrada com `@v7` e adicionar uma asserção sobre
a saída do `update` (que deve ter a forma SHA).

### T5 (BAIXA) — Acoplamento do teste AC4 lê `../../.github/workflows/` via path relativo

**Mecanismo.** Qualquer teste Go que leia `.github/workflows/` para comparar com a tabela usa
`os.ReadFile("../../.github/workflows/...")`. O `go test` define cwd como
`internal/generators/`. No Windows com `checkout CRLF`, os arquivos `.yml` em disco têm `\r\n`
(o `.gitattributes` declara `*.yml` indiferente a whitespace, e `git check-attr eol -- .github/workflows/trackfw-gate.yml` retorna `eol: unspecified`). Se a comparação for
byte-a-byte sem normalização, o teste falhará no Windows CI.

**Contramedida recomendada.** Normalizar a leitura com `strings.ReplaceAll(content, "\r\n", "\n")` antes de comparar. Verificar que o pacote `generators` não está listado em `.github/windows-skips.json` para nenhum teste de acoplamento (medido: nenhuma entrada Pin ou ci_workflow encontrada).

### T6 (BAIXA) — `pypa/gh-action-pypi-publish@release/v1` é referência de branch 152 commits à frente da v1.9.0

**Medição.** HEAD atual da branch `release/v1`: `7245906fb61fa33a13554f9d5fb856fe61758086`.
Tag v1.9.0 (a última tag): commit `ec4db0b4ddc65acdf4bff5fa45ac92d78b56bdf0`.
`gh api compare ec4...7245... → {"ahead_by":152,"behind_by":0}` — a branch está 152 commits
além da última tag. Não existe tag correspondente ao HEAD da branch.

A forma correta é `@7245906fb61fa33a13554f9d5fb856fe61758086 # release/v1 (HEAD 2026-12-30)`.
O Dependabot com `package-ecosystem: github-actions` não atualiza referências de branch da
mesma forma que tags — ele pode não abrir PRs para este caso. Ver §4 (resíduo R4).

---

## §3 — Alvos de falsificação nos dois sentidos

### Superfície A: `uses:` nos templates gerados (`scaffold.go`, `scaffold_doctor.go`)

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (regressão para tag) | Tag mutável substitui SHA nos 6 sítios | `check_action_pins` / `check_checkout_pin` (após atualização do grep em §Z-8); `go test` (AC4 arm 1); `ci_workflow_version_pin_test.go` |
| **FP** (gate estrito demais) | Rejeita `uses: ./.github/actions/local-action` (ação local) ou `uses: docker://alpine:3` (container) | A nova regex deve excluir referencias sem `/` (locais) e com prefixo `docker://`. Hoje inexistentes neste repo — contra-braço sintético obrigatório no ML-1B. |

### Superfície B: Tabela Go de pins

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (SHA errado consistente) | Tabela e workflow concordam mas ambos apontam para o commit errado | Apenas AC3 (medição manual `gh api` pelo implementador) — ver T1 e §4-R1 |
| **FP** (CRLF no Windows) | Comparação byte-a-byte falha por `\r\n` nos workflows em disco | Normalização `\r\n`→`\n` resolve; arquivo sem normalização falha só no Windows CI |

### Superfície C: `.github/workflows/*.yml` deste repositório

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (Dependabot atualiza workflow, tabela não foi atualizada) | PR do Dependabot fica vermelho: AC4 test falha porque SHA no workflow ≠ SHA na tabela | Intencional por D3 — sinal correto, bloqueia o merge até que a tabela seja atualizada |
| **FP** (pypa branch reference) | Um check ingênuo de "externo sem SHA" marca `release/v1` como não-pinado antes do fix | A regex de classificação "external `uses:`" deve excluir os que já têm SHA; verificar que `@release/v1` é rejeitado como "não SHA" mesmo após ser eventualmente pinado a um commit |

### Superfície D: `check_action_pins` / `check_checkout_pin` em `check-ci-workflow-pin-parity.sh`

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (script não atualizado após fix do template) | Script passa: grep `@v` casa linha ausente, `rv` vazio → "pin não encontrado" → FAIL da checagem mas com mensagem errada. Na verdade `make quality` já falha por outro motivo antes. | O script deve ser atualizado no mesmo ML-1B que atualiza os templates |
| **FP** (regex SHA muito larga) | Casa `actions/checkout@v4sha_de_um_commit_de_v4` ou SHAs em comentários | Grep deve ser `uses: ${action}@[0-9a-f]{40}` ancorado na linha |

### Superfície E: Cenário 7 de falsificação (linha 374)

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (sed no-op, sem guarda) | Cenário não modifica o arquivo; `assert_check_fails` reprovaria porque o check passou — o defeito não seria detectado | Adicionar guarda `cmp -s` como nos cenários 5 e 8; atualizar o vetor `sed` para SHA |
| **FP** | n/a (a guarda reprovaria o próprio setup se o sed fosse eficaz mas o check passasse) | — |

### Superfície F: Asserções de teste `@v7` → forma SHA

| Direção | O que quebra | Qual gate captura |
|---|---|---|
| **FN** (testes aceitam ambas as formas) | Regressão para `@v7` passa nos testes | Usar `strings.Contains(x, "actions/checkout@v7")` como NEGATIVA explícita além da afirmação do SHA |
| **FP** (fixtures `consumer_install_test.go` re-pinas com SHA) | Teste deixa de provar que `update` corrigi consumidor legado com `@v7` | Manter os fixtures de ENTRADA com `@v7`; adicionar asserção na SAÍDA do `update` |

---

## §4 — Resíduo declarado

**R1 (SHA authenticity, MÉDIO — aceito com verificação manual).**  
O design pina por SHA e usa AC4 para garantir consistência tabela↔workflow. Nenhum gate
automático verifica que o SHA é o commit ao qual a tag oficial aponta no repositório upstream.
A verificação é feita uma vez, pelo implementador, via `gh api` no momento do PR (AC3). Se o
repositório upstream remover ou retaguear, nenhum sistema avisa. O Dependabot reabre o PR,
o que serve de sinal indireto.

**R2 (Tags lightweight vs. anotadas — cobertura incompleta do deref).**  
Todos os 9 `uses:` externos além do pypa têm tags lightweight (type=commit medido via `gh api`),
e o pypa não usa tag para o seu pin. Se uma action futura usar tag anotada, o implementador
deve deref manualmente antes de registrar o SHA na tabela.

**R3 (Ações compostas e Docker — transitividade não coberta).**  
`actions/upload-pages-artifact@v5`, `actions/deploy-pages@v5` e
`pypa/gh-action-pypi-publish@release/v1` são compostas ou rodam imagens Docker. Seus
`action.yml` internos podem ter `uses:` aninhados por tag. Esses `uses:` transitivos não são
cobertos por este REQ. São outra superfície e outra causa.

**R4 (pypa `release/v1` sem tag correspondente — Dependabot pode não atualizar).**  
O HEAD atual da branch `release/v1` está 152 commits à frente da tag v1.9.0. Não existe tag
que corresponda ao HEAD. O Dependabot com `package-ecosystem: github-actions` abre PR para
commits em repositórios de actions; comportamento para referências de branch puras é menos
documentado. O pin `@7245906f... # release/v1` pode não receber PR automático do Dependabot,
exigindo atenção manual a cada release do pypa.

**R5 (Regressão D4 sobrevive como SHA→SHA — reclamação original do #720 parcialmente aberta).**  
D4 rejeitou a opção 2 (preservar `uses:` editado à mão). Um consumidor que fixa por SHA via
Dependabot e está à frente da tabela do trackfw terá seus SHAs revertidos pelo próximo
`trackfw update` — para os SHAs da tabela do trackfw, não para `@v7`. O pre-push do
consumidor não reprovará mais (os SHAs são válidos), mas o consumidor regride para uma versão
mais antiga do que a que ele tinha. Isso é o resíduo documentado em D4.

---

## §Z — Contrato recomendado para a Wave 1

### Para ML-1A (Ares: `.github/workflows/` e `dependabot.yml`)

**Z1.** Criar `.github/dependabot.yml`:
```yaml
version: 2
updates:
  - package-ecosystem: "github-actions"
    directory: "/"
    schedule:
      interval: "weekly"
```

**Z2.** Pinar todos os 86 `uses:` externos em `.github/workflows/*.yml` para a forma
`@<sha40> # vX.Y.Z`. SHAs medidos via `gh api` em 2026-12-30 (todos lightweight, type=commit):

| Action | Tag usada | SHA (2026-12-30) |
|---|---|---|
| `actions/checkout` | `@v7` → v7.0.1 | `3d3c42e5aac5ba805825da76410c181273ba90b1` |
| `actions/setup-go` | `@v7` → v7.1.0 | `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` |
| `actions/setup-python` | `@v7` | `6d4fd22b20465ccc0f7354476588e8df7c9ca0e0` |
| `actions/setup-node` | `@v7` | `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` |
| `actions/upload-artifact` | `@v4` | `ea165f8d65b6e75b540449e92b4886f43607fa02` |
| `actions/download-artifact` | `@v4` | `d3f86a106a0bac45b974a628896c90dbdf5c8093` |
| `goreleaser/goreleaser-action` | `@v7` | `a4f02ab5355a589de60d917a659ce617ed19b3de` |
| `actions/upload-pages-artifact` | `@v5` | `184611a949513b20f61dfa428290541c8711cfdf` |
| `actions/deploy-pages` | `@v5` | `368f82528645a54fb793d4d04e342629a3f51346` |
| `pypa/gh-action-pypi-publish` | `@release/v1` (branch) | `7245906fb61fa33a13554f9d5fb856fe61758086` |

Para o pypa, usar `# release/v1 (HEAD 2026-12-30)` como comentário porque não há tag
correspondente ao HEAD. Ver resíduo R4.

**Z3.** ML-1A e ML-1B ambos tocam `trackfw-gate.yml` e `trackfw-validate.yml`. Decisão de
ownership necessária: ML-1B é o dono que gera os arquivos a partir dos templates; ML-1A não
deve editar esses dois manualmente. Ordem de execução: ML-1B primeiro, depois ML-1A copia o
output do template já pinado para os dois arquivos do repo. Ou: ML-1A pina todos os workflows
manualmente e ML-1B regenera os dois arquivos gerenciados no final, sobrescrevendo.

### Para ML-1B (Apolo: tabela Go, templates, testes, script de paridade, `docs/cli-parity.md`)

**Z4.** Tabela Go: declarar `var ActionPins map[string]struct{SHA, Tag string}` (ou similar)
em um arquivo separado em `internal/generators/`. Restrições:
- A tabela deve cobrir pelo menos as 2 actions usadas pelos templates gerados
  (`actions/checkout` e `actions/setup-go`).
- O resto (8 actions só em `.github/`) pode ficar na tabela para fechar AC4 arms 1 e 3
  de forma uniforme. Decisão do arquiteto sobre o escopo.
- Nenhuma linha de `scaffold.go` nem `scaffold_doctor.go` deve conter um SHA literal de 40 hex
  — a checagem atual `grep -nE '[0-9a-f]{40}' scaffold.go scaffold_doctor.go` retorna zero
  linhas: AC2 é verde por construção hoje e deve continuar verde.

**Z5.** Templates: os 6 sítios de emissão (incluindo `scaffold_doctor.go:155`, faltando na
REQ) devem ler da tabela. O comentário em `scaffold.go:1763` é prosa e não deve ser alterado
para SHA (seria confuso e enganoso).

**Z6.** AC4 — teste de acoplamento com 3 braços e contra-braços medidos:
- **Braço 1:** pin da tabela difere do pin em `.github/workflows/` → teste falha.
  Contra-braço: tabela e workflow coincidem → teste passa.
- **Braço 2:** `uses:` externo em `.github/workflows/` não está na forma `@[0-9a-f]{40}` →
  teste falha. Excluir: `uses: ./.github/actions/`, `uses: docker://`, e reusable workflows
  (`jobs.<id>.uses:`). Hoje nenhum desses existe neste repo — cada exclusão precisa de
  contra-braço sintético.
- **Braço 3:** comentário de versão (`# vX.Y.Z`) difere entre tabela e workflow → teste falha.
  Contra-braço: comentário coincide → passa.
- Normalização CRLF: `strings.ReplaceAll(content, "\r\n", "\n")` antes de comparar (R2 do §4-FP).
- Não-vacuidade: o teste deve afirmar que pelo menos N `uses:` externos foram encontrados em
  `.github/workflows/` (piso razoável: 86, medido hoje). Ausência do diretório é FAIL, não skip.

**Z7.** `consumer_install_test.go` fixtures: NÃO modificar os literais `@v7` nas linhas 282–283
e 306–307 (são fixtures de entrada). Re-pinar os sha256 das linhas 266 e 293. Adicionar uma
asserção sobre a SAÍDA do `update` em um temp dir: a saída deve ter a forma SHA, não `@v7`.

**Z8.** `scripts/check-ci-workflow-pin-parity.sh`:
- Atualizar `check_action_pins` e `check_checkout_pin` para verificar `@[0-9a-f]{40}` e
  extrair a tag do comentário `# vX.Y.Z` em vez de `@vN`. O grep deve ser:
  `grep -m1 "uses: ${action}@[0-9a-f]"`.
- Adicionar guarda `cmp -s` ao cenário 7 (linha 374), igual aos cenários 5 e 8.
- Atualizar o `sed` do cenário 7 para modificar o SHA (ex.: trocar os primeiros 10 chars por
  zeros) em vez de `@v7` → `@v4`.
- As funções devem verificar TODAS as ocorrências da action no arquivo, não só a primeira
  (`-m1`), porque todas as 31 ocorrências de `actions/checkout@...` em `.github/workflows/`
  devem ter o mesmo SHA.

**Z9.** `docs/cli-parity.md`: adicionar seção documentando (a) a forma do pin
(`@<sha40> # vX.Y.Z`), (b) a localização da tabela Go, (c) o fluxo de atualização
(Dependabot → PR vermelho com AC4 → atualizar tabela → PR verde).

**Z10.** Gate da Wave 0 que substitui o `exit 1` placeholder no roadmap:
```bash
grep -rqE 'uses: [a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+@v[0-9]' internal/generators/scaffold.go internal/generators/scaffold_doctor.go && echo 'FAIL: template ainda emite @vN' && exit 1 || true
grep -c 'uses:' .github/workflows/quality.yml | grep -q '^0$' && echo 'FAIL: quality.yml vazio' && exit 1 || true
echo 'Wave 0 gate: templates não têm @vN; .github/workflows/ não está vazio'
```
Este gate verifica que os templates foram corrigidos (sem `@vN`) e que os workflows existem.
Falha fechada se os templates ainda tiverem `@vN` após o fix.

---

*Documento escrito por Hades (Security) em 2026-12-30. Nenhuma linha de produto foi editada.*

---

## Auditoria do arquiteto (2026-12-30): aprovada com correções

O texto acima fica como foi entregue. Onde ele divergir desta seção, **vale esta seção**.

1. **T6 e R4 estão errados; a linha do pypa em Z2 também.** A última tag do `pypa/gh-action-pypi-publish` não é a v1.9.0.
   `gh api repos/pypa/gh-action-pypi-publish/releases/latest` devolve `v1.14.3`, e o commit dela é `7245906fb61fa33a13554f9d5fb856fe61758086`,
   o mesmo HEAD de `release/v1`. O pin é `@7245906fb61fa33a13554f9d5fb856fe61758086 # v1.14.3`, e o resíduo R4 deixa de existir.
2. **T4 e Z7 se contradizem.** Se os fixtures de entrada não mudam, o sha256 deles também não muda. Não re-pinar nada.
3. **T2 e Z8, cenário 7:** trocar caracteres do SHA não reprova um check que só verifica a forma. O cenário precisa de duas
   falsificações: a volta para tag (`@v7`) e a major inferior no comentário (`# v4.x.y`), ambas com guarda de no-op.
4. **Z6, braço 2:** um reusable workflow externo (`uses: owner/repo/.github/workflows/x.yml@ref`) **não** é exceção, porque também
   é código de terceiro por referência mutável. Só `./` e `docker://` ficam de fora.
5. **Z10 rejeitado.** Ele mede o estado posterior à Wave 1, e portanto não serve de gate da Wave 0. Vale o gate do roadmap.
6. **Z5:** o comentário de `scaffold.go:1763` passa a dizer só `actions/checkout`, sem versão, para não envelhecer.
7. **Z4:** a tabela Go cobre só as actions que os templates usam (`checkout` e `setup-go`). As outras 8 seriam dado morto no
   binário. Para elas, o teste exige a forma SHA e um único pin por action em todos os workflows.
8. **Z3:** a ordem é ML-1A e depois ML-1B. O ML-1B regenera os dois arquivos gerenciados.

As outras 9 actions foram medidas de novo por outro caminho (`gh api repos/<r>/commits/<tag>` cruzado com `/tags`), e os SHAs
conferem com Z2.
