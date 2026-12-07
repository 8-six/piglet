package crush

import (
	"slices"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

// prompt is what the session's prompt is made of, read from PiG.
type prompt struct {
	text        string
	tools       []tool
	skills      []skillRef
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

// mcps counts the active tools of each MCP server, by name.
func (p prompt) mcps() []mcpState {
	counts := map[string]int{}

	for _, t := range p.tools {
		if t.Active && t.MCP {
			counts[mcpServer(t.Name, t.Source)]++
		}
	}

	out := make([]mcpState, 0, len(counts))
	for name, n := range counts {
		out = append(out, mcpState{Name: name, Tools: n})
	}

	slices.SortFunc(out, func(a, b mcpState) int { return strings.Compare(a.Name, b.Name) })

	return out
}

// readPrompt gathers the prompt parts from PiG; whatever PiG cannot give stays empty.
func readPrompt(ctx sdk.Context) prompt {
	var p prompt

	p.text, _ = ctx.GetSystemPrompt()

	opts, err := ctx.GetSystemPromptOptions()
	if err == nil {
		for _, skill := range opts.Skills {
			p.skills = append(p.skills, skillRef{Name: skill.Name, Path: skill.FilePath})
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
