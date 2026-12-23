package page

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

func TestRouteState_SaysThePlaceAndTheTrouble(t *testing.T) {
	t.Parallel()

	down := api.Endpoint{Uptime: new(50.0)}

	for want, route := range map[string]routing.Route{
		"":                     {},
		"preferred 2":          {Place: 2},
		"failing":              {Endpoint: down},
		"preferred 1, failing": {Endpoint: down, Place: 1},
		"blocked":              {Endpoint: down, Out: routing.OutBlocked},
	} {
		if got, _ := routeState(&route); got != want {
			t.Errorf("state = %q, want %q", got, want)
		}
	}
}

func TestColumnNames_StandOverTheFigures(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	view.Last = &api.Generation{Provider: "Alpha", Model: "a/m"}

	contains(t, screen(p), "in/out per 1M  context  uptime", "$0.3/$1     128k     99%", "answered last")

	p.Model = ""

	contains(t, screen(p), "country")
}
