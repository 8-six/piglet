package crushagents

import (
	"fmt"
	"slices"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// checkToolCall enforces permission rules. In a subagent it applies the run's policy from the handoff, with ask as
// deny; in the main session it applies the active mode's rules (crush's permission gate applies the settings' rules),
// and asks the user where a rule says ask.
func (a *agents) checkToolCall(ctx sdk.Context, data map[string]any) (any, error) {
	tool := cast.As[string](data["toolName"])
	input := cast.As[map[string]any](data["input"])

	child := a.childOf(ctx)
	if child != nil {
		return a.checkChild(child, tool, input), nil
	}

	a.touch(ctx)

	// The settings' rules for the main session are crush's permission gate; only the active mode's apply here.
	m, ok := a.primary.Current()
	if !ok {
		return nil, nil //nolint:nilnil // no mode, nothing to enforce
	}

	decision := m.Permission.Intersect(m.ToolPolicy).Evaluate(tool, input)

	switch decision.Action {
	case permission.Deny:
		return block(denyReason(decision)), nil

	case permission.Ask:
		return a.askUser(ctx, tool, decision)

	case permission.Allow:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	return nil, nil //nolint:nilnil // a nil result lets the call through
}

// askUser puts an ask decision to the user; a nil result allows the call.
func (a *agents) askUser(ctx sdk.Context, tool string, decision permission.Decision) (any, error) {
	if !ctx.HasUI() {
		return block(unattendedDenyReason(tool, decision)), nil
	}

	subject := decision.Subject
	if subject == "" {
		subject = "(no arguments)"
	}

	sessionID, _ := ctx.SessionManager().GetSessionID()
	grant := permission.Grant(decision)

	if a.granted(sessionID, grant) {
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	answer, ok, err := ctx.Select(permission.Title(tool, subject, ruleText(decision)), permission.Choices)
	if err != nil {
		return nil, err
	}

	choice := cast.As[string](answer)

	switch {
	case ok && choice == permission.AllowSession:
		a.grant(sessionID, grant)
	case ok && choice == permission.AllowOnce:
	default:
		return block("The user declined this " + tool + " call. Ask them how to proceed instead of retrying."), nil
	}

	return nil, nil //nolint:nilnil // a nil result lets the call through
}

// granted reports whether the user allowed grant for the rest of the session.
func (a *agents) granted(sessionID, grant string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return grant != "" && a.grants[sessionID][grant]
}

// grant remembers "Allow for this session" for the rule behind grant.
func (a *agents) grant(sessionID, grant string) {
	if grant == "" {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.grants == nil {
		a.grants = map[string]map[string]bool{}
	}

	if a.grants[sessionID] == nil {
		a.grants[sessionID] = map[string]bool{}
	}

	a.grants[sessionID][grant] = true
}

// checkChild applies a subagent's handoff policy, ask counting as deny, and the depth limit on the agent tools; nil
// allows the call.
func (a *agents) checkChild(child *subagent.Handoff, tool string, input map[string]any) any {
	if slices.Contains(subagent.ToolNames, tool) && child.Depth > a.settingsNow().Subagents.MaxDepth {
		return block("Subagents cannot start or control subagents (crush-agents subagents.maxDepth).")
	}

	decision := child.Policy.Evaluate(tool, input)
	if decision.Action.Unattended() == permission.Deny {
		return block(unattendedDenyReason(tool, decision))
	}

	return nil
}

// block is a tool_call result that blocks the call with reason.
func block(reason string) map[string]any {
	return map[string]any{"block": true, "reason": reason}
}

func denyAll() permission.Policy {
	rule := permission.Rule{Tool: "*", Action: permission.Deny, Source: "unreadable handoff"}

	return permission.Policy{Rules: []permission.Rule{rule}}
}

// denyReason tells the model why a call was blocked and not to work around it.
func unattendedDenyReason(tool string, d permission.Decision) string {
	if d.Action == permission.Ask {
		return fmt.Sprintf("Blocked: %s needs the user's approval (%s) and nobody can answer here. "+
			"Report that this step needs approval instead of working around it.", tool, ruleText(d))
	}

	return denyReason(d)
}

func denyReason(d permission.Decision) string {
	return fmt.Sprintf("Blocked by permission rule %s. Do not retry or work around it.", ruleText(d))
}

func ruleText(d permission.Decision) string {
	if d.Rule == nil {
		return "(none)"
	}

	text := d.Rule.Tool

	if d.Rule.Pattern != "" {
		text += " " + d.Rule.Pattern
	}

	return fmt.Sprintf("%q from %s", text, d.Rule.Source)
}
