package web

import (
	"net/http"
	"net/url"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// valuesIn reads the query of an address that may have each of these names once, with a value.
//
// Of many mistakes only the first is told, and the parts of a query come in no order, so this is the order in every route:
//  1. The query cannot be read.
//  2. A name is none of these: the first one by the alphabet, with the names that there are.
//  3. A name has no value, or more than one: the first in the order of these names.
//  4. What the route finds wrong in each value, in the same order, and then in all of them together.
func valuesIn(query string, names []string, others string) (map[string]string, *refusal) {
	wrong := func(why string) (map[string]string, *refusal) { return nil, &refusal{http.StatusBadRequest, why} }
	parts, err := url.ParseQuery(query)
	if err != nil {
		return wrong("The address cannot be read.")
	}
	var unknown []string
	for name := range parts {
		if !slices.Contains(names, name) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		return wrong("The address has " + legible.Repeated(slices.Min(unknown)) + ", " + others)
	}
	values := map[string]string{}
	for _, name := range names {
		given, isThere := parts[name]
		if !isThere {
			continue
		}
		if len(given) != 1 || given[0] == "" {
			return wrong("The address has to say one value of " + legible.Repeated(name) + ".")
		}
		values[name] = given[0]
	}
	return values, nil
}
