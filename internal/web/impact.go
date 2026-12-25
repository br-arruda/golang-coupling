package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// impacts gives the impact of a change of a package. It is as Analyzed has it: nothing is concluded here.
type impacts func(name string, maxDepth int, strongestFirst bool) ([]byte, error)

// NotNamed is the error of a name that is not of exactly one package.
type NotNamed struct {
	// Document has why, and the packages that the name may be of, as the page reads them.
	Document []byte
}

func (NotNamed) Error() string { return "the name is not of one package" }

// impactAsked is what a request asks for: the package by any name that --impact takes, and the limit of the search as
// --max-depth has it, 0 for none. Who depends on it directly is by name, or the strongest first.
type impactAsked struct {
	name           string
	maxDepth       int
	strongestFirst bool
}

func (i impacts) answer(w http.ResponseWriter, query string) {
	asked, refused := impactIn(query)
	if refused != nil {
		refuse(w, refused.status, refused.why)
		return
	}
	document, err := i(asked.name, asked.maxDepth, asked.strongestFirst)
	if notNamed, ok := errors.AsType[NotNamed](err); ok {
		w.Header().Set("Content-Type", asJSON)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(notNamed.Document) // a browser that left is told to nobody
		return
	}
	if err != nil {
		refuse(w, http.StatusInternalServerError, "What a change of the package may reach could not be written: "+err.Error())
		return
	}
	give(w, file{asJSON, document})
}

// impactIn takes each name once.
func impactIn(query string) (impactAsked, *refusal) {
	var asked impactAsked
	wrong := func(format string, a ...any) (impactAsked, *refusal) {
		return impactAsked{}, &refusal{http.StatusBadRequest, fmt.Sprintf(format, a...)}
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return wrong("The address cannot be read.")
	}
	for name, given := range values {
		if len(given) != 1 || given[0] == "" {
			return wrong("The address has to say one value of %q.", name)
		}
		switch name {
		case "package":
			asked.name = given[0]
		case "max-depth":
			if asked.maxDepth, err = strconv.Atoi(given[0]); err != nil || asked.maxDepth < 1 {
				return wrong("The limit %q is no number of steps: it is a whole number, from 1.", given[0])
			}
		case "order":
			if asked.strongestFirst = given[0] == "strongest"; !asked.strongestFirst {
				return wrong("The order %q is not known: the list is by name, or with the order strongest.", given[0])
			}
		default:
			return wrong("The address has %q, and what a change reaches is asked with package, max-depth and order.", name)
		}
	}
	if asked.name == "" {
		return wrong("The address has to say the package that changes.")
	}
	return asked, nil
}
