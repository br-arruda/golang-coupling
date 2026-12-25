// Package web serves the web panel: its pages, which are in the binary, the document that they show, the report, the
// couplings of a part of the project, what a change of a package may reach and the lines of code that the evidence names.
package web

import (
	"embed"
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
	code    code
	graphs  graphs
	impacts impacts
}

func handler(address string, analyzed Analyzed) http.Handler {
	files := pagesByPath()
	files["/api/panel"] = file{asJSON, analyzed.Document}
	files["/api/report"] = file{asJSON, analyzed.Report}
	return panel{address, files, codeOf(analyzed), graphsOf(analyzed.Document), analyzed.Impact}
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
	switch {
	case r.Host != p.address && r.Host+":80" != p.address:
		refuse(w, http.StatusMisdirectedRequest, fmt.Sprintf("The panel answers only at http://%s/", p.address))
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		w.Header().Set("Allow", "GET, HEAD")
		refuse(w, http.StatusMethodNotAllowed, "The panel can only be read.")
	case r.URL.Path == "/api/lines":
		p.code.answer(w, r.URL.RawQuery)
	case r.URL.Path == "/api/graph":
		p.graphs.answer(w, r.URL.RawQuery)
	case r.URL.Path == "/api/impact":
		p.impacts.answer(w, r.URL.RawQuery)
	case !isThere:
		refuse(w, http.StatusNotFound, fmt.Sprintf("The panel has no such page. It starts at http://%s/", p.address))
	default:
		give(w, found)
	}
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
