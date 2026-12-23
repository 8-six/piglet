package frontend

import (
	"strings"

	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
)

// openRouterModel is the OpenRouter id of the model at a row of the model overlay, "" for any other row.
func openRouterModel(entries []modelpicker.Entry, at int) string {
	if !isModel(entries, at) {
		return ""
	}

	id, found := strings.CutPrefix(entries[at].Value, "openrouter/")
	if !found {
		return ""
	}

	return id
}

// providerKeys are the keys of the model overlay that open what a provider offers.
func (s *session) providerKeys(key keys.Key, entries []modelpicker.Entry) bool {
	return s.providersKey(key) || s.routingKey(key, entries)
}

// routingKey opens the providers of the highlighted OpenRouter model on ctrl+o in the model overlay.
func (s *session) routingKey(key keys.Key, entries []modelpicker.Entry) bool {
	if s.choose.kind != modelpicker.PickModel || !key.Char("o") || key.Shift || key.Alt {
		return false
	}

	if id := openRouterModel(entries, s.choose.selected); id != "" {
		s.sendProvider("/openrouter model " + id)
	}

	return true
}
