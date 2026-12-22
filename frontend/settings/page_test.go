package settings

import (
	"path/filepath"
	"testing"
)

func TestSorted_DropsUnusablePagesAndOrders(t *testing.T) {
	got := Sorted([]Page{{Title: "b", File: "f", Order: 2}, {Title: "x"}, {Title: "a", File: "f", Order: 1}})
	if len(got) != 2 || got[0].Title != "a" {
		t.Errorf("pages = %+v", got)
	}

	p := Page{Groups: []Group{{Fields: []Field{{Key: "1"}}}, {Fields: []Field{{Key: "2"}}}}}
	if len(p.Fields()) != 2 {
		t.Errorf("fields = %v", p.Fields())
	}
}

func TestApplyField_TheDefaultClearsTheKeyAndItsParents(t *testing.T) {
	p := Page{File: filepath.Join(t.TempDir(), "s.json")}
	f := Field{Key: key, Type: TypeBool, Default: true}

	for _, tt := range []struct {
		value any
		want  int
	}{{false, 1}, {true, 0}} {
		err := ApplyField(p, f, tt.value)
		if err != nil {
			t.Fatal(err)
		}

		if got := len(LoadDoc(p.File)); got != tt.want {
			t.Errorf("after %v: %d keys", tt.value, got)
		}
	}
}

func TestDoc_GetAndSetNestedKeys(t *testing.T) {
	d := Doc{"a": 1}

	if _, ok := d.Get(key); ok {
		t.Error("a number has children")
	}

	d.Set(key, 2)

	if v, ok := d.Get(key); !ok || v != 2 {
		t.Errorf("get = %v, %v", v, ok)
	}

	d.Set("x.y", nil)
	d.Set(key, nil)

	if len(d) != 0 {
		t.Errorf("doc = %v", d)
	}
}
