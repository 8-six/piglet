package dialog

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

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

func TestRenderIsRectangular(t *testing.T) {
	palette := style.Palette{style.Primary: "#aa00ff", style.Secondary: "#0000ff"}
	lines := Render(palette, 30, Frame{Title: "Commands", Parts: []string{"one\ntwo"}, Help: " esc cancel"})

	if len(lines) != 6 {
		t.Fatalf("rows = %d, want 6", len(lines))
	}

	for _, line := range lines {
		if w := ansi.StringWidth(line); w != 30 {
			t.Errorf("row width %d, want 30: %q", w, ansi.Strip(line))
		}
	}

	plain := ansi.Strip(lines[1])
	if !strings.Contains(plain, "Commands ╱╱") {
		t.Errorf("title row = %q, want title then ╱ fill", plain)
	}

	if !strings.HasPrefix(ansi.Strip(lines[0]), "╭") || !strings.HasSuffix(ansi.Strip(lines[5]), "╯") {
		t.Errorf("corners missing:\n%s", ansi.Strip(strings.Join(lines, "\n")))
	}
}

func TestTitleLine(t *testing.T) {
	tests := []struct {
		name  string
		title string
		width int
		want  string
	}{
		{name: "fill", title: "Models", width: 10, want: "Models ╱╱╱"},
		{name: "exact", title: "Models", width: 6, want: "Models"},
		{name: "cut", title: "Models", width: 4, want: "Mod…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(TitleLine(style.Palette{}, tt.title, tt.width)); got != tt.want {
				t.Errorf("TitleLine = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHelpLineKeepsEsc(t *testing.T) {
	hints := []Hint{{"enter", "select"}, {"↑/↓", "choose"}, {"tab", "switch"}, {"esc", "cancel"}}

	tests := []struct {
		name    string
		width   int
		wantEsc bool
		prefix  string
	}{
		{name: "all fit", width: 60, wantEsc: true, prefix: " enter select"},
		{name: "esc moves first", width: 24, wantEsc: true, prefix: " esc cancel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(HelpLine(style.Palette{}, hints, tt.width))
			if strings.Contains(got, "esc") != tt.wantEsc || !strings.HasPrefix(got, tt.prefix) {
				t.Errorf("help = %q, want prefix %q", got, tt.prefix)
			}

			if ansi.StringWidth(got) > tt.width {
				t.Errorf("help is %d cells, want at most %d", ansi.StringWidth(got), tt.width)
			}
		})
	}
}

func TestSelectorBlock(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title:      "Select model",
		Searchable: true,
		Query:      "so",
		Selected:   "b",
		Items: []fe.SelectorItem{
			{ID: "a", Label: "alpha"},
			{ID: "b", Label: "sonnet", Detail: "anthropic", Checked: true},
		},
	}

	block := modal.Selector(style.Palette{}, "selector.1", sel, 100, 40)
	text := ansi.Strip(strings.Join(block.Lines, "\n"))

	for _, want := range []string{"Select model ╱", "> so", "alpha", "sonnet", "✓ anthropic", "enter select"} {
		if !strings.Contains(text, want) {
			t.Errorf("dialog lacks %q:\n%s", want, text)
		}
	}

	if block.X != (100-MaxWidth)/2 || block.Y != (40-len(block.Lines))/2 {
		t.Errorf("block at %d,%d is not centred", block.X, block.Y)
	}
}

func TestSelectorScrollsToSelection(t *testing.T) {
	var modal Modal

	items := make([]fe.SelectorItem, 40)
	for i := range items {
		items[i] = fe.SelectorItem{ID: string(rune('A' + i)), Label: strings.Repeat("x", i%7+1) + string(rune('A'+i))}
	}

	sel := fe.Selector{Title: "Pick", Items: items, Selected: items[30].ID}
	text := ansi.Strip(strings.Join(modal.Selector(style.Palette{}, "s", sel, 100, 24).Lines, "\n"))

	if !strings.Contains(text, string(items[30].Label[len(items[30].Label)-1])) || strings.Contains(text, "A\n") {
		t.Errorf("selected row not shown:\n%s", text)
	}
}

func TestPlace(t *testing.T) {
	tests := []struct {
		anchor string
		x, y   int
	}{
		{"", 40, 10},
		{"top-left", 0, 0},
		{"bottom-right", 80, 20},
		{"top-center", 40, 0},
	}

	for _, tt := range tests {
		if x, y := Place(tt.anchor, 100, 30, 20, 10); x != tt.x || y != tt.y {
			t.Errorf("Place(%q) = %d,%d, want %d,%d", tt.anchor, x, y, tt.x, tt.y)
		}
	}
}

func TestSelectorNotesAreCutToTheFrame(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title: "Pick", Description: strings.Repeat("long ", 40), Items: []fe.SelectorItem{{ID: "a", Label: "a"}},
	}
	block := modal.Selector(style.Palette{}, "s", sel, 100, 30)

	for _, line := range block.Lines {
		if w := ansi.StringWidth(line); w != MaxWidth {
			t.Errorf("row width %d, want %d: %q", w, MaxWidth, ansi.Strip(line))
		}
	}

	if !strings.Contains(ansi.Strip(strings.Join(block.Lines, "\n")), "…") {
		t.Error("long description is not cut with an ellipsis")
	}
}

func TestSkillLines(t *testing.T) {
	view := &fe.View{Root: fe.ViewNode{Kind: fe.ViewKindSkillInvocation, Name: "commit", Text: "# Steps\n\n- one\n- two"}}

	name, content, ok := SkillSource(fe.Lines{Lines: []string{"x"}, View: view})
	if !ok || name != "commit" {
		t.Fatalf("SkillSource = %q %q %v", name, content, ok)
	}

	if _, _, ok := SkillSource(fe.Lines{Lines: []string{"x"}}); ok {
		t.Error("plain lines taken for a skill")
	}

	var md style.Markdown

	text := ansi.Strip(strings.Join(SkillLines(style.Palette{}, &md, nil, 40, name, content), "\n"))
	for _, want := range []string{"▲ commit", "Steps", "one", "two"} {
		if !strings.Contains(text, want) {
			t.Errorf("skill lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "# Steps") {
		t.Errorf("heading marker left in:\n%s", text)
	}
}

func TestStep(t *testing.T) {
	tests := []struct {
		name  string
		total int
		at    int
		cmd   Command
		want  int
	}{
		{"empty", 0, -1, CmdDown, -1},
		{"down", 5, 1, CmdDown, 2},
		{"down wraps", 5, 4, CmdDown, 0},
		{"up wraps", 5, 0, CmdUp, 4},
		{"up from nothing", 5, -1, CmdUp, 4},
		{"down from nothing", 5, -1, CmdDown, 0},
		{"page down clamps", 25, 20, CmdPageDown, 24},
		{"page up clamps", 25, 3, CmdPageUp, 0},
		{"page down", 25, 2, CmdPageDown, 12},
		{"home", 25, 9, CmdTop, 0},
		{"end", 25, 9, CmdBottom, 24},
		{"stale index", 3, 7, CmdDown, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Step(tt.total, tt.at, tt.cmd); got != tt.want {
				t.Errorf("Step(%d, %d) = %d, want %d", tt.total, tt.at, got, tt.want)
			}
		})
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
