package crushbase24

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteIsStableAndIndexed(t *testing.T) {
	themes, _ := Themes()
	dir := t.TempDir()

	paths, err := Write(dir, themes[:3])
	if err != nil || len(paths) != 3 {
		t.Fatalf("Write = %v, %v", paths, err)
	}

	info, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}

	_, err = Write(dir, themes[:3])
	if err != nil {
		t.Fatal(err)
	}

	again, _ := os.Stat(paths[0])
	if !again.ModTime().Equal(info.ModTime()) {
		t.Error("an unchanged theme file was rewritten")
	}

	data, err := os.ReadFile(filepath.Join(dir, indexFile)) //nolint:gosec // a temp dir of this test
	if err != nil {
		t.Fatal(err)
	}

	var index map[string]Entry

	err = json.Unmarshal(data, &index)
	if err != nil || index[themes[0].ID].Name != themes[0].Name {
		t.Errorf("index = %v, err = %v", index, err)
	}
}

func TestShortAuthor(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"link in parentheses", "FredHappyface (https://github.com/FredHappyface)", "FredHappyface"},
		{"bare github link", "https://github.com/catppuccin/catppuccin", "catppuccin"},
		{"plain name", "Chris Kempson", "Chris Kempson"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shortAuthor(tt.in); got != tt.want {
				t.Errorf("shortAuthor(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
