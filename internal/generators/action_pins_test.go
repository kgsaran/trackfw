package generators

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// actionUse is one external `uses:` found by the YAML parser and confirmed on its
// source line.
type actionUse struct {
	Where string // file:line
	Path  string // text before "@", e.g. "actions/checkout"
	SHA   string
	Tag   string
}

var shaRef = regexp.MustCompile(`^[0-9a-f]{40}$`)

// digestPinnedImage is the only `docker://` form that is immutable.
var digestPinnedImage = regexp.MustCompile(`^docker://[^@\s]+@sha256:[0-9a-f]{64}$`)

// unsupportedLineBreaks are characters the YAML parser counts as line breaks and a
// split on "\n" does not. Any of them would make the line read for the version
// comment differ from the line the parser reports.
const unsupportedLineBreaks = "\r\u0085\u2028\u2029"

// pinHint is logged when the coupling with this repository's workflows fails.
const pinHint = `to update a pin, edit internal/generators/action_pins.go (and the workflows under .github/workflows); ` +
	`see docs/cli-parity.md, section "Actions fixadas por SHA"`

// isLocalReusableWorkflow reports whether a job-level `uses:` points at a file that
// loadWorkflows reads: a YAML file directly inside .github/workflows.
func isLocalReusableWorkflow(value string) bool {
	clean := path.Clean(value)
	ext := strings.ToLower(path.Ext(clean))
	return path.Dir(clean) == ".github/workflows" && (ext == ".yml" || ext == ".yaml")
}

// resolveAlias follows YAML aliases (`- *step`) to the anchored node.
func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// mappingValues returns every value of key in the mapping n (duplicates included).
func mappingValues(n *yaml.Node, key string) []*yaml.Node {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var out []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		if resolveAlias(n.Content[i]).Value == key {
			out = append(out, resolveAlias(n.Content[i+1]))
		}
	}
	return out
}

// scanActionUses finds every external `uses:` of one workflow (jobs.<id>.uses and
// jobs.<id>.steps[*].uses) and checks its form. The YAML parser decides what is a
// `uses:`, so comments and `run:` blocks are never counted; the source line decides
// the version comment, which the parser discards. A `uses:` the parser finds and the
// source line does not confirm is a violation, never a skip. Two references are
// accepted without a SHA: a `docker://` image pinned by digest, and a job-level
// "./" reusable workflow inside .github/workflows. Any other local action is a
// violation, because its action.yml is not read. Content that is not UTF-8 text is
// rejected first: the parser decodes UTF-16 and the line split does not, so the two
// would read different lines.
func scanActionUses(name, content string) (uses []actionUse, violations []string) {
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return nil, []string{name + ": not UTF-8 text"}
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if strings.ContainsAny(content, unsupportedLineBreaks) {
		return nil, []string{name + ": unsupported line break character (lone CR, U+0085, U+2028 or U+2029)"}
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, []string{fmt.Sprintf("%s: invalid YAML: %v", name, err)}
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}

	type usesValue struct {
		*yaml.Node
		jobLevel bool
	}
	var values []usesValue
	add := func(jobLevel bool, nodes []*yaml.Node) {
		for _, n := range nodes {
			values = append(values, usesValue{n, jobLevel})
		}
	}
	for _, jobs := range mappingValues(doc.Content[0], "jobs") {
		if jobs == nil || jobs.Kind != yaml.MappingNode {
			continue
		}
		for i := 1; i < len(jobs.Content); i += 2 {
			job := resolveAlias(jobs.Content[i])
			if len(mappingValues(job, "<<")) > 0 {
				violations = append(violations, fmt.Sprintf("%s:%d: YAML merge key in a job cannot be verified", name, job.Line))
			}
			add(true, mappingValues(job, "uses"))
			for _, steps := range mappingValues(job, "steps") {
				if steps == nil || steps.Kind != yaml.SequenceNode {
					continue
				}
				for _, s := range steps.Content {
					step := resolveAlias(s)
					if len(mappingValues(step, "<<")) > 0 {
						violations = append(violations, fmt.Sprintf("%s:%d: YAML merge key in a step cannot be verified", name, step.Line))
					}
					add(false, mappingValues(step, "uses"))
				}
			}
		}
	}

	for _, v := range values {
		value := v.Value
		if digestPinnedImage.MatchString(value) {
			continue
		}
		where := fmt.Sprintf("%s:%d", name, v.Line)
		if strings.HasPrefix(value, "docker://") {
			violations = append(violations, fmt.Sprintf("%s: %q is not pinned to an image digest (@sha256:<64 hex>)", where, value))
			continue
		}
		if strings.HasPrefix(value, "./") {
			if !v.jobLevel || !isLocalReusableWorkflow(value) {
				violations = append(violations, fmt.Sprintf("%s: local action %q: its action.yml is not verified; only a job-level reusable workflow in ./.github/workflows/ is accepted", where, value))
			}
			continue
		}
		action, ref, found := strings.Cut(value, "@")
		if !found || !shaRef.MatchString(ref) {
			violations = append(violations, fmt.Sprintf("%s: %q is not pinned to a 40-hex commit SHA", where, value))
			continue
		}
		line := ""
		if v.Line >= 1 && v.Line <= len(lines) {
			line = lines[v.Line-1]
		}
		textual := regexp.MustCompile(`^\s*(?:-\s+)?["']?uses["']?\s*:\s*["']?` + regexp.QuoteMeta(value) +
			`["']?\s+#\s*(v\d+\.\d+\.\d+)\s*$`)
		m := textual.FindStringSubmatch(line)
		if m == nil {
			violations = append(violations, fmt.Sprintf("%s: %q lacks a \"# vX.Y.Z\" version comment on its line", where, value))
			continue
		}
		uses = append(uses, actionUse{Where: where, Path: action, SHA: ref, Tag: m[1]})
	}
	return uses, violations
}

