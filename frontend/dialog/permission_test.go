package dialog

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestNumbered_OnlyShortPlainLists(t *testing.T) {
	items := []fe.SelectorItem{{ID: "a"}, {ID: "b"}}

	for name, tt := range map[string]struct {
		sel  fe.Selector
		want bool
	}{
		"two":        {fe.Selector{Items: items}, true},
		"one":        {fe.Selector{Items: items[:1]}, false},
		"searchable": {fe.Selector{Items: items, Searchable: true}, false},
		"confirm":    {fe.Selector{Items: items, Confirm: "?"}, false},
		"long":       {fe.Selector{Items: make([]fe.SelectorItem, maxNumbered+1)}, false},
	} {
		if Numbered(tt.sel) != tt.want {
			t.Errorf("%s: %v", name, !tt.want)
		}
	}
}

func TestPermissionKind_NamesTheTool(t *testing.T) {
	for tool, want := range map[string]string{
		toolBash: "Bash command", "edit": "Edit file", "write": "Write file", "read": "Read file", "web": "Web call",
	} {
		if got := permissionKind(tool); got != want {
			t.Errorf("%s = %q", tool, got)
		}
	}

	if ItemID(-1) != "" || ItemID(3) != "3" {
		t.Error("item ids are wrong")
	}
}
