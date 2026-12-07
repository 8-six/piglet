package worktree

import "testing"

func TestDescribeCopies(t *testing.T) {
	tests := []struct {
		name    string
		methods map[string]int
		want    string
	}{
		{"none", map[string]int{}, "none"},
		{"one method", map[string]int{"copy": 2}, "copy"},
		{"mixed methods are sorted", map[string]int{"reflink": 5, "copy": 1}, "copy+reflink"},
		{"symlinks are not a method", map[string]int{"symlink": 3, "copy": 1}, "copy"},
		{"only symlinks", map[string]int{"symlink": 3}, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describe(tt.methods); got != tt.want {
				t.Errorf("describe(%v) = %q, want %q", tt.methods, got, tt.want)
			}
		})
	}
}
