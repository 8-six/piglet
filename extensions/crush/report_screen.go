package crush

import (
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

const (
	screenWidth = 66  // a report screen's width, border excluded
	notifyWidth = 100 // the width reports are drawn at when there is no dialog
	borderCells = 2
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// reportScreen is the extension's report overlay: the frontend replaces it with its own viewer and reads only its
// title row and the "esc close" marker to know which screen opened. The frontend draws the frame, padding, footer and
// scrolling, so this component stays a bare marker. Without a frontend the overlay still closes on its keys.
type reportScreen struct {
	title string
	p     rowtext.Paint
}

// Render draws the title row, a blank row and the close marker the frontend looks for.
func (r *reportScreen) Render(int) []string {
	return []string{r.p.Do(rowtext.TokenAccent, r.title), "", r.p.Do(rowtext.TokenDim, "esc close")}
}

// HandleInput closes the overlay on escape, enter or q.
func (r *reportScreen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	if tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q" {
		return sdk.RemoteComponentResult{Done: true}, nil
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

// openReport opens the report overlay for title; the frontend takes it over and draws the screen.
func openReport(ctx sdk.Context, title string, p rowtext.Paint) error {
	_, err := ctx.Custom(&reportScreen{title: title, p: p}, sdk.RemoteOverlayOptions{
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

// screenCommand opens one screen of the report, or prints it as notices without a UI.
func screenCommand(live *state, title string, rows func(rowtext.Paint, report, int) []string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			r := gather(ctx, live)
			notice(ctx, title, rows(p, r, notifyWidth))

			return nil
		}

		live.write(ctx)

		return openReport(ctx, title, p)
	}
}

// promptsCommand opens the system prompt screen, or prints it as a notice without a UI.
func promptsCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			text := gather(ctx, live).Prompt.text
			notice(ctx, "Prompts", promptRows(p, text, notifyWidth))

			return nil
		}

		live.write(ctx)

		return openReport(ctx, "Prompts", p)
	}
}
