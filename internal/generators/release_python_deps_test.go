package generators

// The publishing workflow may install Python packages only from one file that pins
// each package by version and hash. The checker is closed: a word mentioning pip that
// is not part of the accepted command is a violation, never a skip. The repository
// scripts that release.yml calls may not run pip install at all.

import (
	"fmt"
	"os"
	"path"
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
		// Bash opens a comment only at the start of a word. A "#" glued to ")" or to a
		// backquote continues the word of the substitution, so the rest still runs.
		case r == '#' && !inWord && (i == 0 || strings.ContainsRune(" \t\n;&|", runes[i-1])):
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
	var requireHashes, onlyBinary, forceReinstall bool
	files := 0
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--quiet" || a == "-q":
		case a == "--force-reinstall":
			forceReinstall = true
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
	case !forceReinstall:
		// Without it pip skips an already installed package and checks no hash.
		return "missing --force-reinstall"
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
	// pip splits lines on more characters than this checker does (0x1C-0x1E among
	// them) and honors a PEP 263 cookie, so both are rejected instead of interpreted.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	for _, r := range content {
		if r != '\t' && r != '\n' && (r < 0x20 || r > 0x7e) {
			return []string{fmt.Sprintf("character %U is not printable ASCII, tab or line break", r)}
		}
	}
	if encodingCookie.MatchString(content) {
		return []string{"encoding declaration (coding: or coding=) is not allowed"}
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

var (
	encodingCookie = regexp.MustCompile(`coding[:=]`)

	// A word of a release.yml run: script that names a script file.
	runScriptWord = regexp.MustCompile(`[^\s"'=]*\.(?:sh|bash|py|ps1|js|mjs|cjs)\b|[^\s"'=]*\bscripts/[^\s"']+`)
	// make (or gmake) as a command or inside a quoted command string.
	makeWord = regexp.MustCompile(`(^|[\s/])g?make(\s|$)`)

	// Script references inside a script. Only path forms count: a bare name.sh is
	// usually a file the script itself generates, or prose.
	scriptName   = `[\w./-]*\.(?:sh|bash|py|ps1|js|mjs|cjs)\b`
	repoPathRef  = regexp.MustCompile(`((?:pypi/|npm/)?scripts/` + scriptName + `)`)
	rootVarRef   = regexp.MustCompile(`\$\{?(?:ROOT_DIR|REPO_ROOT|GITHUB_WORKSPACE)\}?/(` + scriptName + `)`)
	ownDirRef    = regexp.MustCompile(`(?:\$\{?SCRIPTS?_DIR\}?|\$\(dirname [^)]*\))/(` + scriptName + `)`)
	varPrefix    = regexp.MustCompile(`\$\{?\w+\}?/`)
	anyScript    = regexp.MustCompile(scriptName)
	sourceLine   = regexp.MustCompile(`(?:^|;|&&|\|\|)\s*(?:\.|source)\s+\S`)
	pipInstall   = regexp.MustCompile(`(?i)\bpip[0-9.]*\b.*\binstall\b`)
	pipList      = regexp.MustCompile(`["']pip[0-9.]*["']\s*,\s*(?:["'][^"'\n]*["']\s*,\s*)*["']install["']`)
	quoteRemoval = strings.NewReplacer(`"`, "", `'`, "", `\`, "")
)

// Lines that mention pip install without running it, by file and exact trimmed
// content. An entry that matches nothing is a violation.
var scriptPipMessages = map[string][]string{
	"pypi/scripts/build_wheel.py": {
		"no npm, repetindo o acidente da v7.6.0.  Use um venv ou `pip install packaging`.",
		`"Instale com: pip install packaging"`,
	},
}

// repoFile returns the content of a repository file, by slash path from the root.
type repoFile func(name string) (string, bool)

// logicalLines drops comment lines and joins backslash continuations.
func logicalLines(content string) (lines []string) {
	pending := ""
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if pending == "" && strings.HasPrefix(line, "#") {
			continue
		}
		if head, continued := strings.CutSuffix(line, `\`); continued {
			pending += head + " "
			continue
		}
		lines = append(lines, pending+line)
		pending = ""
	}
	if pending != "" {
		lines = append(lines, pending)
	}
	return lines
}

// scriptRefs returns the repository scripts a logical line of file names.
func scriptRefs(file, line string) (refs []string) {
	// "$(dirname "$0")/x.sh" has to read as $(dirname $0)/x.sh.
	line = strings.NewReplacer(`"`, "", `'`, "").Replace(line)
	for _, m := range ownDirRef.FindAllStringSubmatch(line, -1) {
		refs = append(refs, path.Join(path.Dir(file), m[1]))
	}
	// Removed so that $SCRIPT_DIR/scripts/x.sh is not read a second time from the root.
	rest := ownDirRef.ReplaceAllString(line, " ")
	for _, m := range rootVarRef.FindAllStringSubmatch(rest, -1) {
		refs = append(refs, path.Clean(m[1]))
	}
	rest = rootVarRef.ReplaceAllString(rest, " ")
	for _, m := range repoPathRef.FindAllStringSubmatch(rest, -1) {
		refs = append(refs, path.Clean(m[1]))
	}
	return refs
}

// makeTargetRecipe returns the recipe of target, or why it cannot be read as is.
func makeTargetRecipe(makefile, target string) (recipe []string, why string) {
	header := regexp.MustCompile(`^` + regexp.QuoteMeta(target) + `\s*:(.*)$`)
	found, inside := 0, false
	for _, line := range strings.Split(strings.ReplaceAll(makefile, "\r\n", "\n"), "\n") {
		if f := strings.Fields(line); len(f) > 0 && (f[0] == "include" || f[0] == "-include" || f[0] == "sinclude") {
			return nil, "Makefile includes another file"
		}
		if m := header.FindStringSubmatch(line); m != nil {
			if strings.TrimSpace(m[1]) != "" {
				return nil, "target " + target + " has prerequisites or an inline recipe"
			}
			found, inside = found+1, true
			continue
		}
		// make ignores blank and column-0 comment lines: they do not end a recipe.
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			inside = false
		} else if inside {
			recipe = append(recipe, line)
		}
	}
	if found != 1 || len(recipe) == 0 {
		return nil, "target " + target + " must be defined exactly once, with a recipe"
	}
	for _, line := range logicalLines(strings.Join(recipe, "\n")) {
		if makeWord.MatchString(line) || strings.Contains(line, "(MAKE)") || strings.Contains(line, "{MAKE}") {
			return nil, "target " + target + " calls make again"
		}
	}
	return recipe, ""
}

// checkReleaseScripts follows the repository scripts that the run: steps of a workflow
// call, and the ones those call, and rejects pip install in any of them. It returns the
// files it read. "make test" is the only make command accepted: the Makefile is read
// and the scripts of that recipe are followed. Local actions and local reusable
// workflows are rejected, because they are not read.
func checkReleaseScripts(workflow string, read repoFile, messages map[string][]string) (reached, violations []string) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(workflow), &doc); err != nil || len(doc.Content) == 0 {
		return nil, []string{"invalid or empty workflow YAML"}
	}
	fail := func(format string, args ...any) {
		violations = append(violations, fmt.Sprintf(format, args...))
	}
	var queue []string
	seen := map[string]bool{}
	follow := func(from, name string) {
		if _, ok := read(name); !ok {
			fail("%s: cites the script %q, which is not in the repository", from, name)
			return
		}
		if !seen[name] {
			seen[name] = true
			queue = append(queue, name)
		}
	}
	rejectLocalUses := func(n *yaml.Node) {
		for _, uses := range mappingValues(n, "uses") {
			if uses != nil && strings.HasPrefix(uses.Value, "./") {
				fail("line %d: uses: %s is local and is not read by this test", uses.Line, uses.Value)
			}
		}
	}
	makeTest := false
	checkRun := func(line int, script string) {
		for _, words := range shellCommands(script) {
			for _, w := range words {
				if makeWord.MatchString(w) {
					if strings.Join(words, " ") == "make test" {
						makeTest = true
					} else {
						fail("line %d: %q: the only make command accepted is \"make test\"", line, strings.Join(words, " "))
					}
					break
				}
			}
			resolved := 0
			for _, w := range words {
				for _, ref := range runScriptWord.FindAllString(w, -1) {
					for _, prefix := range []string{"$GITHUB_WORKSPACE/", "${GITHUB_WORKSPACE}/"} {
						ref = strings.TrimPrefix(ref, prefix)
					}
					// Paths are read from the root, also after "cd .." out of a
					// working-directory; a path that does not exist there is rejected.
					follow(fmt.Sprintf("line %d", line), path.Clean(ref))
					resolved++
				}
			}
			if (words[0] == "." || words[0] == "source") && resolved == 0 {
				fail("line %d: %q: sourced file cannot be resolved", line, strings.Join(words, " "))
			}
		}
	}
	for _, jobs := range mappingValues(doc.Content[0], "jobs") {
		if jobs == nil || jobs.Kind != yaml.MappingNode {
			continue
		}
		for i := 1; i < len(jobs.Content); i += 2 {
			job := resolveAlias(jobs.Content[i])
			rejectLocalUses(job)
			for _, steps := range mappingValues(job, "steps") {
				if steps == nil || steps.Kind != yaml.SequenceNode {
					continue
				}
				for _, s := range steps.Content {
					step := resolveAlias(s)
					rejectLocalUses(step)
					for _, run := range mappingValues(step, "run") {
						if run != nil {
							checkRun(run.Line, run.Value)
						}
					}
				}
			}
		}
	}

	used := map[string]bool{}
	scanPip := func(file, content string) {
		for _, line := range logicalLines(content) {
			if !pipInstall.MatchString(quoteRemoval.Replace(line)) {
				continue
			}
			excepted := false
			for _, message := range messages[file] {
				if line == message {
					used[file+"\x00"+message], excepted = true, true
				}
			}
			if !excepted {
				fail("%s: %q: pip install is not allowed in a script the release calls", file, line)
			}
		}
		// The subprocess list form split over several lines.
		code := strings.Join(logicalLines(content), "\n")
		for _, m := range pipList.FindAllString(code, -1) {
			if strings.Contains(m, "\n") {
				fail("%s: %q: pip install is not allowed in a script the release calls", file, m)
			}
		}
	}
	followLines := func(file string, lines []string) {
		isShell := !strings.HasSuffix(file, ".py")
		for _, line := range lines {
			refs := scriptRefs(file, line)
			for _, ref := range refs {
				follow(file, ref)
			}
			// Any other spelling (bare sibling name, "$HERE/x.sh", another directory)
			// is followed only when it names an existing file, next to the citing
			// script or from the root: a missing one is not told apart from a file the
			// script generates.
			for _, w := range anyScript.FindAllString(varPrefix.ReplaceAllString(quoteRemoval.Replace(line), ""), -1) {
				w = strings.TrimLeft(w, "/")
				for _, name := range []string{path.Join(path.Dir(file), w), path.Clean(w)} {
					if _, ok := read(name); ok {
						follow(file, name)
					}
				}
			}
			if isShell && len(refs) == 0 && sourceLine.MatchString(line) {
				fail("%s: %q: sourced file cannot be resolved", file, line)
			}
		}
	}
	if makeTest {
		makefile, ok := read("Makefile")
		if !ok {
			fail("make test: Makefile not found")
		}
		for _, other := range []string{"GNUmakefile", "makefile"} {
			if _, ok := read(other); ok {
				fail("make test: %s takes precedence over Makefile and is not read", other)
			}
		}
		if ok {
			reached = append(reached, "Makefile")
			// The whole file: a $(shell ...) outside the recipe also runs.
			scanPip("Makefile", makefile)
			recipe, why := makeTargetRecipe(makefile, "test")
			if why != "" {
				fail("make test: %s", why)
			}
			followLines("Makefile", logicalLines(strings.Join(recipe, "\n")))
		}
	}
	if len(queue) == 0 {
		fail("nothing measured: no repository script found in run:")
	}
	for i := 0; i < len(queue); i++ {
		file := queue[i]
		content, _ := read(file)
		reached = append(reached, file)
		scanPip(file, content)
		followLines(file, logicalLines(content))
	}
	for file, lines := range messages {
		for _, message := range lines {
			if !used[file+"\x00"+message] {
				fail("exception matches nothing: %s: %q", file, message)
			}
		}
	}
	return reached, violations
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

