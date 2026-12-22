package trufflecore

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExcerpt_CutsOnACharacter(t *testing.T) {
	t.Parallel()

	got := excerpt(strings.Repeat("é", previewChars))
	if !utf8.ValidString(got) || len(got) > previewChars+len("…") {
		t.Errorf("excerpt of %d bytes", len(got))
	}
}

func TestStoreItemTexts_WritesOnceAndPrunes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := &contextFile{Categories: []contextCategory{{Preview: []contextItem{{text: "kept"}}}}}

	err := os.WriteFile(dir+"/stale.txt", nil, itemsFileMode)
	if err != nil {
		t.Fatal(err)
	}

	err = storeItemTexts(dir, file)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != itemFileName("kept") {
		t.Fatalf("entries = %v, %v", entries, err)
	}

	if file.Categories[0].Preview[0].Path == "" {
		t.Error("the preview does not point at its file")
	}
}
