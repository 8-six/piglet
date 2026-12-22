package trufflecore

import (
	"fmt"
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

const (
	screenWidth = 66  // a report screen's width, border excluded
	notifyWidth = 100 // the width reports are drawn at when there is no dialog
	borderCells = 2
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// reportScreen is the extension's report overlay. The frontend replaces it with its own viewer and reads only its
// title row and the "esc close" marker of its last row to know which screen opened; plain PiG draws it as it is, so
// the rows scroll here.
type reportScreen struct {
	title  string
	p      rowtext.Paint
	rows   []string // the report, drawn at screenWidth; a hint for the screens only the frontend has
	offset int      // first row shown
}

// screenRows is how many report rows the overlay shows at once.
const screenRows = 24

// Render draws the title row, a page of rows and the hint row that ends with the close marker.
func (r *reportScreen) Render(int) []string {
	out := []string{r.p.Do(rowtext.TokenAccent, r.title), ""}

	end := min(r.offset+screenRows, len(r.rows))
	out = append(out, r.rows[r.offset:end]...)

	hint := "esc close"
	if len(r.rows) > screenRows {
		hint = fmt.Sprintf("%d-%d of %d %s ↑/↓ scroll %s esc close", r.offset+1, end, len(r.rows),
			rowtext.GlyphSeparator, rowtext.GlyphSeparator)
	}

	if len(r.rows) > 0 {
		out = append(out, "")
	}

	return append(out, r.p.Do(rowtext.TokenDim, hint))
}

// HandleInput scrolls the rows, and closes the overlay on escape, enter or q.
func (r *reportScreen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	last := max(len(r.rows)-screenRows, 0)

	switch {
	case tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q":
		return sdk.RemoteComponentResult{Done: true}, nil
	case tui.MatchesKey(data, tui.Key.Up) || data == "k":
		r.offset = max(r.offset-1, 0)
	case tui.MatchesKey(data, tui.Key.Down) || data == "j":
		r.offset = min(r.offset+1, last)
	case tui.MatchesKey(data, tui.Key.PageUp):
		r.offset = max(r.offset-screenRows, 0)
	case tui.MatchesKey(data, tui.Key.PageDown) || data == " ":
		r.offset = min(r.offset+screenRows, last)
	default: // any other key does nothing
	}

	return sdk.RemoteComponentResult{}, nil
}

// HandleMouse closes the overlay on a left click, so a frontend that owns the mouse can click it away.
func (r *reportScreen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	if event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// overlayRows are the rows plain PiG shows for a screen the frontend draws as a list: the plan usage for Quota, else a
// hint, since the list itself lives in the frontend.
func overlayRows(p rowtext.Paint, r report, title string, todos []todoItem) []string {
	if title == todoTitle {
		return todoRows(p, todos)
	}

	if title == "Quota" {
		if rows := quotaRows(p, r, screenWidth); len(rows) > 0 {
			return rows[1:] // drop the blank row quotaRows puts before its heading
		}

		return []string{p.Do(rowtext.TokenMuted, "No plan usage from this provider yet.")}
	}

	return []string{p.Do(rowtext.TokenMuted, "This list opens in the Truffle frontend.")}
}

// openReport opens the report overlay for title with its rows; the frontend takes it over and draws its own screen.
func openReport(ctx sdk.Context, title string, p rowtext.Paint, rows []string) error {
	_, err := ctx.Custom(&reportScreen{title: title, p: p, rows: rows}, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(screenWidth + borderCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", title, err)
	}

	return nil
}

// notice prints a report screen as a notice, for sessions without a UI.
func notice(ctx sdk.Context, title string, rows []string) {
	ctx.Notify(title+"\n"+strings.Join(rows, "\n"), "info")
}
