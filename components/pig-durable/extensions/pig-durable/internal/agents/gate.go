package agents

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/cast"
	"github.com/8-six/piglin/extensions/pig-durable/internal/mode"
	"github.com/8-six/piglin/extensions/pig-durable/internal/permission"
	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

// checkToolCall applies the base rules and the active mode, or the handoff policy in a child session.
func (a *agents) checkToolCall(ctx sdk.Context, data map[string]any) (any, error) {
	tool := cast.As[string](data["toolName"])
	input := cast.As[map[string]any](data["input"])

	child := a.childOf(ctx)
	if child != nil {
		return a.checkChild(ctx.Cwd(), child, tool, input), nil
	}

	a.touch(ctx)

	base, fresh, err := a.baseConfig()
	if err != nil && fresh && ctx.HasUI() {
		ctx.Notify("permissions: "+err.Error()+"; the base rules are ignored until the file is fixed", "warning")
	}

	var current *mode.Mode
	if m, ok := a.primary.Current(); ok {
		current = &m
	}

	decision := mainDecision(base, current, ctx.Cwd(), tool, input)

	switch decision.Action {
	case permission.Deny:
		return block(denyReason(tool, decision)), nil

	case permission.Ask:
		return a.askUser(ctx, tool, input, decision)

	case permission.Allow:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	return nil, nil //nolint:nilnil // a nil result lets the call through
}

// mainPolicy is the base rules tightened by the active mode.
func mainPolicy(base permission.Config, m *mode.Mode) permission.Policy {
	policy := base.BasePolicy()
	if m != nil {
		return policy.Intersect(m.Permission).Intersect(m.ToolPolicy)
	}

	return policy
}

// mainDecision applies yolo mode: ask becomes allow, deny stays.
func mainDecision(
	base permission.Config, m *mode.Mode, cwd, tool string, input map[string]any,
) permission.Decision {
	d := mainPolicy(base, m).Evaluate(cwd, tool, input)
	if base.Enabled && base.Yolo && d.Action == permission.Ask {
		d.Action = permission.Allow
	}

	return d
}

// askUser puts an ask decision to the user; a nil result allows the call.
func (a *agents) askUser(
	ctx sdk.Context, tool string, input map[string]any, decision permission.Decision,
) (any, error) {
	sessionID, _ := ctx.SessionManager().GetSessionID()
	grants := permission.Grants(tool, decision)

	if a.granted(sessionID, grants) {
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	if !ctx.HasUI() {
		return block("The " + tool + " call needs approval and there is nobody to ask. Ask the user in chat."), nil
	}

	title := permission.Title(tool, decision.Subject, ruleText(decision))
	if preview := permission.Preview(tool, input); preview != "" {
		title += "\n" + preview
	}

	verdict, choice := prompt(ctx, tool, title)
	if choice == permission.AllowSession {
		a.grant(sessionID, grants)
	}

	return verdict, nil
}

// prompt asks until the user answers and returns the verdict, nil to allow the call, with the choice behind it.
func prompt(ctx sdk.Context, tool, title string) (verdict any, choice string) {
	for {
		answer, ok, err := ctx.Select(title, permission.Choices)
		if err != nil {
			return block("The approval dialog failed: " + err.Error()), "" // fail closed
		}

		if choice = cast.As[string](answer); !ok {
			return block(denial(tool, "")), ""
		}

		switch choice {
		case permission.AllowOnce, permission.AllowSession:
			return nil, choice
		case permission.DenyReason:
			reason, sent, err := ctx.Input("Why deny this "+tool+" call?", "Tell the agent what to do instead")
			if err != nil || sent {
				return block(denial(tool, cast.As[string](reason))), choice
			}
			// Leaving the field goes back to the choices.
		default:
			return block(denial(tool, "")), choice
		}
	}
}

// denial tells the model that the user refused a call, with their reason when they gave one.
func denial(tool, reason string) string {
	if reason = strings.TrimSpace(reason); reason != "" {
		return "The user denied this " + tool + " call: " + reason
	}

	return "The user denied this " + tool + " call. Ask them how to proceed instead of retrying."
}

// granted reports whether the user allowed every one of grants for the rest of the session.
func (a *agents) granted(sessionID string, grants []string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return !slices.ContainsFunc(grants, func(g string) bool { return !a.grants[sessionID][g] })
}

// grant remembers "Allow for this session" for each of grants.
func (a *agents) grant(sessionID string, grants []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.grants == nil {
		a.grants = map[string]map[string]bool{}
	}

	if a.grants[sessionID] == nil {
		a.grants[sessionID] = map[string]bool{}
	}

	for _, g := range grants {
		a.grants[sessionID][g] = true
	}
}

// checkChild applies the handoff policy, with ask as deny, and the depth limit. nil allows the call.
func (a *agents) checkChild(cwd string, child *subagent.Handoff, tool string, input map[string]any) any {
	if slices.Contains(subagent.ToolNames, tool) && child.Depth > a.settingsNow().Subagents.MaxDepth {
		return block("Subagents cannot start or control subagents (pig-agents subagents.maxDepth).")
	}

	decision := child.Policy.Evaluate(cwd, tool, input)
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

// unattendedDenyReason tells the model why a child's call was blocked and not to work around it; ask becomes deny.
func unattendedDenyReason(tool string, d permission.Decision) string {
	if d.Action == permission.Ask {
		return fmt.Sprintf("Blocked: %s needs the user's approval (%s) and nobody can answer here. "+
			"Report that this step needs approval instead of working around it.", tool, ruleText(d))
	}

	return denyReason(tool, d)
}

// denyReason tells the model why a call was blocked: the rule's reason when it has one, else the rule text.
func denyReason(tool string, d permission.Decision) string {
	if d.Rule != nil && d.Rule.Reason != "" {
		return "Permission denied for " + tool + ": " + d.Rule.Reason
	}

	return "Permission denied for " + tool + " by rule " + ruleText(d) + ". Do not retry it."
}

// ruleText is the rule that decided d as "tool" or "tool pattern", "*" when none matched.
func ruleText(d permission.Decision) string {
	if d.Rule == nil {
		return "*"
	}

	if d.Rule.Pattern == "" {
		return d.Rule.Tool
	}

	return d.Rule.Tool + " " + d.Rule.Pattern
}
