package crushask

import (
	"strings"
	"testing"
)

func TestParsePreservesOptions(t *testing.T) {
	q, err := parse(map[string]any{"questions": []any{map[string]any{
		"question": "Choose?", "header": "Pick", "multiSelect": true,
		"options": []any{map[string]any{"label": "A", "preview": "example"}, map[string]any{"label": "B"}},
	}}})
	if err != nil || len(q) != 1 || !q[0].MultiSelect || q[0].Options[0].Preview != "example" {
		t.Fatalf("parsed = %#v, %v", q, err)
	}
}

func TestParse(t *testing.T) {
	option := func(label string) map[string]any { return map[string]any{"label": label} }
	question := func(header string, options ...any) map[string]any {
		return map[string]any{"question": "Q?", "header": header, "options": options}
	}

	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"ok", map[string]any{"questions": []any{question("H", option("a"), option("b"))}}, ""},
		{"none", map[string]any{}, "1 to 4"},
		{"one option", map[string]any{"questions": []any{question("H", option("a"))}}, "options must hold"},
		{"no header", map[string]any{"questions": []any{question("", option("a"), option("b"))}}, "header"},
		{"empty label", map[string]any{"questions": []any{question("H", option(""), option("b"))}}, "label"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(tt.args)

			got := ""
			if err != nil {
				got = err.Error()
			}

			if (tt.want == "") != (err == nil) || !strings.Contains(got, tt.want) {
				t.Fatalf("error = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}
