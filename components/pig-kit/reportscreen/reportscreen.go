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
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(Width + borderCells + 2*sideCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", s.title, err)
	}

	return nil
}

// Fields lays out lines of "Label: value" as two columns in width cells, the value wrapped in its own.
func Fields(p rowtext.Paint, text string, width int) []string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	column := 0

	for _, line := range lines {
		if label, _, ok := strings.Cut(line, ": "); ok {
			column = max(column, rowtext.Visible(label)+fieldGap)
		}
	}

	var rows []string

	for _, line := range lines {
		label, value, ok := strings.Cut(line, ": ")
		if !ok {
			rows = append(rows, p.Do(rowtext.TokenText, line))

			continue
		}

		lead := p.Do(rowtext.TokenMuted, label) + strings.Repeat(" ", column-rowtext.Visible(label))

		for _, part := range rowtext.Wrap(value, max(width-column, 1)) {
			rows = append(rows, lead+p.Do(rowtext.TokenText, part))
			lead = strings.Repeat(" ", column)
		}
	}

	return rows
}

const fieldGap = 2 // cells between the label column and the values

// Width is a screen's width in cells, border excluded.
const Width = 66

const (
	borderCells = 2
	sideCells   = 1  // of padding on each side of the rows
	narrowCells = 10 // the frame, its padding and the margins a frontend keeps on a narrow terminal
	pageRows    = 24 // report rows shown at once
)

// Render draws the title row, a page of rows and the hint row that ends with the close marker.
func (s *Screen) Render(width int) []string {
	if s.fields != "" && width > narrowCells {
		room := Width
		if width < Width+borderCells+2*sideCells {
			room = width - narrowCells
		}

		s.rows = Fields(s.p, s.fields, room)
		s.offset = min(s.offset, max(len(s.rows)-pageRows, 0))
	}

	out := []string{s.p.Do(rowtext.TokenAccent, s.title), ""}

	end := min(s.offset+pageRows, len(s.rows))
	out = append(out, s.rows[s.offset:end]...)

	esc := s.p.Strong(rowtext.TokenMuted, "esc") + s.p.Do(rowtext.TokenDim, " close")

	hint := esc
	if len(s.rows) > pageRows {
		hint = s.p.Do(rowtext.TokenDim, fmt.Sprintf("%d-%d of %d %s ↑/↓ scroll %s ", s.offset+1, end, len(s.rows),
			rowtext.GlyphSeparator, rowtext.GlyphSeparator)) + esc
	}

	if len(s.rows) > 0 {
		out = append(out, "")
	}

	out = append(out, hint)
	for i, row := range out {
		out[i] = strings.Repeat(" ", sideCells) + row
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
