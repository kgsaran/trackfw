package generators

// The publishing workflow may install Python packages only from one file that pins
// each package by version and hash. The checker is closed: a word mentioning pip that
// is not part of the accepted command is a violation, never a skip.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const releaseRequirements = ".github/requirements/release.txt"

var pinnedRequirement = regexp.MustCompile(
	`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?==[0-9]+(?:\.[0-9]+)*(?:(?:a|b|rc|\.post|\.dev)[0-9]+)*` +
		`(?:\s+--hash=sha256:[0-9a-f]{64})+$`)

// shellCommands splits a run: script into commands of words. Comments are dropped,
// quotes and backslashes are removed (so p"i"p reads as pip), and a
// backslash-newline joins two lines.
func shellCommands(script string) [][]string {
	var (
		commands [][]string
		words    []string
		word     strings.Builder
		inWord   bool
		quote    rune
	)
	endWord := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	endCommand := func() {
		endWord()
		if len(words) > 0 {
			commands = append(commands, words)
			words = nil
		}
	}
	runes := []rune(strings.ReplaceAll(script, "\r\n", "\n"))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\\' && quote != '\'' && i+1 < len(runes):
			i++
			if runes[i] != '\n' {
				word.WriteRune(runes[i])
				inWord = true
			}
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inWord = true
		case r == '#' && !inWord:
			for i+1 < len(runes) && runes[i+1] != '\n' {
				i++
			}
		case r == ' ' || r == '\t':
			endWord()
		case strings.ContainsRune("\n;&|()`", r):
			endCommand()
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	endCommand()
	return commands
}

func mentionsPip(words []string) bool {
	for _, w := range words {
		if strings.Contains(strings.ReplaceAll(strings.ToLower(w), "pipefail", ""), "pip") {
			return true
		}
	}
	return false
}

// checkPipCommand returns why words is not the accepted install, or "". Accepted:
// pip, pip3, python -m pip or python3 -m pip, then "install" and only the options
// below. Any other option or argument, including a package name, is rejected.
func checkPipCommand(words []string) string {
	var args []string
	switch {
	case words[0] == "pip" || words[0] == "pip3":
		args = words[1:]
	case len(words) >= 3 && (words[0] == "python" || words[0] == "python3") && words[1] == "-m" && words[2] == "pip":
		args = words[3:]
	default:
		return "mentions pip outside the accepted command forms"
	}
	if len(args) == 0 || args[0] != "install" {
		return "the only accepted pip subcommand is install, right after pip"
	}
	var requireHashes, onlyBinary bool
	files := 0
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--quiet" || a == "-q":
		case a == "--require-hashes":
			requireHashes = true
		case a == "--only-binary=:all:":
			onlyBinary = true
		case a == "--only-binary" && i+1 < len(args) && args[i+1] == ":all:":
			onlyBinary = true
			i++
		case (a == "-r" || a == "--requirement") && i+1 < len(args) && args[i+1] == releaseRequirements:
			files++
			i++
		case a == "--requirement="+releaseRequirements:
			files++
		default:
			return fmt.Sprintf("argument %q is not allowed", a)
		}
	}
	switch {
	case !requireHashes:
		return "missing --require-hashes"
	case !onlyBinary:
		return "missing --only-binary :all:"
	case files != 1:
		return "must read exactly one -r " + releaseRequirements
	}
	return ""
}

// checkReleasePipInstalls checks jobs.<id>.steps[*].run of one workflow: every job, or
// only onlyJob when it is not empty. Finding no accepted install is a violation, so it
// cannot pass by measuring nothing.
func checkReleasePipInstalls(content, onlyJob string) (violations []string) {
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return []string{"not UTF-8 text"}
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.ContainsAny(content, unsupportedLineBreaks) {
		return []string{"unsupported line break character"}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return []string{fmt.Sprintf("invalid YAML: %v", err)}
	}
	installs := 0
	if len(doc.Content) > 0 {
		for _, jobs := range mappingValues(doc.Content[0], "jobs") {
			if jobs == nil || jobs.Kind != yaml.MappingNode {
				continue
			}
			for i := 1; i < len(jobs.Content); i += 2 {
				if onlyJob != "" && resolveAlias(jobs.Content[i-1]).Value != onlyJob {
					continue
				}
				job := resolveAlias(jobs.Content[i])
				if len(mappingValues(job, "<<")) > 0 {
					violations = append(violations, fmt.Sprintf("line %d: YAML merge key in a job cannot be verified", job.Line))
				}
				for _, steps := range mappingValues(job, "steps") {
					if steps == nil || steps.Kind != yaml.SequenceNode {
						continue
					}
					for _, s := range steps.Content {
						step := resolveAlias(s)
						if len(mappingValues(step, "<<")) > 0 {
							violations = append(violations, fmt.Sprintf("line %d: YAML merge key in a step cannot be verified", step.Line))
						}
						for _, run := range mappingValues(step, "run") {
							if run == nil || run.Kind != yaml.ScalarNode {
								violations = append(violations, fmt.Sprintf("line %d: run: is not a string", step.Line))
								continue
							}
							for _, words := range shellCommands(run.Value) {
								if !mentionsPip(words) {
									continue
								}
								if why := checkPipCommand(words); why != "" {
									violations = append(violations, fmt.Sprintf("line %d: %q: %s", run.Line, strings.Join(words, " "), why))
									continue
								}
								installs++
							}
						}
					}
				}
			}
		}
	}
	if installs == 0 {
		violations = append(violations, "nothing measured: no accepted pip install found")
	}
	return violations
}

