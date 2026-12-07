package crush

import (
	"os"
	"path/filepath"
	"testing"
)

func TestItemsDirSitsBesideTheLiveFile(t *testing.T) {
	if got := itemsDir("/a/live/abc.json"); got != "/a/live/abc.items" {
		t.Errorf("itemsDir = %q", got)
	}
}

func TestStoreItemTextsSavesEachTextOnceAndPrunesTheRest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x.items")
	report := &contextFile{Categories: []contextCategory{{Preview: []contextItem{
		{Title: "a", text: "first text"}, {Title: "b", text: "first text"}, {Title: "none"},
	}}}}

	err := storeItemTexts(dir, report)
	if err != nil {
		t.Fatal(err)
	}

	items := report.Categories[0].Preview
	if items[0].Path == "" || items[0].Path != items[1].Path || items[2].Path != "" {
		t.Fatalf("paths = %q, %q, %q: one file per text, none for an empty one", items[0].Path, items[1].Path, items[2].Path)
	}

	data, err := os.ReadFile(items[0].Path)
	if err != nil || string(data) != "first text" {
		t.Fatalf("file = %q, %v", data, err)
	}

	info, err := os.Stat(items[0].Path)
	if err != nil || info.Mode().Perm() != itemsFileMode {
		t.Errorf("mode = %v, %v; want private", info.Mode().Perm(), err)
	}

	old := items[0].Path
	next := &contextFile{Categories: []contextCategory{{Preview: []contextItem{{Title: "c", text: "second"}}}}}

	err = storeItemTexts(dir, next)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(old)
	if !os.IsNotExist(err) {
		t.Errorf("the text no item names any more was kept: %v", err)
	}
}

func TestStoreItemTextsWithoutAReport(t *testing.T) {
	err := storeItemTexts(filepath.Join(t.TempDir(), "x.items"), nil)
	if err != nil {
		t.Errorf("nil report: %v", err)
	}
}

func TestPreviewItemsCarryTheirWholeText(t *testing.T) {
	b := &bucket{label: "User"}
	long := string(make([]byte, previewChars*2))
	b.add("User message", long, 10)

	cat := b.category("user", 1)
	if got := cat.Preview[0]; got.text != long || len(got.Excerpt) >= len(long) {
		t.Errorf("item keeps text %d bytes, excerpt %d bytes", len(got.text), len(got.Excerpt))
	}
}
