package promptcapture

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// ProjectPromptCapture builds the append text for Claude Code from capture.
func ProjectPromptCapture(capture *Capture, readTool string, debugLogPath string) (appendText string, err error) {
	//nolint:revive // the shape follows the reference
	defer capture.lock()()

	return projectCapture(capture, readTool, debugLogPath, map[*Capture]bool{})
}

// lock takes the registry mutex and returns the unlock; a hand-built Capture has none.
func (c *Capture) lock() func() {
	if c.mu == nil {
		return func() {}
	}

	c.mu.Lock()

	return c.mu.Unlock
}

// utf16Len is JavaScript's String.prototype.length, which the diagnostic texts report.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= firstAstralRune {
			n++
		}
	}

	return n
}

//nolint:cyclop,funlen,gocognit // port of the reference; its control flow stays comparable
func projectCapture(capture *Capture, readTool, debugLogPath string, visiting map[*Capture]bool) (string, error) {
	if visiting[capture] {
		return "", errCyclic
	}

	visiting[capture] = true
	defer delete(visiting, capture)

	inheritedSkillPaths := map[string]bool{}

	for _, edge := range capture.Inherited {
		for _, skill := range collectPromptSkills(edge.Parent) {
			path, _ := skill["filePath"].(string)
			inheritedSkillPaths[path] = true
		}
	}

	ownSkillPaths := map[string]bool{}

	var ownSkills []map[string]any

	for _, skill := range capture.Skills {
		path, _ := skill["filePath"].(string)
		if skillHidden(skill) || inheritedSkillPaths[path] || ownSkillPaths[path] {
			continue
		}

		ownSkillPaths[path] = true

		ownSkills = append(ownSkills, skill)
	}

	custom, err := projectCustom(capture, readTool, debugLogPath, visiting)
	if err != nil {
		return "", err
	}

	var parts []promptPart

	files := make([]map[string]any, len(capture.ContextFiles))
	for i, f := range capture.ContextFiles {
		files[i] = map[string]any{"path": f.Path, "content": f.Content}
	}

	if context, ok := convert.FormatProjectContext(files); ok {
		parts = append(parts, promptPart{"the project context block", context})
	}

	if skills, ok := convert.RenderSkillsBlock(ownSkills, readTool); ok {
		parts = append(parts, promptPart{"the skills block", skills})
	}

	if custom != "" {
		parts = append(parts, promptPart{"the custom prompt", custom})
	}

	if capture.Append != "" {
		parts = append(parts, promptPart{"the appended instructions", capture.Append})
	}
	// Pi's builder renders custom sections last, after cwd — the one built-in section with nothing portable to forward
	// — so they follow the append here.
	for _, s := range capture.Sections {
		if s.Text == "" {
			continue
		}

		parts = append(parts, promptPart{"the " + s.Name + " section", "<" + s.Name + ">\n" + s.Text + "\n</" + s.Name + ">"})
	}

	err = assertSendablePrompt(parts, capture, debugLogPath)
	if err != nil {
		return "", err
	}

	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.text
	}

	return strings.Join(texts, "\n\n"), nil
}

func assertSendablePrompt(parts []promptPart, capture *Capture, debugLogPath string) error {
	var findings []string

	for _, p := range parts {
		for _, marker := range append([]string{PiPreamble}, PigHarnessTexts...) {
			if offset := harnessAtLineStart(p.text, marker); offset != -1 {
				findings = append(
					findings,
					fmt.Sprintf(
						"pi's preamble (\"%s\") in %s, at offset %d of %d chars",
						marker,
						p.label,
						utf16Len(p.text[:offset]),
						utf16Len(p.text),
					),
				)
			}
		}
		// The pair has to co-occur in one part; the two phrases split across parts are not detected.
		both := true
		for _, trigger := range anthropicThirdPartyTriggers {
			both = both && strings.Contains(p.text, trigger)
		}

		if both {
			findings = append(findings, strings.Join(anthropicThirdPartyTriggers, " and ")+" in "+p.label)
		}
	}

	if len(findings) == 0 {
		return nil
	}

	source := capture.Source
	if source == "" {
		source = "unknown"
	}

	lines := []string{
		"prompt-capture: refusing to send this prompt. Claude Code's Anthropic path reads a request",
		"  carrying pi's harness, or the phrase pair its subscription gate rejects, as a third-party",
		"  app: it fails with 400 or is billed as extra usage.",
	}
	for _, f := range findings {
		lines = append(lines, "  Found: "+f+".")
	}

	lines = append(lines,
		fmt.Sprintf("  Capture: %s, %d inherited capture(s) substituted.", source, len(capture.Inherited)),
		"  If this came from an inherited pi prompt, see README \"Compatibility with other extensions\".",
		"  If it is your own text, reword or remove it. CLAUDE_BRIDGE_DEBUG=1 writes the full prompt to",
		"  "+debugLogPath+".")

	//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
	return errors.New(strings.Join(lines, "\n"))
}

// harnessAtLineStart is the offset of marker at the start of a line, or -1.
func harnessAtLineStart(text, marker string) int {
	for from := 0; from <= len(text); {
		i := strings.Index(text[from:], marker)
		if i < 0 {
			return -1
		}

		offset := from + i
		if offset == 0 || text[offset-1] == '\n' {
			return offset
		}

		from = offset + len(marker)
	}

	return -1
}

func projectCustom(capture *Capture, readTool, debugLogPath string, visiting map[*Capture]bool) (string, error) {
	if capture.Custom == "" || len(capture.Inherited) == 0 {
		return capture.Custom, nil
	}

	var result strings.Builder

	cursor := 0
	for _, edge := range capture.Inherited {
		_, _ = result.WriteString(capture.Custom[cursor:edge.Start])

		projected, err := projectCapture(edge.Parent, readTool, debugLogPath, visiting)
		if err != nil {
			return "", err
		}

		_, _ = result.WriteString(projected)

		cursor = edge.End
	}

	_, _ = result.WriteString(capture.Custom[cursor:])

	return result.String(), nil
}

// firstAstralRune is the first rune that JavaScript counts as two UTF-16 units.
const firstAstralRune = 0x10000

func collectPromptSkills(capture *Capture) []map[string]any {
	var result []map[string]any

	seenPaths := map[string]bool{}
	visited := map[*Capture]bool{}

	var visit func(*Capture)

	visit = func(node *Capture) {
		if visited[node] {
			return
		}

		visited[node] = true
		for _, edge := range node.Inherited {
			visit(edge.Parent)
		}

		for _, skill := range node.Skills {
			path, _ := skill["filePath"].(string)
			if skillHidden(skill) || seenPaths[path] {
				continue
			}

			seenPaths[path] = true

			result = append(result, skill)
		}
	}
	visit(capture)

	return result
}

func skillHidden(skill map[string]any) bool {
	hidden, _ := skill["disableModelInvocation"].(bool)

	return hidden
}

// promptPart is one piece of the append, named so a refusal can say where it found the text.
type promptPart struct{ label, text string }