// checkActionPins checks a set of workflows (file name -> content) against the pin
// table and returns the violations. An empty result means it measured something and
// found nothing wrong: zero external uses, or a table action no workflow uses, are
// violations.
func checkActionPins(files map[string]string, table map[string]actionPin) []string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)

	var violations []string
	first := map[string]actionUse{}
	total := 0
	for _, n := range names {
		uses, v := scanActionUses(n, files[n])
		violations = append(violations, v...)
		for _, u := range uses {
			total++
			// GitHub resolves owner/repo case-insensitively.
			key := strings.ToLower(u.Path)
			if prev, seen := first[key]; !seen {
				first[key] = u
			} else if prev.SHA != u.SHA || prev.Tag != u.Tag {
				violations = append(violations, fmt.Sprintf("%s: %s has a second pin (%s # %s; %s uses %s # %s)",
					u.Where, u.Path, u.SHA, u.Tag, prev.Where, prev.SHA, prev.Tag))
			}
			pin, ok := table[key]
			if !ok {
				continue
			}
			if u.SHA != pin.SHA {
				violations = append(violations, fmt.Sprintf("%s: %s SHA %s differs from the actionPins table (%s)", u.Where, u.Path, u.SHA, pin.SHA))
			}
			if u.Tag != pin.Tag {
				violations = append(violations, fmt.Sprintf("%s: %s version comment %s differs from the actionPins table (%s)", u.Where, u.Path, u.Tag, pin.Tag))
			}
		}
	}
	if total == 0 {
		violations = append(violations, "nothing measured: no pinned external uses found in any workflow")
	}
	actions := make([]string, 0, len(table))
	for a := range table {
		actions = append(actions, a)
	}
	sort.Strings(actions)
	for _, a := range actions {
		if _, ok := first[a]; !ok {
			violations = append(violations, fmt.Sprintf("nothing measured: table action %s appears in no workflow", a))
		}
	}
	return violations
}

// loadWorkflows reads every .yml and .yaml file in dir, matching the extension
// case-insensitively. A missing or empty directory is an error, so the coupling test
// can never pass by reading nothing.
func loadWorkflows(dir string) (map[string]string, error) {
	files := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if e.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files[e.Name()] = string(data)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no workflow files in %s", dir)
	}
	return files, nil
}

var repoWorkflowsDir = filepath.Join("..", "..", ".github", "workflows")

func TestActionPins_RepositoryWorkflowsAreCoupled(t *testing.T) {
	files, err := loadWorkflows(repoWorkflowsDir)
	if err != nil {
		t.Fatal(err)
	}
	violations := checkActionPins(files, actionPins)
	for _, v := range violations {
		t.Error(v)
	}
	if len(violations) > 0 {
		t.Log(pinHint)
	}
}

