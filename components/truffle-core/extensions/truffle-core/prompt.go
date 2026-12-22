package trufflecore

import (
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

// prompt is what the session's prompt is made of, read from PiG.
type prompt struct {
	text        string
	tools       []tool
	skillTokens int
	memory      int // tokens of the context files

	files      []item // the context files, by path
	skillItems []item
}

// tool is one tool the session knows, with what its declaration costs in the prompt.
type tool struct {
	Name, Source string
	Tokens       int
	Active, MCP  bool
	Summary      string // the start of its description
}

// mcpServers is how many MCP servers give the session a tool.
func (p prompt) mcpServers() int {
	servers := map[string]bool{}

	for _, t := range p.tools {
		if t.MCP {
			servers[mcpServer(t.Name, t.Source)] = true
		}
	}

	return len(servers)
}

// readPrompt gathers the prompt parts from PiG; whatever PiG cannot give stays empty.
func readPrompt(ctx sdk.Context) prompt {
	var p prompt

	p.text, _ = ctx.GetSystemPrompt()

	opts, err := ctx.GetSystemPromptOptions()
	if err == nil {
		for _, skill := range opts.Skills {
			tokens := estimate(skill.Name + skill.Description + skill.FilePath)
			p.skillTokens += tokens
			p.skillItems = append(p.skillItems, item{title: skill.Name, text: skill.Description, tokens: tokens})
		}

		for _, file := range opts.ContextFiles {
			tokens := estimate(file.Content)
			p.memory += tokens
			p.files = append(p.files, item{title: file.Path, text: file.Content, tokens: tokens})
		}
	}

	active, _ := ctx.GetActiveTools()
	all, _ := ctx.GetAllTools()

	for _, t := range all {
		source := t.SourceInfo.Source

		p.tools = append(p.tools, tool{
			Name: t.Name, Source: source, Active: slices.Contains(active, t.Name), MCP: isMCP(t.Name, source),
			Tokens: estimate(t.Name + t.Description + string(t.Parameters)), Summary: t.Description,
		})
	}

	return p
}

// estimate is a token count for text.
func estimate(text string) int {
	return (len(text) + stats.CharsPerToken - 1) / stats.CharsPerToken
}

// isMCP reports whether a tool comes from an MCP server, by its name or its source.
func isMCP(name, source string) bool {
	return strings.HasPrefix(name, "mcp__") || strings.Contains(strings.ToLower(source), "mcp")
}

// mcpServer is the server of a tool named "mcp__server__tool", else the tool's source.
func mcpServer(name, source string) string {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return source
	}

	server, _, _ := strings.Cut(rest, "__")

	return server
}
