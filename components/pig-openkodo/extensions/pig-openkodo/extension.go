// Package pigopenkodo is the OpenKodo model provider. The key comes from PiG's login or OPENKODO_API_KEY.
package pigopenkodo

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openkodo/internal/catalog"
)

// Extension is the factory PiG calls. It does no I/O: the catalog is read when PiG refreshes the providers' models.
func Extension() *sdk.Extension {
	e := sdk.New("pig-openkodo")
	e.RegisterProvider(ProviderID, providerConfig(catalog.Client{Root: root()}))

	return e
}
