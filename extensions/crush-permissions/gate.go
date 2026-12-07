package crushpermissions

import (
	"fmt"
	"strings"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// The approval dialog's choices, in its order. The frontend draws the dialog as Crush's permission dialog when the
// title is a [Title] and these are its items.
const (
	AllowOnce    = "Allow"
	AllowSession = "Allow for this session"
	DenyCall     = "Deny"
	DenyReason   = "Deny with a reason"
)

// Choices are the approval dialog's items.
func Choices() []string { return []string{AllowOnce, AllowSession, DenyCall, DenyReason} }

// Title is the dialog's title, "Allow bash? git push (rule bash git push*)"; the frontend finds the tool between "Allow
// " and "?", the subject after it and the rule in the trailing parentheses.
func Title(tool, subject, rule string) string {
	if subject == "" {
		subject = "(no arguments)"
	}

	return fmt.Sprintf("Allow %s? %s (rule %s)", tool, subject, rule)
}

// gate decides each tool call of the main session. It holds the approvals given "for this session".
type gate struct {
	path string    // the policy file; "" reads it from the agent directory
	once sync.Once // subscribes the settings page once

	mu      sync.Mutex // guards granted
	granted map[string]bool
}

// toolCall is the tool_call handler: nil lets the call run, a block result stops it with a reason for the model.
func (g *gate) toolCall(ctx sdk.Context, data map[string]any) (any, error) {
	if g.file() == "" {
		return nil, nil //nolint:nilnil // no agent directory, no policy
	}

	policy, err := Load(g.file())
	if err != nil {
		if ctx.HasUI() {
			ctx.Notify("permissions: "+err.Error()+"; every call is allowed until the file is fixed", "warning")
		}

		return nil, nil //nolint:nilnil // a broken file must not stop the session
	}

	tool := text(data["toolName"])
	input, _ := data["input"].(map[string]any) //nolint:revive // a call without input has none

	d := policy.Decide(tool, input)

	if d.Action == Deny {
		return block(denied(tool, d)), nil
	}

	if d.Action == Ask {
		return g.ask(ctx, tool, d)
	}

	return nil, nil //nolint:nilnil // a nil result lets the call run
}

// ask puts the call to the user. With no UI it is denied, fail-closed.
func (g *gate) ask(ctx sdk.Context, tool string, d Decision) (any, error) {
	key := tool + "\x00" + d.Subject
	if g.isGranted(key) {
		return nil, nil //nolint:nilnil // granted for the session
	}

	if !ctx.HasUI() {
		return block("The " + tool + " call needs approval and there is nobody to ask. Ask the user in chat."), nil
	}

	answer, ok, err := ctx.Select(Title(tool, d.Subject, ruleText(d)), Choices())
	if err != nil {
		return block("The approval dialog failed: " + err.Error()), nil //nolint:nilerr // fail closed
	}

	choice, _ := answer.(string) //nolint:revive // a dismissed dialog answers nothing
	if !ok {
		choice = DenyCall
	}

	return g.answered(ctx, tool, key, choice), nil
}

// answered is the tool_call result for the user's choice: nil lets the call run.
func (g *gate) answered(ctx sdk.Context, tool, key, choice string) any {
	switch choice {
	case AllowOnce:
		return nil
	case AllowSession:
		g.grant(key)

		return nil
	case DenyReason:
		reason, given, _ := ctx.Input("Why deny this "+tool+" call?", "Tell the agent what to do instead")
		if text, isText := reason.(string); given && isText && strings.TrimSpace(text) != "" {
			return block("The user denied this " + tool + " call: " + strings.TrimSpace(text))
		}
	default:
	}

	return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying.")
}

// file is the policy file: the one set for a test, else the agent directory's.
func (g *gate) file() string {
	if g.path != "" {
		return g.path
	}

	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return Path(dir)
}

func (g *gate) isGranted(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.granted[key]
}

func (g *gate) grant(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.granted == nil {
		g.granted = map[string]bool{}
	}

	g.granted[key] = true
}

// reset forgets the session's approvals, at the start of another session.
func (g *gate) reset() {
	g.mu.Lock()
	g.granted = nil
	g.mu.Unlock()
}

// denied is the reason a deny gives the model: the rule's own reason, or which rule denied.
func denied(tool string, d Decision) string {
	if d.Rule != nil && d.Rule.Reason != "" {
		return "Permission denied for " + tool + ": " + d.Rule.Reason
	}

	return "Permission denied for " + tool + " by rule " + ruleText(d) + ". Do not retry it."
}

func ruleText(d Decision) string {
	if d.Rule == nil {
		return "*"
	}

	if d.Rule.Pattern == "" {
		return d.Rule.Tool
	}

	return d.Rule.Tool + " " + d.Rule.Pattern
}

// block is a tool_call result that stops the call with reason.
func block(reason string) map[string]any { return map[string]any{"block": true, "reason": reason} }
