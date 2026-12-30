package generators

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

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
		if n.Content[i].Value == key {
			out = append(out, resolveAlias(n.Content[i+1]))
		}
	}
	return out
}

// scanActionUses finds every external `uses:` of one workflow (jobs.<id>.uses and
// jobs.<id>.steps[*].uses) and checks its form. The YAML parser decides what is a
// `uses:`, so comments and `run:` blocks are never counted; the source line decides
// the version comment, which the parser discards. A `uses:` the parser finds and the
// source line does not confirm is a violation, never a skip. Only "./" and
// "docker://" references are not external.
func scanActionUses(name, content string) (uses []actionUse, violations []string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, []string{fmt.Sprintf("%s: invalid YAML: %v", name, err)}
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}

	var values []*yaml.Node
	for _, jobs := range mappingValues(doc.Content[0], "jobs") {
		if jobs == nil || jobs.Kind != yaml.MappingNode {
			continue
		}
		for i := 1; i < len(jobs.Content); i += 2 {
			job := resolveAlias(jobs.Content[i])
			if len(mappingValues(job, "<<")) > 0 {
				violations = append(violations, fmt.Sprintf("%s:%d: YAML merge key in a job cannot be verified", name, job.Line))
			}
			values = append(values, mappingValues(job, "uses")...)
			for _, steps := range mappingValues(job, "steps") {
				if steps == nil || steps.Kind != yaml.SequenceNode {
					continue
				}
				for _, s := range steps.Content {
					step := resolveAlias(s)
					if len(mappingValues(step, "<<")) > 0 {
						violations = append(violations, fmt.Sprintf("%s:%d: YAML merge key in a step cannot be verified", name, step.Line))
					}
					values = append(values, mappingValues(step, "uses")...)
				}
			}
		}
	}

	for _, v := range values {
		value := v.Value
		if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "docker://") {
			continue
		}
		where := fmt.Sprintf("%s:%d", name, v.Line)
		path, ref, found := strings.Cut(value, "@")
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
		uses = append(uses, actionUse{Where: where, Path: path, SHA: ref, Tag: m[1]})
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

// loadWorkflows reads every *.yml and *.yaml in dir. A missing or empty directory is
// an error, so the coupling test can never pass by reading nothing.
func loadWorkflows(dir string) (map[string]string, error) {
	files := map[string]string{}
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			data, err := os.ReadFile(m)
			if err != nil {
				return nil, err
			}
			files[filepath.Base(m)] = string(data)
		}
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
	for _, v := range checkActionPins(files, actionPins) {
		t.Error(v)
	}
}

func TestActionPins_CheckerRejects(t *testing.T) {
	table := map[string]actionPin{"actions/checkout": {SHA: strings.Repeat("a", 40), Tag: "v7.0.1"}}
	good := "actions/checkout@" + strings.Repeat("a", 40) + " # v7.0.1"
	other := strings.Repeat("b", 40)
	steps := func(lines ...string) string {
		return "jobs:\n  j:\n    steps:\n      " + strings.Join(lines, "\n      ") + "\n"
	}
	base := "- uses: " + good

	cases := []struct {
		name    string
		content string
		want    string // substring of one violation; "" means no violation
	}{
		{"clean", steps(base), ""},
		{"clean CRLF", strings.ReplaceAll(steps(base), "\n", "\r\n"), ""},
		{"clean quoted", steps(`- uses: "actions/checkout@` + strings.Repeat("a", 40) + `" # v7.0.1`), ""},
		{"clean key without hyphen", steps("- name: x", "  uses: "+good), ""},
		{"local and docker are not external", steps(base, "- uses: ./.github/actions/x", "- uses: docker://alpine:3"), ""},
		{"run block and comments are not uses", steps(base, "# uses: a/b@v1", "- run: |", "    uses: a/b@v1"), ""},
		{"alias of a pinned step", steps("- &s", "  uses: "+good, "- *s"), ""},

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
			t.Errorf("%s differs from the producer template\n--- template ---\n%s\n--- disk ---\n%s", name, want, got)
		}
	}
}
