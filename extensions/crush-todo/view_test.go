package crushtodo

import (
	"testing"
)

func TestPill(t *testing.T) {
	l := list{Items: []item{
		{Content: "Plan", Status: completed},
		{Content: "Write tests", Status: inProgress, ActiveForm: "Writing tests"},
		{Content: "Ship", Status: pending},
	}}

	tests := []struct {
		name  string
		list  list
		width int
		want  string
	}{
		{"current task", l, 60, "To-Do 1/3  → Writing tests"},
		{"cut task", l, 25, "To-Do 1/3  → Writing tes…"},
		{"no room", l, 16, "To-Do 1/3"},
		{"nothing in progress", list{Items: []item{{Content: "a", Status: pending}}}, 60, "To-Do 0/1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pill(nil, tt.list, tt.width); got != tt.want {
				t.Errorf("pill = %q, want %q", got, tt.want)
			}
		})
	}
}
