package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

var writeReadme = flag.Bool("write-readme", false, "write the outputs of the README again")

// readme is where the README is, from the directory of these tests.
var readme = filepath.Join("..", "..", "README.md")

// The comments of the two files that a project may have, the second of which has three parts.
const (
	ofSettings  = "configuration"
	ofRules     = "declared rules"
	ofDecisions = "declared decisions"
	ofOwners    = "declared owners"
)

// The comment above a block of the README says how the block is checked, and shows on no page.
var (
	block      = regexp.MustCompile("(?ms)^(?:<!-- ([^\n]*) -->\n)?```(\\w+)\n(.*?)^```$")
	ofOutput   = regexp.MustCompile(`^output in ([\w ]+?)(?:; from "((?:\\"|[^"])*)")?(?:; to "((?:\\"|[^"])*)")?(?:; exit (\d))?$`)
	ofPanel    = regexp.MustCompile(`^served in ([\w ]+)$`)
	ofCommand  = regexp.MustCompile(`^(?:workflow, )?run in ([\w ]+)$`)
	ofPipeline = regexp.MustCompile(`^pipeline of a project that generates code$`)
	ofScript   = regexp.MustCompile(`^proven by (scripts/[\w-]+\.sh): (\w+)$`)
)

// places are the projects that the examples run on. Each makes its own and gives the directory to run in.
var places = map[string]func(*testing.T) string{
	"this repository":   func(*testing.T) string { return filepath.Join("..", "..") },
	"the shop":          func(t *testing.T) string { return copied(t, "shop") },
	"the workspace":     func(t *testing.T) string { return copied(t, "workspace") },
	"the changed shop":  changedShop,
	"the reviewed shop": reviewedShop,
	"the shop with a renamed command": func(t *testing.T) string {
		root := largeCommand(t, "")
		git(t, root, "mv", "cmd/shop", "cmd/store")
		git(t, root, "commit", "--quiet", "--message", "a move")
		return root
	},
	"the moving shop": func(t *testing.T) string { return filepath.Join(movingShop(t), "shop") },
}

// copied is a project of testdata in a directory of its own, which is in no repository of git.
func copied(t *testing.T, project string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", project))); err != nil {
		t.Fatal(err)
	}
	return root
}

// readmeText is the README with its lines ended by "\n", which git on Windows may check out otherwise.
func readmeText(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(text), "\r\n", "\n")
}

