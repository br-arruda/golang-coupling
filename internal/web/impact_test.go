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
	server := handler(address, Analyzed{Impact: func(name string, maxDepth int, strongestFirst bool) ([]byte, error) {
		if name == "none" {
			return nil, NotNamed{[]byte(`{"why":"No package."}`)}
		}
		if name == "broken" {
			return nil, errors.New("no more")
		}
		return fmt.Appendf(nil, "%q up to %d, strongest first: %t", name, maxDepth, strongestFirst), nil
	}})
	request := httptest.NewRequest(method, "/api/impact?"+query, nil)
	request.Host = host
	answer := httptest.NewRecorder()
	server.ServeHTTP(answer, request)
	return answer
}

func TestTheImpactOfAPackageIsAskedByItsNameWithTheLimitOfTheSearch(t *testing.T) {
	for query, want := range map[string]string{
		"package=internal/store":                `"internal/store" up to 0, strongest first: false`,
		"package=.&max-depth=2":                 `"." up to 2, strongest first: false`,
		"max-depth=1&package=a%20b%2Fc":         `"a b/c" up to 1, strongest first: false`,
		"package=a&max-depth=3&order=strongest": `"a" up to 3, strongest first: true`,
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
		"package=a&order=farthest":        {http.StatusBadRequest, `The order "farthest" is not known: the list is by name, or with the order strongest.`},
		"package=a&scope=b":               {http.StatusBadRequest, `The address has "scope", and what a change reaches is asked with package, max-depth and order.`},
		"package=%zz":                     {http.StatusBadRequest, "The address cannot be read."},
		"package=none":                    {http.StatusNotFound, `{"why":"No package."}`},
		"package=broken":                  {http.StatusInternalServerError, "What a change of the package may reach could not be written: no more"},
	} {
		answer := askImpact(http.MethodGet, address, query)

		if text := strings.TrimSpace(answer.Body.String()); answer.Code != want.status || text != want.text {
			t.Errorf("%q answers %d and\n%s\nwant %d and\n%s", query, answer.Code, text, want.status, want.text)
		}
		if kind := answer.Header().Get("Content-Type"); (kind == "application/json") != (query == "package=none") {
			t.Errorf("%q is answered as %q, and only the name that is of no package has a document", query, kind)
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

func TestAnAddressOfAnImpactWithManyMistakesHasOneAnswerWhateverTheirOrder(t *testing.T) {
	ask := func(query string) *httptest.ResponseRecorder { return askImpact(http.MethodGet, address, query) }
	for _, test := range []struct {
		parts []string
		want  string
	}{
		{[]string{"x=1", "order=zz", "max-depth=0", "package="}, `The address has "x"`},
		{[]string{"order=", "max-depth=0", "package="}, `one value of "package"`},
		{[]string{"order=", "max-depth=0", "package=none"}, `one value of "order"`},
		{[]string{"order=zz", "max-depth=0", "package=none"}, `The limit "0"`},
		{[]string{"order=zz", "max-depth=1"}, `The order "zz"`},
	} {
		wantOneAnswer(t, ask, test.parts, test.want)
	}
}

func TestARefusalOfAnImpactRepeatsOnlyTheStartOfWhatIsLong(t *testing.T) {
	long := strings.Repeat("a", 100_000)
	for _, query := range []string{"package=a&max-depth=" + long, "package=a&order=" + long, "package=a&" + long + "=1"} {
		if answer := askImpact(http.MethodGet, address, query); answer.Body.Len() > 500 || !strings.Contains(answer.Body.String(), `aaa"… (the first 200 of its 100000 characters)`) {
			t.Errorf("%.24s… is answered with %d bytes: %.300s", query, answer.Body.Len(), answer.Body)
		}
	}
}
