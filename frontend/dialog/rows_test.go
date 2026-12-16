package dialog

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestHeaderAndDefaultRows(t *testing.T) {
	palette := style.Palette{
		style.FgBase: "#ffffff", style.Separator: "#888888", style.Primary: "#ff0000",
		style.OnPrimary: "#000000", style.FgMostSubtle: "#777777",
	}
	rows := []Row{
		{Title: "Pinned", Header: true, Hover: true},
		{Title: "Model", Info: "272k model-id", InfoTag: "default"},
	}

	lines := List(palette, rows, 0, 0, 2, 60)
	if !strings.Contains(ansi.Strip(lines[0]), "Pinned ─") ||
		strings.Contains(lines[0], palette.Fill(style.Primary, style.OnPrimary, " ")) {
		t.Errorf("header = %q", lines[0])
	}

	if !strings.Contains(ansi.Strip(lines[1]), "272k default model-id") {
		t.Errorf("default row = %q", lines[1])
	}

	narrow := ansi.Strip(List(palette, rows[1:], -1, 0, 1, 25)[0])
	if strings.Contains(narrow, "default") {
		t.Errorf("narrow row = %q", narrow)
	}
}

func TestHeaderHasNoClickTarget(t *testing.T) {
	var modal Modal

	choice := Choice{Title: "Models", Rows: []Row{{Title: "Pinned", Header: true}, {Title: "Model"}}, Selected: 1}

	block := modal.Choose(style.Palette{}, "models", choice, area(80, 30))
	if block.List == nil || len(block.List.Rows) != 2 || block.List.Rows[0] != "" || block.List.Rows[1] != "1" {
		t.Fatalf("hit = %+v", block.List)
	}
}

func TestSplit(t *testing.T) {
	tests := []struct {
		name        string
		title, info string
		width       int
		wantTitle   string
		wantInfo    string
		wantGap     int
	}{
		{name: "plain", title: "model", width: 12, wantTitle: "model", wantGap: 5},
		{name: "info right", title: "model", info: "x", width: 20, wantTitle: "model", wantInfo: " x ", wantGap: 10},
		{name: "title cut", title: "a very long title", width: 10, wantTitle: "a very …", wantGap: 0},
		{
			name: "info capped at half", title: "t", info: "provider name", width: 14,
			wantTitle: "t", wantInfo: " pro… ", wantGap: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, info, gap := split(tt.title, tt.info, tt.width)
			if gap != tt.wantGap {
				t.Errorf("gap = %d, want %d", gap, tt.wantGap)
			}

			if title != tt.wantTitle || info != tt.wantInfo {
				t.Errorf("split = %q %q, want %q %q", title, info, tt.wantTitle, tt.wantInfo)
			}

			if got := ansi.StringWidth(title) + ansi.StringWidth(info) + gap + 2; got > tt.width {
				t.Errorf("row is %d cells, want at most %d", got, tt.width)
			}
		})
	}
}

func TestScrollFollow(t *testing.T) {
	tests := []struct {
		name                         string
		start, total, selected, rows int
		want                         int
	}{
		{name: "fits", total: 3, selected: 2, rows: 5, want: 0},
		{name: "down past the window", total: 20, selected: 7, rows: 5, want: 3},
		{name: "up above the window", start: 10, total: 20, selected: 4, rows: 5, want: 4},
		{name: "inside keeps", start: 3, total: 20, selected: 5, rows: 5, want: 3},
		{name: "shrunk list clamps", start: 15, total: 8, selected: -1, rows: 5, want: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Scroll{Offset: tt.start}
			if got := s.Follow(tt.total, tt.selected, tt.rows); got != tt.want {
				t.Errorf("offset = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMatches(t *testing.T) {
	tests := []struct {
		text, query string
		want        []int
	}{
		{"claude-sonnet", "", nil},
		{"claude-sonnet", "SON", []int{7, 8, 9}},
		{"claude-sonnet", "cs", []int{0, 7}},
		{"claude", "zz", nil},
	}

	for _, tt := range tests {
		if got := Matches(tt.text, tt.query); !slices.Equal(got, tt.want) {
			t.Errorf("Matches(%q, %q) = %v, want %v", tt.text, tt.query, got, tt.want)
		}
	}
}

func TestScrollFollowMinimal(t *testing.T) {
	var s Scroll

	for _, step := range [][2]int{{0, 0}, {9, 0}, {10, 1}, {19, 10}, {5, 5}, {0, 0}} {
		if got := s.Follow(20, step[0], 10); got != step[1] {
			t.Errorf("Follow(selected %d) = %d, want %d", step[0], got, step[1])
		}
	}
}
