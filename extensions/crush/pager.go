package crush

import (
	"fmt"
	"math"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

const (
	screenWidth = 66  // a report screen's width, border excluded
	notifyWidth = 100 // the width reports are drawn at when there is no dialog
	frameRows   = 6   // rows of a report screen besides its body: title, hints, spacing, border
	heightNumer = 4   // a screen takes heightNumer/heightDenom of the terminal's height
	heightDenom = 5
	borderCells = 2
)

// pager is a scrolling report screen: a title, height body rows at a time, a hint line. The frontend draws the frame.
type pager struct {
	title  string
	height int
	body   func(width int) []string
	p      rowtext.Paint
	top    int // first body row shown
}

// Render draws the rows from the scroll position.
func (g *pager) Render(width int) []string {
	body := g.body(max(width, 1))
	hints := "esc close"

	if len(body) > g.height {
		g.top = min(max(g.top, 0), len(body)-g.height)
		body = body[g.top : g.top+g.height]
		hints = "↑↓ scroll " + rowtext.GlyphBullet + " pgup/pgdn page " + rowtext.GlyphBullet + " esc close"
	}

	rows := append([]string{g.p.Do(rowtext.TokenAccent, g.title), ""}, body...)

	return append(rows, "", g.p.Do(rowtext.TokenDim, hints))
}

// HandleInput scrolls, or closes on escape, enter or q.
func (g *pager) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	switch {
	case strings.HasPrefix(data, "\x1b[<"):
	case tui.MatchesKey(data, tui.Key.Up), data == "k":
		g.top--
	case tui.MatchesKey(data, tui.Key.Down), data == "j":
		g.top++
	case tui.MatchesKey(data, tui.Key.PageUp):
		g.top -= g.height
	case tui.MatchesKey(data, tui.Key.PageDown), data == " ":
		g.top += g.height
	case tui.MatchesKey(data, tui.Key.Home), data == "g":
		g.top = 0
	case tui.MatchesKey(data, tui.Key.End), data == "G":
		g.top = math.MaxInt32
	case tui.MatchesKey(data, tui.Key.Escape), tui.MatchesKey(data, tui.Key.Enter), data == "q":
		return sdk.RemoteComponentResult{Done: true}, nil
	default:
	}

	g.top = max(g.top, 0)

	return sdk.RemoteComponentResult{}, nil
}

// show opens a pager over rows, or prints them as a notice without a UI.
func show(ctx sdk.Context, title string, rows func(width int) []string) error {
	if !ctx.HasUI() || ctx.Mode() == "rpc" {
		ctx.Notify(title+"\n"+strings.Join(rows(notifyWidth), "\n"), "info")

		return nil
	}

	height := max(ctx.Height()*heightNumer/heightDenom-frameRows, frameRows)
	pager := &pager{title: title, height: height, body: rows, p: cards.Painter(ctx)}

	_, err := ctx.Custom(pager, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(screenWidth + borderCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", title, err)
	}

	return nil
}

// screenCommand opens one screen of the report, or prints it as notices without a UI.
func screenCommand(live *state, title string, rows func(rowtext.Paint, report, int) []string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		r := gather(ctx, live)
		p := cards.Painter(ctx)

		return show(ctx, title, func(width int) []string { return rows(p, r, width) })
	}
}

// promptsCommand opens the system prompt in a pager.
func promptsCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		text := gather(ctx, live).Prompt.text
		p := cards.Painter(ctx)

		return show(ctx, "Prompts", func(width int) []string { return promptRows(p, text, width) })
	}
}
