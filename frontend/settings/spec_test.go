package settings

import "testing"

func TestSpec_ValidateByKind(t *testing.T) {
	number := Spec{Label: "n", Kind: Number, Min: 1, Max: 9, Unit: " min"}
	enum := Spec{Label: "e", Kind: Enum, Choices: []string{"a", "b"}}
	text := Spec{Kind: Text, Default: "d"}

	for _, tt := range []struct {
		spec        Spec
		value, want string
		bad         bool
	}{
		{number, "3 min", "3", false},
		{number, "10", "", true},
		{enum, "b", "b", false},
		{enum, "c", "", true},
		{Spec{Kind: Bool}, "yes", "", true},
		{text, " ", "d", false},
	} {
		got, err := tt.spec.Validate(tt.value)
		if got != tt.want || (err != nil) != tt.bad {
			t.Errorf("%q = %q, %v", tt.value, got, err)
		}
	}
}

func TestStepList_WrapsBothWays(t *testing.T) {
	steps := []int{2, 5, 9}

	for _, tt := range [][3]int{{2, 1, 5}, {9, 1, 2}, {5, -1, 2}, {2, -1, 9}, {3, 1, 5}} {
		if got := stepList(steps, tt[0], tt[1]); got != tt[2] {
			t.Errorf("stepList(%d, %d) = %d", tt[0], tt[1], got)
		}
	}
}
