BINARY=trackfw
BUILD_DIR=bin
HASH_CMD := $(shell command -v sha256sum >/dev/null 2>&1 && echo sha256sum || echo "shasum -a 256")

.PHONY: build test parity parity-rest parity-falsify falsify-recalibrate self-governance lint check-prereqs quality install clean check-integration-assets package-smoke check-required-full check-gates-remutation gen-manifests

build:
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/trackfw

test:
	# ML-1A (REQ-2026-11-20, #690): teto por pacote — internal/generators em 5m,
	# demais pacotes em 2m. Ponto único: quality.yml e release.yml chamam make test.
	# Guarda de vacuidade: lista de pacotes vazia reprova o alvo.
	TRACKFW_DISABLE_EXTERNAL_COMMANDS=1 go test -timeout 5m ./internal/generators/
	pkgs=$$(go list ./... | grep -v '^github\.com/kgsaran/trackfw/internal/generators$$'); \
	[ -n "$$pkgs" ] || { echo 'ERROR: lista de pacotes vazia — verificar go list'; exit 1; }; \
	TRACKFW_DISABLE_EXTERNAL_COMMANDS=1 go test -timeout 2m $$pkgs

# ML-2G (ROADMAP-2026-09-06-perfil-e-aceleracao-do-check-gates-falsify): o alvo
# `parity` foi dividido em dois -- `parity-rest` (os gates curtos) e
# `parity-falsify` (só o gate que domina o tempo de parede, ~78% do job) --
# para que o job `parity` do CI possa shardar o segundo em jobs de matriz
# enquanto o primeiro roda uma vez só, em paralelo. `parity` continua
# executando os dois, na mesma ordem de antes (build -> resto -> falsify).
# `scripts/check-parity-call-site-pins.sh` não distingue por alvo (lê
# toda linha de recipe do Makefile), então os pins de HASH_CMD_BIN/PYTHON_BIN
# continuam cobertos onde já estavam.
# ML-3A/3B/3C (v8): remoção das reimplementações Node e Python. test-node e
# test-python removidos de quality. Gates de paridade tripla removidos de
# parity-rest. Gates REESCREVER mantidos com braços Go apenas.
parity: build parity-rest parity-falsify

