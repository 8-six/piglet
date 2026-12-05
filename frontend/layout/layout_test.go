package layout

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestComputeSizes(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		want          Geometry
	}{
		{
			name: "full at the breakpoint", width: 120, height: 30,
			want: Geometry{
				Chat:    Rect{1, 1, 77, 22},
				Sidebar: Rect{80, 1, 39, 28},
				Editor:  Rect{1, 24, 77, 4},
				Status:  Rect{0, 28, 79, 2},
			},
		},
		{
			name: "compact when narrow", width: 119, height: 40,
			want: Geometry{
				Compact: true,
				Header:  Rect{1, 1, 117, 1},
				Chat:    Rect{1, 3, 116, 31},
				Editor:  Rect{1, 34, 116, 4},
				Status:  Rect{0, 38, 119, 2},
			},
		},
		{
			name: "full when wide", width: 200, height: 50,
			want: Geometry{
				Chat:    Rect{1, 1, 157, 42},
				Sidebar: Rect{160, 1, 39, 48},
				Editor:  Rect{1, 44, 157, 4},
				Status:  Rect{0, 48, 159, 2},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compute(tt.width, tt.height, EditorRows); got != tt.want {
				t.Errorf("Compute(%d, %d) = %+v, want %+v", tt.width, tt.height, got, tt.want)
			}
		})
	}
}

func TestComputeForWithoutSidebar(t *testing.T) {
	geo := ComputeFor(200, 50, EditorRows, 0)

	if !geo.Compact || geo.Sidebar.W != 0 || geo.Chat.W != 197 {
		t.Errorf("200x50 without a sidebar = %+v, want the compact header over the full width", geo)
	}

	if got := ComputeFor(200, 50, EditorRows, SidebarWidth); got != Compute(200, 50, EditorRows) {
		t.Errorf("ComputeFor(true) = %+v, want Compute's", got)
	}
}

func TestComputeCompactWhenShort(t *testing.T) {
	if got := Compute(160, 29, EditorRows); !got.Compact || got.Sidebar.W != 0 {
		t.Errorf("160x29 = %+v, want compact without a sidebar", got)
	}
}

func TestComputeNeverNegativeNorOutside(t *testing.T) {
	for width := range 140 {
		for height := range 40 {
			geo := Compute(width, height, EditorRows)

			for name, r := range map[string]Rect{
				"header": geo.Header, "chat": geo.Chat, "sidebar": geo.Sidebar, "editor": geo.Editor, "status": geo.Status,
			} {
				if !inside(r, width, height) {
					t.Fatalf("%dx%d: %s = %+v outside the terminal", width, height, name, r)
				}
			}

			if geo.Editor.W > 0 && geo.Chat.Bottom() > geo.Editor.Y {
				t.Fatalf("%dx%d: chat %+v overlaps editor %+v", width, height, geo.Chat, geo.Editor)
			}
		}
	}
}

func TestHeaderFitsWidth(t *testing.T) {
	details := []string{"~/Projects/pig-crush", "12%"}

	for _, width := range []int{0, 1, 4, 5, 10, 30, 80, 117} {
		line := Header(style.Palette{}, width, details)
		if got := ansi.StringWidth(line); got > width {
			t.Errorf("width %d: header is %d cells: %q", width, got, line)
		}
	}
}

func TestHeaderContent(t *testing.T) {
	line := ansi.Strip(Header(style.Palette{}, 40, []string{"a", "b"}))

	if !strings.HasPrefix(line, "PIG ╱") || !strings.HasSuffix(line, "a • b") {
		t.Errorf("header = %q, want wordmark, diagonals, then details joined by bullets", line)
	}

	if got := ansi.StringWidth(line); got != 40 {
		t.Errorf("header is %d cells, want 40", got)
	}
}

// inside reports whether r is a valid rect within the terminal; an empty rect is valid wherever it sits.
func inside(r Rect, width, height int) bool {
	if r.W < 0 || r.H < 0 {
		return false
	}

	if r.W == 0 || r.H == 0 {
		return true
	}

	return r.X >= 0 && r.Y >= 0 && r.Right() <= width && r.Bottom() <= height
}

func TestPopupSitsAboveEditor(t *testing.T) {
	geo := Compute(120, 30, EditorRows)

	tests := []struct {
		name string
		rows int
		want Rect
	}{
		{name: "none", rows: 0, want: Rect{}},
		{name: "short list", rows: 3, want: Rect{1, geo.Editor.Y - 3, geo.Editor.W, 3}},
		{name: "capped", rows: 20, want: Rect{1, geo.Editor.Y - PopupRows, geo.Editor.W, PopupRows}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Popup(geo, tt.rows); got != tt.want {
				t.Errorf("Popup(%d) = %+v, want %+v", tt.rows, got, tt.want)
			}
		})
	}

	if got := Popup(Compute(120, 8, EditorRows), 8); got.Y < 0 || got.Bottom() > Compute(120, 8, EditorRows).Editor.Y {
		t.Errorf("popup in a short terminal = %+v, want it above the editor and on screen", got)
	}
}

func TestClipPopupKeepsCounter(t *testing.T) {
	lines := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "(1/9)"}

	got := ClipPopup(lines)
	if len(got) != PopupRows || got[len(got)-1] != "(1/9)" || got[0] != "1" {
		t.Errorf("ClipPopup = %v, want %d rows ending in the counter", got, PopupRows)
	}

	if short := ClipPopup(lines[:3]); len(short) != 3 {
		t.Errorf("short list changed: %v", short)
	}
}

func TestSidebarWidthDrivesGeometry(t *testing.T) {
	tests := []struct {
		name          string
		width, sidebr int
		compact       bool
		chat, sidebar int
	}{
		{"default", 200, 40, false, 200 - 2 - 40 - 1, 40 - 1},
		{"wide sidebar", 200, 60, false, 200 - 2 - 60 - 1, 60 - 1},
		{"narrow sidebar", 130, 24, false, 130 - 2 - 24 - 1, 24 - 1},
		{"chat would be under 60", 120, 60, true, 120 - 2 - 1, 0},
		{"below the compact width", 119, 24, true, 119 - 2 - 1, 0},
		{"none", 200, 0, true, 200 - 2 - 1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			geo := ComputeFor(tt.width, 50, EditorRows, tt.sidebr)
			if geo.Compact != tt.compact || geo.Chat.W != tt.chat || geo.Sidebar.W != tt.sidebar {
				t.Errorf("compact %v chat %d sidebar %d, want %v %d %d", geo.Compact, geo.Chat.W, geo.Sidebar.W,
					tt.compact, tt.chat, tt.sidebar)
			}
		})
	}
}
