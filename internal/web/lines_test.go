package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/nametest"
)

// The evidence of the document names a line, and that is what a page asks for.
func TestTheLinesAroundAPlaceOfTheEvidenceAreGiven(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "store/store.go", numberedLines(30))

	for line, want := range map[int][2]int{1: {1, 8}, 12: {5, 19}, 30: {23, 30}} {
		got := given(t, askLines(naming(root, "store/store.go", line), "store/store.go", line))

		if got.File != "store/store.go" || got.Line != line || got.Changed || got.Lines[0].Number != want[0] || got.Lines[len(got.Lines)-1].Number != want[1] {
			t.Errorf("around the line %d the answer is %+v, want the lines from %d to %d", line, got, want[0], want[1])
		}
		for _, each := range got.Lines {
			if want := fmt.Sprintf("\t// line %d", each.Number); each.Text != want || each.Cut {
				t.Errorf("the line %d is %q (cut: %t), want %q", each.Number, each.Text, each.Cut, want)
			}
		}
	}
}

// The document names nothing that the configuration excludes nor that was not analyzed, so none of it can be asked for.
func TestOnlyAPlaceThatTheEvidenceNamesIsGiven(t *testing.T) {
	root := newDirectory(t)
	for _, file := range []string{"store/store.go", "store/other.go", "excluded/keys.go", "ignored.go", ".env", "go.mod"} {
		put(t, root, file, numberedLines(30))
	}
	analyzed := naming(root, "store/store.go", 12)
	for _, place := range []struct {
		file string
		line int
	}{
		{"store/store.go", 13}, {"store/other.go", 12}, {"excluded/keys.go", 1}, {"ignored.go", 1}, {".env", 1}, {"go.mod", 1},
		{"store/../store/store.go", 12}, {"./store/store.go", 12}, {"/store/store.go", 12}, {filepath.Join(root, "store", "store.go"), 12},
		{"store//store.go", 12}, {`store\store.go`, 12}, {"STORE/store.go", 12}, {"store/store.go\x00", 12}, {"../../etc/passwd", 1}, {"", 1},
	} {
		wantRefused(t, askLines(analyzed, place.file, place.line), http.StatusNotFound, root)
	}
}

func TestARequestThatNamesNoPlaceIsWrong(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "a.go", numberedLines(30))
	for _, query := range []string{
		"", "file=a.go", "line=7", "file=a.go&line=", "file=a.go&line=x", "file=a.go&line=0", "file=a.go&line=-7", "file=a.go&line=7.0",
		"file=a.go&line=%2B7", "file=a.go&line=07", "file=a.go&line=7&line=8", "file=a.go&file=b.go&line=7", "file=a.go&line=7&root=/",
		"file=a.go&line=99999999999999999999", "file=a.go&line=7;x", "file=%zz&line=7",
	} {
		wantRefused(t, askQuery(naming(root, "a.go", 7), query), http.StatusBadRequest, root)
	}
}

// The evidence comes from the source of a project that may be of somebody else, and its files may have changed since: what it
// names is looked at as if anybody had named it.
func TestAPlaceOutsideTheAnalyzedDirectoryIsRefusedEvenWhenTheEvidenceNamesIt(t *testing.T) {
	above := newDirectory(t)
	root := filepath.Join(above, "project")
	put(t, above, "secret.go", "package secret\n")
	put(t, root, "a.go", "package a\n")
	for _, file := range []string{"../secret.go", "a/../../secret.go", filepath.ToSlash(filepath.Join(above, "secret.go")), "/secret.go", ".."} {
		answer := askLines(naming(root, file, 1), file, 1)
		wantRefused(t, answer, http.StatusForbidden, "package")
		wantWhy(t, answer, "it is outside the analyzed directory")
	}
}

func TestAFileThatIsNoGoFileIsRefusedEvenWhenTheEvidenceNamesIt(t *testing.T) {
	root := newDirectory(t)
	for _, file := range []string{".env", "go.mod", "keys.go.txt", "go", "a.GO"} {
		put(t, root, file, "SECRET\n")
		answer := askLines(naming(root, file, 1), file, 1)
		wantRefused(t, answer, http.StatusForbidden, root)
		wantWhy(t, answer, "it is not a Go file")
	}
}

