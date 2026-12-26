// Package web serves the web panel: its pages, which are in the binary, the document that they show, the report, the
// couplings of a part of the project, what a change of a package may reach and the lines of code that the evidence names.
package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

//go:embed pages
var pages embed.FS

// Serve answers with the pages and with this analysis at the address of the listener. It returns only when it fails.
func Serve(listener net.Listener, analyzed Analyzed) error {
	server := http.Server{Handler: handler(listener.Addr().String(), analyzed), ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(listener)
}

// file is what a path of the panel answers with.
type file struct {
	kind string
	text []byte
}

// panel is a server of the machine of a person, on which any page that the person opens may call: what it gives is for its
// own pages alone.
type panel struct {
	address string
	files   map[string]file
	now     answers
	// past is nil where there is none to ask for.
	past *revisions
}

func handler(address string, analyzed Analyzed) http.Handler {
	made := panel{address: address, files: pagesByPath(), now: answersOf(analyzed)}
	if analyzed.Past != nil {
		made.past = revisionsOf(analyzed.Past, analyzed.Took)
	}
	return made
}

// answers are what is given of an analysis: of the project now, or as it was at a commit.
type answers struct {
	files   map[string]file
	code    code
	graphs  func() graphs
	impacts impacts
}

func answersOf(analyzed Analyzed) answers {
	made := answersOfPast(analyzed)
	read := graphsOf(analyzed.Document)
	made.graphs = func() graphs { return read }
	return made
}

// answersOfPast reads the document again for each request of the couplings, as many revisions are kept and it takes a moment.
func answersOfPast(analyzed Analyzed) answers {
	return answers{
		files:   map[string]file{"/api/panel": {asJSON, analyzed.Document}, "/api/report": {asJSON, analyzed.Report}},
		code:    codeOf(analyzed),
		graphs:  func() graphs { return graphsOf(analyzed.Document) },
		impacts: analyzed.Impact,
	}
}

const (
	pathOfLines  = "/api/lines"
	pathOfGraph  = "/api/graph"
	pathOfImpact = "/api/impact"
)

// answer gives what is asked at a path, or says that it has nothing there.
func (a answers) answer(w http.ResponseWriter, path, query string) (isThere bool) {
	found, isThere := a.files[path]
	switch {
	case path == pathOfLines:
		a.code.answer(w, query)
	case path == pathOfGraph:
		a.graphs().answer(w, query)
	case path == pathOfImpact:
		a.impacts.answer(w, query)
	case isThere:
		give(w, found)
	default:
		return false
	}
	return true
}

// kinds are those of the pages, told here because what the system says of an extension changes from one machine to another.
var kinds = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".mjs":  "text/javascript; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".svg":  "image/svg+xml",
	".txt":  "text/plain; charset=utf-8",
}

func pagesByPath() map[string]file {
	files := map[string]file{}
	_ = fs.WalkDir(pages, "pages", func(name string, entry fs.DirEntry, _ error) error { // what is in the binary is always read
		if !entry.IsDir() {
			text, _ := pages.ReadFile(name)
			files[strings.TrimPrefix(name, "pages")] = file{kinds[path.Ext(name)], text}
		}
		return nil
	})
	files["/"] = files["/index.html"]
	delete(files, "/index.html")
	return files
}

// headers go with every answer. The policy lets the pages load only what this server gives, and run no script and no style
// that is written in a page.
var headers = map[string]string{
	"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
	"Cross-Origin-Resource-Policy": "same-origin",
	"Cross-Origin-Opener-Policy":   "same-origin",
	"X-Content-Type-Options":       "nosniff",
	"Referrer-Policy":              "no-referrer",
	// The next analysis, perhaps of another project and by another version, answers at the same address.
	"Cache-Control": "no-store",
}

// ServeHTTP answers only what is asked of the address of the panel: a site whose name leads to this machine has its own name
// there.
func (p panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	for name, value := range headers {
		w.Header().Set(name, value)
	}
	found, isThere := p.files[r.URL.Path]
	commit, path, isPast := commitIn(r.URL.Path)
	switch {
	case r.Host != p.address && r.Host+":80" != p.address:
		refuse(w, http.StatusMisdirectedRequest, fmt.Sprintf("The panel answers only at http://%s/", p.address))
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		w.Header().Set("Allow", "GET, HEAD")
		refuse(w, http.StatusMethodNotAllowed, "The panel can only be read.")
	case isThere:
		give(w, found)
	case p.past != nil && (isPast || r.URL.Path == pathOfHistory):
		p.answerOfPast(w, r, commit, path)
	case p.now.answer(w, r.URL.Path, r.URL.RawQuery):
	default:
		p.refusePath(w)
	}
}

func (p panel) refusePath(w http.ResponseWriter) {
	refuse(w, http.StatusNotFound, fmt.Sprintf("The panel has no such page. It starts at http://%s/", p.address))
}

const (
	pathOfHistory = "/api/history"
	// pathOfCommit is before the path of what is asked of the project at a commit, whose name is between the two.
	pathOfCommit = "/at/"
)

// commitIn takes apart a path that asks for the project at a commit, as /at/3b82b52a52b8/api/panel.
func commitIn(path string) (commit, rest string, isOne bool) {
	after, isOne := strings.CutPrefix(path, pathOfCommit)
	commit, rest, _ = strings.Cut(after, "/")
	return commit, "/" + rest, isOne
}

// answerOfPast has the past analyzed, where it is not yet. No page of another site may make this machine work: it could not read the
// answer, and a browser says by itself which site asked. "none" is the person who typed the address.
func (p panel) answerOfPast(w http.ResponseWriter, r *http.Request, commit, path string) {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		refuse(w, http.StatusForbidden, "Only the pages of the panel may ask for the past of the project.")
		return
	}
	switch {
	case r.URL.Path == pathOfHistory:
		told, err := p.past.history()
		if err != nil {
			refuse(w, http.StatusInternalServerError, "The history could not be written: "+err.Error())
			return
		}
		giveAsJSON(w, told)
	case path == "/api/commit":
		told, refused := p.past.about(r.Context(), commit)
		if refused != nil {
			refuse(w, refused.status, refused.why)
			return
		}
		giveAsJSON(w, told)
	case !p.now.has(path):
		p.refusePath(w)
	default:
		found, refused := p.past.at(r.Context(), commit, path == pathOfImpact)
		if refused != nil {
			refuse(w, refused.status, refused.why)
			return
		}
		found.answer(w, path, r.URL.RawQuery)
	}
}

// has says whether something is given at a path, so that nothing is analyzed for a path that has no answer.
func (a answers) has(path string) bool {
	_, isFile := a.files[path]
	return isFile || path == pathOfLines || path == pathOfGraph || path == pathOfImpact
}

func giveAsJSON(w http.ResponseWriter, told any) {
	text, err := json.Marshal(told)
	if err != nil {
		refuse(w, http.StatusInternalServerError, "The answer could not be written: "+err.Error())
		return
	}
	give(w, file{asJSON, text})
}

const asJSON = "application/json"

func give(w http.ResponseWriter, found file) {
	w.Header().Set("Content-Type", found.kind)
	w.Header().Set("Content-Length", strconv.Itoa(len(found.text)))
	_, _ = w.Write(found.text) // a browser that left is told to nobody
}

func refuse(w http.ResponseWriter, status int, why string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintln(w, why)
}
