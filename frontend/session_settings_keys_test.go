package frontend

import (
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/settings"
)

func TestNumberEditingReplacesValueAndRejectsInvalidInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.json")
	field := settings.Field{Key: "number", Label: "Number", Type: settings.TypeInt, Default: 10, Min: 1, Max: 100}
	page := settings.Page{File: path}

	spec := settings.Specs()[0]
	for _, row := range []setRow{{field: &field, page: &page}, {spec: &spec}} {
		s := &session{}
		st := &settingsUI{}
		s.activate("", st, row, 0)

		for _, input := range []string{"4", "0"} {
			key, _ := keys.Parse(input)
			s.editKey(st, row, key)
		}

		if got := st.edit.String(); got != "40" {
			t.Fatalf("typed value = %q, want 40", got)
		}

		key, _ := keys.Parse("x")
		s.editKey(st, row, key)
		s.commitEdit(st, row)

		if st.status == "" || st.edit == nil {
			t.Fatal("invalid input should leave the editor open with an error")
		}
	}
}
