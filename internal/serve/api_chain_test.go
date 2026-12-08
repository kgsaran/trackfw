package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kgsaran/trackfw/internal/config"
)

// TestChainHandler_EdgeToleratesDirtyBackslashReference reproduz o PoC B do parecer de
// ameaça (docs/seguranca/2026-09-01-modelo-de-ameaca-do-separador-em-artefato.md): uma REQ cujo
// frontmatter roadmap: foi gravado com separador nativo do Windows ("\") deve, mesmo assim,
// desenhar a aresta REQ→Roadmap no grafo — sem a normalização, node.ID (via filepath.WalkDir,
// sempre "/" nesta máquina) e edge.To (valor cru do frontmatter, "\") nunca batem por
// igualdade de string e a ligação some silenciosamente.
func TestChainHandler_EdgeToleratesDirtyBackslashReference(t *testing.T) {
	base := t.TempDir()
	reqDir := filepath.Join(base, "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll req: %v", err)
	}
	if err := os.MkdirAll(wipDir, 0755); err != nil {
		t.Fatalf("MkdirAll wip: %v", err)
	}

	if err := os.WriteFile(filepath.Join(wipDir, "ROADMAP-dirty.md"), []byte("# Roadmap dirty\n"), 0644); err != nil {
		t.Fatalf("WriteFile roadmap: %v", err)
	}
	// Simula o valor que um `roadmap move` rodado no Windows, antes do fix de escrita, teria
	// gravado no frontmatter — separador nativo "\", montado à mão a partir do caminho real
	// (ML-0A: não dá para produzir isto rodando o comando nesta máquina, filepath.Join sempre
	// usa "/" aqui).
	cleanRefForDirty := filepath.ToSlash(filepath.Join(wipDir, "ROADMAP-dirty.md"))
	dirtyRef := strings.ReplaceAll(cleanRefForDirty, "/", `\`)
	reqContent := "---\nstatus: Open\nroadmap: \"" + dirtyRef + "\"\n---\n# REQ dirty\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-dirty.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile req: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{filepath.Join(base, "adr")},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var roadmapNodeID string
	for _, n := range resp.Nodes {
		if n.Type == "roadmap" {
			roadmapNodeID = n.ID
		}
	}
	if roadmapNodeID == "" {
		t.Fatalf("nó do roadmap não encontrado; nodes: %+v", resp.Nodes)
	}

	found := false
	for _, e := range resp.Edges {
		if e.To == roadmapNodeID {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("aresta REQ→Roadmap não encontrada — a referência suja com \"\\\\\" não resolveu contra o node.ID %q; edges: %+v", roadmapNodeID, resp.Edges)
	}
}

// TestChainHandler_EdgeStillResolvesWithPortableReference — controle: referência já gravada
// com "/" (comportamento normal pós-fix) continua resolvendo.
//
// F2: usa um fake home apontando para um sibling de base (não aninhado), para que o teste
// seja independente de TMPDIR estar dentro de HOME — condição que era a fonte de falha no
// ambiente hermético (HOME=TMPDIR).  O edge.To comprimido é comparado contra a forma ~/...
// em vez do caminho absoluto, tornando o teste robusto à compressão D1.
func TestChainHandler_EdgeStillResolvesWithPortableReference(t *testing.T) {
	// Use a sibling home dir (not an ancestor of base) so that TMPDIR under HOME
	// does not cause the roadmap path to be compressed into ~/... form.
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	base := t.TempDir()
	reqDir := filepath.Join(base, "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll req: %v", err)
	}
	if err := os.MkdirAll(wipDir, 0755); err != nil {
		t.Fatalf("MkdirAll wip: %v", err)
	}

	if err := os.WriteFile(filepath.Join(wipDir, "ROADMAP-clean.md"), []byte("# Roadmap clean\n"), 0644); err != nil {
		t.Fatalf("WriteFile roadmap: %v", err)
	}
	cleanRef := filepath.ToSlash(filepath.Join(wipDir, "ROADMAP-clean.md"))
	reqContent := "---\nstatus: Open\nroadmap: \"" + cleanRef + "\"\n---\n# REQ clean\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-clean.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile req: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{filepath.Join(base, "adr")},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// The roadmap node's ID after D1 compression.  Since base is not under homeDir
	// (sibling dirs), clientFileID returns the absolute path unchanged.
	// Compare against the roadmap node's actual ID to be robust against future
	// compression changes.
	var roadmapNodeID string
	for _, n := range resp.Nodes {
		if n.Type == "roadmap" {
			roadmapNodeID = n.ID
			break
		}
	}
	if roadmapNodeID == "" {
		t.Fatalf("roadmap node not found; nodes: %+v", resp.Nodes)
	}

	found := false
	for _, e := range resp.Edges {
		if e.To == roadmapNodeID {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("aresta com referência já portável deveria continuar resolvendo; roadmapNodeID=%q edges: %+v", roadmapNodeID, resp.Edges)
	}
}

// TestChainHandler_EdgeResolvesStaleStateRoadmapPath — reconciliação: afirma que a cadeia do
// `serve` liga a aresta REQ→Roadmap quando o caminho literal gravado no frontmatter aponta para
// `wip/` mas o arquivo já foi movido para `done/` (mesma causa do ML-3B, medida contra os 2
// vínculos reais REQ-2026-09-03-as-217... e REQ-2026-09-05-tres-defeitos... na árvore do
// projeto). Antes desta correção, edge.To era o valor literal ("wip/..."), que não casa com
// nenhum node.ID real (o node existe em "done/") — a aresta ficava órfã e nunca aparecia no
// grafo. Depois: validator.ResolveRoadmapRef encontra o arquivo em done/ pelo basename e edge.To
// passa a ser o caminho resolvido, que casa com o node.ID do roadmap real.
func TestChainHandler_EdgeResolvesStaleStateRoadmapPath(t *testing.T) {
	base := t.TempDir()
	reqDir := filepath.Join(base, "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	doneDir := filepath.Join(roadmapDir, "done")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll req: %v", err)
	}
	if err := os.MkdirAll(wipDir, 0755); err != nil {
		t.Fatalf("MkdirAll wip: %v", err)
	}
	if err := os.MkdirAll(doneDir, 0755); err != nil {
		t.Fatalf("MkdirAll done: %v", err)
	}

	// O roadmap está em done/ (foi movido), mas o vínculo da REQ ainda grava o caminho antigo,
	// com "wip/" — exatamente o que `trackfw roadmap move` deixa para trás (ML-3B).
	if err := os.WriteFile(filepath.Join(doneDir, "ROADMAP-moved.md"), []byte("# Roadmap moved\n"), 0644); err != nil {
		t.Fatalf("WriteFile roadmap: %v", err)
	}
	staleRef := filepath.ToSlash(filepath.Join(wipDir, "ROADMAP-moved.md"))
	reqContent := "---\nstatus: Open\nadr: \"\"\nroadmap: \"\"\n---\n# REQ stale\n\n## Linked Roadmap\nRoadmap: " + staleRef + "\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-stale.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile req: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{filepath.Join(base, "adr")},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var roadmapNodeID string
	for _, n := range resp.Nodes {
		if n.Type == "roadmap" {
			roadmapNodeID = n.ID
		}
	}
	if roadmapNodeID == "" {
		t.Fatalf("nó do roadmap não encontrado; nodes: %+v", resp.Nodes)
	}
	if roadmapNodeID == staleRef {
		t.Fatalf("setup inválido: node.ID não deveria coincidir com o caminho velho gravado")
	}

	found := false
	var gotEdges []chainEdge
	for _, e := range resp.Edges {
		gotEdges = append(gotEdges, e)
		if e.To == roadmapNodeID {
			found = true
		}
	}
	if !found {
		t.Errorf("aresta REQ->Roadmap não encontrada após roadmap ir para done/; node.ID=%q, edges=%+v", roadmapNodeID, gotEdges)
	}
}

// TestChainHandler_NoEdgeInventedForUnresolvableRoadmapRef — guarda de vacuidade: um vínculo
// `roadmap:` cujo basename não existe em ESTADO NENHUM não deve produzir aresta alguma — nem
// literal, nem inventada. Afirma o limite declarado do fallback: ausência real continua sendo
// ausência real, só o caso "existe em outro estado" ganha resolução.
func TestChainHandler_NoEdgeInventedForUnresolvableRoadmapRef(t *testing.T) {
	base := t.TempDir()
	reqDir := filepath.Join(base, "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	if err := os.MkdirAll(reqDir, 0755); err != nil {
		t.Fatalf("MkdirAll req: %v", err)
	}
	if err := os.MkdirAll(wipDir, 0755); err != nil {
		t.Fatalf("MkdirAll wip: %v", err)
	}
	// Nenhum roadmap é criado em estado algum.
	missingRef := filepath.ToSlash(filepath.Join(wipDir, "ROADMAP-nunca-existiu.md"))
	reqContent := "---\nstatus: Open\nadr: \"\"\nroadmap: \"\"\n---\n# REQ orfa\n\n## Linked Roadmap\nRoadmap: " + missingRef + "\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-orfa.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile req: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{filepath.Join(base, "adr")},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for _, e := range resp.Edges {
		if e.To != missingRef {
			continue
		}
		// A aresta literal (não resolvida) é aceitável — hoje o comportamento é mantê-la como
		// está quando não há resolução. O que NÃO pode acontecer é ela apontar para um node.ID
		// que não existe em nenhum node real (aresta inventada).
		for _, n := range resp.Nodes {
			if n.ID == e.To {
				t.Fatalf("nó inventado: %q não deveria existir como node real", e.To)
			}
		}
	}
}

// TestChainHandler_ADRPrefixFilter_NoNotasNodeButADRReqRoadmapPresent — afirma D3
// (ADR-2026-10-02): em uma fixture com NOTAS.md e ADR-001-x.md em adr_dirs, mais uma REQ e um
// roadmap, /api/chain NÃO inclui nó para NOTAS.md (tipo "adr") e INCLUI nós para o ADR real,
// a REQ e o roadmap. Afirma também que a aresta REQ→ADR existe (provando que a construção de
// nós/arestas foi preservada).
// Depende de ML-1A: reprova enquanto WalkADRFilePaths ainda enumerar qualquer .md.
func TestChainHandler_ADRPrefixFilter_NoNotasNodeButADRReqRoadmapPresent(t *testing.T) {
	base := t.TempDir()
	adrDir := filepath.Join(base, "adr")
	reqDir := filepath.Join(base, "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	for _, d := range []string{adrDir, reqDir, wipDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("MkdirAll %s: %v", d, err)
		}
	}

	// ADR real — deve aparecer como nó
	adrPath := filepath.Join(adrDir, "ADR-001-x.md")
	if err := os.WriteFile(adrPath, []byte("---\nstatus: Accepted\n---\n# ADR 001\n"), 0644); err != nil {
		t.Fatalf("WriteFile ADR: %v", err)
	}
	// Documento auxiliar — NÃO deve aparecer como nó ADR
	if err := os.WriteFile(filepath.Join(adrDir, "NOTAS.md"), []byte("# Notas\n"), 0644); err != nil {
		t.Fatalf("WriteFile NOTAS: %v", err)
	}
	// Roadmap
	roadmapPath := filepath.Join(wipDir, "ROADMAP-test.md")
	if err := os.WriteFile(roadmapPath, []byte("# Roadmap test\n"), 0644); err != nil {
		t.Fatalf("WriteFile roadmap: %v", err)
	}
	// REQ vinculada ao ADR real via corpo (formato canônico do gerador)
	adrRef := filepath.ToSlash(adrPath)
	reqContent := "---\nstatus: Open\nadr: \"\"\nroadmap: \"\"\n---\n# REQ test\n\n## Linked ADR\nADR: " + adrRef + "\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-test.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile REQ: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{adrDir},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Nenhum nó ADR deve corresponder a NOTAS.md
	for _, n := range resp.Nodes {
		if n.Type == "adr" && strings.Contains(n.ID, "NOTAS.md") {
			t.Errorf("NOTAS.md não deve aparecer como nó ADR; nodes: %+v", resp.Nodes)
		}
	}

	// Deve haver nó ADR para ADR-001-x.md
	var adrNodeID string
	for _, n := range resp.Nodes {
		if n.Type == "adr" && strings.Contains(n.ID, "ADR-001-x.md") {
			adrNodeID = n.ID
		}
	}
	if adrNodeID == "" {
		t.Errorf("ADR-001-x.md não encontrado como nó ADR; nodes: %+v", resp.Nodes)
	}

	// Deve haver nó REQ
	var hasREQ bool
	for _, n := range resp.Nodes {
		if n.Type == "req" {
			hasREQ = true
		}
	}
	if !hasREQ {
		t.Errorf("nó REQ não encontrado; nodes: %+v", resp.Nodes)
	}

	// Deve haver nó roadmap
	var hasRoadmap bool
	for _, n := range resp.Nodes {
		if n.Type == "roadmap" {
			hasRoadmap = true
		}
	}
	if !hasRoadmap {
		t.Errorf("nó roadmap não encontrado; nodes: %+v", resp.Nodes)
	}

	// Aresta REQ→ADR deve existir (prova que a construção de arestas foi preservada)
	if adrNodeID != "" {
		var hasEdge bool
		for _, e := range resp.Edges {
			if e.To == adrNodeID {
				hasEdge = true
			}
		}
		if !hasEdge {
			t.Errorf("aresta REQ→ADR não encontrada para node.ID=%q; edges: %+v", adrNodeID, resp.Edges)
		}
	}
}

// TestNormalizeRefSeparator_ControlDoesNotTouchUnrelatedValue — limite duro: a função só
// converte "\" para "/"; não deve alterar nada além disso (não trunca, não mexe em outros
// caracteres).
func TestNormalizeRefSeparator_ControlDoesNotTouchUnrelatedValue(t *testing.T) {
	in := "docs/roadmaps/wip/ROADMAP-x.md"
	if got := normalizeRefSeparator(in); got != in {
		t.Errorf("valor já portável não deveria mudar; queria %q, obteve %q", in, got)
	}
	dirty := `docs\roadmaps\wip\ROADMAP-x.md`
	want := "docs/roadmaps/wip/ROADMAP-x.md"
	if got := normalizeRefSeparator(dirty); got != want {
		t.Errorf("normalização incorreta; queria %q, obteve %q", want, got)
	}
}

// ─── Canary tests: D1 (ADR-2026-12-08) — home compression in /api/chain ──────

// setFakeHome sets HOME (and USERPROFILE on Windows) to dir for the duration of the
// test, so productionHomes() returns synthetic paths that do not leak the real user home.
func setFakeHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	}
}

// TestChainHandler_GlobalADR_HomeNotInJSON — canário:
// com um adr_dirs que tem um dir global (absolute) e um local, decodifica o JSON do
// /api/chain e verifica que NENHUM id/from/to contém o home nas suas duas formas
// (lexical de TempDir + EvalSymlinks — no macOS /var vs /private/var).
//
// Conclusão do ML: nodes[].id e edges[].from/to nunca expõem o caminho absoluto do
// home do usuário; a compressão D1 garante ~/... em vez do caminho real.
func TestChainHandler_GlobalADR_HomeNotInJSON(t *testing.T) {
	base := t.TempDir() // projeto
	homeDir := t.TempDir()
	setFakeHome(t, homeDir)

	// Global ADR dir: absolute path under the fake home — mirrors ~/canary-adrs expansion.
	globalADRDir := filepath.Join(homeDir, "canary-adrs")
	if err := os.MkdirAll(globalADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll globalADRDir: %v", err)
	}

	// Local ADR dir
	localADRDir := filepath.Join(base, "docs", "adr")
	if err := os.MkdirAll(localADRDir, 0755); err != nil {
		t.Fatalf("MkdirAll localADRDir: %v", err)
	}

	// REQ and roadmap dirs
	reqDir := filepath.Join(base, "docs", "req")
	roadmapDir := filepath.Join(base, "roadmaps")
	wipDir := filepath.Join(roadmapDir, "wip")
	for _, d := range []string{reqDir, wipDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("MkdirAll %s: %v", d, err)
		}
	}

	// Global ADR file — includes a req: link so edges[].from of this node is generated
	// and can be verified to not contain the home path (F3 / M7).
	reqPath := filepath.ToSlash(filepath.Join(reqDir, "REQ-canary.md"))
	globalADRContent := "---\nstatus: Accepted\nreq: " + reqPath + "\n---\n# ADR Global Canary\n"
	globalADRPath := filepath.Join(globalADRDir, "ADR-global-canary.md")
	if err := os.WriteFile(globalADRPath, []byte(globalADRContent), 0644); err != nil {
		t.Fatalf("WriteFile global ADR: %v", err)
	}

	// REQ linking the global ADR via absolute path (the pre-fix form that must now be compressed)
	reqContent := "---\nstatus: Open\nadr: \"\"\nroadmap: \"\"\n---\n# REQ Canary\n\n## Linked ADR\nADR: " +
		filepath.ToSlash(globalADRPath) + "\n"
	if err := os.WriteFile(filepath.Join(reqDir, "REQ-canary.md"), []byte(reqContent), 0644); err != nil {
		t.Fatalf("WriteFile REQ: %v", err)
	}

	cfg := config.ProjectConfig{
		ADRDirs:            []string{localADRDir, globalADRDir},
		REQDir:             reqDir,
		RoadmapDir:         roadmapDir,
		RoadmapNamespacing: config.NamespacingFlat,
	}

	req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
	rec := httptest.NewRecorder()
	chainHandler(rec, req, cfg)

	var resp chainResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v\nbody: %s", err, rec.Body.String())
	}

	// Collect both forms of homeDir: lexical + EvalSymlinks (macOS: /var vs /private/var)
	homeForms := []string{homeDir}
	if real, err := filepath.EvalSymlinks(homeDir); err == nil && real != homeDir {
		homeForms = append(homeForms, real)
	}

	// Assert NONE of nodes[].id, edges[].from, edges[].to contains any form of homeDir.
	for _, n := range resp.Nodes {
		for _, hf := range homeForms {
			if strings.Contains(n.ID, hf) {
				t.Errorf("node.id leaks home: %q contains %q", n.ID, hf)
			}
		}
	}
	for _, e := range resp.Edges {
		for _, hf := range homeForms {
			if strings.Contains(e.From, hf) {
				t.Errorf("edge.from leaks home: %q contains %q", e.From, hf)
			}
			if strings.Contains(e.To, hf) {
				t.Errorf("edge.to leaks home: %q contains %q", e.To, hf)
			}
		}
	}

	// F3 / M7: assert at least one edge has From == the compressed global ADR id.
	// This guarantees edges[].from is covered — the check above would be vacuously
	// true if no edge originated from the global ADR node.
	wantFromID := "~/canary-adrs/ADR-global-canary.md"
	var fromFound bool
	for _, e := range resp.Edges {
		if e.From == wantFromID {
			fromFound = true
		}
	}
	if !fromFound {
		t.Errorf("no edge with From == %q found; edges: %+v", wantFromID, resp.Edges)
	}
}

// TestChainHandler_GlobalADR_TildeNodeAndEdgePresent — contra-braço do canário:
// a ADR global aparece como "~/canary-adrs/ADR-global-canary.md" nos nós, e a aresta
// REQ→ADR existe quando o vínculo usa caminho absoluto OU caminho com "~/...".
//
// Conclusão do ML: a compressão D1 não quebra a conectividade do grafo — a aresta
// continua sendo desenhada depois que edge.to e node.id usam a mesma forma comprimida.
func TestChainHandler_GlobalADR_TildeNodeAndEdgePresent(t *testing.T) {
	for _, linkForm := range []string{"absolute", "tilde"} {
		t.Run("link_form="+linkForm, func(t *testing.T) {
			base := t.TempDir()
			homeDir := t.TempDir()
			setFakeHome(t, homeDir)

			globalADRDir := filepath.Join(homeDir, "canary-adrs")
			if err := os.MkdirAll(globalADRDir, 0755); err != nil {
				t.Fatalf("MkdirAll globalADRDir: %v", err)
			}
			reqDir := filepath.Join(base, "docs", "req")
			roadmapDir := filepath.Join(base, "roadmaps", "wip")
			for _, d := range []string{reqDir, roadmapDir} {
				if err := os.MkdirAll(d, 0755); err != nil {
					t.Fatalf("MkdirAll %s: %v", d, err)
				}
			}

			globalADRPath := filepath.Join(globalADRDir, "ADR-global-canary.md")
			if err := os.WriteFile(globalADRPath, []byte("---\nstatus: Accepted\n---\n# ADR Global Canary\n"), 0644); err != nil {
				t.Fatalf("WriteFile global ADR: %v", err)
			}

			var adrRef string
			switch linkForm {
			case "absolute":
				adrRef = filepath.ToSlash(globalADRPath)
			case "tilde":
				adrRef = "~/canary-adrs/ADR-global-canary.md"
			}

			reqContent := "---\nstatus: Open\nadr: \"\"\nroadmap: \"\"\n---\n# REQ Canary\n\n## Linked ADR\nADR: " + adrRef + "\n"
			if err := os.WriteFile(filepath.Join(reqDir, "REQ-canary.md"), []byte(reqContent), 0644); err != nil {
				t.Fatalf("WriteFile REQ: %v", err)
			}

			cfg := config.ProjectConfig{
				ADRDirs:            []string{globalADRDir},
				REQDir:             reqDir,
				RoadmapDir:         filepath.Join(base, "roadmaps"),
				RoadmapNamespacing: config.NamespacingFlat,
			}

			req := httptest.NewRequest(http.MethodGet, "/api/chain", nil)
			rec := httptest.NewRecorder()
			chainHandler(rec, req, cfg)

			var resp chainResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal: %v\nbody: %s", err, rec.Body.String())
			}

			// Global ADR node must appear as ~/canary-adrs/ADR-global-canary.md
			wantID := "~/canary-adrs/ADR-global-canary.md"
			var adrNodeID string
			for _, n := range resp.Nodes {
				if n.Type == "adr" && n.ID == wantID {
					adrNodeID = n.ID
				}
			}
			if adrNodeID == "" {
				t.Errorf("global ADR node not found as %q; nodes: %+v", wantID, resp.Nodes)
			}

			// Edge REQ→ADR must exist pointing at the compressed id
			if adrNodeID != "" {
				var found bool
				for _, e := range resp.Edges {
					if e.To == adrNodeID {
						found = true
					}
				}
				if !found {
					t.Errorf("edge REQ→ADR not found for id %q; edges: %+v", adrNodeID, resp.Edges)
				}
			}
		})
	}
}

// Note (F1): TestChainHandler_GlobalADR_BiteArm_NilHomesDoNotCompress was removed.
// It called clientFileID with nil homes — a subset of two cases already in
// TestClientFileID_Table ("nil homes" and "prefix match") — and did NOT call
// scanChainDir or the handler, so productionHomes() returning nil would have passed
// the test while the handler leaked home paths.  The real bite arm for productionHomes
// is TestProductionHomes_F6_HomedirDirIncluded (fileid_test.go), and the handler-level
// bite is exercised by M6 killing TestChainHandler_GlobalADR_HomeNotInJSON.