func TestALinkIsFollowedOnlyToAGoFileOfTheAnalyzedDirectory(t *testing.T) {
	above := newDirectory(t)
	root := filepath.Join(above, "project")
	put(t, above, "secret.go", "SECRET\n")
	put(t, above, "outside/secret.go", "SECRET\n")
	put(t, root, ".env", "SECRET\n")
	put(t, root, "real/real.go", "package a\n")
	link(t, filepath.Join(above, "secret.go"), filepath.Join(root, "absolute.go"))
	link(t, filepath.Join("..", "secret.go"), filepath.Join(root, "relative.go"))
	link(t, filepath.Join(above, "outside"), filepath.Join(root, "directory"))
	link(t, ".env", filepath.Join(root, "env.go"))
	link(t, "loop.go", filepath.Join(root, "loop.go"))
	link(t, filepath.Join("real", "real.go"), filepath.Join(root, "inside.go"))
	link(t, "real", filepath.Join(root, "linked"))

	for file, want := range map[string]refusal{
		"absolute.go":         {http.StatusForbidden, "it is outside the analyzed directory"},
		"relative.go":         {http.StatusForbidden, "it is outside the analyzed directory"},
		"directory/secret.go": {http.StatusForbidden, "it is outside the analyzed directory"},
		"env.go":              {http.StatusForbidden, "it is not a Go file"},
		"loop.go":             {http.StatusNotFound, "cannot be read"},
	} {
		answer := askLines(naming(root, file, 1), file, 1)
		wantRefused(t, answer, want.status, "SECRET")
		if text := answer.Body.String(); strings.Contains(text, above) || !strings.Contains(text, want.why) {
			t.Errorf("%s answers\n%s\nwant it refused, as %s, with no path of the machine", file, text, want.why)
		}
	}
	for _, file := range []string{"inside.go", "linked/real.go"} {
		if got := given(t, askLines(naming(root, file, 1), file, 1)); got.File != file || got.Lines[0].Text != "package a" {
			t.Errorf("%s answers %+v, want the line that it leads to", file, got)
		}
	}
}

// The server goes on while the person works, and what is then in the place of the project was not analyzed.
func TestAfterTheAnalyzedDirectoryIsReplacedNothingIsGiven(t *testing.T) {
	for name, replace := range map[string]struct {
		by  func(t *testing.T, root, other string)
		why string
	}{
		"by a link": {func(t *testing.T, root, other string) { link(t, other, root) }, "it is outside the analyzed directory"},
		"by another directory": {func(t *testing.T, root, other string) {
			if err := os.Rename(other, root); err != nil {
				t.Fatal(err)
			}
		}, "another directory is now in the place of the analyzed one"},
		"by nothing": {func(*testing.T, string, string) {}, "cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			above := newDirectory(t)
			root, other := filepath.Join(above, "project"), filepath.Join(above, "other")
			put(t, root, "a.go", "package a\n")
			put(t, other, "a.go", "SECRET\n")
			server := handler(address, naming(root, "a.go", 1))
			given(t, askOf(server, "file=a.go&line=1"))

			if err := os.Rename(root, filepath.Join(above, "moved")); err != nil {
				t.Fatal(err)
			}
			replace.by(t, root, other)

			answer := askOf(server, "file=a.go&line=1")
			if answer.Code == http.StatusOK || strings.Contains(answer.Body.String(), "SECRET") || strings.Contains(answer.Body.String(), above) {
				t.Errorf("the answer is %d and\n%s\nwant a refusal with no path of the machine", answer.Code, answer.Body)
			}
			wantWhy(t, answer, replace.why)
		})
	}
}

// As the caller gives it on Windows, where Go takes a junction for no link.
func TestTheLinesAreGivenWhereALinkIsLeftInThePathOfTheDirectory(t *testing.T) {
	above := newDirectory(t)
	put(t, above, "real/shop/a.go", "package a\n")
	link(t, filepath.Join(above, "real"), filepath.Join(above, "absolute"))
	link(t, "absolute", filepath.Join(above, "relative"))

	for _, through := range []string{"absolute", "relative"} {
		given(t, askOf(handler(address, naming(filepath.Join(above, through, "shop"), "a.go", 1)), "file=a.go&line=1"))
	}
}

func TestADirectoryAndAFileThatIsNotThereAreRefused(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "directory.go/a.go", "package a\n")

	answer := askLines(naming(root, "directory.go", 1), "directory.go", 1)
	wantRefused(t, answer, http.StatusForbidden, root)
	wantWhy(t, answer, "it is not a file")
	wantRefused(t, askLines(naming(root, "gone.go", 1), "gone.go", 1), http.StatusNotFound, root)
}

