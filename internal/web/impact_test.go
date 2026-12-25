package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// askImpact asks a panel whose impacts tell what they were asked for, and which knows no package named "none".
func askImpact(method, host, query string) *httptest.ResponseRecorder {
	server := handler(address, Analyzed{Impact: func(name string, maxDepth int) ([]byte, error) {
		if name == "none" {
			return nil, errors.New("no package of the project has the name \"none\"\n\nAvailable packages:\n  1. ./shop")
		}
		return fmt.Appendf(nil, "%q up to %d", name, maxDepth), nil
	}})
	request := httptest.NewRequest(method, "/api/impact?"+query, nil)
	request.Host = host
	answer := httptest.NewRecorder()
	server.ServeHTTP(answer, request)
	return answer
}

func TestTheImpactOfAPackageIsAskedByItsNameWithTheLimitOfTheSearch(t *testing.T) {
	for query, want := range map[string]string{
		"package=internal/store":        `"internal/store" up to 0`,
		"package=.&max-depth=2":         `"." up to 2`,
		"max-depth=1&package=a%20b%2Fc": `"a b/c" up to 1`,
	} {
		answer := askImpact(http.MethodGet, address, query)

		if answer.Code != http.StatusOK || answer.Header().Get("Content-Type") != "application/json" || answer.Body.String() != want {
			t.Errorf("%s answers %d, %q and\n%s\nwant 200, JSON and\n%s", query, answer.Code, answer.Header().Get("Content-Type"), answer.Body, want)
		}
	}
}

func TestARequestForNoImpactIsRefusedInWords(t *testing.T) {
	for query, want := range map[string]struct {
		status int
		text   string
	}{
		"":                                {http.StatusBadRequest, "The address has to say the package that changes."},
		"max-depth=1":                     {http.StatusBadRequest, "The address has to say the package that changes."},
		"package=":                        {http.StatusBadRequest, `The address has to say one value of "package".`},
		"package=a&package=b":             {http.StatusBadRequest, `The address has to say one value of "package".`},
		"package=a&max-depth=1&max-depth": {http.StatusBadRequest, `The address has to say one value of "max-depth".`},
		"package=a&max-depth=0":           {http.StatusBadRequest, `The limit "0" is no number of steps: it is a whole number, from 1.`},
		"package=a&max-depth=-1":          {http.StatusBadRequest, `The limit "-1" is no number of steps: it is a whole number, from 1.`},
		"package=a&max-depth=two":         {http.StatusBadRequest, `The limit "two" is no number of steps: it is a whole number, from 1.`},
		"package=a&order=farthest":        {http.StatusBadRequest, `The address has "order", and what a change reaches is asked with package and max-depth.`},
		"package=a&scope=b":               {http.StatusBadRequest, `The address has "scope", and what a change reaches is asked with package and max-depth.`},
		"package=%zz":                     {http.StatusBadRequest, "The address cannot be read."},
		"package=none":                    {http.StatusNotFound, "no package of the project has the name \"none\"\n\nAvailable packages:\n  1. ./shop"},
	} {
		answer := askImpact(http.MethodGet, address, query)

		if text := strings.TrimSpace(answer.Body.String()); answer.Code != want.status || text != want.text {
			t.Errorf("%q answers %d and\n%s\nwant %d and\n%s", query, answer.Code, text, want.status, want.text)
		}
	}
}

func TestTheImpactIsGivenOnlyToThePagesOfThePanel(t *testing.T) {
	const query = "package=internal/store"
	if answer := askImpact(http.MethodGet, "evil.example", query); answer.Code != http.StatusMisdirectedRequest || strings.Contains(answer.Body.String(), "store") {
		t.Errorf("another host is answered %d and\n%s\nwant 421", answer.Code, answer.Body)
	}
	if answer := askImpact(http.MethodPost, address, query); answer.Code != http.StatusMethodNotAllowed || answer.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("a POST is answered %d, allowing %q, want 405 and GET, HEAD", answer.Code, answer.Header().Get("Allow"))
	}
}
