package crushcheckpoints

import (
	"strings"
	"testing"
)

func TestCardRows(t *testing.T) {
	plain := func(_, text string) string { return text }

	files := make([]string, maxCardRow+3)
	for i := range files {
		files[i] = "f.go"
	}

	tests := []struct {
		name  string
		turns []string
		files []string
		want  string
	}{
		{"header then files", []string{"#3 fix"}, []string{"a.go", "b.go"}, "✓ Checkpoints Undid #3 fix\n    a.go\n    b.go"},
		{"several turns", []string{"#3 a", "#2 b"}, nil, "Checkpoints Undid #3 a; #2 b"},
		{"long list is cut", []string{"#1 x"}, files, "and 3 more"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(cardRows(plain, "Undid", tt.turns, tt.files), "\n")
			if !strings.Contains(got, tt.want) || !strings.Contains(got, "Undid") {
				t.Errorf("rows = %q, want it to hold %q", got, tt.want)
			}
		})
	}
}

func TestCardRowsSitInTheChatCardColumn(t *testing.T) {
	plainPaint := func(_, text string) string { return text }

	rows := cardRows(plainPaint, "Undid", []string{"#3 fix"}, []string{"a.go"})

	if !strings.HasPrefix(rows[1], "  ✓ Checkpoints") || strings.HasPrefix(rows[1], "   ") {
		t.Errorf("header %q, want it two cells in like a tool card", rows[1])
	}

	if !strings.HasPrefix(rows[2], "    a.go") {
		t.Errorf("file row %q, want it under the title", rows[2])
	}
}
