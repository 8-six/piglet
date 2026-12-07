package chat

import (
	"cmp"
	"fmt"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/style"
)

// mainArguments are the argument names that head a tool header, in order of preference.
//
//nolint:gochecknoglobals // read-only table
var mainArguments = []string{
	"command", "path", "file_path", "pattern", "query", "url", "file", "name",
}

// toolParams is a short summary, or PiG's own header while arguments are still streaming in.
func toolParams(card fe.ToolCard) string {
	if card.Arguments == nil {
		return card.Header
	}

	if text, ok := summaryParams(card); ok {
		return text
	}

	if card.Name == toolAgent || strings.HasPrefix(card.Name, toolLegacyAgent) {
		return agentParams(card)
	}

	for _, key := range mainArguments {
		if value, ok := card.Arguments[key].(string); ok && value != "" {
			return scalar(value)
		}
	}

	return ""
}

func agentParams(card fe.ToolCard) string {
	action := scalar(card.Arguments["action"])
	if action == "" {
		action = strings.TrimPrefix(card.Name, "crush_agent_")
		if action == card.Name || card.Name == toolLegacyAgent {
			action = "run"
		}
	}

	target := firstOf(scalar(card.Arguments["id"]), scalar(card.Arguments["mode"]))
	if action == "run" {
		target = firstOf(scalar(card.Arguments["mode"]), scalar(card.Arguments["id"]))
	}

	return strings.TrimSpace(action + " " + target)
}

// summaryParams is the header text of the tools whose arguments Crush sums up instead of listing.
func summaryParams(card fe.ToolCard) (string, bool) {
	if todos, ok := card.Arguments["todos"].([]any); ok && card.Name == toolTodo {
		return todoParams(todos), true
	}

	if ids, ok := card.Arguments["tool_call_ids"].([]any); ok && card.Name == toolCompress {
		return compressParams(len(ids)), true
	}

	return "", false
}

// todoParams is Crush's to-do header text: `done/total · task in progress`.
func todoParams(todos []any) string {
	done, current := 0, ""

	for _, raw := range todos {
		fields, _ := raw.(map[string]any) //nolint:revive // other shapes count as pending

		switch fields["status"] {
		case "completed":
			done++
		case "in_progress":
			current = cmp.Or(scalar(fields["activeForm"]), scalar(fields["content"]))
		default:
		}
	}

	text := fmt.Sprintf("%d/%d", done, len(todos))
	if current != "" {
		text += " " + style.DetailSeparator + " " + current
	}

	return text
}

// compressParams is the header text of a compress call: how many tool outputs it replaces.
func compressParams(n int) string {
	if n == 1 {
		return "1 output"
	}

	return fmt.Sprintf("%d outputs", n)
}