// utf16Workflow encodes s as UTF-16 with a byte order mark, little or big endian.
func utf16Workflow(s string, bigEndian bool) string {
	var out []byte
	for _, u := range utf16.Encode([]rune("\ufeff" + s)) {
		hi, lo := byte(u>>8), byte(u)
		if bigEndian {
			out = append(out, hi, lo)
		} else {
			out = append(out, lo, hi)
		}
	}
	return string(out)
}

// forgedUTF16Workflow hides the ASCII line forged in the raw bytes of a UTF-16 comment.
// The parser reads real; a split of the raw bytes on "\n" finds forged on raw line 5:
// the two U+0A0A after "#" hold four 0x0A bytes. forged must not contain "(" or ")",
// which can pair into U+2028 or U+2029.
func forgedUTF16Workflow(forged, real string, bigEndian bool) string {
	raw := forged + "\n"
	if len(raw)%2 != 0 {
		raw = forged + " \n"
	}
	comment := []rune{'#', 0x0a0a, 0x0a0a}
	for i := 0; i < len(raw); i += 2 {
		if bigEndian {
			comment = append(comment, rune(raw[i])<<8|rune(raw[i+1]))
		} else {
			comment = append(comment, rune(raw[i+1])<<8|rune(raw[i]))
		}
	}
	return utf16Workflow(string(comment)+"\n"+real, bigEndian)
}

