// Package crushprovidersubq registers SubQ (docs.subq.ai) as a model provider.
package crushprovidersubq

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// Extension is the factory PiG calls. It registers the provider "subq" with SubQ's chat models, so they show in the
// model overlay once a key is set (see docs/subq.md).
func Extension() *sdk.Extension {
	e := sdk.New("crush-provider-subq")

	e.RegisterProvider(providerName, provider())

	return e
}
