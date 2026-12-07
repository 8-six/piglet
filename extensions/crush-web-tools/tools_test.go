package crushwebtools

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/fetch"
	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

func TestSearchTextListsResults(t *testing.T) {
	got := searchText("go", []search.Result{{Title: "Go", URL: "https://go.dev/", Snippet: "lang"}})
	if got != "1. Go\n   https://go.dev/\n   lang" {
		t.Errorf("text = %q", got)
	}

	if got := searchText("go", nil); got != "No results for go." {
		t.Errorf("empty = %q", got)
	}
}

func TestPageTextNamesTheURLAndTheCut(t *testing.T) {
	got := pageText(fetch.Page{URL: "https://go.dev/", Title: "Go", Text: "body", Truncated: true})
	if !strings.HasPrefix(got, "URL: https://go.dev/\nTitle: Go\n\nbody") || !strings.HasSuffix(got, "[cut at 50 KB]") {
		t.Errorf("text = %q", got)
	}
}

func TestSchemasCarryClaudeCodesInputs(t *testing.T) {
	searchProps, _ := searchTool(&answers{}).Parameters["properties"].(map[string]any) //nolint:revive // nil fails below
	for _, key := range []string{"query", "allowed_domains", "blocked_domains", "max_results"} {
		if _, ok := searchProps[key]; !ok {
			t.Errorf("web_search has no %s", key)
		}
	}

	fetchProps, _ := fetchTool(&answers{}).Parameters["properties"].(map[string]any) //nolint:revive // nil fails below
	for _, key := range []string{"url", "prompt", "raw"} {
		if _, ok := fetchProps[key]; !ok {
			t.Errorf("web_fetch has no %s", key)
		}
	}
}

func TestStrsDropsBlanksAndOtherTypes(t *testing.T) {
	got := strs([]any{" a ", "", 3, "b"})
	if strings.Join(got, ",") != "a,b" {
		t.Errorf("strs = %v", got)
	}
}

func TestClampResultsKeepsAtLeastOne(t *testing.T) {
	for n, want := range map[float64]int{0.5: 1, 1: 1, 7: 7, 500: maxResults} {
		if got := clampResults(n); got != want {
			t.Errorf("clampResults(%v) = %d, want %d", n, got, want)
		}
	}
}
