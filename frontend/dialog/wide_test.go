package dialog

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestListRowsKeepWidthWithWideRunes(t *testing.T) {
	var palette style.Palette

	//nolint:gosmopolitan // wide runes are the point
	titles := []string{"模型选择器很长的名字", "emoji 🎉🎉🎉 party 🎉", "日本語 mixed ascii"}

	for _, title := range titles {
		for width := 6; width <= 30; width++ {
			rows := []Row{{Title: title, Info: "信息"}} //nolint:gosmopolitan // wide runes are the point

			for _, line := range List(palette, rows, 0, 0, 1, width) {
				if got := ansi.StringWidth(line); got != width {
					t.Fatalf("%q at width %d drew %d cells: %q", title, width, got, ansi.Strip(line))
				}
			}
		}
	}
}