// To write the outputs again after a change that is wanted: mise run readme.
func TestTheReadmeShowsWhatTheCommandPrints(t *testing.T) {
	text := readmeText(t)
	linkedAs(t, versionIn(t, text))
	var written strings.Builder
	shown, last := 0, 0
	for _, at := range block.FindAllStringSubmatchIndex(text, -1) {
		how := ofOutput.FindStringSubmatch(group(text, at, 1))
		if how == nil {
			continue
		}
		shown++
		line, _, _ := strings.Cut(group(text, at, 3), "\n")
		var want string
		t.Run(line, func(t *testing.T) { want = line + "\n" + outputOf(t, line, how) })
		if got := group(text, at, 3); want != "" && got != want && !*writeReadme {
			t.Errorf("the README shows\n%s\nand the command prints\n%s\nTo write it again: mise run readme", got, want)
		}
		written.WriteString(text[last:at[6]] + want)
		last = at[7]
	}
	written.WriteString(text[last:])

	if shown == 0 {
		t.Fatal("the README shows no output")
	}
	if *writeReadme && !t.Failed() {
		if err := os.WriteFile(readme, []byte(written.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// outputOf runs a command line of the README, "$ golang-coupling ...", and gives the part of what it prints that the comment
// asks for, with "..." where the rest was cut.
func outputOf(t *testing.T, line string, how []string) string {
	t.Helper()
	typed, ok := strings.CutPrefix(line, "$ ")
	if !ok {
		t.Fatalf("the block starts with %q, want a command line after \"$ \"", line)
	}
	place, from, to, exit := how[1], strings.ReplaceAll(how[2], `\"`, `"`), strings.ReplaceAll(how[3], `\"`, `"`), "0"
	if how[4] != "" {
		exit = how[4]
	}

	status, printed := runIn(t, place, typed)

	if fmt.Sprint(status) != exit {
		t.Fatalf("%s exits with %d, want %s", typed, status, exit)
	}
	if from != "" {
		printed = "...\n" + strings.TrimPrefix(printed[lineStarting(t, printed, from):], "\n")
	}
	if to != "" {
		printed = strings.TrimRight(printed[:lineStarting(t, printed, to)], "\n") + "\n...\n"
	}
	return printed
}

// lineStarting is where the first line that starts so begins.
func lineStarting(t *testing.T, text, start string) int {
	t.Helper()
	at := strings.Index("\n"+text, "\n"+start)
	if at < 0 {
		t.Fatalf("no line starts with %q in\n%s", start, text)
	}
	return at
}

// runIn runs a command line in this place. The command has to understand it and to say nothing on the error output.
func runIn(t *testing.T, place, typed string) (status int, printed string) {
	t.Helper()
	project, ok := places[place]
	if !ok {
		t.Fatalf("no place is named %q", place)
	}
	words := strings.Fields(typed)
	if words[0] != name || slices.Contains(words, "--web") {
		t.Fatalf("%q is no command line of %s that prints and ends", typed, name)
	}
	t.Chdir(project(t))
	var stdout, stderr strings.Builder
	status = run(words[1:], present, &stdout, &stderr)
	if status == exitWrongUse || stderr.Len() != 0 {
		t.Fatalf("%s exits with %d and says %q", typed, status, stderr.String())
	}
	return status, stdout.String()
}

func TestEveryBlockOfTheReadmeIsCheckedInOneWay(t *testing.T) {
	text := readmeText(t)
	for _, at := range block.FindAllStringSubmatchIndex(text, -1) {
		how, language, content := group(text, at, 1), group(text, at, 2), group(text, at, 3)
		switch script := ofScript.FindStringSubmatch(how); {
		case (ofOutput.MatchString(how) || ofPanel.MatchString(how)) && language == "console", (how == ofSettings || how == ofRules || how == ofDecisions || how == ofOwners) && language == "toml":
		case ofPipeline.MatchString(how) && language == "bash": // TestThePipelineOfTheReadmePreparesTheRevisionAndComparesWithIt runs it
		case ofCommand.MatchString(how):
			place := ofCommand.FindStringSubmatch(how)[1]
			commands := commandsOf(t, language, content)
			for _, typed := range commands {
				t.Run(typed, func(t *testing.T) { runIn(t, place, typed) })
			}
		case script != nil && language == "bash":
			// The script takes the block out of the README by what follows the colon.
			source, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(script[1])))
			if err != nil || !strings.Contains(string(source), "readme-block.sh "+script[2]) {
				t.Errorf("%s does not take the block %q of the README (error %v)", script[1], script[2], err)
			}
		default:
			t.Errorf("nothing checks this block of the README, whose comment is %q:\n%s", how, content)
		}
	}
	if fences := strings.Count(text, "\n```"); fences != 2*len(block.FindAllString(text, -1)) {
		t.Errorf("the README has %d lines of a fence, and this test reads %d blocks", fences, len(block.FindAllString(text, -1)))
	}
}

// commandsOf gives the command lines of a block, which has no other. Of a workflow, they are the steps that run something, and
// GitHub gives the name of the branch.
func commandsOf(t *testing.T, language, content string) []string {
	t.Helper()
	var commands []string
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		if language == "yaml" {
			step, runs := strings.CutPrefix(line, "- run: ")
			if !runs || strings.HasPrefix(step, "go install ") {
				continue // the test of the versions reads what is installed
			}
			line = strings.ReplaceAll(step, `"origin/$GITHUB_BASE_REF"`, "main")
		}
		commands = append(commands, line)
	}
	if len(commands) == 0 {
		t.Errorf("no command line was found in\n%s", content)
	}
	return commands
}

// The panel has no end to wait for, so it is not one of the outputs: it is started as the README says, at a port that is
// free, asked for its first page and ended. It is never started without --no-open, which would open a browser.
func TestThePanelOfTheReadmeIsServed(t *testing.T) {
	served := 0
	for _, each := range block.FindAllStringSubmatch(readmeText(t), -1) {
		how := ofPanel.FindStringSubmatch(each[1])
		if how == nil {
			continue
		}
		served++
		line, shown, _ := strings.Cut(each[3], "\n")
		words := strings.Fields(strings.TrimPrefix(line, "$ "+name))
		at := slices.Index(words, "--port") + 1
		if !slices.Contains(words, "--web") || !slices.Contains(words, "--no-open") || at == 0 || at == len(words) {
			t.Fatalf("the README starts the panel with %q, want --web, --no-open and --port", line)
		}
		port := words[at]
		words[at] = freePort(t)
		command := exec.Command(built(t), words...)
		command.Dir = places[how[1]](t)

		panel := serving(t, command)

		if page := panel.get(t, "/"); !strings.HasPrefix(page, "<!DOCTYPE html>") {
			t.Errorf("the panel starts with\n%s\nwant a page", page)
		}
		if want := "The panel is at " + strings.Replace(panel.address, words[at], port, 1) + "\nPress Ctrl+C to end it.\n"; shown != want {
			t.Errorf("the README shows\n%s\nand the command prints\n%s", shown, want)
		}
	}
	if served != 1 {
		t.Errorf("the README starts the panel %d times, want 1", served)
	}
}

func TestTheWorkflowOfTheReadmeFailsOnAnIssueThatIsNew(t *testing.T) {
	text := readmeText(t)
	workflow := blockOf(t, text, "workflow")
	commands := commandsOf(t, "yaml", workflow)

	own, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	// The workflow of this repository names each action by its commit, with its version beside it.
	uses := regexp.MustCompile(`uses: (\S+)@(v\d+)\n`).FindAllStringSubmatch(workflow, -1)
	if all := strings.Count(workflow, "uses:"); len(uses) != all {
		t.Errorf("the workflow uses %d actions, and names %d by their major version:\n%s", all, len(uses), workflow)
	}
	for _, action := range uses {
		if used := regexp.MustCompile(regexp.QuoteMeta(action[1]) + `@\S+ # ` + action[2] + `\.`); !used.Match(own) {
			t.Errorf("the README uses %s@%s, and the workflow of this repository another version", action[1], action[2])
		}
	}
	for _, needed := range []string{"\non: pull_request\n", "fetch-depth: 0 "} {
		if !strings.Contains(workflow, needed) {
			t.Errorf("the workflow does not have %q:\n%s", needed, workflow)
		}
	}

	if status, printed := runIn(t, "the changed shop", commands[0]); status != exitNotPassed || !strings.Contains(printed, "❌ FAILED") {
		t.Errorf("%v exits with %d and prints\n%s\nwant %d for the new issue", commands, status, printed, exitNotPassed)
	}
}

func TestTheConfigurationOfTheReadmeIsReadAndEachPatternSelectsSomething(t *testing.T) {
	files := map[string]string{".coupling.toml": blockOf(t, readmeText(t), ofSettings), "go.mod": "module example.com/shop\n"}
	for _, directory := range []string{"cmd/shop", "internal/pricing", "internal/report", "internal/config", "internal/geometry", "internal/legacy", "internal/log"} {
		files[directory+"/a.go"] = "package " + directory[strings.LastIndex(directory, "/")+1:] + "\n"
	}

	printed := succeed(t, "--summary", projectOf(t, files))

	if strings.Contains(printed, "selected nothing") {
		t.Errorf("a pattern of the configuration of the README selects nothing:\n%s", printed)
	}
	if !strings.Contains(printed, "1 file (internal/legacy/a.go) was left out by the configuration") {
		t.Errorf("the configuration of the README leaves no file out:\n%s", printed)
	}
}

func TestTheDeclaredRulesOfTheReadmeAreReadAndEachPatternSelectsSomething(t *testing.T) {
	root := projectOf(t, map[string]string{
		".coupling-context.toml": blockOf(t, readmeText(t), ofRules), "go.mod": "module example.com/shop\n",
		"internal/pricing/a.go": "package pricing\n", "internal/report/a.go": "package report\n",
	})

	document := agentOf(t, "--focus", "pricing", root)

	rule := at(t, document, "declared", "rules", "entries", 0)
	if got := fmt.Sprint(at(t, rule, "id"), at(t, rule, "other_packages", "entries"), at(t, rule, "verification", "entries")); got != "price-in-cents[internal/report] [go test ./internal/pricing]" {
		t.Errorf("the rule of the README is told as %s", got)
	}
	if notes := areasOf(t, at(t, document, "not_analyzed", "notes")); strings.Contains(notes, "rules-unmatched") {
		t.Errorf("the notes are %s, want each pattern to select something", notes)
	}
}

func TestTheDeclaredDecisionsOfTheReadmeAreReadAndEachPatternSelectsSomething(t *testing.T) {
	root := projectOf(t, map[string]string{
		".coupling-context.toml": blockOf(t, readmeText(t), ofDecisions), "go.mod": "module example.com/shop\n",
		"internal/pricing/a.go": "package pricing\n", "internal/report/a.go": "package report\n",
	})

	document := agentOf(t, "--focus", "pricing", root)

	decision := at(t, document, "decisions", "decisions", "entries", 0)
	if got := fmt.Sprint(at(t, decision, "id"), at(t, decision, "declared", "review_on", "entries"), at(t, decision, "declared", "evidence", "entries")); got != "price-in-two-places[changed new-issue worsened-issue cross-team] [docs/incidents/price.md]" {
		t.Errorf("the decision of the README is told as %s", got)
	}
	if notes := areasOf(t, at(t, document, "not_analyzed", "notes")); strings.Contains(notes, "rules-unmatched") {
		t.Errorf("the notes are %s, want each pattern to select something", notes)
	}
}

func TestTheDeclaredOwnersOfTheReadmeAreReadAndGoOverTheOnesOfTheRepository(t *testing.T) {
	root := projectOf(t, map[string]string{
		".coupling-context.toml": blockOf(t, readmeText(t), ofOwners), "go.mod": "module example.com/shop\n", "CODEOWNERS": "* @all\n",
		"internal/pricing/a.go": "package pricing\n\nfunc Of() {}\n", "internal/report/a.go": "package report\n\nimport \"example.com/shop/internal/pricing\"\n\nfunc Run() { pricing.Of() }\n",
	})
	gittest.Init(t, root)

	document := agentOf(t, "--focus", "pricing", root)

	owners, tell := at(t, document, "focus", "declarations", "entries", 0, "owners", "owners", "entries"), at(t, document, "owners", "to_tell", "entries", 0, "owners", "entries")
	if got := fmt.Sprintln(owners, tell); got != "[@acme/pricing] [@all]\n" {
		t.Errorf("the owners of the README are told as %s", got)
	}
	if notes := areasOf(t, at(t, document, "not_analyzed", "notes")); strings.Contains(notes, "rules-unmatched") {
		t.Errorf("the notes are %s, want each pattern to select something", notes)
	}
}

func TestEveryFlagThatTheReadmeNamesIsOneOfTheCommand(t *testing.T) {
	text := block.ReplaceAllString(readmeText(t), "")
	ofDocker := []string{"--read-only", "--tmpfs", "--user"}
	_, flags := newRequest(present)
	named := regexp.MustCompile("`(?:golang-coupling )?(--?[a-z][a-z-]*)[^`]*`").FindAllStringSubmatch(text, -1)
	if len(named) == 0 {
		t.Fatal("the README names no flag")
	}
	for _, each := range named {
		long, isLong := strings.CutPrefix(each[1], "--")
		known := isLong && flags.Lookup(long) != nil || !isLong && flags.ShorthandLookup(each[1][1:]) != nil
		if !known && !slices.Contains(ofDocker, each[1]) {
			t.Errorf("the README names %s, which the command does not have", each[1])
		}
	}
	// What the command prints in place of the report is what a person comes to the README for.
	for _, choice := range choices {
		if !strings.Contains(text, "`--"+choice.flag) {
			t.Errorf("the README does not tell --%s", choice.flag)
		}
	}
}

func TestTheReadmeNamesOneVersionAndTheGoOfTheModule(t *testing.T) {
	text := readmeText(t)
	version := versionIn(t, text)
	for _, wrong := range otherVersionsIn(text, version) {
		t.Errorf("the README installs %s, and %s", version, wrong)
	}
	module, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if needs := regexp.MustCompile(`(?m)^go (\d+\.\d+)`).FindSubmatch(module); !strings.Contains(text, "With Go "+string(needs[1])+" or later") {
		t.Errorf("the module needs Go %s, and the README does not say so", needs[1])
	}
}

// Each of these would have a person run another version than the one that the README installs, or one that moves.
func TestAnotherVersionInTheReadmeIsSeenInEveryForm(t *testing.T) {
	text := readmeText(t)
	version := versionIn(t, text)
	number := strings.TrimPrefix(version, "v")
	const image = "ghcr.io/br-arruda/golang-coupling"
	for _, change := range []struct{ is, becomes string }{
		{"/releases/download/" + version, "/releases/download/v0.5.9"},
		{"/releases/download/" + version, "/releases/latest/download"},
		{"/releases/download/" + version, "/releases/download/" + number},
		{"golang-coupling_" + number + "_windows", "golang-coupling_0.5.9_windows"},
		{"golang-coupling_" + number + "_windows", "golang-coupling_" + version + "_windows"},
		{"golang-coupling_" + number + "_windows", "golang-coupling_windows"},
		{image + ":" + version, image + ":v0.5.9"},
		{image + ":" + version, image + ":0.5.9"},
		{image + ":" + version, image + ":" + number},
		{image + ":" + version, image + ":latest"},
		{image + ":" + version, image + ":" + version + "-amd64"},
		{image + ":" + version, image + "@sha256:" + strings.Repeat("0", 64)},
		{image + ":" + version, image + ":" + version + "@sha256:" + strings.Repeat("0", 64)},
		{image + ":" + version, image},
		{image + ":" + version, "br-arruda/golang-coupling"},
		{image + ":" + version, "docker.io/br-arruda/golang-coupling:" + version},
		{"answers `golang-coupling " + version, "answers `golang-coupling v0.5.9"},
		{"answers `golang-coupling " + version, "answers `golang-coupling " + number},
		{"run: go install github.com/br-arruda/golang-coupling/cmd/golang-coupling@" + version, "run: go run github.com/br-arruda/golang-coupling/cmd/golang-coupling@latest"},
		{"git clone https://", "git clone --branch v0.5.9 https://"},
	} {
		if !strings.Contains(text, change.is) {
			t.Errorf("the README does not have %q", change.is)
		}
		if changed := strings.Replace(text, change.is, change.becomes, 1); len(otherVersionsIn(changed, version)) == 0 {
			t.Errorf("no one sees %q in the place of %q", change.becomes, change.is)
		}
	}
}

// otherVersionsIn tells what in the README names the command in a version that is not this one, or in no version where one is
// needed. The numbers of what the command prints are left to the test that compares it.
func otherVersionsIn(text, version string) []string {
	const image = "ghcr.io/br-arruda/golang-coupling"
	number := strings.TrimPrefix(version, "v")
	var wrong []string
	for _, form := range []struct{ what, pattern, want string }{
		{"the module", "golang-coupling@([^\\s\"'`),]*)", version},
		{"the address of a release", "golang-coupling/releases/([^\\s\"'`),]*)", "download/" + version},
		{"the name of an archive", "golang-coupling_([^\\s\"'`),_]*)", number},
		{"the image", "((?:ghcr\\.io/|[^\\s\"'`(),]*golang-coupling:)[^\\s\"'`),]*)", image + ":" + version},
		{"the answer of --version", "`golang-coupling --version` answers `([^`]*)`", "golang-coupling " + version},
	} {
		named := regexp.MustCompile(form.pattern).FindAllStringSubmatch(text, -1)
		if len(named) == 0 {
			wrong = append(wrong, form.what+" is nowhere")
		}
		for _, each := range named {
			if each[1] != form.want {
				wrong = append(wrong, fmt.Sprintf("%s has %q, want %q", form.what, each[1], form.want))
			}
		}
	}
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "docker ") && !slices.Contains(strings.Fields(line), image+":"+version) {
			wrong = append(wrong, fmt.Sprintf("%q does not run %s:%s", line, image, version))
		}
	}
	// Whatever else has the form of a version, but for the one that the original ended with.
	rest := regexp.MustCompile("(?ms)^```console\n.*?^```$").ReplaceAllString(text, "")
	rest = strings.Replace(rest, "the last one of the original, 0.5.0.", "", 1)
	for _, named := range regexp.MustCompile(`\d+\.\d+\.\d+`).FindAllString(rest, -1) {
		if named != number {
			wrong = append(wrong, fmt.Sprintf("it has the version %q", named))
		}
	}
	return wrong
}