func TestActionPins_CheckerRejects(t *testing.T) {
	table := map[string]actionPin{"actions/checkout": {SHA: strings.Repeat("a", 40), Tag: "v7.0.1"}}
	good := "actions/checkout@" + strings.Repeat("a", 40) + " # v7.0.1"
	other := strings.Repeat("b", 40)
	steps := func(lines ...string) string {
		return "jobs:\n  j:\n    steps:\n      " + strings.Join(lines, "\n      ") + "\n"
	}
	base := "- uses: " + good
	forged := "      - uses: " + good
	stale := steps("- uses: actions/checkout@" + strings.Repeat("a", 40) + " # v6.0.0")

	cases := []struct {
		name    string
		content string
		want    string // substring of one violation; "" means no violation
	}{
		{"clean", steps(base), ""},
		{"clean CRLF", strings.ReplaceAll(steps(base), "\n", "\r\n"), ""},
		{"clean quoted", steps(`- uses: "actions/checkout@` + strings.Repeat("a", 40) + `" # v7.0.1`), ""},
		{"clean key without hyphen", steps("- name: x", "  uses: "+good), ""},
		{"docker image by digest", steps(base, "- uses: docker://alpine@sha256:"+strings.Repeat("d", 64)), ""},
		{"local reusable workflow", steps(base) + "  r:\n    uses: ./.github/workflows/x.yml\n", ""},
		{"run block and comments are not uses", steps(base, "# uses: a/b@v1", "- run: |", "    uses: a/b@v1"), ""},
		{"alias of a pinned step", steps("- &s", "  uses: "+good, "- *s"), ""},
		{"clean with UTF-8 BOM", "\ufeff" + steps(base), ""},

		{"SHA differs from table", steps("- uses: actions/checkout@" + other + " # v7.0.1"), "differs from the actionPins table"},
		{"comment differs from table", steps("- uses: actions/checkout@" + strings.Repeat("a", 40) + " # v7.0.2"), "version comment v7.0.2 differs"},
		{"tag reference", steps(base, "- uses: a/b@v1"), "not pinned"},
		{"branch reference", steps(base, "- uses: a/b@release/v1"), "not pinned"},
		{"short SHA", steps(base, "- uses: a/b@abc1234 # v1.0.0"), "not pinned"},
		{"quoted tag without hyphen", steps(base, "- name: x", `  uses: 'a/b@v1'`), "not pinned"},
		{"missing comment", steps(base, "- uses: a/b@"+other), "lacks a"},
		{"incomplete version comment", steps(base, "- uses: a/b@"+other+" # v1"), "lacks a"},
		{"flow mapping", steps(base, "- {uses: a/b@"+other+"} # v1.0.0"), "lacks a"},
		{"external reusable workflow", steps(base) + "  r:\n    uses: o/r/.github/workflows/x.yml@main\n", "not pinned"},
		{"two pins outside the table", steps(base, "- uses: a/b@"+other+" # v1.0.0", "- uses: a/b@"+strings.Repeat("c", 40)+" # v1.0.0"), "second pin"},
		{"two version comments outside the table", steps(base, "- uses: a/b@"+other+" # v1.0.0", "- uses: a/b@"+other+" # v1.0.1"), "second pin"},
		{"merge key in a step", "x-base: &x\n  uses: a/b@v1\n" + steps(base, "- <<: *x"), "merge key in a step"},
		{"merge key in a job", "x-job: &y\n  uses: o/r/.github/workflows/x.yml@v1\n" + steps(base) + "  r:\n    <<: *y\n", "merge key in a job"},
		{"zero external uses", steps("- run: true"), "no pinned external uses"},
		{"table action absent", steps("- uses: a/b@" + other + " # v1.0.0"), "table action actions/checkout appears in no workflow"},

		{"alias as uses key", steps(base, "- name: &k uses", `  run: "true"`, "- *k : a/b@main"), "not pinned"},
		{"alias as steps key", "env:\n  A: &k steps\n" + steps(base) + "  r:\n    *k :\n      - uses: a/b@main\n", "not pinned"},
		{"alias as jobs key", "env:\n  A: &k jobs\n*k :\n  j:\n    steps:\n      - uses: a/b@main\n", "not pinned"},
		{"docker image by tag", steps(base, "- uses: docker://alpine:3"), "image digest"},
		{"docker image with short digest", steps(base, "- uses: docker://alpine@sha256:abc123"), "image digest"},
		{"local composite action", steps(base, "- uses: ./.github/actions/x"), "action.yml is not verified"},
		{"local action escaping the workflows dir", steps(base) + "  r:\n    uses: ./.github/workflows/../actions/x.yml\n", "action.yml is not verified"},
		{"step-level local action under workflows", steps(base, "- uses: ./.github/workflows/foo"), "action.yml is not verified"},
		{"step-level local action named like a workflow", steps(base, "- uses: ./.github/workflows/x.yml"), "action.yml is not verified"},
		{"U+2028 shifting the version comment line", "# a\u2028\u2028\n" + steps("- uses: actions/checkout@"+strings.Repeat("a", 40)+" # v6.0.0", "  env:", "    uses: "+good), "unsupported line break"},
		{"U+2029", steps(base, "# a\u2029"), "unsupported line break"},
		{"U+0085", steps(base, "# a\u0085"), "unsupported line break"},
		{"lone CR", steps(base, "# a\r# b"), "unsupported line break"},
		{"invalid YAML", "jobs:\n  j: [unclosed\n", "invalid YAML"},
		{"UTF-16 clean", utf16Workflow(steps(base), false), "not UTF-8 text"},
		{"UTF-16 tag reference", utf16Workflow(steps(base, "- uses: a/b@v1"), false), "not UTF-8 text"},
		{"UTF-16 with U+2028", utf16Workflow("# a\u2028\u2028\n"+stale, false), "not UTF-8 text"},
		{"UTF-16LE forged version line", forgedUTF16Workflow(forged, stale, false), "not UTF-8 text"},
		{"UTF-16BE forged version line", forgedUTF16Workflow(forged, stale, true), "not UTF-8 text"},
		{"NUL byte", steps(base, "# a\x00"), "not UTF-8 text"},
		{"docker image with space before digest", steps(base, "- uses: docker://alpine:latest x@sha256:"+strings.Repeat("d", 64)), "image digest"},
		{"docker image with argument before digest", steps(base, "- uses: docker://evil:latest --platform=@sha256:"+strings.Repeat("d", 64)), "image digest"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkActionPins(map[string]string{"w.yml": c.content}, table)
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no violations, got %q", got)
				}
				return
			}
			if !strings.Contains(strings.Join(got, "\n"), c.want) {
				t.Fatalf("want a violation containing %q, got %q", c.want, got)
			}
		})
	}
}

func TestActionPins_LoaderFailsWithoutWorkflows(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadWorkflows(filepath.Join(dir, "absent")); err == nil {
		t.Error("absent directory: want error")
	}
	if _, err := loadWorkflows(dir); err == nil {
		t.Error("empty directory: want error")
	}
}

