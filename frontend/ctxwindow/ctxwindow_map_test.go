package ctxwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestContextGridHeight(t *testing.T) {
	v := viewOf("blocks")

	_, rows := v.gridShape(70)
	if rows != 3 {
		t.Errorf("blocks rows = %d", rows)
	}

	v.Grid = "compact"

	_, rows = v.gridShape(70)
	if rows != 1 {
		t.Errorf("compact rows = %d", rows)
	}

	v.Zoom = true

	_, rows = v.gridShape(70)
	if rows != 6 {
		t.Errorf("zoom rows = %d", rows)
	}
}

func TestContextUsesOneGlyph(t *testing.T) {
	out := plain(viewOf("blocks").Render(style.Palette{}, area(120, 60), -1))

	for _, old := range []string{"▌", "▲", "◆", "●", "▪", "░", "▓", "▒", "▞", "■", "◉"} {
		if strings.Contains(out, old) {
			t.Errorf("old glyph %q still drawn", old)
		}
	}
}

func TestContextMapFillsTheWidth(t *testing.T) {
	for _, columns := range []int{80, 100, 140} {
		block := viewOf("blocks").Render(style.Palette{}, area(columns, 60), -1)
		most := 0

		for _, line := range block.Lines {
			if strings.Count(ansi.Strip(line), "█") > most {
				most = strings.Count(ansi.Strip(line), "█")
			}
		}

		width, _ := dialog.Size(area(columns, 60))
		if want := (width - dialog.BorderCells - pad*2 - barCells + 1) / cellWidth; most < want-1 {
			t.Errorf("columns %d: widest map row has %d cells, want about %d", columns, most, want)
		}
	}
}

func TestContextShadesAreDistinct(t *testing.T) {
	palettes := map[string]style.Palette{
		"dark": {
			style.Primary: "#bd93f9", style.Secondary: "#6272a4", style.Info: "#8be9fd", style.Success: "#50fa7b",
			style.Warning: "#f1fa8c", style.Error: "#ff5555", style.FgBase: "#f8f8f2", style.FgSubtle: "#a0a4b8",
			style.FgMostSubtle: "#44475a",
		},
		"light": {
			style.Primary: "#6c3fc4", style.Secondary: "#8a8fa8", style.Info: "#0f6fa8", style.Success: "#1a7f37",
			style.Warning: "#b08800", style.Error: "#cf222e", style.FgBase: "#24292f", style.FgSubtle: "#57606a",
			style.FgMostSubtle: "#c0c4cc",
		},
	}

	ids := make([]string, 0, len(categoryShades))
	for id := range categoryShades {
		ids = append(ids, id)
	}

	for name, palette := range palettes {
		seen := map[string]string{}

		for _, id := range ids {
			paint := categoryCell(palette, id)
			if other, dup := seen[paint]; dup {
				t.Errorf("%s: %s and %s share a colour", name, id, other)
			}

			seen[paint] = id
		}
	}
}

func TestLegendHasFreeSpaceWithItsColour(t *testing.T) {
	palette := style.Palette{style.FgMostSubtle: "#44475a", style.FgSubtle: "#a0a4b8"}
	v := viewOf("blocks")
	block := v.Render(palette, area(140, 60), -1)

	chip := palette.Fg(style.FgMostSubtle, style.Cell)

	for _, line := range block.Lines {
		if strings.Contains(ansi.Strip(line), "Free space") {
			if !strings.Contains(line, chip) {
				t.Errorf("Free space legend row lacks its glyph in the free-space colour: %q", line)
			}

			return
		}
	}

	t.Error("the map legend has no Free space row")
}