// versionIn is the version that the README installs, the same wherever it does.
func versionIn(t *testing.T, text string) string {
	t.Helper()
	installs := regexp.MustCompile(`go install (\S+)@(\S+)`).FindAllStringSubmatch(text, -1)
	if len(installs) == 0 {
		t.Fatal("the README does not say how to install the command")
	}
	for _, each := range installs {
		if each[0] != installs[0][0] {
			t.Errorf("the README has %q and %q", installs[0][0], each[0])
		}
	}
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(installs[0][2]) {
		t.Fatalf("the README installs %q, which is not a version", installs[0][2])
	}
	return installs[0][2]
}

func TestEveryLinkOfTheReadmeToAFileLeadsToOne(t *testing.T) {
	for _, link := range regexp.MustCompile(`\]\(([^)]+)\)`).FindAllStringSubmatch(readmeText(t), -1) {
		if strings.HasPrefix(link[1], "https://") {
			continue
		}
		if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(link[1]))); err != nil {
			t.Errorf("the README links to %s: %v", link[1], err)
		}
	}
}

// blockOf is what the only block whose comment starts so has.
func blockOf(t *testing.T, text, how string) string {
	t.Helper()
	var found []string
	for _, each := range block.FindAllStringSubmatch(text, -1) {
		if strings.HasPrefix(each[1], how) {
			found = append(found, each[3])
		}
	}
	if len(found) != 1 {
		t.Fatalf("the README has %d blocks of the kind %q, want 1", len(found), how)
	}
	return found[0]
}

// group is what a group of a match has, empty when it took no part in it.
func group(text string, at []int, number int) string {
	if at[2*number] < 0 {
		return ""
	}
	return text[at[2*number]:at[2*number+1]]
}
