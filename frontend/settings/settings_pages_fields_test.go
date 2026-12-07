package settings

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestFieldParseAndNext(t *testing.T) {
	count := Field{Label: "Minimum", Type: TypeInt, Min: 1, Max: 100, Step: 5, Default: 10}

	_, err := count.Parse("500")
	if err == nil {
		t.Error("an int above Max was accepted")
	}

	if got := count.Next(Doc{}, 1); got != 15 {
		t.Errorf("next = %v, want 15", got)
	}

	if got := count.Next(Doc{}, -5); got != 1 {
		t.Errorf("next below Min = %v, want 1", got)
	}

	list := Field{Type: TypeList}

	got, err := list.Parse(" a, b ,, a")
	if err != nil {
		t.Fatal(err)
	}

	items, ok := got.([]string)
	if !ok || len(items) != 2 || items[0] != "a" || items[1] != "b" {
		t.Errorf("list = %v, want [a b]", items)
	}

	flag := Field{Type: TypeBool, Default: true}
	if on, ok := flag.Next(Doc{}, 1).(bool); !ok || on {
		t.Error("a switch that was on stayed on")
	}
}

func TestStringFieldIsTypedAndEmptyByDefault(t *testing.T) {
	f := Field{Key: "defaultMode", Label: "Mode", Type: TypeString, Default: ""}
	doc := Doc{"defaultMode": "plan"}

	if !f.Typed() || f.Shown(doc) != "plan" || f.IsDefault(doc) {
		t.Errorf("typed %v shown %q default %v", f.Typed(), f.Shown(doc), f.IsDefault(doc))
	}

	if got := f.Shown(Doc{}); got != "none" || !f.IsDefault(Doc{}) {
		t.Errorf("unset shows %q", got)
	}

	v, err := f.Parse(" review ")
	if err != nil || v != "review" {
		t.Errorf("parse = %v, %v", v, err)
	}
}

func TestTypedDefaultComparison(t *testing.T) {
	tests := []struct {
		name  string
		field Field
		value any
		want  bool
	}{
		{"bool", Field{Type: TypeBool, Default: true}, false, false},
		{"integer", Field{Type: TypeInt, Default: 3}, float64(3), true},
		{"empty and none", Field{Type: TypeString, Default: ""}, "none", false},
		{"empty lists", Field{Type: TypeList, Default: []any{}}, []string{}, true},
		{"list order", Field{Type: TypeList, Default: []any{"a", "b"}}, []string{"b", "a"}, false},
		{"list composition", Field{Type: TypeList, Default: []any{"a, b"}}, []string{"a", "b"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.field.Key = "value"

			doc := Doc{"value": tt.value}
			if got := tt.field.IsDefault(doc); got != tt.want {
				t.Errorf("IsDefault = %v, want %v", got, tt.want)
			}

			page := Page{File: filepath.Join(t.TempDir(), "settings.json")}

			err := ApplyField(page, tt.field, tt.value)
			if err != nil {
				t.Fatal(err)
			}

			_, exists := LoadDoc(page.File).Get("value")
			if exists == tt.want {
				t.Errorf("key exists = %v, default = %v", exists, tt.want)
			}
		})
	}
}

func TestFieldTyped(t *testing.T) {
	tests := map[string]bool{TypeBool: false, TypeInt: true, TypeList: true, TypeString: true}

	for typ, want := range tests {
		if got := (Field{Type: typ}).Typed(); got != want {
			t.Errorf("Typed(%s) = %v, want %v", typ, got, want)
		}
	}
}

func TestFieldCurrentFallsBackOnWrongType(t *testing.T) {
	f := Field{Key: "n", Type: TypeInt, Default: 7}

	if got := f.Current(Doc{"n": "text"}); got != 7 {
		t.Errorf("a string in an int field = %v, want the default 7", got)
	}

	if got := f.Current(Doc{"n": float64(3)}); got != 3 {
		t.Errorf("a stored 3 = %v, want 3", got)
	}
}

func TestFieldParseErrors(t *testing.T) {
	count := Field{Label: "Count", Type: TypeInt, Min: 2, Max: 9}

	for _, text := range []string{"1", "10", "x"} {
		_, err := count.Parse(text)
		if !errors.Is(err, ErrRange) {
			t.Errorf("Parse(%q) error = %v, want ErrRange", text, err)
		}
	}

	_, err := (Field{Type: "other"}).Parse("x")
	if !errors.Is(err, ErrType) {
		t.Errorf("unknown type error = %v, want ErrType", err)
	}
}

func TestFieldInputJoinsAList(t *testing.T) {
	f := Field{Key: "k", Type: TypeList}

	if got := f.Input(Doc{"k": []any{"a", "b"}}); got != "a, b" {
		t.Errorf("Input = %q, want %q", got, "a, b")
	}
}

func TestOverriddenOnlyByAValidProjectValue(t *testing.T) {
	f := Field{Key: "max", Type: TypeInt}

	tests := []struct {
		project Doc
		want    bool
	}{
		{Doc{}, false},
		{Doc{"max": float64(3)}, true},
		{Doc{"max": "three"}, false},
	}

	for _, tt := range tests {
		if got := f.Overridden(tt.project); got != tt.want {
			t.Errorf("Overridden(%v) = %v, want %v", tt.project, got, tt.want)
		}
	}
}
