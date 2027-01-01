package generators

// The release binaries are built by GoReleaser in one exact version, written once in
// .tool-versions. Every goreleaser-action step reads that file, and a job of
// quality.yml runs the release as a snapshot on every pull request.
//
// The action accepts any text after "goreleaser" without validating it (for latest,
// nightly or a range it looks up the release list), so these checkers are the only
// barrier against it.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

const (
	goreleaserAction      = "goreleaser/goreleaser-action"
	goreleaserSnapshotJob = "goreleaser-snapshot"
	goreleaserReleaseArgs = "release --clean"
	goreleaserDryRunArgs  = "release --snapshot --clean"
	goreleaserSelfTestRun = "scripts/check-goreleaser-snapshot.sh --self-test"
	goreleaserDistRun     = "scripts/check-goreleaser-snapshot.sh dist"
	// How the action treats version-file was read in this major.
	goreleaserActionMajor = "# v7."
	updateNoticeWorkflow  = "goreleaser-update-notice.yml"
	updateNoticeRun       = "python3 scripts/goreleaser-update-notice.py"
)

// Configuration files GoReleaser also reads. One of them beside .goreleaser.yaml could
// replace it and leave these checkers reading a dead file.
var otherGoReleaserConfigs = []string{".config/goreleaser.yaml", ".config/goreleaser.yml", ".goreleaser.yml", "goreleaser.yaml", "goreleaser.yml"}

var (
	exactGoReleaserLine = regexp.MustCompile(`^goreleaser [0-9]+\.[0-9]+\.[0-9]+$`)
	secretsContext      = regexp.MustCompile(`(?i)\bsecrets\b`)
)

