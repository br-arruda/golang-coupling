package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// impacts gives the impact of a change of a package. It is as Analyzed has it: nothing is concluded here.
type impacts func(name string, maxDepth int, strongestFirst bool) ([]byte, error)

// NotNamed is the error of a name that is not of exactly one package.
type NotNamed struct {
	// Document has why, and the packages that the name may be of, as the page reads them.
	Document []byte
}

func (NotNamed) Error() string { return "the name is not of one package" }

// impactAsked is what a request asks for: the package by its address in the pages or by any name that
// --impact takes, and the limit of the search as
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

// impactIn refuses the first mistake of an address in the order that valuesIn has.
func impactIn(query string) (impactAsked, *refusal) {
	wrong := func(why string) (impactAsked, *refusal) { return impactAsked{}, &refusal{http.StatusBadRequest, why} }
	values, refused := valuesIn(query, []string{"package", "max-depth", "order"}, "and what a change reaches is asked with package, max-depth and order.")
	if refused != nil {
		return impactAsked{}, refused
	}
	asked := impactAsked{name: values["package"]}
	if limit, isAsked := values["max-depth"]; isAsked {
		var err error
		if asked.maxDepth, err = strconv.Atoi(limit); err != nil || asked.maxDepth < 1 {
			return wrong("The limit " + legible.Repeated(limit) + " is no number of steps: it is a whole number, from 1.")
		}
	}
	if order, isAsked := values["order"]; isAsked {
		if asked.strongestFirst = order == "strongest"; !asked.strongestFirst {
			return wrong("The order " + legible.Repeated(order) + " is not known: the list is by name, or with the order strongest.")
		}
	}
	if asked.name == "" {
		return wrong("The address has to say the package that changes.")
	}
	return asked, nil
}
