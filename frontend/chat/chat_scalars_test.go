package chat

import "testing"

func TestScalar(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{"nil", nil, ""},
		{"string with breaks", "a \n  b\tc", "a b c"},
		{"number", 3, "3"},
		{"bool", true, "true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scalar(tt.value); got != tt.want {
				t.Errorf("scalar(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestScalarRawKeepsLineBreaksOfStringsOnly(t *testing.T) {
	if got := scalarRaw("a\nb"); got != "a\nb" {
		t.Errorf("scalarRaw = %q", got)
	}

	if got := scalarRaw(5); got != "" {
		t.Errorf("scalarRaw of a number = %q, want empty", got)
	}
}

func TestNumberReadsJSONNumbersOnly(t *testing.T) {
	if n, ok := number(float64(7)); !ok || n != 7 {
		t.Errorf("number(7.0) = %d, %v", n, ok)
	}

	if _, ok := number("7"); ok {
		t.Error("a string counted as a number")
	}
}

func TestFirstOfSkipsEmptyValues(t *testing.T) {
	if got := firstOf("", "", "x", "y"); got != "x" {
		t.Errorf("firstOf = %q, want x", got)
	}

	if got := firstOf(); got != "" {
		t.Errorf("firstOf of nothing = %q", got)
	}
}

func TestPlural(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{{0, "0 lines"}, {1, "1 line"}, {2, "2 lines"}}

	for _, tt := range tests {
		if got := plural(tt.n, "line", "lines"); got != tt.want {
			t.Errorf("plural(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestCountLinesCountsBlankOnesAndIgnoresOneTrailingBreak(t *testing.T) {
	tests := []struct {
		name, text string
		want       int
	}{
		{"empty", "", 0},
		{"one line", "a", 1},
		{"trailing break", "a\n", 1},
		{"blank inside", "a\n\n  \nb\n", 4},
		{"blank last line", "a\n\n", 2},
		{"blank only", "\n", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := countLines(tt.text); got != tt.want {
				t.Errorf("countLines(%q) = %d, want %d", tt.text, got, tt.want)
			}
		})
	}
}