// The document has the name between the quotes of Go, as JSON holds no such byte.
func TestTheLinesOfAFileWhoseNameIsNoTextAreGiven(t *testing.T) {
	root := newDirectory(t)
	const name = "x\xff/b.go"
	if err := os.Mkdir(filepath.Join(root, "x\xff"), 0o750); err != nil {
		t.Skipf("this system has no directory with such a name: %q", err)
	}
	put(t, root, name, numberedLines(3))
	quoted := legible.Quoted(name)

	answer := askLines(naming(root, quoted, 2), quoted, 2)

	if answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), "// line 2") {
		t.Errorf("the server answers %d %q, want the lines", answer.Code, answer.Body)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
		t.Fatalf("%q", err)
	}
	wantWhy(t, askLines(naming(root, quoted, 2), quoted, 2), quoted+" cannot be read: ")
	outside := legible.Quoted("../x\xff.go")
	wantRefused(t, askLines(naming(root, outside, 1), outside, 1), http.StatusForbidden, root)
}

// A refusal has the name as the terminal prints it. No other answer of the server that is no document nor a page has a name of the project.
func TestTheNameOfAFileIsAsTheTerminalPrintsItInEachRefusal(t *testing.T) {
	const odd = "a\x1b[31m\nb\u202ec\rd\u200be\U000e0041.go"
	root := newDirectory(t)
	put(t, root, "short.go", "package a\n")
	for place, why := range map[[2]string]string{
		{"directory/" + odd, "gone"}: "cannot be read",
		{odd + ".txt", "file"}:       "it is not a Go file",
		{"../" + odd, "gone"}:        "it is outside the analyzed directory",
		{odd, "directory"}:           "it is not a file",
		{"more" + odd, "file"}:       "has no line 9 now",
	} {
		name := place[0]
		t.Run(place[1]+" "+strconv.Quote(name), func(t *testing.T) {
			switch place[1] {
			case "file":
				nametest.Need(t, name)
				put(t, root, name, "package a\n")
			case "directory":
				nametest.Need(t, name)
				put(t, root, name+"/a.go", "package a\n")
			}

			answer := askLines(naming(root, name, 9), name, 9)

			text := strings.TrimSuffix(answer.Body.String(), "\n")
			if answer.Code < 400 || !strings.HasPrefix(text, legible.Quoted(name)+" ") || !strings.Contains(text, why) || !legible.Is(text) {
				t.Errorf("of %q the server answers %d %q, want its name between quotes and %q", name, answer.Code, text, why)
			}
		})
	}
}

func TestAFileThatIsTooLargeIsRefusedAndItsSizeIsNotRead(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "large.go", "package a\n")
	if err := os.Truncate(filepath.Join(root, "large.go"), mostBytes+1); err != nil {
		t.Fatal(err)
	}

	answer := askLines(naming(root, "large.go", 1), "large.go", 1)
	wantRefused(t, answer, http.StatusForbidden, root)
	wantWhy(t, answer, "it is too large")
}

func TestALongLineIsCutAndSaysSo(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "a.go", strings.Repeat("é", mostOfALine)+"\n"+strings.Repeat("é", mostOfALine+1)+"\r\nend")

	got := given(t, askLines(naming(root, "a.go", 1), "a.go", 1)).Lines

	want := []codeLine{{1, strings.Repeat("é", mostOfALine), false}, {2, strings.Repeat("é", mostOfALine), true}, {3, "end", false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the lines are %+v, want %+v", got, want)
	}
}

// A letter that turns the text around shows a code that is not the one that runs.
func TestALetterThatIsNotSeenIsWritten(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "a.go", "\tif x \u202e{ // <b>\x00\x1b[31m\xff é 世界\u200b\u3164\n")

	got := given(t, askLines(naming(root, "a.go", 1), "a.go", 1)).Lines[0].Text

	if want := "\tif x \\u202e{ // <b>\\x00\\x1b[31m\ufffd é 世界\\u200b\\u3164"; got != want {
		t.Errorf("the line is %q, want %q", got, want)
	}
}

