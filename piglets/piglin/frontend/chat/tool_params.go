package chat

import (
	"cmp"
	"fmt"
	"strings"
	"unicode"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// mainArguments are the argument names that head a tool header, in order of preference.
var mainArguments = []string{ //nolint:gochecknoglobals // read-only table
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

	return strings.TrimSpace(action + " " + shortID(target))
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
		fields, _ := raw.(map[string]any)

		switch fields["status"] {
		case todoCompleted:
			done++
		case todoInProgress:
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

// toolTitles are Crush's names for the tools it shares with PiG.
var toolTitles = map[string]string{ //nolint:gochecknoglobals // the one display-name map
	toolRead: "Read", toolFind: "Find", "ls": "List", toolGrep: "Grep", toolBash: "Bash",
	toolEdit: "Edit", toolWrite: "Write", "lsp_diagnostics": "Diagnostics", toolTodo: "To-Do",
	toolCompress: "Compress", toolAgent: agentTitle, toolLegacyAgent: agentTitle,
	"crush_agent_status": agentTitle, "crush_agent_steer": agentTitle, "crush_agent_stop": agentTitle,
}

// toolTitle is the header name: Crush's where it has one, else the tool name with words capitalised.
func toolTitle(name string) string {
	if title, ok := toolTitles[name]; ok {
		return title
	}

	words := strings.Fields(strings.ReplaceAll(name, "_", " "))
	for i, word := range words {
		words[i] = titleCase(word)
	}

	return strings.Join(words, " ")
}

// toolIcons are the tools with a picture of their own; every other one has the general picture.
var toolIcons = map[string]icon.Icon{ //nolint:gochecknoglobals // a constant table
	toolBash: icon.Shell, toolRead: icon.Read, "ls": icon.Folder, toolFind: icon.Search, toolGrep: icon.Search,
	toolEdit: icon.Edit, toolWrite: icon.Edit, toolTodo: icon.Todo, toolAsk: icon.Question, toolAgent: icon.Agent,
	toolLegacyAgent: icon.Agent, "crush_agent_status": icon.Agent, "crush_agent_steer": icon.Agent,
	"crush_agent_stop": icon.Agent, "web_search": icon.Web, "web_fetch": icon.Web, "fetch": icon.Web,
}

// toolIcon is the picture before a tool's name.
func toolIcon(name string) icon.Icon {
	if picture, ok := toolIcons[name]; ok {
		return picture
	}

	return icon.Tool
}

func titleCase(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return name
	}

	runes[0] = unicode.ToUpper(runes[0])

	return string(runes)
}
