package chat

import (
	"strings"
	"unicode"
)

// toolTitles are Crush's names for the tools it shares with PiG.
//
//nolint:gochecknoglobals // read-only table
var toolTitles = map[string]string{
	toolRead:             "View",
	toolFind:             "Glob",
	"ls":                 "List",
	"web_fetch":          "Fetch",
	"web_search":         "Search",
	"lsp_diagnostics":    "Diagnostics",
	toolTodo:             "To-Do",
	toolCompress:         "Compress",
	toolAgent:            agentTitle,
	toolLegacyAgent:      agentTitle,
	"crush_agent_status": agentTitle,
	"crush_agent_steer":  agentTitle,
	"crush_agent_stop":   agentTitle,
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

func titleCase(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return name
	}

	runes[0] = unicode.ToUpper(runes[0])

	return string(runes)
}
