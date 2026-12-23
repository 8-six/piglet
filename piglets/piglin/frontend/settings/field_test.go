package settings

import (
	"errors"
	"reflect"
	"testing"
)

const key = "a.b"

func TestField_ParseByType(t *testing.T) {
	for _, tt := range []struct {
		field Field
		text  string
		want  any
	}{
		{Field{Type: TypeInt, Min: 1, Max: 9}, " 3 ", 3},
		{Field{Type: TypeList}, "a, b,a,,", []string{"a", "b"}},
		{Field{Type: TypeString}, " x ", "x"},
		{Field{Type: TypeBool}, "true", true},
	} {
		got, err := tt.field.Parse(tt.text)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s %q = %v, %v", tt.field.Type, tt.text, got, err)
		}
	}

	for _, tt := range []struct {
		field Field
		want  error
	}{
		{Field{Type: TypeInt, Min: 1, Max: 9}, ErrRange},
		{Field{Type: TypeInt, Min: 1}, ErrRange},
		{Field{Type: "other"}, ErrType},
	} {
		_, err := tt.field.Parse("99x")
		if !errors.Is(err, tt.want) {
			t.Errorf("%+v = %v", tt.field, err)
		}
	}
}

func TestField_CurrentFallsBackAndShows(t *testing.T) {
	f := Field{Key: key, Type: TypeInt, Default: 2000, Unit: "tok", Min: 1, Max: 3000, Step: 500}
	bad := Doc{"a": map[string]any{"b": "x"}}
	good := Doc{"a": map[string]any{"b": float64(2800)}}

	if f.Current(bad) != 2000 || f.Current(good) != 2800 || f.Overridden(bad) || !f.Overridden(good) {
		t.Error("current is wrong")
	}

	if f.Next(good, 1) != 3000 || f.Next(good, -1) != 2300 || f.Shown(good) != "2.8k tok" || f.Input(good) != "2800" {
		t.Errorf("next = %v, shown %q", f.Next(good, 1), f.Shown(good))
	}

	if !f.IsDefault(bad) || f.IsDefault(good) {
		t.Error("default is wrong")
	}
}

func TestField_TextsOfTheOtherTypes(t *testing.T) {
	flag := Field{Key: key, Type: TypeBool, Default: false}
	list := Field{Key: key, Type: TypeList, Default: []any{"x", 1}}
	text := Field{Key: key, Type: TypeString, Default: ""}

	on, _ := flag.Next(Doc{}, 1).(bool)
	if flag.Shown(Doc{}) != "off" || !on {
		t.Error("bool is wrong")
	}

	if list.Shown(Doc{}) != "x" || list.Input(Doc{}) != "x" || !reflect.DeepEqual(list.Next(Doc{}, 1), []string{"x"}) {
		t.Errorf("list = %q", list.Shown(Doc{}))
	}

	if text.Shown(Doc{}) != "none" || !text.Typed() || flag.Typed() {
		t.Error("text is wrong")
	}
}

func TestField_ZeroHasAWord(t *testing.T) {
	f := Field{Key: "n", Type: TypeInt, Unit: "turns", Zero: "unlimited", Default: 0}
	if got := f.Shown(Doc{}); got != "unlimited" {
		t.Errorf("0 = %q", got)
	}
}