parity-rest: build
	# Defeito 3 (PR #352): valida sintaxe YAML de todos os .github/workflows/*.yml
	# antes do push, sem credencial. Guarda de vacuidade: falha se nenhum arquivo
	# encontrado. Fecha a classe: workflow inválido não atravessa mais o ciclo local.
	# ML-3C: também valida `needs:` para detectar referências a jobs removidos.
	python3 scripts/check-workflow-yaml.py
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-validate-rule-pins.sh
	scripts/check-referential-integrity.sh
	scripts/check-req-path-literals.sh
	scripts/check-parity-contract-coverage.sh
	scripts/check-static-assets.sh
	scripts/check-integration-assets.sh
	scripts/check-tty-detection.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-barrier.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-slash-parity.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-rules-parity.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-update-parity.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-release-tag-parity.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-git-branch-guard-hook-schema.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-git-branch-guard-hook-schema.sh --self-test
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-serve-address-parity.sh
	scripts/check-serve-browser-security.sh
	scripts/check-serve-api-file-security.sh
	# ML-1A (REQ-2026-09-17-jira-base-url-*): AC7 anti-reintroduction gate — no authenticated
	# URL built by string concatenation from a config-derived field in internal/**/*.go.
	scripts/check-jira-url-concat.sh --self-test
	scripts/check-jira-url-concat.sh
	scripts/check-raw-read-ban.sh
	# ML-1B (ROADMAP-2026-09-23-bash-consome-stdout-de-python3-sem-normalizar-crlf...):
	# todo $(python3 ...) em scripts/*.sh normaliza via strip_cr (lib-crlf-normalize.sh).
	# Impede reintroducao de captura sem normalizacao apos ML-1A corrigir os 19 sitios.
	scripts/check-crlf-normalize-capture.sh
	# ML-1B (ROADMAP-2026-09-23-a-apuracao-do-censo-morre-no-shard-limpo...):
	# nenhuma captura $$(cmd ... || echo N) sobre comando que JA emite no caminho de
	# falha. `grep -c` imprime "0" e sai 1: o `|| echo 0` acrescenta uma segunda
	# linha, a captura vira $$'0\n0' e o $$(( )) a jusante quebra — foi o que matou
	# a apuracao do censo de Windows no primeiro shard limpo. Forma correta:
	# VAR=$$( { grep -ac 'PAT' "$$F" || true; } ).
	scripts/check-emitting-capture-fallback.sh
	# ML-2H (ROADMAP-2026-09-23-a-apuracao-do-censo-morre-no-shard-limpo...):
	# gate IRMAO do de cima, para a captura SEM FALLBACK NENHUM cujo rc PROPAGA —
	# `v=$$(grep PAT f)`, `v=$$(a | grep PAT)` e `v=$$(a | grep PAT | b)` sob pipefail.
	# Ali o rc de "nao casou" mata o script sob set -e, trocando o diagnostico que a
	# linha seguinte ja escreveu por MORTE MUDA. Forma correta: `v=$$( { grep … || true; } )`
	# — e, quando o valor e COMPARADO com outra captura, o `|| true` SOZINHO vira
	# aprovacao vacua (ML-2I): precisa tambem de guarda de nao-vacuidade.
	# Alargar o gate de cima para cobrir esta forma foi medido e reprovado (ML-2E):
	# sem a exigencia de fallback, a regex dele acusaria todo $$(a | b) legitimo.
	scripts/check-unguarded-capture-rc.sh
	# ML-1B (ROADMAP-2026-09-24-caminho-posix-interpolado-dentro-do-codigo-python...):
	# nenhum caminho interpolado pelo shell DENTRO do texto do programa Python. O MSYS
	# converte caminho POSIX -> Windows em `argv`, e NAO dentro de string de codigo: o
	# `python3 -c "… open('$$VAR') …"` recebe /d/a/... literal e morre com FileNotFoundError.
	# Medido no run 36017761462: matou o chunk_0 inteiro do censo de Windows (CHUNK_ABORT)
	# e removeu o rotulo integration-assets/direction-b-shim-absent — dano do tipo REMOVE
	# MEDICAO, nao do tipo produz vermelho. Forma correta: passar por `sys.argv[1]`
	# (precedente VIVO: check-thirdparty-parity.sh:167; heredoc citado em :176).
	# O discriminante olha a CLASSE DE CITACAO, nao o token `$$`: `-c '…'` e `<<'PY'` nao
	# expandem, e acusa-los reprovaria a linha que o PR #417 acabou de consertar.
	scripts/check-interpolated-path-in-python.sh
	# ML-2A (ROADMAP-2026-08-31-guarda-de-folha-resolve-o-caminho-e-afirma-contencao-antes-de-escrever):
	# todo sítio de escrita em internal/**/*.go (produção) carrega marcador write-containment-allowed:
	# ou reprova. Impede reintrodução de escrita desguardada após a Wave 1. Nasce falsificável.
	unset WRITE_CONTAINMENT_SCAN_DIR && scripts/check-write-containment.sh
	scripts/check-write-containment.sh --self-test
	# ML-1B (ROADMAP-2026-09-28-trackfw-init-reexecutado-destroi-configuracao-do-consumidor):
	# todo os.WriteFile em internal/generators/scaffold.go que toca arquivo autorado pelo
	# consumidor (trackfw.yaml, lefthook.yml) deve ter ReadFile no mesmo bloco de funcao
	# OU marker consumer-config-merge-allowed: na linha ou na linha acima. Impede
	# reintroducao de overwrite incondicional apos a correcao da Wave 1.
	scripts/check-init-preserves-user-config.sh --self-test
	scripts/check-init-preserves-user-config.sh
	# ML-1B (REQ-2026-09-29 / ADR-2026-09-29 — context reporta zero ADRs onde status reporta 145):
	# nenhum enumerador de ADR em internal/ usa os.ReadDir ou filepath.Glob raiz-only em vez de
	# walkADRFilePaths/ResolveADRFiles. Impede reintroducao dos 3 sitios de classe-(iii)
	# corrigidos por ML-1A (context.go, adr.go ListADRs, adr.go NewADRDraft).
	scripts/check-adr-enumeration-single-point.sh --self-test
	scripts/check-adr-enumeration-single-point.sh
	# ML-1B (ROADMAP-2026-09-11-o-ciclo-testa-onde-funciona): toda criacao de
	# symlink/fifo em arquivo de teste passa por guarda de capacidade (nao por
	# guarda de plataforma). Gate impede a decima-primeira instancia da issue #315.
	scripts/check-symlink-privilege-guard.sh
	scripts/check-symlink-privilege-guard.sh --self-test
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-agent-models-parity.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-agent-namespace-union.sh
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-thirdparty-parity.sh
	scripts/check-install-version-pin.sh
	scripts/check-install-checksum.sh
	scripts/check-ci-workflow-pin-parity.sh
	scripts/check-ci-workflow-job-id-collision.sh
	scripts/check-ci-workflow-binary-provenance.sh
	# ML-3C: REESCREVER — Partes B e C (pins comportamentais do barrier) preservadas.
	# Apenas as invocações cross-runtime node/py da Parte A foram removidas.
	# ML-1B-bis: a tripwire de disco (TRACKFW_SELF_GOVERNED=1) foi movida para o alvo
	# `self-governance` — invocado pelo CI do upstream, não pela suíte geral. O consumidor
	# continua rodando as Partes B e C (corpus congelado, hashes) sem a tripwire.
	GO_BIN=$(BUILD_DIR)/$(BINARY) HASH_CMD_BIN="$(HASH_CMD)" scripts/check-roadmap-barrier-contract.sh
	# Usage e erro de USO; violacao e erro de RUNTIME. O gate exercita as DUAS
	# direcoes e traz self-test: um gate que so afirmasse a supressao passaria
	# num binario que nunca imprime usage, inclusive quando o usuario erra a linha.
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-usage-silencing.sh
	scripts/check-usage-silencing.sh --self-test
	scripts/check-ref-separator-portability.sh
	scripts/check-output-encoding-declared.sh
	# REQ-2026-09-02 ML-1B AC3: autoteste do gate de declaracao de encoding Python (ALVO 1 + ALVO 2).
	scripts/check-output-encoding-declared.sh --self-test
	scripts/check-parity-call-site-pins.sh
	# ML-1C (fix/orphan-req-reprova-estado-correto): cada regra que decide "esta REQ
	# deveria ter roadmap?" deve chamar reqStatusIsDone antes de emitir violation.
	# Regras sob contrato: req_has_roadmap (validator.go) e traceid_orphan_req (validator_traceid.go).
	# Janela de extração: narrow (readFileForRule → applyRule), não função inteira.
	# Isenções explícitas: req_roadmap_lifecycle (já filtra via reqStatusIsOpen),
	# ref_targets_exist (mede existência de arquivo, não obrigação de vínculo).
	scripts/check-req-roadmap-rule-is-status-aware.sh --self-test
	scripts/check-req-roadmap-rule-is-status-aware.sh
	# ML-NOVO (ROADMAP-2026-09-11-serve-interpola-host-...): gate da classe — todo
	# check-*.sh deve ter consumidor. Inclui --self-test para falsificar os 4 braços.
	scripts/check-orphan-gates.sh --self-test
	scripts/check-orphan-gates.sh
	# --self-test: `make parity` roda fora de um pull request, entao nao ha corpo de
	# PR para medir. O autoteste exercita o MESMO matcher que o CI usa (nao ha
	# segunda copia da regex) nas duas direcoes + a guarda de vacuidade. A medicao
	# do corpo real acontece no job `pr-closing-keyword` de
	# .github/workflows/pr-closing-keyword.yml -- workflow PROPRIO desde o ML-N3 da
	# REQ-2026-09-05, porque ele precisa do tipo de evento `edited` e po-lo no
	# quality.yml dispararia as 13 suites daquele arquivo a cada edicao de descricao.
	scripts/check-pr-closing-keyword.sh --self-test
	# ML-2A (ROADMAP-2026-09-06-ratchet-por-nome-e-classe-propria-para-suite-que-nao-carrega):
	# autoteste do ratchet de nomes do Windows. Roda localmente sem artefatos de CI (--self-test
	# usa artefatos sinteticos). A verificacao real acontece no step "ML-2A — ratchet de nomes"
	# do job windows-full-suites em .github/workflows/quality.yml.
	python3 scripts/check-windows-known-failures.py --self-test
	# ML-4B corretivo: autoteste do gate de concordância entre declared/required/workflow checks.
	# --self-test usa fixtures sinteticas (sem chamada ao gh api nem leitura de workflow).
	# O job CI roda --scope dw (D\W apenas, sem token). A verificacao completa D/R/W
	# usa 'make check-required-full' (requer credencial de mantenedor, ver alvo abaixo).
	python3 scripts/check-required-status-checks.py --self-test
	# ML-1D (ROADMAP-2026-09-11-o-ciclo-testa-onde-funciona): autoteste do gate
	# de anotações de job. A verificação real acontece no workflow check-annotations.yml
	# (workflow_run, só roda da branch default após merge à main).
	python3 scripts/check-job-annotations.py --self-test
	# ML-1A (v8 ROADMAP-2026-09-12-v8-um-binario-muitos-canais): AC3 + partial #338.
	# Generates platform manifests from internal/version/version.go (single source of truth)
	# and verifies each manifest version matches the Go source AND the CHANGELOG top section.
	scripts/check-manifest-version-gate.sh
	# ML-1A (v8 ROADMAP-2026-09-12-v8-um-binario-muitos-canais): D2 — paridade de plataformas.
	# Asserts .goreleaser.yaml build matrix == gen-platform-manifests.sh PLATFORMS.
	# Divergence is permanent: publishing @trackfw-bin/X without a binary is irreversible.
	scripts/check-platform-matrix-parity.sh
	# ML-1A-D6write (v8): normalização semver→PEP440 no nome da wheel.
	scripts/check-wheel-filename.sh
	# ML-1B (ROADMAP-2026-10-28-documentacao-e-canais-refletem-o-produto-11-x): AC3 —
	# METADATA da wheel contém Description-Content-Type e corpo igual ao README.md.
	# Contra-braços auto-falsificantes: README ausente/vazio, Content-Type removido, corpo vazio.
	scripts/check-wheel-metadata-readme.sh
	# ML-1A (v8): D7 — conteúdo dos pacotes publicados.
	scripts/check-channels-content.sh --self-test
	# ML-1D (v8): AC9 — byte-identidade do shim.
	scripts/check-shim-byte-identity.sh
	# ML-1E (v8): AC10 — instalação sob restrição.
	scripts/check-install-restriction.sh
	# ML-1F (v8): gate de NUL literal em fonte. Exceções estruturais removidas (ML-3A apagou os
	# dois arquivos npm/src que tinham NUL; o arquivo de exceções foi limpo junto).
	scripts/check-no-literal-nul-in-source.sh --self-test
	scripts/check-no-literal-nul-in-source.sh
	# ML-3C (v8): pins comportamentais do validate extraídos antes da deleção do check-validate-parity.sh.
	# ML-3E (v8): garante que .goreleaser.yaml declara prerelease: auto no bloco release:.
	# Sem essa chave, o GoReleaser usa false (padrão), e tags rc publicam como latest estável.
	# Medido em 2026-09-16: v8.0.0-rc1 ficou como latest por 3 dias. --self-test inclui
	# as duas direções de falsificação (chave ausente/errada e configuração correta).
	scripts/check-goreleaser-prerelease.sh --self-test
	scripts/check-goreleaser-prerelease.sh
	# ML-3C (ROADMAP-2026-09-09-req-nasce-orfa-porque-criar-req-e-criar-roadmap-sao-dois-comandos...):
	# AC14 -- a medicao que autorizou o matcher branch<->roadmap do ML-3A vira gate. Corpus
	# CONGELADO em scripts/testdata/branch-roadmap-slug-corpus/ (205 branches x 201 roadmaps +
	# o caso externo do #273), nunca consulta a git/gh em tempo de gate: corpus alcancavel so
	# por ref local e corpus que o CI nao tem (licao do ML-7C da REQ-2026-08-31). Mutacao no
	# matcher reprova NOMEANDO a branch cujo veredito mudou. O --self-test reconstroi o matcher
	# com o limiar mutado em copia isolada do modulo (jamais na arvore real) e exige que o gate
	# reprove nomeando -- mais as 4 guardas de nao-vacuidade (corpus ausente, populacao zero,
	# pin do limiar divergente, identidade fixture<->disco).
	# unset TRACKFW_SLUG_CORPUS_DIR: mesma razao do WRITE_CONTAINMENT_SCAN_DIR acima -- override
	# esquecido no ambiente nao pode apontar o gate para outro corpus.
	unset TRACKFW_SLUG_CORPUS_DIR && GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-roadmap-slug-matching.sh --self-test
	unset TRACKFW_SLUG_CORPUS_DIR && GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/check-roadmap-slug-matching.sh
	# ML-1A (REQ-2026-10-02-driver-de-falsificacao-paralelo-espera-para-sempre-por-chunk-
	# que-nao-termina-limite-de-tempo-por-chunk-com-fail-nomeado.md): autoteste do limite
	# de tempo por chunk em run-gates-falsify-parallel.sh. Exercita 5 bracos: timeout
	# invalido aborta, chunks normais passam, chunk travado e morto com FAIL nomeado e
	# arvore impressa, isolamento de stdin, e contra-braco (driver antigo 0bf66679 nao
	# termina). Ligado SOMENTE em parity-rest (ubuntu-latest): kill -- -PGID nao existe
	# em Git Bash / MSYS, o script skipa declaradamente nessa plataforma (residuo R4).
	scripts/check-falsify-chunk-timeout.sh
	# ML-1A (REQ-2026-10-03, #403): autoteste da recalibracao dos pesos do falsify.
	# Exercita 4 bracos (run completo, shard ausente, fork, ts invalido) e 2 provas
	# de mordida (S1: guarda do fork; S2: guarda do shard ausente). Sem RUN real:
	# usa gh falso em $SCRATCH, nao chama a API do GitHub.
	scripts/check-falsify-recalibrate.sh
	# ML-1D (ADR-2026-11-06 D5): | grep -q sob pipefail causa 141 (SIGPIPE) intermitente.
	# A forma correta é | grep ... >/dev/null. Este gate impede a reintrodução do padrão.
	bash scripts/check-no-grep-q-under-pipefail.sh --self-test
	bash scripts/check-no-grep-q-under-pipefail.sh
	# REQ-2026-11-07 / #671: trap EXIT que cita variável local é desvinculada antes do EXIT
	# disparar; valor deve ser capturado no momento da instalação com printf %q.
	bash scripts/check-no-trap-local-var.sh --self-test
	bash scripts/check-no-trap-local-var.sh
	# ML-1B (REQ-2026-11-11 #676): every V=$(mktemp …) must have guaranteed EXIT cleanup per ADR D2.
	bash scripts/check-mktemp-cleanup.sh --self-test
	bash scripts/check-mktemp-cleanup.sh
	# REQ-2026-11-12: self-test verifies the allowlist covers all 27 arms
	scripts/check-needs-success.sh --self-test
	# ML-1B (REQ-2027-01-01, #724): autotestes sem rede do aviso de versao nova do
	# GoReleaser e da conferencia do release simulado.
	python3 scripts/goreleaser-update-notice.py --self-test
	scripts/check-goreleaser-snapshot.sh --self-test

