package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

// previewView is a View on the preview page of a category with two items, the second without a saved text.
func previewView() *View {
	v := &View{Data: Data{Window: 1000, Used: 100, Categories: []Category{{
		ID: "user", Label: "User messages", Tokens: 100, Preview: []Item{
			{Title: "First", Tokens: 60, Excerpt: "start of one", Path: "/items/one.txt"},
			{Title: "Second", Tokens: 40, Excerpt: "start of two"},
		},
	}}}}
	v.Open()
	v.Choose(0)

	return v
}

func TestPreviewKeysMoveOverItemsAndEnterOpens(t *testing.T) {
	v := previewView()

	if path, ok := v.ItemPath(); !ok || path != "/items/one.txt" {
		t.Fatalf("ItemPath on entry = %q, %v; want the first item's", path, ok)
	}

	if act, _ := v.Key("\r"); act != OpenItem {
		t.Fatalf("enter on an item = %v, want OpenItem", act)
	}

	v.Key("\x1b[B")

	if _, ok := v.ItemPath(); ok {
		t.Error("down did not move to the second item, which has no saved text")
	}
}

func TestReadingPageShowsTheWholeTextAndEscReturns(t *testing.T) {
	v := previewView()
	v.ShowItem("line one\nline two of the full text")

	if !v.Reading() || !v.Previewing() {
		t.Fatal("ShowItem did not open the reading page")
	}

	out := plain(v.Render(style.Palette{}, area(120, 40), -1))
	for _, want := range []string{"First", "line two of the full text"} {
		if !strings.Contains(out, want) {
			t.Errorf("reading page lacks %q:\n%s", want, out)
		}
	}

	if v.Text() != "line one\nline two of the full text" {
		t.Errorf("c on the reading page copies %q, want the item's text", v.Text())
	}

	if act, _ := v.Key("\x1b"); act == Close || v.Reading() || !v.Previewing() {
		t.Fatalf("esc on the reading page: act %v, reading %v; want the preview back", act, v.Reading())
	}
}

func TestClickItemFocusesOnlyOnThePreview(t *testing.T) {
	v := previewView()

	if !v.ClickItem(1) || v.item != 1 {
		t.Fatalf("ClickItem(1) left the keys on %d", v.item)
	}

	if v.ClickItem(5) {
		t.Error("ClickItem took an index past the items")
	}

	v.ShowItem("text")

	if v.ClickItem(0) {
		t.Error("ClickItem acted on the reading page")
	}
}

func TestPreviewItemsAreClickTargets(t *testing.T) {
	v := previewView()
	block := v.Render(style.Palette{}, area(120, 40), -1)

	if block.List == nil || !strings.Contains(strings.Join(block.List.Rows, ","), "1") {
		t.Fatalf("preview hits = %+v, want a row per item line", block.List)
	}
}