func TestActionPins_LoaderReadsUppercaseExtensions(t *testing.T) {
	dir := t.TempDir()
	content := "jobs:\n  j:\n    steps:\n      - uses: a/b@v1\n"
	for _, name := range []string{"upper.YML", "mixed.Yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := loadWorkflows(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(checkActionPins(files, nil), "\n")
	for _, name := range []string{"upper.YML", "mixed.Yaml"} {
		if !strings.Contains(got, name+`:4: "a/b@v1" is not pinned`) {
			t.Errorf("%s was not checked; violations: %q", name, got)
		}
	}
}

func TestActionPins_UnknownActionPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("actionRef of an action outside the table must panic, not return an empty reference")
		}
	}()
	_ = actionRef("actions/not-in-table")
}

// generatedWorkflows returns every GitHub Actions template variant the CLI writes.
func generatedWorkflows() map[string]string {
	out := map[string]string{}
	for _, producer := range []bool{true, false} {
		for _, trigger := range []string{"pull_request", "manual"} {
			suffix := fmt.Sprintf("producer=%v/%s", producer, trigger)
			out["gate/"+suffix] = buildGitHubActionsWorkflowContentWithTrigger(producer, trigger)
			out["discover/"+suffix] = BuildDiscoverGitHubActionsWorkflowContentWithTrigger(producer, trigger)
		}
	}
	return out
}

func TestActionPins_GeneratedTemplatesUsePinnedForm(t *testing.T) {
	for name, content := range generatedWorkflows() {
		t.Run(name, func(t *testing.T) {
			if strings.HasSuffix(name, "/manual") != strings.Contains(content, "workflow_dispatch:") {
				t.Fatalf("trigger variant was not applied:\n%s", content)
			}
			uses, violations := scanActionUses(name, content)
			for _, v := range violations {
				t.Error(v)
			}
			want := 1 // consumer: checkout
			if strings.Contains(name, "producer=true") {
				want = 2 // producer: checkout and setup-go
			}
			if len(uses) != want {
				t.Fatalf("want %d external uses, got %d:\n%s", want, len(uses), content)
			}
			for _, u := range uses {
				if pin := actionPins[u.Path]; u.SHA != pin.SHA || u.Tag != pin.Tag {
					t.Errorf("%s: %s@%s # %s is not the table pin", u.Where, u.Path, u.SHA, u.Tag)
				}
			}
			if regexp.MustCompile(`uses:\s*\S+@v`).MatchString(content) {
				t.Errorf("template still emits a tag reference:\n%s", content)
			}
		})
	}
}

// TestActionPins_TemplatesFollowTheTable changes the table and checks that every
// template follows it, which a SHA written directly into a template would not.
func TestActionPins_TemplatesFollowTheTable(t *testing.T) {
	orig := actionPins
	defer func() { actionPins = orig }()
	actionPins = map[string]actionPin{
		"actions/checkout": {SHA: strings.Repeat("1", 40), Tag: "v1.1.1"},
		"actions/setup-go": {SHA: strings.Repeat("2", 40), Tag: "v2.2.2"},
	}
	for name, content := range generatedWorkflows() {
		uses, violations := scanActionUses(name, content)
		if len(violations) != 0 || len(uses) == 0 {
			t.Fatalf("%s: uses=%d violations=%q", name, len(uses), violations)
		}
		for _, u := range uses {
			if pin := actionPins[u.Path]; u.SHA != pin.SHA || u.Tag != pin.Tag {
				t.Errorf("%s: %s did not follow the table: %s # %s", name, u.Path, u.SHA, u.Tag)
			}
		}
	}
}

// TestActionPins_ManagedWorkflowsEqualProducerTemplate compares the two workflows of
// this repository that trackfw manages with the producer templates (this repository's
// trackfw.yaml sets no ci_trigger, so the pull_request variant applies).
func TestActionPins_ManagedWorkflowsEqualProducerTemplate(t *testing.T) {
	cases := map[string]string{
		"trackfw-gate.yml":     buildGitHubActionsWorkflowContentWithTrigger(true, "pull_request"),
		"trackfw-validate.yml": BuildDiscoverGitHubActionsWorkflowContentWithTrigger(true, "pull_request"),
	}
	for name, want := range cases {
		data, err := os.ReadFile(filepath.Join(repoWorkflowsDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.ReplaceAll(string(data), "\r\n", "\n"); got != want {
			t.Errorf("%s differs from the producer template\n--- template ---\n%s\n--- disk ---\n%s\n%s", name, want, got, pinHint)
		}
	}
}