parity-falsify: build
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/run-gates-falsify-parallel.sh

# ML-1A (REQ-2026-10-03, #403): recalibracao dos pesos do falsify a partir de
# timing logs do CI. Requer RUN=<run-id> (ex: make falsify-recalibrate RUN=1234567890).
# Autoteste: check-falsify-recalibrate.sh, ligado em parity-rest (roda no CI a cada push).
falsify-recalibrate:
ifndef RUN
	$(error RUN nao definido -- use: make falsify-recalibrate RUN=<run-id>)
endif
	bash scripts/falsify-recalibrate.sh $(RUN)

# ML-1B-bis (ROADMAP-2026-09-22-teste-e-gate-leem-a-arvore-de-governanca-do-
# repositorio-onde-rodam-e-o-consumidor-nao-consegue-rodar-a-suite.md):
# Alvo de governança do upstream. Invoca a tripwire de disco que exige os 144
# roadmaps do mantenedor no disco — não faz parte de `parity-rest` porque o
# consumidor não possui esses artefatos. Chamado pelo CI do upstream
# (parity-other-gates, .github/workflows/quality.yml).
# TRACKFW_SELF_GOVERNED=1: pin verificado por check-parity-call-site-pins.sh
# (ML-2E, mesma família de HASH_CMD_BIN). Remover este pin reprova o gate.
self-governance: build
	TRACKFW_SELF_GOVERNED=1 GO_BIN=$(BUILD_DIR)/$(BINARY) HASH_CMD_BIN="$(HASH_CMD)" scripts/check-roadmap-barrier-contract.sh

