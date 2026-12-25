package web

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	address        = "127.0.0.1:3000"
	document       = `{"project":"<shop>"}`
	reportDocument = `{"title":"Report of <shop>"}`
)

func TestTheServerGivesThePagesAndTheDocument(t *testing.T) {
	for path, want := range map[string]struct{ kind, text string }{
		"/":            {"text/html; charset=utf-8", "<!DOCTYPE html>"},
		"/favicon.svg": {"image/svg+xml", "<svg "},
		"/api/panel":   {"application/json", document},
		"/api/report":  {"application/json", reportDocument},
	} {
		answer := ask(http.MethodGet, address, path)

		text := answer.Body.String()
		if answer.Code != http.StatusOK || answer.Header().Get("Content-Type") != want.kind || !strings.HasPrefix(text, want.text) {
			t.Errorf("%s answers %d, %q and\n%s\nwant 200, %q and %q", path, answer.Code, answer.Header().Get("Content-Type"), text, want.kind, want.text)
		}
	}
}

func TestWhatIsNoFileOfThePanelIsNotFound(t *testing.T) {
	for _, path := range []string{"/js", "/js/", "/index.html", "/server.go", "/../server.go", "/api/", "/api/graph/", "/pages/index.html"} {
		if answer := ask(http.MethodGet, address, path); answer.Code != http.StatusNotFound {
			t.Errorf("%s answers %d, want 404", path, answer.Code)
		}
	}
}

// A page of another site may have its name lead to this machine, and then ask as if it were of the panel: the name stays in
// the Host of what it asks.
func TestARequestMadeToAnotherAddressIsRefused(t *testing.T) {
	for _, host := range []string{"evil.example:3000", "localhost:3000", "127.0.0.1", "127.0.0.1:3001", "127.0.0.1:3000.evil.example", "[::1]:3000", ""} {
		for _, path := range []string{"/", "/api/panel", "/api/report"} {
			answer := ask(http.MethodGet, host, path)

			text := answer.Body.String()
			if answer.Code != http.StatusMisdirectedRequest || strings.Contains(text, "shop") || !strings.Contains(text, "http://127.0.0.1:3000/") {
				t.Errorf("%s of the host %q answers %d and\n%s\nwant 421 and the address of the panel", path, host, answer.Code, text)
			}
		}
	}
}

func TestTheAddressOfThePortOfTheWebNeedsNoPort(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = "127.0.0.1"
	answer := httptest.NewRecorder()

	handler("127.0.0.1:80", Analyzed{}).ServeHTTP(answer, request)

	if answer.Code != http.StatusOK {
		t.Errorf("a request to 127.0.0.1 at the port 80 answers %d, want 200", answer.Code)
	}
}

func TestARequestCanOnlyRead(t *testing.T) {
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "CONNECT"} {
		answer := ask(method, address, "/api/panel")

		if answer.Code != http.StatusMethodNotAllowed || answer.Header().Get("Allow") != "GET, HEAD" || strings.Contains(answer.Body.String(), "shop") {
			t.Errorf("%s answers %d, allowing %q, and\n%s\nwant 405 and GET, HEAD", method, answer.Code, answer.Header().Get("Allow"), answer.Body)
		}
	}
}

func TestEveryAnswerKeepsOtherOriginsOut(t *testing.T) {
	for name, answer := range map[string]*httptest.ResponseRecorder{
		"a page":          ask(http.MethodGet, address, "/"),
		"the document":    ask(http.MethodGet, address, "/api/panel"),
		"no page":         ask(http.MethodGet, address, "/none"),
		"another host":    ask(http.MethodGet, "evil.example", "/"),
		"a change":        ask(http.MethodPost, address, "/"),
		"another origin?": ask(http.MethodOptions, address, "/api/panel"),
	} {
		for header, want := range map[string]string{
			"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
				"base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
			"Cross-Origin-Resource-Policy": "same-origin",
			"Cross-Origin-Opener-Policy":   "same-origin",
			"X-Content-Type-Options":       "nosniff",
			"Referrer-Policy":              "no-referrer",
			"Cache-Control":                "no-store",
		} {
			if got := answer.Header().Get(header); got != want {
				t.Errorf("%s has %s %q, want %q", name, header, got, want)
			}
		}
		for header := range answer.Header() {
			if strings.HasPrefix(header, "Access-Control-") {
				t.Errorf("%s has %s, which lets another origin read it", name, header)
			}
		}
	}
}

func TestThePanelIsServedAtTheAddressOfTheListenerUntilItCloses(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- Serve(listener, Analyzed{Document: []byte(document)}) }()

	answer, err := http.Get("http://" + listener.Addr().String() + "/api/panel")
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(answer.Body)
	_ = answer.Body.Close()
	if err != nil || answer.StatusCode != http.StatusOK || string(text) != document {
		t.Errorf("the panel answers %d and %q (error %v), want 200 and the document", answer.StatusCode, text, err)
	}

	if head, err := http.Head("http://" + listener.Addr().String() + "/api/panel"); err != nil || head.StatusCode != http.StatusOK || head.ContentLength != int64(len(document)) {
		t.Errorf("a HEAD answers %+v (error %v), want 200 and the length of the document", head, err)
	}

	_ = listener.Close()
	if err := <-ended; err == nil {
		t.Error("the end of the listener is no error, and the command would end as if it had been asked to")
	}
}

func ask(method, host, path string) *httptest.ResponseRecorder {
	return askTo(handler(address, Analyzed{Document: []byte(document), Report: []byte(reportDocument)}), method, host, path)
}

// askAt reads this path at the address of the panel.
func askAt(server http.Handler, path string) *httptest.ResponseRecorder {
	return askTo(server, http.MethodGet, address, path)
}

func askTo(server http.Handler, method, host, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/", nil)
	request.URL.Path, request.Host = path, host
	answer := httptest.NewRecorder()
	server.ServeHTTP(answer, request)
	return answer
}