// exactRepoFile reads a file under root only when every path element exists with that
// exact case, so a case-insensitive disk answers like the Linux runner.
func exactRepoFile(root string) repoFile {
	return func(name string) (string, bool) {
		dir := root
		for _, part := range strings.Split(name, "/") {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return "", false
			}
			found := false
			for _, e := range entries {
				found = found || e.Name() == part
			}
			if !found {
				return "", false
			}
			dir = filepath.Join(dir, part)
		}
		data, err := os.ReadFile(dir)
		return string(data), err == nil
	}
}

func TestReleasePythonDeps_ScriptsCalledByReleaseDoNotInstall(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoWorkflowsDir, "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	reached, violations := checkReleaseScripts(string(data), exactRepoFile(filepath.Join("..", "..")), scriptPipMessages)
	t.Logf("files read from release.yml:\n%s", strings.Join(reached, "\n"))
	for _, v := range violations {
		t.Error(v)
	}
}

func TestReleasePythonDeps_ScriptCheckerRejects(t *testing.T) {
	workflow := func(run string) string {
		return "jobs:\n  j:\n    steps:\n      - run: |\n          " + strings.ReplaceAll(run, "\n", "\n          ") + "\n"
	}
	const call = "bash scripts/a.sh"
	const notAllowed = "pip install is not allowed"
	const makefile = "test:\n\tgo test ./...\n"
	files := func(kv ...string) map[string]string {
		m := map[string]string{"scripts/a.sh": "echo ok\n"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	a := func(content string) map[string]string { return files("scripts/a.sh", content) }
	cases := []struct {
		name     string
		content  string
		files    map[string]string
		messages map[string][]string
		want     string
	}{
		{"clean", workflow(call), a("set -euo pipefail\n# pip install build\n  # pip install build\n"), nil, ""},
		{"clean make test", workflow("make test\n" + call), files("Makefile", makefile), nil, ""},
		{"clean named message", workflow(call), a("echo 'run pip install x'\n"), map[string][]string{"scripts/a.sh": {"echo 'run pip install x'"}}, ""},
		{"clean cycle", workflow(call), a("bash scripts/a.sh\n"), nil, ""},

		{"pip", workflow(call), a("pip install build\n"), nil, notAllowed},
		{"pip3", workflow(call), a("pip3 install build\n"), nil, notAllowed},
		{"module", workflow(call), a("python -m pip --quiet install build\n"), nil, notAllowed},
		{"venv path", workflow(call), a("venv/bin/pip install build\n"), nil, notAllowed},
		{"continued line", workflow(call), a("python -m pip \\\n  install build\n"), nil, notAllowed},
		{"quotes inside the word", workflow(call), a(`p"i"p install build`), nil, notAllowed},
		{"subprocess list", workflow("python3 scripts/b.py"), files("scripts/b.py", `subprocess.run([sys.executable, "-m", "pip", "install", "build"])`), nil, notAllowed},
		{"subprocess list over lines", workflow("python3 scripts/b.py"), files("scripts/b.py", "run([\n    'pip',\n    'install',\n])\n"), nil, notAllowed},
		{"comment ended by a lone CR", workflow("python3 scripts/b.py"), files("scripts/b.py", "# c\ros.system('pip install build')\n"), nil, notAllowed},
		{"second script", workflow(call), files("scripts/a.sh", "bash scripts/b.sh\n", "scripts/b.sh", "pip install build\n"), nil, notAllowed},
		{"third script", workflow(call), files("scripts/a.sh", "bash scripts/b.sh\n", "scripts/b.sh", `python3 "$ROOT_DIR/scripts/c.py"`, "scripts/c.py", "os.system('pip install build')"), nil, notAllowed},
		{"bare sibling name", workflow(call), files("scripts/a.sh", "cd scripts && bash b.sh\n", "scripts/b.sh", "pip install build\n"), nil, notAllowed},
		{"another variable", workflow(call), files("scripts/a.sh", `bash "$HERE/b.sh"`, "scripts/b.sh", "pip install build\n"), nil, notAllowed},
		{"another directory", workflow(call), files("scripts/a.sh", "bash tools/b.sh\n", "tools/b.sh", "pip install build\n"), nil, notAllowed},
		{"sourced with SCRIPT_DIR", workflow(call), files("scripts/a.sh", `. "$SCRIPT_DIR/lib.sh"`, "scripts/lib.sh", "pip install build\n"), nil, notAllowed},
		{"sourced with dirname", workflow(call), files("scripts/a.sh", `source "$(dirname "$0")/lib.sh"`, "scripts/lib.sh", "pip install build\n"), nil, notAllowed},
		{"sourced file unresolved", workflow(call), a(`. "$LIB"`), nil, "sourced file cannot be resolved"},
		{"sourced in run unresolved", workflow(call + "\n. ./env"), files(), nil, "sourced file cannot be resolved"},
		{"cited script absent", workflow(call + "\nbash scripts/gone.sh"), files(), nil, "not in the repository"},
		{"script absent without extension", workflow(call + "\nscripts/gone"), files(), nil, "not in the repository"},
		{"script cited by a script absent", workflow(call), a("bash scripts/gone.sh\n"), nil, "not in the repository"},
		{"no script", workflow("echo hello"), files(), nil, "nothing measured"},
		{"script only in a comment", workflow("# " + call), files(), nil, "nothing measured"},
		{"stale exception", workflow(call), files(), map[string][]string{"scripts/a.sh": {"pip install x"}}, "exception matches nothing"},
		{"exception is the exact line", workflow(call), a("echo 'pip install x'; pip install build\n"), map[string][]string{"scripts/a.sh": {"echo 'pip install x'"}}, notAllowed},
		{"local action", workflow(call) + "      - uses: ./.github/actions/x\n", files(), nil, "is local"},
		{"local reusable workflow", workflow(call) + "  k:\n    uses: ./.github/workflows/x.yml\n", files(), nil, "is local"},
		{"another make target", workflow(call + "\nmake dist"), files(), nil, "only make command accepted"},
		{"make with a flag", workflow(call + "\nmake -C x test"), files(), nil, "only make command accepted"},
		{"make with a variable", workflow(call + "\nmake test X=1"), files(), nil, "only make command accepted"},
		{"make in bash -c", workflow(call + "\nbash -c 'make dist'"), files(), nil, "only make command accepted"},
		{"pip in the test recipe", workflow("make test\n" + call), files("Makefile", "test:\n\tpip install build\n"), nil, notAllowed},
		{"pip elsewhere in the Makefile", workflow("make test\n" + call), files("Makefile", "X := $(shell pip install build)\n"+makefile), nil, notAllowed},
		{"script of the test recipe", workflow("make test"), files("Makefile", "test:\n\tbash scripts/a.sh\n", "scripts/a.sh", "pip install build\n"), nil, notAllowed},
		{"blank line inside the test recipe", workflow("make test"), files("Makefile", "test:\n\tgo test ./...\n\n\tbash scripts/a.sh\n", "scripts/a.sh", "pip install build\n"), nil, notAllowed},
		{"comment inside the test recipe", workflow("make test"), files("Makefile", "test:\n\tgo test ./...\n# c\n\tbash scripts/a.sh\n", "scripts/a.sh", "pip install build\n"), nil, notAllowed},
		{"test with prerequisites", workflow("make test\n" + call), files("Makefile", "test: deps\n\tgo test ./...\n"), nil, "prerequisites"},
		{"test recipe calls make", workflow("make test\n" + call), files("Makefile", "test:\n\t$(MAKE) deps\n"), nil, "calls make again"},
		{"Makefile includes", workflow("make test\n" + call), files("Makefile", "include x.mk\n"+makefile), nil, "includes another file"},
		{"GNUmakefile shadows", workflow("make test\n" + call), files("Makefile", makefile, "GNUmakefile", makefile), nil, "takes precedence"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			read := func(name string) (string, bool) {
				content, ok := c.files[name]
				return content, ok
			}
			_, violations := checkReleaseScripts(c.content, read, c.messages)
			assertViolation(t, violations, c.want)
		})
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
	const flags = " --force-reinstall --require-hashes --only-binary :all: -r " + releaseRequirements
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
		{"clean other forms", workflow("pip install"+flags, "pip3 install -q --force-reinstall --only-binary=:all: --require-hashes --requirement="+releaseRequirements, "python3 -m pip install"+flags), ""},
		{"clean continuation", workflow("python -m pip install \\", "  --force-reinstall --require-hashes --only-binary :all: \\", "  -r "+releaseRequirements), ""},

		{"old publish-pypi line", workflow("pip install --quiet build packaging"), `"build" is not allowed`},
		{"old verify-channels line", "jobs:\n  j:\n    steps:\n      - run: pip install --quiet packaging\n", `"packaging" is not allowed`},
		{"package beside the file", workflow(good + " build"), `"build" is not allowed`},
		{"package on a continued line", workflow(good+" \\", "  build"), `"build" is not allowed`},
		{"missing force-reinstall", workflow("pip install --require-hashes --only-binary :all: -r " + releaseRequirements), "missing --force-reinstall"},
		{"hash sign glued to a backquote", workflow(good, "echo `date`#; pip install build"), `"build" is not allowed`},
		{"hash sign glued to a substitution", workflow(good, "echo $(date)#; pip install build"), `"build" is not allowed`},
		{"comment after a separator", workflow(good+";# pip install build", "true &&# pip install build"), ""},
		{"missing require-hashes", workflow("pip install --force-reinstall --only-binary :all: -r " + releaseRequirements), "missing --require-hashes"},
		{"missing only-binary", workflow("pip install --force-reinstall --require-hashes -r " + releaseRequirements), "missing --only-binary"},
		{"missing file", workflow("pip install --force-reinstall --require-hashes --only-binary :all:"), "exactly one -r"},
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
	const workflow = "jobs:\n  a:\n    steps:\n      - run: |\n          pip install --force-reinstall --require-hashes --only-binary :all: -r " +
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
		{"byte 0x1C in a comment", "packaging==26.4 " + hash + "\n# c\x1cbuild\n", "U+001C"},
		{"byte 0x1D in a comment", "packaging==26.4 " + hash + "\n# c\x1dbuild\n", "U+001D"},
		{"byte 0x1E in a comment", "packaging==26.4 " + hash + "\n# c\x1ebuild\n", "U+001E"},
		{"lone CR", "packaging==26.4 " + hash + "\n# c\rbuild\n", "U+000D"},
		{"non ASCII", "# c\u2028build\npackaging==26.4 " + hash, "U+2028"},
		{"utf-7 cookie", "# -*- coding: utf-7 -*-\npackaging==26.4 " + hash + "\n# +AAo-build\n", "encoding declaration"},
		{"cookie with equals", "# coding=utf-7\npackaging==26.4 " + hash, "encoding declaration"},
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
