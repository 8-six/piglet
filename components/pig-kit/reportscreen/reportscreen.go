// Package reportscreen is the scrolling overlay of read-only screens. A frontend may replace it, recognising the title
// row and "esc close".
package reportscreen

import (
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// Screen is a report overlay: a title, a page of rows that scrolls and a hint row. It is not safe for concurrent use.
type Screen struct {
	title  string
	p      rowtext.Paint
	rows   []string
	fields string // the text the rows come from, for a screen of [OpenFields]
	offset int    // first row shown
}

// New returns a screen showing rows, drawn at [Width], under title.
func New(title string, p rowtext.Paint, rows []string) *Screen {
	return &Screen{title: title, p: p, rows: rows}
}

// Open shows a [Screen] as a centred overlay of ctx's UI and returns once PiG has taken it.
func Open(ctx sdk.Context, title string, p rowtext.Paint, rows []string) error {
	return show(ctx, New(title, p, rows))
}

// OpenFields is [Open] for a text of [Fields], laid out again for a narrow terminal.
func OpenFields(ctx sdk.Context, title string, p rowtext.Paint, text string) error {
	s := New(title, p, Fields(p, text, Width))
	s.fields = text

	return show(ctx, s)
}

func show(ctx sdk.Context, s *Screen) error {
	_, err := ctx.Custom(s, sdk.RemoteOverlayOptions{
		Overlay: true,
		OverlayOptions: &sdk.OverlayOptions{
			Width: sdk.OverlayCells(Width + chromeCells), Anchor: "center",
			Margin: &sdk.OverlayMargin{Left: marginCells, Right: marginCells},
		},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", s.title, err)
	}

	return nil
}

// Fields lays out lines of "Label: value" as two columns in width cells, the value wrapped in its own. In a
// narrow width each value stands under its label.
func Fields(p rowtext.Paint, text string, width int) []string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	column := 0

	for _, line := range lines {
		if label, _, ok := strings.Cut(line, ": "); ok {
			column = max(column, rowtext.Visible(label)+fieldGap)
		}
	}

	stacked := width-column < leastValue

	var rows []string

	for _, line := range lines {
		label, value, ok := strings.Cut(line, ": ")
		if !ok {
			rows = append(rows, p.Do(rowtext.TokenText, line))

			continue
		}

		lead := p.Do(rowtext.TokenMuted, label) + strings.Repeat(" ", max(column-rowtext.Visible(label), 0))

		if stacked {
			rows, column = append(rows, lead), fieldGap
			lead = strings.Repeat(" ", column)
		}

		for _, part := range rowtext.Wrap(value, max(width-column, 1)) {
			rows = append(rows, lead+p.Do(rowtext.TokenText, part))
			lead = strings.Repeat(" ", column)
		}
	}

	return rows
}

const (
	fieldGap   = 2  // cells between the label column and the values, or before a value under its label
	leastValue = 20 // the narrowest column of values that stands beside the labels
)

// Width is a screen's width in cells, border excluded.
const Width = 66

const (
	sideCells   = 1               // of padding on each side of the rows
	chromeCells = 2 + 2*sideCells // the frame and the padding
	marginCells = 6               // free on each side of the frame, as a frontend may draw it in from the edges
	pageRows    = 16              // report rows shown at once; the frame then fits a terminal of 24 rows
)

// Render draws the title row, a page of rows and the hint row that ends with the close marker.
func (s *Screen) Render(width int) []string {
	if s.fields != "" && width > chromeCells {
		s.rows = Fields(s.p, s.fields, min(width-chromeCells, Width))
		s.offset = min(s.offset, max(len(s.rows)-pageRows, 0))
	}

	out := []string{s.p.Do(rowtext.TokenAccent, s.title), ""}

	end := min(s.offset+pageRows, len(s.rows))
	out = append(out, s.rows[s.offset:end]...)

	if len(s.rows) > 0 {
		out = append(out, "")
	}

	out = append(out, s.help(width, end))
	side := strings.Repeat(" ", sideCells)

	for i, row := range out {
		out[i] = side + row + side
	}

	return out
}

// HandleInput scrolls the rows, and closes the overlay on escape, enter or q.
func (s *Screen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	last := max(len(s.rows)-pageRows, 0)

	switch {
	case tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q":
		return sdk.RemoteComponentResult{Done: true}, nil
	case tui.MatchesKey(data, tui.Key.Up) || data == "k":
		s.offset = max(s.offset-1, 0)
	case tui.MatchesKey(data, tui.Key.Down) || data == "j":
		s.offset = min(s.offset+1, last)
	case tui.MatchesKey(data, tui.Key.PageUp):
		s.offset = max(s.offset-pageRows, 0)
	case tui.MatchesKey(data, tui.Key.PageDown) || data == " ":
		s.offset = min(s.offset+pageRows, last)
	default: // any other key does nothing
	}

	return sdk.RemoteComponentResult{}, nil
}

// HandleMouse closes the overlay on a left click, so a frontend that owns the mouse can click it away.
func (*Screen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	if event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// help is the last row: the rows shown up to end, when the page scrolls, and the keys that fit in width.
func (s *Screen) help(width, end int) string {
	esc := s.p.Strong(rowtext.TokenMuted, "esc") + s.p.Do(rowtext.TokenDim, " close")
	if len(s.rows) <= pageRows {
		return esc
	}

	separator := " " + rowtext.GlyphSeparator + " "
	place := fmt.Sprintf("%d-%d of %d", s.offset+1, end, len(s.rows))
	keys := separator + "↑/↓ scroll"

	if width > 0 && rowtext.Visible(place+keys+separator+"esc close") > width-chromeCells {
		keys = ""
	}

	return s.p.Do(rowtext.TokenDim, place+keys+separator) + esc
}
