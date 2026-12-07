package rowtext

import (
	"strings"
	"testing"
)

func TestWrap(t *testing.T) {
	tests := []struct {
		line  string
		width int
		want  string
	}{
		{"aa bb cc", 5, "aa bb|cc"},
		{"abcdefgh", 3, "abc|def|gh"},
		{"", 5, ""},
		{"héllo wörld", 5, "héllo|wörld"},
	}

	for _, tt := range tests {
		if got := strings.Join(Wrap(tt.line, tt.width), "|"); got != tt.want {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tt.line, tt.width, got, tt.want)
		}
	}
}

func TestVisibleIgnoresColourCodes(t *testing.T) {
	if got := Visible("\x1b[38;5;1mred\x1b[0m!"); got != 4 {
		t.Errorf("Visible = %d, want 4", got)
	}
}

func TestPairRightAligns(t *testing.T) {
	if got := Pair("ab", "cd", 8); got != "ab    cd" {
		t.Errorf("Pair = %q", got)
	}

	if got := Pair("abcd", "efgh", 4); got != "abcd efgh" {
		t.Errorf("a full row keeps one space: %q", got)
	}
}

func TestHeadingFillsTheWidth(t *testing.T) {
	if got := Heading(nil, "Tools", 10); got != "Tools ────" {
		t.Errorf("Heading = %q", got)
	}

	if got := Heading(nil, "Long label", 4); got != "Long label " {
		t.Errorf("Heading wider than the row = %q", got)
	}
}

func TestCut(t *testing.T) {
	tests := []struct {
		name, in string
		width    int
		want     string
	}{
		{name: "fits", in: "abc", width: 3, want: "abc"},
		{name: "cut by runes", in: "ação", width: 3, want: "aç…"},
		{name: "no room", in: "abc", width: 0, want: "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Cut(tt.in, tt.width); got != tt.want {
				t.Errorf("Cut(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
			}
		})
	}
}
