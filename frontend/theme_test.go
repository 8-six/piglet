package frontend

import (
	"os"
	"path/filepath"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestThemePicker_NamesAndOrdersSchemes(t *testing.T) {
	s, _ := testSession(t)
	path := themePath(filepath.Clean(os.Getenv("PIG_CODING_AGENT_DIR")))

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	index := `{"z":{"name":"Zed","author":"me","swatch":["#000000"]},"b":{"name":"Abc"}}`

	err = os.WriteFile(path, []byte(index), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got := s.themePicker(fe.Selector{Items: []fe.SelectorItem{
		{ID: "z"}, {ID: "dark", Label: "dark"}, {ID: "b"}, {ID: "auto", Label: "Automatic"},
	}})

	for i, want := range []string{"auto", "dark", "b", "z"} {
		if got.Items[i].ID != want {
			t.Errorf("item %d = %q", i, got.Items[i].ID)
		}
	}

	if s.themeName("z") != "Zed" || s.themeName("dark") != "dark" || got.Items[3].Detail != "me" {
		t.Errorf("items = %+v", got.Items)
	}

	if themePath("") != "" {
		t.Error("no agent directory has a theme path")
	}
}
