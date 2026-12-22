package agents

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/cast"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

// checkToolCall enforces permission rules: base permissions.json intersected with the active primary mode in the main
// session, and only the handoff policy in a child session.
func (a *agents) checkToolCall(ctx sdk.Context, data map[string]any) (any, error) {
	tool := cast.As[string](data["toolName"])
	input := cast.As[map[string]any](data["input"])

	child := a.childOf(ctx)
	if child != nil {
		return a.checkChild(child, tool, input), nil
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

	decision := mainDecision(base, current, tool, input)

	switch decision.Action {
	case permission.Deny:
		return block(denyReason(tool, decision)), nil

	case permission.Ask:
		return a.askUser(ctx, tool, decision)

	case permission.Allow:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	return nil, nil //nolint:nilnil // a nil result lets the call through
}

// mainPolicy is the main session's effective policy: the base rules, tightened by the active mode's rules and tool
// list when there is one.
func mainPolicy(base permission.Config, m *mode.Mode) permission.Policy {
	policy := base.BasePolicy()
	if m != nil {
		return policy.Intersect(m.Permission).Intersect(m.ToolPolicy)
	}

	return policy
}

// mainDecision evaluates the main session's policy and applies yolo mode: a final ask becomes allow, while deny stays
// deny.
func mainDecision(
	base permission.Config, m *mode.Mode, tool string, input map[string]any,
) permission.Decision {
	d := mainPolicy(base, m).Evaluate(tool, input)
	if base.Enabled && base.Yolo && d.Action == permission.Ask {
		d.Action = permission.Allow
	}

	return d
}

// askUser puts an ask decision to the user; a nil result allows the call.
func (a *agents) askUser(ctx sdk.Context, tool string, decision permission.Decision) (any, error) {
	sessionID, _ := ctx.SessionManager().GetSessionID()
	grant := permission.Grant(tool, decision)

	if a.granted(sessionID, grant) {
		return nil, nil //nolint:nilnil // a nil result lets the call through
	}

	if !ctx.HasUI() {
		return block("The " + tool + " call needs approval and there is nobody to ask. Ask the user in chat."), nil
	}

	answer, ok, err := ctx.Select(permission.Title(tool, decision.Subject, ruleText(decision)), permission.Choices)
	if err != nil {
		return block("The approval dialog failed: " + err.Error()), nil //nolint:nilerr // fail closed
	}

	choice := cast.As[string](answer)

	switch {
	case ok && choice == permission.AllowOnce:
		return nil, nil //nolint:nilnil // a nil result lets the call through
	case ok && choice == permission.AllowSession:
		a.grant(sessionID, grant)

		return nil, nil //nolint:nilnil // a nil result lets the call through
	case ok && choice == permission.DenyReason:
		return a.denyWithReason(ctx, tool)
	default:
		return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying."), nil
	}
}

// denyWithReason asks why the call is denied and passes the reason to the model.
func (a *agents) denyWithReason(ctx sdk.Context, tool string) (any, error) {
	reason, given, _ := ctx.Input("Why deny this "+tool+" call?", "Tell the agent what to do instead")
	if text, ok := reason.(string); given && ok && strings.TrimSpace(text) != "" {
		return block("The user denied this " + tool + " call: " + strings.TrimSpace(text)), nil
	}

	return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying."), nil
}

// granted reports whether the user allowed grant for the rest of the session.
func (a *agents) granted(sessionID, grant string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return grant != "" && a.grants[sessionID][grant]
}

// grant remembers "Allow for this session" for the tool and subject behind grant.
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
		return block("Subagents cannot start or control subagents (pig-agents subagents.maxDepth).")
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
