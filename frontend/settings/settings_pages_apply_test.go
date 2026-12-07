package settings

import (
	"path/filepath"
	"testing"
)

func TestApplyWritesDottedKeysAndClearsDefaults(t *testing.T) {
	page := Page{File: filepath.Join(t.TempDir(), "sub", "prune.json")}
	count := Field{Key: "gate.minTokens", Label: "Minimum", Type: TypeInt, Min: 1, Max: 100, Default: 10}
	names := Field{Key: "protect.tools", Label: "Tools", Type: TypeList, Default: []any{}}

	err := ApplyField(page, count, 40)
	if err != nil {
		t.Fatal(err)
	}

	err = ApplyField(page, names, []string{"read", "grep"})
	if err != nil {
		t.Fatal(err)
	}

	doc := LoadDoc(page.File)
	if got := count.Shown(doc); got != "40" {
		t.Errorf("int shown = %q, want 40", got)
	}

	if got := names.Input(doc); got != "read, grep" {
		t.Errorf("list input = %q, want %q", got, "read, grep")
	}

	if count.IsDefault(doc) {
		t.Error("a changed int reports default")
	}

	err = ApplyField(page, count, 10)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := LoadDoc(page.File).Get("gate.minTokens"); ok {
		t.Error("the default left its key in the file")
	}

	if _, ok := LoadDoc(page.File).Get("gate"); ok {
		t.Error("the emptied parent stayed")
	}
}

func TestApplyNilClearsAKeyAndKeepsSiblings(t *testing.T) {
	page := Page{File: filepath.Join(t.TempDir(), "p.json")}
	a := Field{Key: "group.a", Type: TypeInt, Min: 1, Max: 9, Default: 1}
	b := Field{Key: "group.b", Type: TypeInt, Min: 1, Max: 9, Default: 1}

	for _, f := range []Field{a, b} {
		err := ApplyField(page, f, 5)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := ApplyField(page, a, nil)
	if err != nil {
		t.Fatal(err)
	}

	doc := LoadDoc(page.File)
	if _, ok := doc.Get("group.a"); ok {
		t.Error("nil left the key in the file")
	}

	if v, ok := doc.Get("group.b"); !ok || v != float64(5) {
		t.Errorf("sibling = %v, %v, want 5", v, ok)
	}
}
