package page

import (
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// shown are the routes that match every word of the filter.
func (p *Page) shown() []routing.Route {
	routes := p.routes()
	words := strings.Fields(strings.ToLower(p.filter))

	if len(words) == 0 {
		return routes
	}

	view := p.View()

	var out []routing.Route

	for _, r := range routes {
		country := strings.ToLower(view.Country(r.Slug()))
		matches := true

		for _, word := range words {
			matches = matches && matchesWord(&r, country, word)
		}

		if matches {
			out = append(out, r)
		}
	}

	return out
}

// matchesWord reports whether a lower-case word of the filter is true of the route: a feature, a price such as "<0.5",
// a country, a quantization, or a part of the name.
func matchesWord(r *routing.Route, country, word string) bool {
	switch word {
	case "zdr":
		return r.ZDR
	case "tools":
		return r.Tools()
	case "cache":
		_, priced := api.PerMillion(r.Price.CacheRead)

		return priced || r.ImplicitCache
	default:
	}

	if limit, found := strings.CutPrefix(word, "<"); found {
		return cheaper(r, strings.TrimPrefix(limit, "$"))
	}

	return word == country || strings.Contains(r.Quantization, word) ||
		strings.Contains(strings.ToLower(r.Provider+" "+r.Tag), word)
}

// cheaper reports whether the input price is under limit, in USD per million tokens. A limit still being typed hides
// nothing.
func cheaper(r *routing.Route, limit string) bool {
	most, err := strconv.ParseFloat(limit, 64)
	price, known := api.PerMillion(r.Price.Prompt)

	return err != nil || known && price < most
}