func TestAFileThatChangedSinceTheAnalysisIsToldAsSuch(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "a.go", numberedLines(9))
	analyzed := naming(root, "a.go", 7)
	later := analyzed.Since.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "a.go"), later, later); err != nil {
		t.Fatal(err)
	}

	if got := given(t, askLines(analyzed, "a.go", 7)); !got.Changed || len(got.Lines) != 9 {
		t.Errorf("the answer is %+v, want the lines, of a file that changed", got)
	}

	put(t, root, "a.go", numberedLines(6))
	answer := askLines(analyzed, "a.go", 7)
	wantRefused(t, answer, http.StatusNotFound, root)
	if text := answer.Body.String(); !strings.Contains(text, "has no line 7") {
		t.Errorf("the answer is %q, want it to say that the line is not there", text)
	}
}

func TestTheLinesAreForThePanelAlone(t *testing.T) {
	root := newDirectory(t)
	put(t, root, "a.go", "package secret\n")
	analyzed := naming(root, "a.go", 1)
	for _, test := range []struct {
		method, host string
		status       int
	}{{http.MethodGet, "evil.example", http.StatusMisdirectedRequest}, {http.MethodPost, address, http.StatusMethodNotAllowed}} {
		request := httptest.NewRequest(test.method, "/api/lines?file=a.go&line=1", nil)
		request.Host = test.host
		answer := httptest.NewRecorder()
		handler(address, analyzed).ServeHTTP(answer, request)

		wantRefused(t, answer, test.status, "secret")
	}
	if answer := askLines(analyzed, "a.go", 1); answer.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" || answer.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("the headers are %v, want those that keep other origins out", answer.Header())
	}
}

// naming is an analysis of this directory in which the evidence of an issue names this line, and nothing else.
func naming(root, file string, line int) Analyzed {
	place, _ := json.Marshal(map[string]any{"file": file, "line": line})
	document := fmt.Sprintf(`{"issues":[{"evidence":[]},{"evidence":[{"file":"history.go"},%s]}]}`, place)
	return Analyzed{Document: []byte(document), Root: root, Since: time.Now().Add(time.Minute)}
}

func askLines(analyzed Analyzed, file string, line int) *httptest.ResponseRecorder {
	return askQuery(analyzed, url.Values{"file": {file}, "line": {fmt.Sprint(line)}}.Encode())
}

func askQuery(analyzed Analyzed, query string) *httptest.ResponseRecorder {
	return askOf(handler(address, analyzed), query)
}

func askOf(server http.Handler, query string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/lines", nil)
	request.URL.RawQuery, request.Host = query, address
	answer := httptest.NewRecorder()
	server.ServeHTTP(answer, request)
	return answer
}

func given(t *testing.T, answer *httptest.ResponseRecorder) codeAround {
	t.Helper()
	var got codeAround
	if err := json.Unmarshal(answer.Body.Bytes(), &got); err != nil || answer.Code != http.StatusOK || answer.Header().Get("Content-Type") != "application/json" || len(got.Lines) == 0 {
		t.Fatalf("the answer is %d and\n%q\n(error %v), want lines", answer.Code, answer.Body, err)
	}
	return got
}

// wantRefused wants an answer of a line that tells nothing of the machine.
func wantRefused(t *testing.T, answer *httptest.ResponseRecorder, status int, secret string) {
	t.Helper()
	text := answer.Body.String()
	if answer.Code != status || strings.Count(text, "\n") != 1 || strings.Contains(text, secret) || strings.Contains(text, "// line") {
		t.Errorf("the answer is %d and\n%q\nwant %d and a line with the reason", answer.Code, text, status)
	}
}

// wantWhy wants this reason, as one refusal has the status of another.
func wantWhy(t *testing.T, answer *httptest.ResponseRecorder, why string) {
	t.Helper()
	if text := answer.Body.String(); !strings.Contains(text, why) {
		t.Errorf("the answer is\n%q\nwant the reason that %q", text, why)
	}
}

// newDirectory gives a directory by its path with no link in it, as the analysis gives the analyzed one. The temporary
// directory of macOS is below a link, and that of Windows may have a short name.
func newDirectory(t *testing.T) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func numberedLines(count int) string {
	var text strings.Builder
	for i := range count {
		_, _ = fmt.Fprintf(&text, "\t// line %d\n", i+1)
	}
	return text.String()
}

func put(t *testing.T, root, file, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("%q", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("%q", err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("this system makes no link: %v", err)
	}
}
