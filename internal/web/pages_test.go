package web

import (
	"os/exec"
	"path"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// What no file of the panel may have, with what would go wrong.
var forbidden = map[string]*regexp.Regexp{
	"names another host, and the panel works with no network":     regexp.MustCompile(`(?i)\b(?:https?|wss?|ftp):|["'(=]\s*//|\bdata:`),
	"has a script or a style in the page, which the policy stops": regexp.MustCompile(`(?i)<script(?:>|\s+type="[a-z]*">)|<style|\sstyle=|\son[a-z]+\s*=\s*["']`),
	"reads a text as a page, and a name may hold a tag":           regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function|srcdoc|DOMParser`),
	"speaks of Rust": regexp.MustCompile(`(?i)\b(?:crates?|traits?|cargo|rust|impl)\b|\.rs\b`),
	"has a control of a view that is not there yet":        regexp.MustCompile(`(?i)hotspot|timeline|\b[23]d\b|blast|canvas`),
	"has a colour or a size that is written in the script": regexp.MustCompile(`\.style\b|cssText`),
}

const namespaceOfSVG = `xmlns="http://www.w3.org/2000/svg"`

func TestNoFileOfThePanelHasWhatItMayNot(t *testing.T) {
	for name, file := range pagesByPath() {
		text := strings.ReplaceAll(string(file.text), namespaceOfSVG, "")
		for what, pattern := range forbidden {
			if found := pattern.FindString(text); found != "" {
				t.Errorf("%s %s: %q", name, what, found)
			}
		}
		for _, letter := range text {
			if unicode.In(letter, unicode.Hiragana, unicode.Katakana, unicode.Han) {
				t.Errorf("%s has a text in Japanese, at %q", name, letter)
				break
			}
		}
	}
}

func TestWhatNoFileMayHaveIsFound(t *testing.T) {
	for _, text := range []string{
		`<script src="https://cdn.example/x.js">`, `<link href="//cdn.example/x.css">`, `url(//cdn.example/x.png)`, `fetch('http://a.example')`,
		`<script>go()</script>`, `<script type="module">go()</script>`, `<style>`, `<p style="color:red">`, `<a onclick="go()">`,
		`node.innerHTML = name`, `the crate`, `lib.rs`, `<button>Hotspots</button>`,
	} {
		found := false
		for _, pattern := range forbidden {
			found = found || pattern.MatchString(text)
		}
		if !found {
			t.Errorf("%s would pass", text)
		}
	}
}

var (
	named    = regexp.MustCompile(`(?:src|href)="([^"#]*)"`)
	imported = regexp.MustCompile(`(?:from |import\()'([^']*)'`)
)

// loadedLater are the scripts of the picture of the couplings, whose page is still to come.
var loadedLater = map[string]bool{"/js/layers.mjs": true}

func TestEveryFileThatThePanelLoadsIsServedWithItsKind(t *testing.T) {
	files := pagesByPath()
	loaded := map[string]bool{"/": true}
	for name, file := range files {
		if file.kind == "" {
			t.Errorf("%s has no kind", name)
		}
		for _, found := range named.FindAllStringSubmatch(string(file.text), -1) {
			loaded[found[1]] = true
		}
		for _, found := range imported.FindAllStringSubmatch(string(file.text), -1) {
			loaded[path.Join(path.Dir(name), found[1])] = true
		}
	}
	for name := range loaded {
		if _, isThere := files[name]; !isThere {
			t.Errorf("the panel loads %s, which is not served", name)
		}
	}
	for name := range files {
		if isLicence := path.Ext(name) == ".txt"; !loaded[name] && !isLicence && !loadedLater[name] {
			t.Errorf("%s is served and no page loads it", name)
		}
	}
}

// The scripts are tested by what they put on the page, with no browser: node reads them as they are.
func TestTheScriptsOfThePanel(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	if said, err := exec.Command(node, "--test", "testdata/panel.test.mjs", "testdata/issues.test.mjs", "testdata/layers.test.mjs", "testdata/report.test.mjs", "testdata/start.test.mjs", "testdata/style.test.mjs").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, said)
	}
}
