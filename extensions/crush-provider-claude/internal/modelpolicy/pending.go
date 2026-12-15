package modelpolicy

import (
	_ "embed" // pendingJSON
	"encoding/json"
)

// pendingJSON holds models Claude Code ships before pi-ai's catalog does, in pi-ai's entry shape. Drop an entry once a
// regenerated catalog carries its id; TestPendingEntriesLeaveWithTheCatalog fails until that happens.
//
// claude-mythos-5-2 and claude-mythos-5-1: Claude Code 2.1.328's catalog, the Fable entries of the same version under
// the Mythos id (5.1 defaults to 64K output). Both answered a live probe; claude-mythos-5 was refused, so it is not
// listed.
//
//go:embed pending.json
var pendingJSON []byte

func pendingEntries() []map[string]any {
	var entries []map[string]any

	err := json.Unmarshal(pendingJSON, &entries)
	if err != nil {
		panic("models: pending catalog is invalid: " + err.Error())
	}

	return entries
}