// checkPinnedRequirements accepts only "name==version --hash=sha256:<64 hex>" lines
// (more hashes and backslash continuations allowed), comments and blank lines. Option
// lines such as --index-url or -r are rejected, and so is a file with no requirement.
func checkPinnedRequirements(content string) (violations []string) {
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return []string{"not UTF-8 text"}
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.ContainsAny(content, unsupportedLineBreaks+"\v\f") {
		return []string{"unsupported line break character"}
	}
	requirements := 0
	pending := ""
	check := func() {
		line := strings.TrimSpace(pending)
		pending = ""
		if i := strings.Index(line, " #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			return
		}
		requirements++
		if !pinnedRequirement.MatchString(line) {
			violations = append(violations, fmt.Sprintf("%q is not name==version with --hash=sha256:<64 hex>", line))
		}
	}
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			check()
			continue
		}
		if head, continued := strings.CutSuffix(line, `\`); continued {
			pending += head
			continue
		}
		pending += line
		check()
	}
	check()
	if requirements == 0 {
		violations = append(violations, "nothing measured: no requirement line")
	}
	return violations
}

const releasePinHint = `edit ` + releaseRequirements + `; see docs/cli-parity.md, section "Actions fixadas por SHA"`

func TestReleasePythonDeps_WorkflowInstallsOnlyByHash(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoWorkflowsDir, "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range checkReleasePipInstalls(string(data), "") {
		t.Errorf("release.yml: %s", v)
	}
}

// The release jobs run on tags only; package-smoke is what installs the file on a PR.
// Other jobs of quality.yml are out of scope.
func TestReleasePythonDeps_PackageSmokeInstallsTheSameFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoWorkflowsDir, "quality.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range checkReleasePipInstalls(string(data), "package-smoke") {
		t.Errorf("quality.yml, job package-smoke: %s", v)
	}
}

func TestReleasePythonDeps_RequirementsFileIsPinned(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(releaseRequirements)))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range checkPinnedRequirements(string(data)) {
		t.Errorf("%s\n%s", v, releasePinHint)
	}
}

func TestReleasePythonDeps_WorkflowCheckerRejects(t *testing.T) {
	const flags = " --require-hashes --only-binary :all: -r " + releaseRequirements
	const good = "python -m pip install --quiet" + flags
	workflow := func(run ...string) string {
		return "jobs:\n  j:\n    steps:\n      - run: |\n          " + strings.Join(run, "\n          ") + "\n"
	}
	cases := []struct {
		name    string
		content string
		want    string // substring of one violation; "" means no violation
	}{
		{"clean", workflow("set -euo pipefail", "# pip install build", good), ""},
		{"clean other forms", workflow("pip install"+flags, "pip3 install -q --only-binary=:all: --require-hashes --requirement="+releaseRequirements, "python3 -m pip install"+flags), ""},
		{"clean continuation", workflow("python -m pip install \\", "  --require-hashes --only-binary :all: \\", "  -r "+releaseRequirements), ""},

		{"old publish-pypi line", workflow("pip install --quiet build packaging"), `"build" is not allowed`},
		{"old verify-channels line", "jobs:\n  j:\n    steps:\n      - run: pip install --quiet packaging\n", `"packaging" is not allowed`},
		{"package beside the file", workflow(good + " build"), `"build" is not allowed`},
		{"package on a continued line", workflow(good+" \\", "  build"), `"build" is not allowed`},
		{"missing require-hashes", workflow("pip install --only-binary :all: -r " + releaseRequirements), "missing --require-hashes"},
		{"missing only-binary", workflow("pip install --require-hashes -r " + releaseRequirements), "missing --only-binary"},
		{"missing file", workflow("pip install --require-hashes --only-binary :all:"), "exactly one -r"},
		{"file twice", workflow(good + " -r " + releaseRequirements), "exactly one -r"},
		{"another file", workflow(good + " -r other.txt"), `"-r" is not allowed`},
		{"binary rule undone", workflow(good + " --no-binary :all:"), `"--no-binary" is not allowed`},
		{"another index", workflow(good + " --index-url https://example.invalid/simple"), `"--index-url" is not allowed`},
		{"second command with semicolon", workflow(good + "; pip install build"), `"build" is not allowed`},
		{"second command with &&", workflow(good + " && python3 -m pip install build"), `"build" is not allowed`},
		{"second line", workflow(good, "pip3 install build"), `"build" is not allowed`},
		{"subshell", workflow(good, `v="$(pip install build)"`), "outside the accepted"},
		{"option before install", workflow(good, "pip --quiet install build"), "only accepted pip subcommand"},
		{"versioned pip", workflow(good, "pip3.12 install build"), "outside the accepted"},
		{"attached module flag", workflow(good, "python -mpip install build"), "outside the accepted"},
		{"interpreter flag", workflow(good, "python -I -m pip install build"), "outside the accepted"},
		{"path to pip", workflow(good, "venv/bin/pip install build"), "outside the accepted"},
		{"prefixed by env", workflow(good, "PIP_NO_CACHE_DIR=1 pip install build"), "outside the accepted"},
		{"wrapped in bash -c", workflow(good, `bash -c "pip install build"`), "outside the accepted"},
		{"quotes inside the word", workflow(good, `p"i"p install build`), `"build" is not allowed`},
		{"backslash inside the word", workflow(good, `p\ip install build`), `"build" is not allowed`},
		{"hash after a quoted hash sign", workflow(good, `echo " #"; pip install build`), `"build" is not allowed`},
		{"run in a second job", workflow(good) + "  k:\n    steps:\n      - run: pip install build\n", `"build" is not allowed`},
		{"aliased step", workflow(good) + "  k:\n    steps:\n      - &s\n        run: pip install build\n      - *s\n", `"build" is not allowed`},
		{"merge key in a step", "x: &x\n  run: pip install build\n" + workflow(good) + "      - <<: *x\n", "merge key in a step"},
		{"no install at all", workflow("echo hello"), "nothing measured"},
		{"install only in a comment", workflow("# " + good), "nothing measured"},
		{"invalid YAML", "jobs:\n  j: [unclosed\n", "invalid YAML"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertViolation(t, checkReleasePipInstalls(c.content, ""), c.want)
		})
	}
}

func TestReleasePythonDeps_JobFilter(t *testing.T) {
	const workflow = "jobs:\n  a:\n    steps:\n      - run: |\n          pip install --require-hashes --only-binary :all: -r " +
		releaseRequirements + "\n  b:\n    steps:\n      - run: pip install build\n"
	assertViolation(t, checkReleasePipInstalls(workflow, "a"), "")
	assertViolation(t, checkReleasePipInstalls(workflow, "b"), `"build" is not allowed`)
	assertViolation(t, checkReleasePipInstalls(workflow, "absent"), "nothing measured")
}

func TestReleasePythonDeps_RequirementsCheckerRejects(t *testing.T) {
	hash := "--hash=sha256:" + strings.Repeat("a", 64)
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"clean", "# comment\n\npackaging==26.4 " + hash + " # why\n", ""},
		{"clean continuation and two hashes", "packaging==26.4 \\\n    " + hash + " \\\n    " + hash + "\r\n", ""},

		{"range", "packaging>=26.4 " + hash, "is not name==version"},
		{"wildcard", "packaging==26.* " + hash, "is not name==version"},
		{"no version", "packaging " + hash, "is not name==version"},
		{"no hash", "packaging==26.4", "is not name==version"},
		{"short hash", "packaging==26.4 --hash=sha256:abc", "is not name==version"},
		{"other algorithm", "packaging==26.4 --hash=md5:" + strings.Repeat("a", 32), "is not name==version"},
		{"second line unpinned", "packaging==26.4 " + hash + "\nbuild\n", "is not name==version"},
		{"direct URL", "packaging @ https://example.invalid/p.whl " + hash, "is not name==version"},
		{"index option", "--index-url https://example.invalid\npackaging==26.4 " + hash, "is not name==version"},
		{"nested file", "packaging==26.4 " + hash + "\n-r other.txt\n", "is not name==version"},
		{"comment does not continue", "# c \\\nbuild\npackaging==26.4 " + hash, "is not name==version"},
		{"only comments", "# packaging==26.4 " + hash + "\n", "nothing measured"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertViolation(t, checkPinnedRequirements(c.content), c.want)
		})
	}
}

func assertViolation(t *testing.T, got []string, want string) {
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
