package editor

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	maxChipName = 15
	chipGap     = 1
)

// textIcon is Crush's icon for a text attachment.
const textIcon = style.TextIcon

var pasteMarker = regexp.MustCompile(`\[paste #(\d+)(?: (\+\d+ lines|\d+ chars))?\]`)

// Chips lists the attachments PiG shows in the editor text as paste markers, one label per marker.
func Chips(text string) []string {
	matches := pasteMarker.FindAllStringSubmatch(text, -1)
	labels := make([]string, 0, len(matches))

	for _, m := range matches {
		labels = append(labels, "paste #"+m[1])
	}

	return labels
}

// FitChips drops chips from the end until the row fits width, leaving room for an "N more…" hint.
func FitChips(labels []string, width int) (shown []string, more int) {
	used := 0

	for i, label := range labels {
		label = ansi.Truncate(label, maxChipName, style.Ellipsis)
		need := chipWidth(label) + chipGap

		if used+need > width || (i < len(labels)-1 && used+need+moreWidth(len(labels)-i-1) > width) {
			return shown, len(labels) - i
		}

		shown = append(shown, label)
		used += need
	}

	return shown, 0
}

func chipWidth(label string) int {
	return ansi.StringWidth(" " + textIcon + " " + label + " ")
}

func moreWidth(n int) int {
	return ansi.StringWidth(strconv.Itoa(n) + " more" + style.Ellipsis)
}

// ChipRow paints the chips above the text, or "" without chips.
func ChipRow(palette style.Palette, labels []string, width int) string {
	shown, more := FitChips(labels, width)
	row := &strings.Builder{}

	for _, label := range shown {
		chip := " " + textIcon + " " + label + " "
		// Writes to a [strings.Builder] cannot fail.
		_, _ = row.WriteString(palette.Bg(style.FgMoreSubtle, palette.Fg(style.FgBase, chip)) + " ")
	}

	if more > 0 {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = row.WriteString(palette.Fg(style.FgSubtle, strconv.Itoa(more)+" more"+style.Ellipsis))
	}

	return row.String()
}

// TextRow is how many rows above the first text row the editor draws: one for the attachment chip row.
func TextRow(text string) int {
	if len(Chips(text)) > 0 {
		return 1
	}

	return 0
}
