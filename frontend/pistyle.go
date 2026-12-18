package frontend

// The Pi look's footer, picked with TRUFFLE_STYLE=pi. A prototype, not part of the shipped frontend.

import (
	"fmt"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

// piFooter is Pi's two footer rows: the folder and branch over the usage and context, with the model on the right.
// Truffle's own state, the mode and what runs, sits on the right of the first row.
//
//nolint:funlen,cyclop,gocognit // one branch per case it draws
func (s *session) piFooter(foot fe.Footer, width int) []string {
	p := s.palette
	live := s.live.view()
	dim := func(text string) string { return p.Fg(style.TextSubtle, text) }

	where := foot.Cwd
	if foot.GitBranch != "" {
		where += " (" + foot.GitBranch + ")"
	}

	if foot.SessionName != "" {
		where += " • " + foot.SessionName
	}

	right1 := ""
	if !piFrame {
		right1 = p.Fg(style.TextSubtle, "mode ") + p.Fg(style.Accent, sidebar.Mode(live))
	}

	room1 := max(0, width-ansi.StringWidth(ansi.Strip(right1))-2) //nolint:mnd // the gap before the right side
	row1 := sidebar.Pad(dim(ansi.Truncate(where, room1, "…")), right1, width)

	f, _ := live.Streaming.Apply(foot, nil)
	u := f.UsageTotals

	var stats []string
	if u.Input > 0 || u.Output > 0 {
		stats = append(stats, "↑"+format.Tokens(u.Input), "↓"+format.Tokens(u.Output))
	}

	if u.CacheRead > 0 {
		stats = append(stats, "R"+format.Tokens(u.CacheRead))
	}

	if u.Cost > 0 || f.UsingSubscription {
		stats = append(stats, fmt.Sprintf("$%.3f", u.Cost))
	}

	left := dim(strings.Join(stats, " "))

	if c := f.ContextUsage; !c.Unknown && c.ContextWindow > 0 {
		ctx := fmt.Sprintf("%.1f%%/%s", c.Percent, format.Tokens(c.ContextWindow))
		if f.AutoCompact {
			ctx += " (auto)"
		}

		token := style.TextSubtle
		if c.Percent > 70 { //nolint:mnd // Pi's warning threshold
			token = style.Warning
		}

		if left != "" {
			left += " "
		}

		left += p.Fg(token, ctx)
	}

	model := foot.Model
	if foot.Provider != "" {
		model = "(" + foot.Provider + ") " + model
	}

	if foot.ThinkingLevel != "" && foot.ThinkingLevel != thinkingOff {
		model += " • " + foot.ThinkingLevel
	}

	return []string{row1, sidebar.Pad(left, dim(model), width)}
}
