package bridge

import (
	"maps"
	"slices"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/promptcapture"
)

// Event entry points the extension forwards from PiG (index.ts default export).

// promptOptions are the pi prompt options stashed at before_agent_start.
type promptOptions struct {
	input promptcapture.Input
	// selectedTools is nil when the options named none (every tool counts as selected).
	selectedTools []string
	hasSelected   bool
}

// parsePromptOptions reads systemPromptOptions.
func parsePromptOptions(options map[string]any) *promptOptions {
	if options == nil {
		return nil
	}

	p := &promptOptions{
		input: promptcapture.Input{Custom: str(options["customPrompt"]), Append: str(options["appendSystemPrompt"])},
	}
	p.input.ContextFiles = parseContextFiles(options["contextFiles"])
	p.input.Skills = parseSkills(options["skills"])
	p.input.Sections = parseSections(options["sections"])
	p.selectedTools, p.hasSelected = parseSelectedTools(options["selectedTools"])

	return p
}

func parseContextFiles(value any) []promptcapture.ContextFile {
	switch files := value.(type) {
	case []promptcapture.ContextFile:
		return files
	case []any:
		var out []promptcapture.ContextFile

		for _, raw := range files {
			f := obj(raw)
			out = append(out, promptcapture.ContextFile{Path: str(f[keyPath]), Content: str(f[keyContent])})
		}

		return out
	default:
		return nil
	}
}

func parseSkills(value any) []map[string]any {
	switch skills := value.(type) {
	case []map[string]any:
		return skills
	case []any:
		var out []map[string]any

		for _, raw := range skills {
			if s := obj(raw); s != nil {
				out = append(out, s)
			}
		}

		return out
	default:
		return nil
	}
}

func parseSections(value any) []promptcapture.Section {
	switch sections := value.(type) {
	case []promptcapture.Section:
		return sections
	case map[string]string:
		var out []promptcapture.Section

		for _, name := range slices.Sorted(maps.Keys(sections)) {
			out = append(out, promptcapture.Section{Name: name, Text: sections[name]})
		}

		return out
	case map[string]any:
		var out []promptcapture.Section

		for _, name := range sortedKeys(sections) {
			out = append(out, promptcapture.Section{Name: name, Text: str(sections[name])})
		}

		return out
	default:
		return nil
	}
}

// parseSelectedTools returns the selected tool names and whether the options named any list at all.
func parseSelectedTools(value any) (tools []string, named bool) {
	switch selected := value.(type) {
	case []string:
		return selected, true
	case []any:
		for _, t := range selected {
			tools = append(tools, str(t))
		}

		return tools, true
	default:
		return nil, false
	}
}

// recordSystemPrompt keys the prompt pi rendered, with the stashed options, at one capture boundary.
func (b *Bridge) recordSystemPrompt(source, systemPrompt string, options *promptOptions) {
	if systemPrompt == "" {
		return
	}

	var in promptcapture.Input
	if options != nil {
		in = options.input
		// Skills are read through the read tool; with it deselected there is no way to load them.
		if options.hasSelected && !slices.Contains(options.selectedTools, "read") {
			in.Skills = nil
		}
	}

	b.captures.Record(systemPrompt, in, source)
}

func (b *Bridge) stashedPromptOptions() *promptOptions {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.lastPromptOptions
}

func (b *Bridge) recordHostPrompt(host Host, source string) {
	prompt, err := host.SystemPrompt()
	if err != nil {
		b.debugf("%s: cannot read the system prompt: %v", source, err)

		return
	}

	b.recordSystemPrompt(source, prompt, b.stashedPromptOptions())
}
