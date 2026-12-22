// Package pigopenkodo is the pig-openkodo extension: the OpenKodo model provider. PiG streams its models itself, each
// in its vendor's protocol, and the model list comes from OpenKodo's catalog.
//
// The key is the one /login stores for the provider, or OPENKODO_API_KEY.
package pigopenkodo

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-openkodo/internal/catalog"
)

// Extension is the factory PiG calls. It does no I/O: the catalog is read when PiG refreshes the providers' models.
func Extension() *sdk.Extension {
	e := sdk.New("pig-openkodo")
	e.RegisterProvider(ProviderID, providerConfig(catalog.Client{Root: root()}))

	return e
}
