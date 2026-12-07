package crushcheckpoints

import "testing"

func TestRelPath(t *testing.T) {
	tests := []struct{ name, cwd, path, want string }{
		{"inside", "/w", "/w/a/b.go", "a/b.go"},
		{"outside", "/w", "/etc/hosts", "/etc/hosts"},
		{"sibling with the prefix", "/w", "/w2/x", "/w2/x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := relPath(tt.cwd, tt.path); got != tt.want {
				t.Errorf("Rel = %q, want %q", got, tt.want)
			}
		})
	}
}
