package crush

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

func TestStrReadsOnlyStrings(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{{"x", "x"}, {nil, ""}, {5, ""}, {[]string{"x"}, ""}}

	for _, tt := range tests {
		if got := value.As[string](tt.in); got != tt.want {
			t.Errorf("value.As[string](%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDecodeReadsStructsAndMaps(t *testing.T) {
	type payload struct {
		Todos []todoItem `json:"todos"`
	}

	want := []todoItem{{Content: "a", Status: "pending"}}

	var fromStruct, fromMap payload

	if !decode(payload{Todos: want}, &fromStruct) || len(fromStruct.Todos) != 1 || fromStruct.Todos[0] != want[0] {
		t.Errorf("struct payload decoded to %+v", fromStruct)
	}

	wire := map[string]any{"todos": []any{map[string]any{"content": "a", "status": "pending"}}}
	if !decode(wire, &fromMap) || len(fromMap.Todos) != 1 || fromMap.Todos[0] != want[0] {
		t.Errorf("wire payload decoded to %+v", fromMap)
	}
}

func TestDecodeRefusesWhatCannotBeRead(t *testing.T) {
	var out struct{ N int }

	if decode(map[string]any{"N": "text"}, &out) {
		t.Error("a string decoded into an int")
	}

	if decode(func() {}, &out) {
		t.Error("an unencodable payload decoded")
	}
}
