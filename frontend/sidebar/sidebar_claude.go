package sidebar

import (
	"strings"

	"github.com/8-six/pig-crush/frontend/style"
)

// Claude is crush-claude-agent's state as it publishes it (docs/claude.md): the plan of the Claude Code login, "" while
// it is unknown, fast mode, and the session's account profile, "" for Claude Code's default login.
type Claude struct {
	Plan    string `json:"plan,omitempty"`
	Fast    bool   `json:"fast"`
	Account string `json:"account,omitempty"`
}

// claudeRows are the login and session state of the Claude Code bridge: the account with its plan, a green dot when the
// plan is known (the login answered) and a dim one when it is not, then fast mode.
func claudeRows(p style.Palette, c *Claude, width int) []string {
	account := c.Account
	if account == "" {
		account = "default login"
	}

	plan, dot := "plan unknown", style.FgSubtle
	if c.Plan != "" {
		plan, dot = strings.ToUpper(c.Plan[:1])+c.Plan[1:], style.Success
	}

	fast := "off"
	if c.Fast {
		fast = "on"
	}

	return []string{
		row{icon: p.Fg(dot, style.StatusDot), title: account, desc: plan}.render(p, width),
		row{title: "fast mode", desc: fast}.render(p, width),
	}
}
