package sidebar

import (
	"slices"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestHeaderDetails(t *testing.T) {
	f := fe.Footer{Cwd: "~/a/b/c/d/e/f", GitBranch: "main", ContextUsage: fe.ContextUsage{Percent: 12}}
	got := plain(HeaderDetails(palette(), f, Live{LSPs: []LSP{{Errors: 2}, {Errors: 1}}, Git: &Git{Ahead: 1}}, 40))
	want := []string{"main ⇡1 ~/a/b/c/d/e/f", "× 3", "12%"}

	if !slices.Equal(got, want) {
		t.Errorf("details = %q, want %q", got, want)
	}
}

func TestHeaderDetailsShortenThePathToTheRoom(t *testing.T) {
	f := fe.Footer{Cwd: "~/Projects/github/8-six/pig-crush", GitBranch: "main", ContextUsage: fe.ContextUsage{Percent: 12}}

	got := plain(HeaderDetails(palette(), f, Live{}, 38))
	if got[0] != "main ~/P/g/8-six/pig-crush" {
		t.Errorf("details = %q", got)
	}
}