check-required-full:
	# D/R/W — verificação completa: declared vs required_status_checks (API) vs workflow checks.
	# Requer credencial de mantenedor: gh auth login com scope 'repo'.
	# NUNCA em CI: GITHUB_TOKEN não tem permissão de administrador para ler
	# /branches/main/protection (medido em run CI 34605163678, PR #317 — retornou 404).
	# Pré-condição de release: execute ANTES de 'git tag -a'.
	python3 scripts/check-required-status-checks.py

check-gates-remutation:
	# AC5: re-mutação de gates existentes. Roda a suíte completa de falsificação.
	# NUNCA em CI de PR. Pré-condição de release: execute ANTES de 'git tag -a'.
	GO_BIN=$(BUILD_DIR)/$(BINARY) scripts/run-gates-falsify-parallel.sh

check-integration-assets:
	scripts/check-integration-assets.sh

package-smoke: build check-integration-assets
	# PYTHON_BIN pinado (ML-2E).
	PYTHON_BIN=python3 scripts/smoke-integration-packages.sh

lint:
	go vet ./...

# check-prereqs — qualifica o ambiente antes de rodar qualquer suíte (AC4).
# Cada ferramenta é verificada via execução (não apenas presença no PATH).
# Para git: git --version (Prescrição 5 — executar, não apenas localizar).
# Para bash: exige versão 4+ via BASH_VERSINFO[0]; /bin/bash do macOS é 3.2 e não
# suporta declare -A nem mapfile, usados pelos scripts de paridade.
# Para módulo Python: python3 -c 'import <mod>' (verifica o módulo, não apenas o intérprete).
# Sem ferramenta: imprime ERRO nomeado e sai rc=1 após checar todas.
# Com tudo presente: rc=0, sem saída além do eco normal do make.
check-prereqs:
	@_fail=0; \
	go version >/dev/null 2>&1 \
	  || { printf 'ERRO: ambiente incompleto — go não encontrado\n'; _fail=1; }; \
	python3 --version >/dev/null 2>&1 \
	  || { printf 'ERRO: ambiente incompleto — python3 não encontrado\n'; _fail=1; }; \
	python3 -c 'import yaml' >/dev/null 2>&1 \
	  || { printf 'ERRO: ambiente incompleto — yaml (módulo Python) não encontrado\n'; _fail=1; }; \
	git --version >/dev/null 2>&1 \
	  || { printf 'ERRO: ambiente incompleto — git não encontrado\n'; _fail=1; }; \
	bash -c '[ "$${BASH_VERSINFO[0]}" -ge 4 ]' >/dev/null 2>&1 \
	  || { printf 'ERRO: ambiente incompleto — bash 4+ não encontrado (os scripts usam declare -A e mapfile)\n'; _fail=1; }; \
	exit $$_fail

quality: check-prereqs test lint parity

install: build
	mv $(BUILD_DIR)/$(BINARY) /usr/local/bin/$(BINARY)

# gen-manifests — generates per-platform @trackfw-bin/<platform>/package.json artefacts
# from the single version source in internal/version/version.go. Output is gitignored
# (build/npm-platform/). Run this before publishing platform npm packages.
gen-manifests:
	scripts/gen-platform-manifests.sh

clean:
	rm -rf $(BUILD_DIR)
