// Package sessionlog reads session entries from the SDK's local copy of the session. SessionManager().GetBranch asks
// the host, which encodes the whole branch on every call; on a long session that is most of a turn's CPU.
package sessionlog

import (
	"encoding/json"
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Raws returns the raw entries with the given IDs, in session order. The newest entries are found first, so asking for
// recent ones is cheap.
func Raws(ctx sdk.Context, ids []string) ([]json.RawMessage, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	entries, err := ctx.GetEntries()
	if err != nil {
		return nil, err
	}

	return pick(entries, ids), nil
}

func pick(entries []json.RawMessage, ids []string) []json.RawMessage {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}

	var out []json.RawMessage

	for i := len(entries) - 1; i >= 0 && len(want) > 0; i-- {
		var head struct {
			ID string `json:"id"`
		}

		if json.Unmarshal(entries[i], &head) == nil && want[head.ID] {
			delete(want, head.ID)

			out = append(out, entries[i])
		}
	}

	slices.Reverse(out)

	return out
}

// IDsAfter returns the IDs of the branch entries after the one called last, and whether last is on the branch. Without
// it, every ID is returned.
func IDsAfter(branch []sdk.BranchEntry, last string) (ids []string, found bool) {
	from := 0

	for i := len(branch) - 1; i >= 0 && last != ""; i-- {
		if branch[i].ID == last {
			from, found = i+1, true

			break
		}
	}

	ids = make([]string, 0, len(branch)-from)
	for _, e := range branch[from:] {
		ids = append(ids, e.ID)
	}

	return ids, found
}
