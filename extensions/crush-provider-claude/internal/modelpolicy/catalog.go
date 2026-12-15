// The Anthropic catalog of @earendil-works/pi-ai 1.7.0 as a snapshot (catalog.json); the generator of the reference is
// not part of this module.

package modelpolicy

import (
	_ "embed" // catalogJSON
	"encoding/json"
	"sync"
)

// CatalogSource names the pi-ai release the embedded catalog was generated from.
const CatalogSource = "@earendil-works/pi-ai@1.7.0"

//go:embed catalog.json
var catalogJSON []byte

var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	catalogOnce sync.Once
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	catalogEntries []map[string]any
)

// Catalog returns pi-ai's Anthropic catalog entries with every field pi-ai carries. The result is shared and must not
// be modified.
func Catalog() []map[string]any {
	catalogOnce.Do(func() {
		err := json.Unmarshal(catalogJSON, &catalogEntries)
		if err != nil {
			panic("models: embedded catalog is invalid: " + err.Error())
		}

		catalogEntries = append(catalogEntries, pendingEntries()...)
	})

	return catalogEntries
}