// checkToolVersions applies the rule of the action (drop "#" to the end of the line,
// trim) after rejecting every byte that the action and Go could split differently: a
// BOM or a Unicode space hides a "goreleaser latest" line from Go but not from the
// action.
func checkToolVersions(content string) (violations []string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	for _, r := range content {
		if r != '\t' && r != '\n' && (r < 0x20 || r > 0x7e) {
			return []string{fmt.Sprintf("character %U is not printable ASCII, tab or line break", r)}
		}
	}
	var lines []string
	for _, line := range strings.Split(content, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if f := strings.Fields(line); len(f) > 0 && f[0] == "goreleaser" {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		return []string{fmt.Sprintf("want exactly one goreleaser line, found %d", len(lines))}
	}
	if !exactGoReleaserLine.MatchString(lines[0]) {
		return []string{fmt.Sprintf("%q is not \"goreleaser X.Y.Z\"", lines[0])}
	}
	return nil
}

// onlyValue returns the value of key when the mapping has it exactly once.
func onlyValue(n *yaml.Node, key string) *yaml.Node {
	if v := mappingValues(n, key); len(v) == 1 {
		return v[0]
	}
	return nil
}

func scalarValue(n *yaml.Node, key string) string {
	if v := onlyValue(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

func sequence(n *yaml.Node) (out []*yaml.Node) {
	if n != nil && n.Kind == yaml.SequenceNode {
		for _, item := range n.Content {
			out = append(out, resolveAlias(item))
		}
	}
	return out
}

func mentionsSecrets(n *yaml.Node, depth int) bool {
	n = resolveAlias(n)
	if n == nil || depth > 20 {
		return false
	}
	if n.Kind == yaml.ScalarNode && secretsContext.MatchString(n.Value) {
		return true
	}
	return slices.ContainsFunc(n.Content, func(c *yaml.Node) bool { return mentionsSecrets(c, depth+1) })
}

func usesAction(step *yaml.Node, action string) bool {
	name, _, _ := strings.Cut(scalarValue(step, "uses"), "@")
	return strings.EqualFold(name, action)
}

// runsGoReleaser reports whether a run: command calls or installs GoReleaser outside
// the action. Names such as goreleaser_os or goreleaser-dist do not count, nor does
// the word inside a quoted message: a quoted string is read as commands only when it
// is a script (after -c or eval, or holding a command substitution).
func runsGoReleaser(words []string) bool {
	for i, word := range words {
		word = strings.ToLower(word)
		for _, ref := range []string{"goreleaser/goreleaser", "goreleaser.com", "docker://goreleaser"} {
			if strings.Contains(word, ref) {
				return true
			}
		}
		if strings.ContainsAny(word, " \t\n") {
			script := strings.Contains(word, "$(") || strings.Contains(word, "`") ||
				(i > 0 && (words[i-1] == "-c" || words[i-1] == "eval"))
			if script && slices.ContainsFunc(shellCommands(word), runsGoReleaser) {
				return true
			}
			continue
		}
		for _, token := range strings.FieldsFunc(word, func(r rune) bool { return strings.ContainsRune("=@${}", r) }) {
			if base := path.Base(token); base == "goreleaser" || base == "goreleaser.exe" {
				return true
			}
		}
	}
	return false
}

// checkGoReleaserStep checks the inputs of one goreleaser-action step. Input names are
// case-insensitive on GitHub. Any input besides version-file and args is rejected:
// version, workdir, distribution and install-only all change what runs.
func checkGoReleaserStep(file string, step *yaml.Node) (violations []string) {
	where := fmt.Sprintf("%s:%d", file, step.Line)
	if uses := onlyValue(step, "uses"); uses == nil || !strings.HasPrefix(uses.LineComment, goreleaserActionMajor) {
		violations = append(violations, fmt.Sprintf("%s: the action comment must start with %q: for another major, reread how the action treats version-file, then change goreleaserActionMajor in this test", where, goreleaserActionMajor))
	}
	with := onlyValue(step, "with")
	if with == nil || with.Kind != yaml.MappingNode {
		return append(violations, where+": the action step has no single with: mapping")
	}
	inputs := map[string]string{}
	for i := 0; i+1 < len(with.Content); i += 2 {
		key := strings.ToLower(resolveAlias(with.Content[i]).Value)
		if key != "version-file" && key != "args" {
			violations = append(violations, fmt.Sprintf("%s: input %q is not allowed", where, key))
		}
		if _, dup := inputs[key]; dup {
			violations = append(violations, fmt.Sprintf("%s: input %q appears twice", where, key))
		}
		inputs[key] = resolveAlias(with.Content[i+1]).Value
	}
	if inputs["version-file"] != ".tool-versions" {
		violations = append(violations, fmt.Sprintf("%s: version-file must be .tool-versions, got %q", where, inputs["version-file"]))
	}
	allowed := []string{goreleaserReleaseArgs, goreleaserDryRunArgs}
	switch file {
	case "release.yml":
		allowed = []string{goreleaserReleaseArgs}
	case "quality.yml":
		allowed = []string{goreleaserDryRunArgs}
	}
	if !slices.Contains(allowed, inputs["args"]) {
		violations = append(violations, fmt.Sprintf("%s: args %q is not one of %q", where, inputs["args"], allowed))
	}
	return violations
}

// onlyInputs rejects any key of with: outside allowed, and a key written twice. Input
// names are case-insensitive on GitHub.
func onlyInputs(with *yaml.Node, allowed ...string) (violations []string) {
	if with == nil || with.Kind != yaml.MappingNode {
		return nil
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(with.Content); i += 2 {
		key := strings.ToLower(resolveAlias(with.Content[i]).Value)
		if !slices.Contains(allowed, key) || seen[key] {
			violations = append(violations, fmt.Sprintf("input %q is not allowed", key))
		}
		seen[key] = true
	}
	return violations
}

// checkSnapshotJob checks the pull request job: nothing may skip it or swallow its
// failure, it holds no secret, and after the snapshot it runs the two script commands
// exactly as written.
func checkSnapshotJob(root, job *yaml.Node) (violations []string) {
	fail := func(format string, args ...any) {
		violations = append(violations, "quality.yml: job "+goreleaserSnapshotJob+": "+fmt.Sprintf(format, args...))
	}
	for _, key := range []string{"if", "continue-on-error", "permissions", "defaults", "secrets"} {
		if len(mappingValues(job, key)) > 0 {
			fail("%s: is not allowed", key)
		}
	}
	if len(mappingValues(root, "defaults")) > 0 {
		fail("workflow-level defaults: is not allowed")
	}
	if scalarValue(job, "runs-on") != "ubuntu-latest" {
		fail("runs-on must be ubuntu-latest")
	}
	if mentionsSecrets(job, 0) || mentionsSecrets(onlyValue(root, "env"), 0) {
		fail("must not reference secrets")
	}
	// The order of these is the order of the steps.
	var seen []string
	for _, step := range sequence(onlyValue(job, "steps")) {
		for _, key := range []string{"if", "continue-on-error"} {
			if len(mappingValues(step, key)) > 0 {
				fail("line %d: %s: on a step is not allowed", step.Line, key)
			}
		}
		with := onlyValue(step, "with")
		switch run := scalarValue(step, "run"); {
		case usesAction(step, "actions/checkout"):
			if scalarValue(with, "fetch-depth") != "0" || scalarValue(with, "persist-credentials") != "false" {
				fail("line %d: checkout needs fetch-depth: 0 and persist-credentials: false", step.Line)
			}
			// ref: or repository: would snapshot something other than the pull request.
			for _, v := range onlyInputs(with, "fetch-depth", "persist-credentials") {
				fail("line %d: checkout: %s", step.Line, v)
			}
			seen = append(seen, "checkout")
		case usesAction(step, "actions/setup-go"):
			if scalarValue(with, "go-version-file") != "go.mod" {
				fail("line %d: setup-go needs go-version-file: go.mod", step.Line)
			}
			// go-version wins over go-version-file.
			for _, v := range onlyInputs(with, "go-version-file", "cache") {
				fail("line %d: setup-go: %s", step.Line, v)
			}
			seen = append(seen, "setup-go")
		case usesAction(step, goreleaserAction):
			seen = append(seen, "snapshot")
		case run == goreleaserSelfTestRun || run == goreleaserDistRun:
			// A shell: or env: on the step could make the same line run nothing.
			for i := 0; i+1 < len(step.Content); i += 2 {
				if k := step.Content[i].Value; k != "name" && k != "run" {
					fail("line %d: key %q is not allowed on a script step", step.Line, k)
				}
			}
			seen = append(seen, run)
		default:
			// Any other step could replace dist/ between the snapshot and its check.
			fail("line %d: step not allowed in this job", step.Line)
		}
	}
	want := []string{"checkout", "setup-go", "snapshot", goreleaserSelfTestRun, goreleaserDistRun}
	if !slices.Equal(seen, want) {
		fail("steps must be, in order, %q; found %q", want, seen)
	}
	return violations
}

// checkParityCoupling requires the parity job, the only required check involved, to
// always run, to depend on the snapshot job and to pass its name to
// check-needs-success.sh. A skipped job counts as success on a required check.
func checkParityCoupling(parity *yaml.Node) (violations []string) {
	fail := func(msg string) { violations = append(violations, "quality.yml: parity: "+msg) }
	needs := onlyValue(parity, "needs")
	listed := needs != nil && needs.Kind == yaml.ScalarNode && needs.Value == goreleaserSnapshotJob
	for _, n := range sequence(needs) {
		listed = listed || n.Value == goreleaserSnapshotJob
	}
	if !listed {
		fail(goreleaserSnapshotJob + " is not in needs")
	}
	if v := scalarValue(parity, "if"); v != "always()" && v != "${{ always() }}" {
		fail("if: must be always()")
	}
	if len(mappingValues(parity, "continue-on-error")) > 0 {
		fail("continue-on-error: is not allowed")
	}
	checked := false
	for _, step := range sequence(onlyValue(parity, "steps")) {
		commands := shellCommands(scalarValue(step, "run"))
		if len(commands) != 1 || path.Base(commands[0][0]) != "check-needs-success.sh" {
			continue
		}
		if len(mappingValues(step, "continue-on-error"))+len(mappingValues(step, "if")) > 0 {
			continue
		}
		checked = checked || slices.Contains(commands[0][1:], goreleaserSnapshotJob)
	}
	if !checked {
		fail("no check-needs-success.sh step names " + goreleaserSnapshotJob)
	}
	return violations
}

// checkUpdateNotice requires the notice workflow to be scheduled and to run the script
// with no flag: --dry-run or --self-test would stay green and never open an issue.
func checkUpdateNotice(root *yaml.Node) (violations []string) {
	fail := func(format string, args ...any) {
		violations = append(violations, updateNoticeWorkflow+": "+fmt.Sprintf(format, args...))
	}
	if len(sequence(onlyValue(onlyValue(root, "on"), "schedule"))) == 0 {
		fail("on: has no schedule")
	}
	runs := 0
	jobs := onlyValue(root, "jobs")
	for i := 1; jobs != nil && i < len(jobs.Content); i += 2 {
		for _, step := range sequence(onlyValue(resolveAlias(jobs.Content[i]), "steps")) {
			run := strings.TrimSpace(scalarValue(step, "run"))
			if !strings.Contains(run, "goreleaser-update-notice") {
				continue
			}
			runs++
			if run != updateNoticeRun {
				fail("line %d: run: must be exactly %q", step.Line, updateNoticeRun)
			}
		}
	}
	if runs == 0 {
		fail("no step runs %q", updateNoticeRun)
	}
	return violations
}

// checkOtherConfigs rejects a second GoReleaser configuration file.
func checkOtherConfigs(repo fs.FS) (violations []string) {
	for _, name := range otherGoReleaserConfigs {
		if _, err := fs.Stat(repo, name); !errors.Is(err, fs.ErrNotExist) {
			violations = append(violations, name+": only .goreleaser.yaml may configure GoReleaser")
		}
	}
	return violations
}

// checkGoReleaserWorkflows checks a set of workflows (file name -> content). Measuring
// nothing is a violation: release.yml and quality.yml must both use the action, and
// the notice workflow must be there.
func checkGoReleaserWorkflows(files map[string]string) (violations []string) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)

	used := map[string]int{}
	var snapshot, parity, notice bool
	for _, name := range names {
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(strings.ReplaceAll(files[name], "\r\n", "\n")), &doc); err != nil {
			violations = append(violations, fmt.Sprintf("%s: invalid YAML: %v", name, err))
			continue
		}
		if len(doc.Content) == 0 {
			continue
		}
		root := doc.Content[0]
		if name == updateNoticeWorkflow {
			notice = true
			violations = append(violations, checkUpdateNotice(root)...)
		}
		jobs := onlyValue(root, "jobs")
		if jobs == nil || jobs.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(jobs.Content); i += 2 {
			id, job := resolveAlias(jobs.Content[i]).Value, resolveAlias(jobs.Content[i+1])
			merge := len(mappingValues(job, "<<")) > 0
			for _, step := range sequence(onlyValue(job, "steps")) {
				merge = merge || len(mappingValues(step, "<<")) > 0
				switch uses := scalarValue(step, "uses"); {
				case usesAction(step, goreleaserAction):
					used[name]++
					violations = append(violations, checkGoReleaserStep(name, step)...)
				case strings.Contains(strings.ToLower(uses), "goreleaser"):
					violations = append(violations, fmt.Sprintf("%s:%d: %q runs GoReleaser outside the action", name, step.Line, uses))
				}
				for _, words := range shellCommands(scalarValue(step, "run")) {
					if runsGoReleaser(words) {
						violations = append(violations, fmt.Sprintf("%s:%d: run: %q calls or installs GoReleaser outside the action", name, step.Line, strings.Join(words, " ")))
					}
				}
			}
			if merge {
				violations = append(violations, fmt.Sprintf("%s:%d: YAML merge key cannot be verified", name, job.Line))
			}
			if name == "quality.yml" && id == goreleaserSnapshotJob {
				snapshot = true
				violations = append(violations, checkSnapshotJob(root, job)...)
			}
			if name == "quality.yml" && id == "parity" {
				parity = true
				violations = append(violations, checkParityCoupling(job)...)
			}
		}
	}
	for _, name := range []string{"release.yml", "quality.yml"} {
		if used[name] == 0 {
			violations = append(violations, "nothing measured: no "+goreleaserAction+" step in "+name)
		}
	}
	if !snapshot {
		violations = append(violations, "quality.yml: job "+goreleaserSnapshotJob+" not found")
	}
	if !parity {
		violations = append(violations, "quality.yml: job parity not found")
	}
	if !notice {
		violations = append(violations, updateNoticeWorkflow+" not found")
	}
	return violations
}

// checkExtraFiles requires every release.extra_files glob of .goreleaser.yaml to match
// a file of the repository. The snapshot skips publishing and exits 0 without them.
func checkExtraFiles(config string, repo fs.FS) (violations []string) {
	var c struct {
		Release struct {
			ExtraFiles []struct {
				Glob string `yaml:"glob"`
			} `yaml:"extra_files"`
		} `yaml:"release"`
	}
	if err := yaml.Unmarshal([]byte(config), &c); err != nil {
		return []string{fmt.Sprintf("invalid YAML: %v", err)}
	}
	if len(c.Release.ExtraFiles) == 0 {
		return []string{"nothing measured: release.extra_files is empty or absent"}
	}
	for _, e := range c.Release.ExtraFiles {
		// "**", braces and templates mean something else to GoReleaser than to fs.Glob.
		if strings.Contains(e.Glob, "**") || strings.Contains(e.Glob, "{") {
			violations = append(violations, fmt.Sprintf("glob %q uses a form this test cannot read", e.Glob))
			continue
		}
		matches, err := fs.Glob(repo, path.Clean(e.Glob))
		files := 0
		for _, m := range matches {
			if info, statErr := fs.Stat(repo, m); statErr == nil && info.Mode().IsRegular() {
				files++
			}
		}
		if err != nil || e.Glob == "" || files == 0 {
			violations = append(violations, fmt.Sprintf("glob %q matches no file", e.Glob))
		}
	}
	return violations
}

var repoRootDir = filepath.Join("..", "..")

func readRepoText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRootDir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// wantViolation fails unless got is empty (want == "") or contains want.
func wantViolation(t *testing.T, got []string, want string) {
	t.Helper()
	if want == "" {
		if len(got) != 0 {
			t.Fatalf("want no violations, got %q", got)
		}
		return
	}
	if !strings.Contains(strings.Join(got, "\n"), want) {
		t.Fatalf("want a violation containing %q, got %q", want, got)
	}
}

func TestGoReleaserPin_RepositoryIsPinned(t *testing.T) {
	files, err := loadWorkflows(repoWorkflowsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range checkToolVersions(readRepoText(t, ".tool-versions")) {
		t.Error(".tool-versions: " + v)
	}
	for _, v := range checkGoReleaserWorkflows(files) {
		t.Error(v)
	}
	for _, v := range checkExtraFiles(readRepoText(t, ".goreleaser.yaml"), os.DirFS(repoRootDir)) {
		t.Error(".goreleaser.yaml: " + v)
	}
	for _, v := range checkOtherConfigs(os.DirFS(repoRootDir)) {
		t.Error(v)
	}
}

func TestGoReleaserPin_OnlyOneConfigFile(t *testing.T) {
	t.Run("the only file", func(t *testing.T) {
		wantViolation(t, checkOtherConfigs(fstest.MapFS{".goreleaser.yaml": {}}), "")
	})
	for _, name := range otherGoReleaserConfigs {
		t.Run(name, func(t *testing.T) {
			wantViolation(t, checkOtherConfigs(fstest.MapFS{".goreleaser.yaml": {}, name: {}}), name+": only")
		})
	}
}

// editJob applies edit to the text of one job: from its id line to the next job id.
func editJob(t *testing.T, content, job string, edit func(string) string) string {
	t.Helper()
	start := strings.Index(content, "\n  "+job+":\n")
	if start < 0 {
		t.Fatalf("job %s not found", job)
	}
	body := start + len(job) + 5
	end := len(content)
	if next := regexp.MustCompile(`(?m)^  [A-Za-z0-9_-]+:$`).FindStringIndex(content[body:]); next != nil {
		end = body + next[0]
	}
	return content[:start] + edit(content[start:end]) + content[end:]
}

func TestGoReleaserPin_ToolVersionsForms(t *testing.T) {
	const good = "goreleaser 2.20.6\n"
	cases := []struct{ name, content, want string }{
		{"exact", good, ""},
		{"CRLF, comments and another tool", "# pin\r\ngolang 1.25.0\r\ngoreleaser 2.20.6 # note\r\n", ""},

		{"BOM hides latest", "\ufeffgoreleaser latest\n" + good, "U+FEFF"},
		{"no-break space", "goreleaser\u00a0latest\n" + good, "U+00A0"},
		{"U+2028", "goreleaser\u2028latest\n" + good, "U+2028"},
		{"lone CR", "goreleaser latest\r" + good, "U+000D"},
		{"latest before the good line", "goreleaser latest\n" + good, "found 2"},
		{"two equal lines", good + good, "found 2"},
		{"empty", "", "found 0"},
		{"only commented out", "# " + good, "found 0"},
		{"latest", "goreleaser latest\n", "is not"},
		{"nightly", "goreleaser nightly\n", "is not"},
		{"range", "goreleaser ~> v2\n", "is not"},
		{"major only", "goreleaser 2\n", "is not"},
		{"v prefix", "goreleaser v2.20\n", "is not"},
		{"suffix", "goreleaser 2.21.0-abc-nightly\n", "is not"},
		{"fallback version", "goreleaser 2.20.6 latest\n", "is not"},
		{"tab separator", "goreleaser\t2.20.6\n", "is not"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantViolation(t, checkToolVersions(c.content), c.want) })
	}
}

// Every case edits the real workflows of this repository, so a case cannot pass on a
// fixture that stopped resembling them.
func TestGoReleaserPin_WorkflowMutations(t *testing.T) {
	const (
		rel, qua, upd = "release.yml", "quality.yml", updateNoticeWorkflow
		snap          = goreleaserSnapshotJob
		pinned        = "version-file: .tool-versions\n          args: release --clean"
		dryRun        = "args: " + goreleaserDryRunArgs
		jobHead       = "  goreleaser-snapshot:\n"
		distStep      = "      - run: " + goreleaserDistRun + "\n"
		action        = "      - uses: goreleaser/goreleaser-action"
		checkout      = "persist-credentials: false\n"
		goMod         = "go-version-file: go.mod\n"
		// Regular expressions, matched inside the parity job only.
		parityIf    = `(?m)^    if: .*always\(\).*\n`
		needsTerm   = `(?m)^(    needs: .*?)goreleaser-snapshot`
		checkedTerm = `(?m)^( +run: scripts/check-needs-success\.sh .*?)goreleaser-snapshot`
		checkedLine = `(?m)^( +run: scripts/check-needs-success\.sh .*)$`
		// Regular expressions, so that a SHA or cron bump does not break the case.
		actionMajor   = `(goreleaser-action@[0-9a-f]+ # )v7\.`
		actionComment = `(goreleaser-action@[0-9a-f]+) # v7\.[0-9.]+`
		schedule      = `(?m)^  schedule:\n(    - cron: .*\n)+`
	)
	addStep := func(step string) [2]string { return [2]string{action, step + action} }
	type mutation struct {
		name, file string
		edit       [2]string // first occurrence of edit[0] becomes edit[1]
		want       string
	}
	cases := []mutation{
		{"unchanged", rel, [2]string{}, ""},
		{"CRLF checkout", rel, [2]string{"\n", "\r\n"}, ""},
		{"comment naming goreleaser", rel, addStep("      - run: |\n          # goreleaser release\n          echo goreleaser-dist \"$goreleaser_os\"\n          echo \"goreleaser may have failed\"\n"), ""},

		{"version beside version-file", rel, [2]string{pinned, "version: latest\n          " + pinned}, `input "version" is not allowed`},
		{"version latest instead", rel, [2]string{"version-file: .tool-versions", "version: latest"}, "version-file must be"},
		{"other version-file", rel, [2]string{"version-file: .tool-versions", "version-file: ./.tool-versions"}, "version-file must be"},
		{"workdir", rel, [2]string{pinned, "workdir: x\n          " + pinned}, `input "workdir"`},
		{"distribution", rel, [2]string{pinned, "distribution: goreleaser-pro\n          " + pinned}, `input "distribution"`},
		{"input in another case", rel, [2]string{pinned, "Version: latest\n          " + pinned}, `input "version"`},
		{"input twice", rel, [2]string{pinned, "Version-File: other\n          " + pinned}, "appears twice"},
		{"release as snapshot", rel, [2]string{"args: release --clean", dryRun}, "is not one of"},
		{"step removed", rel, [2]string{"uses: " + goreleaserAction, "uses: actions/cache"}, "no goreleaser/goreleaser-action step in release.yml"},
		{"action in another case", rel, [2]string{"uses: goreleaser/goreleaser-action", "uses: GoReleaser/GoReleaser-Action"}, ""},
		{"docker image", rel, addStep("      - uses: docker://goreleaser/goreleaser:latest\n"), "outside the action"},
		{"go run", rel, addStep("      - run: go run github.com/goreleaser/goreleaser/v2@latest release\n"), "outside the action"},
		{"download script", rel, addStep("      - run: curl -sfL https://goreleaser.com/static/run | bash\n"), "outside the action"},
		{"bare command", rel, addStep("      - run: goreleaser release --clean\n"), "outside the action"},
		{"command inside bash -c", rel, addStep("      - run: bash -c \"goreleaser release\"\n"), "outside the action"},
		{"quoted command substitution", rel, addStep("      - run: echo \"$(goreleaser --version)\"\n"), "outside the action"},
		{"package install", rel, addStep("      - run: brew install goreleaser\n"), "outside the action"},

		{"args check", qua, [2]string{dryRun, "args: check"}, "is not one of"},
		{"no version-file on the PR", qua, [2]string{"version-file: .tool-versions", "version: latest"}, "version-file must be"},
		{"step if", qua, [2]string{distStep, distStep + "        if: false\n"}, "on a step is not allowed"},
		{"step shell", qua, [2]string{distStep, distStep + "        shell: echo {0}\n"}, `key "shell" is not allowed`},
		{"script failure swallowed", qua, [2]string{distStep, "      - run: " + goreleaserDistRun + " || true\n"}, "steps must be"},
		{"host check skipped", qua, [2]string{distStep, "      - run: " + goreleaserDistRun + " --no-exec\n"}, "steps must be"},
		{"self-test removed", qua, [2]string{"      - run: " + goreleaserSelfTestRun + "\n", ""}, "steps must be"},
		{"credentials persisted", qua, [2]string{"persist-credentials: false", "persist-credentials: true"}, "persist-credentials: false"},
		{"dist replaced before the check", qua, [2]string{distStep, "      - run: tar -xzf prebaked.tgz\n" + distStep}, "step not allowed"},
		{"other action before the check", qua, [2]string{distStep, "      - uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2\n" + distStep}, "step not allowed"},
		{"second checkout", qua, [2]string{distStep, "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n" + distStep}, "steps must be"},
		{"job renamed", qua, [2]string{"  goreleaser-snapshot:\n", "  other:\n"}, "job goreleaser-snapshot not found"},

		{"notice left in dry-run", upd, [2]string{updateNoticeRun, updateNoticeRun + " --dry-run"}, "run: must be exactly"},
		{"notice step gone", upd, [2]string{"run: " + updateNoticeRun, "run: true"}, "no step runs"},
	}
	// Cases confined to one job, so that the same text elsewhere is never the one edited.
	inJob := []struct {
		mutation
		job   string
		regex bool
	}{
		{mutation{"action major bumped on release", rel, [2]string{actionMajor, "${1}v8."}, "reread how the action treats version-file"}, "release", true},
		{mutation{"action comment removed on the PR", qua, [2]string{actionComment, "${1}"}, "reread how the action treats version-file"}, snap, true},
		{mutation{"parity without if", qua, [2]string{parityIf, ""}, "if: must be always()"}, "parity", true},
		{mutation{"parity only on push", qua, [2]string{parityIf, "    if: github.event_name == 'push'\n"}, "if: must be always()"}, "parity", true},
		{mutation{"parity if as expression", qua, [2]string{parityIf, "    if: $${{ always() }} # expression\n"}, ""}, "parity", true},
		{mutation{"out of needs", qua, [2]string{needsTerm, "${1}other-job"}, "is not in needs"}, "parity", true},
		{mutation{"out of the needs check", qua, [2]string{checkedTerm, "${1}other-job"}, "no check-needs-success.sh step names"}, "parity", true},
		{mutation{"needs check swallowed", qua, [2]string{checkedLine, "${1} || true"}, "no check-needs-success.sh step names"}, "parity", true},
		{mutation{"checkout ref", qua, [2]string{checkout, checkout + "          ref: main\n"}, `input "ref" is not allowed`}, snap, false},
		{mutation{"checkout ref in another case", qua, [2]string{checkout, checkout + "          Ref: ${{ github.base_ref }}\n"}, `input "ref" is not allowed`}, snap, false},
		{mutation{"checkout repository", qua, [2]string{checkout, checkout + "          repository: other/repo\n"}, `input "repository" is not allowed`}, snap, false},
		{mutation{"setup-go go-version", qua, [2]string{goMod, goMod + "          go-version: '1.20'\n"}, `input "go-version" is not allowed`}, snap, false},
		{mutation{"job continue-on-error", qua, [2]string{jobHead, jobHead + "    continue-on-error: true\n"}, "continue-on-error: is not allowed"}, snap, false},
		{mutation{"job if", qua, [2]string{jobHead, jobHead + "    if: false\n"}, "if: is not allowed"}, snap, false},
		{mutation{"job permissions", qua, [2]string{jobHead, jobHead + "    permissions: write-all\n"}, "permissions: is not allowed"}, snap, false},
		{mutation{"job secret", qua, [2]string{jobHead, jobHead + "    env:\n      T: ${{ secrets.X }}\n"}, "must not reference secrets"}, snap, false},
	}
	original, err := loadWorkflows(repoWorkflowsDir)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range original {
		original[name] = strings.ReplaceAll(content, "\r\n", "\n")
	}
	run := func(c mutation, apply func(*testing.T, string) string) {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{}
			for name, content := range original {
				files[name] = content
			}
			if c.edit[0] != "" {
				edited := apply(t, files[c.file])
				if edited == files[c.file] {
					t.Fatalf("the edit changed nothing in %s: %q not found", c.file, c.edit[0])
				}
				files[c.file] = edited
			}
			wantViolation(t, checkGoReleaserWorkflows(files), c.want)
		})
	}
	run(mutation{"scheduled no more", upd, [2]string{schedule, ""}, "has no schedule"}, func(_ *testing.T, content string) string {
		return regexp.MustCompile(schedule).ReplaceAllString(content, "")
	})
	for _, c := range cases {
		run(c, func(_ *testing.T, content string) string {
			if c.name == "CRLF checkout" {
				return strings.ReplaceAll(content, "\n", "\r\n")
			}
			return strings.Replace(content, c.edit[0], c.edit[1], 1)
		})
	}
	for _, c := range inJob {
		run(c.mutation, func(t *testing.T, content string) string {
			return editJob(t, content, c.job, func(block string) string {
				if c.regex {
					return regexp.MustCompile(c.edit[0]).ReplaceAllString(block, c.edit[1])
				}
				return strings.Replace(block, c.edit[0], c.edit[1], 1)
			})
		})
	}
	t.Run("no workflow", func(t *testing.T) {
		wantViolation(t, checkGoReleaserWorkflows(nil), "nothing measured")
	})
}

func TestGoReleaserPin_ExtraFilesMustExist(t *testing.T) {
	repo := fstest.MapFS{"scripts/install.sh": {Data: []byte("x")}, "scripts/install.ps1": {Data: []byte("x")}}
	config := func(globs ...string) string {
		out := "release:\n  extra_files:\n"
		for _, g := range globs {
			out += "    - glob: '" + g + "'\n"
		}
		return out
	}
	cases := []struct{ name, config, want string }{
		{"both files", config("scripts/install.sh", "./scripts/install.ps1"), ""},
		{"wildcard", config("scripts/*.sh"), ""},
		{"missing file", config("scripts/install.sh", "scripts/gone.ps1"), `"scripts/gone.ps1" matches no file`},
		{"directory only", config("scripts"), "matches no file"},
		{"empty glob", config(""), "matches no file"},
		{"double star", config("scripts/**"), "cannot read"},
		{"template", config("scripts/{{ .Os }}.sh"), "cannot read"},
		{"empty list", "release:\n  extra_files: []\n", "nothing measured"},
		{"no release key", "version: 2\n", "nothing measured"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantViolation(t, checkExtraFiles(c.config, repo), c.want) })
	}
}
