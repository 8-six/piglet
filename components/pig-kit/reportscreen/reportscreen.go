// Package reportscreen is the scrolling report overlay the extensions open for their read-only screens. Plain PiG draws
// it as it is; a frontend may replace it with its own viewer, knowing the screen by its title row and by the
// "esc close" marker of its last row.
package reportscreen

import (
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
)

// Screen is a report overlay: a title, a page of rows that scrolls and a hint row. It is not safe for concurrent use.
type Screen struct {
	title  string
	p      rowtext.Paint
	rows   []string
	offset int // first row shown
}

// New returns a screen showing rows, drawn at [Width], under title.
func New(title string, p rowtext.Paint, rows []string) *Screen {
	return &Screen{title: title, p: p, rows: rows}
}

// Open shows a [Screen] as a centred overlay of ctx's UI and returns once PiG has taken it.
func Open(ctx sdk.Context, title string, p rowtext.Paint, rows []string) error {
	_, err := ctx.Custom(New(title, p, rows), sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(Width + borderCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", title, err)
	}

	return nil
}

// Width is a screen's width in cells, border excluded.
const Width = 66

const (
	borderCells = 2
	pageRows    = 24 // report rows shown at once
)

// Render draws the title row, a page of rows and the hint row that ends with the close marker.
func (s *Screen) Render(int) []string {
	out := []string{s.p.Do(rowtext.TokenAccent, s.title), ""}

	end := min(s.offset+pageRows, len(s.rows))
	out = append(out, s.rows[s.offset:end]...)

	hint := "esc close"
	if len(s.rows) > pageRows {
		hint = fmt.Sprintf("%d-%d of %d %s ↑/↓ scroll %s esc close", s.offset+1, end, len(s.rows),
			rowtext.GlyphSeparator, rowtext.GlyphSeparator)
	}

	if len(s.rows) > 0 {
		out = append(out, "")
	}

	return append(out, s.p.Do(rowtext.TokenDim, hint))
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
