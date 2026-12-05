package chat

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// hintMark tags the hint row inside toolLines so it can be painted on its own.
const hintMark = "\x00"

// clickMarker is the text every expand hint carries.
const clickMarker = "[click or space to expand]"

// mainArguments are the argument names that head a tool header, in order of preference.
//
//nolint:gochecknoglobals // read-only table
var mainArguments = []string{
	"command", "path", "file_path", "pattern", "query", "url", "file", "name",
}

// toolLines draws one card: `● Name main (k=v)`, a blank row and the output on a faint block.
func (c *Chat) toolLines(id string, card fe.ToolCard, width int) []string {
	if c.isCompact(card) {
		return c.compactLines(id, card, width)
	}

	inner := max(1, width-messagePad)
	fg := c.fgFor(id)
	lines := []string{c.toolHeader(card, inner, fg)}

	body := toolBody(card)
	if len(body) == 0 {
		return prefixed(lines, strings.Repeat(" ", messagePad))
	}

	if !c.expanded[id] && !card.Expanded {
		kept, hidden := collapse(body, limit(c.toolRows))
		if hidden > 0 {
			body = append(slices.Clone(kept), hintMark+hiddenHint(hidden))
		}
	}

	lines = append(lines, "")
	blockWidth := max(1, inner-messagePad)

	for _, row := range body {
		if text, isHint := strings.CutPrefix(row, hintMark); isHint {
			row = fit(" "+text, blockWidth)
			lines = append(lines, strings.Repeat(" ", messagePad)+c.hint(row, blockWidth, fg))

			continue
		}

		row = fit(" "+row, blockWidth)
		lines = append(lines, strings.Repeat(" ", messagePad)+c.box(style.FgSubtle, row, blockWidth))
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// fit cuts row to width with an ellipsis, unless only trailing blanks (a renderer's padding) overflow.
func fit(row string, width int) string {
	if ansi.StringWidth(strings.TrimRight(ansi.Strip(row), " ")) <= width {
		return ansi.Truncate(row, width, "")
	}

	return ansi.Truncate(row, width, "…")
}

// fgFor is the painter for a card's text: shifted while the pointer is on the card.
func (c *Chat) fgFor(id string) func(style.Token, string) string {
	if c.hover == id {
		return c.palette.FgHover
	}

	return c.palette.Fg
}

func (c *Chat) toolHeader(card fe.ToolCard, width int, fg func(style.Token, string) string) string {
	prefix := c.toolIcon(card.Status) + " " + fg(style.Info, toolTitle(card.Name)) + " "
	room := max(0, width-ansi.StringWidth(ansi.Strip(prefix)))
	params := ansi.Truncate(toolParams(card), room, "…")

	return prefix + fg(style.FgSubtle, params)
}

// hint is the expand hint row, on the faint block like the body.
func (c *Chat) hint(row string, width int, fg func(style.Token, string) string) string {
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	return c.palette.Bg(style.BgLeastVisible, fg(style.FgSubtle, row)+filler)
}

// clickRows are the rows of a drawn entry that toggle it: a tool card's header, and any expand hint.
func clickRows(node fe.Node, lines []string) []int {
	var rows []int

	card, isCard := node.(fe.ToolCard)
	if isCard && len(toolBody(card)) > 0 {
		rows = append(rows, 0)
	}

	if _, notice := node.(fe.Lines); notice {
		return rows // a skill's expansion comes from PiG's node, not from the list
	}

	for i, line := range lines {
		if i > 0 && strings.Contains(line, clickMarker) {
			rows = append(rows, i)
		}
	}

	return rows
}

func (c *Chat) toolIcon(status fe.ToolStatus) string {
	switch status {
	case fe.ToolDone:
		return c.palette.Fg(style.Success, style.ToolSuccess)
	case fe.ToolError:
		return c.palette.Fg(style.Error, style.ToolError)
	case fe.ToolCancelled:
		return c.palette.Fg(style.FgMoreSubtle, style.ToolPending)
	case fe.ToolPending, fe.ToolRunning:
		fallthrough
	default:
		return c.palette.Fg(style.SuccessMostSubtle, style.ToolPending)
	}
}

// toolParams is `main (k=v, ...)` from the arguments, or PiG's own header while they are still streaming in.
func toolParams(card fe.ToolCard) string {
	if card.Arguments == nil {
		return card.Header
	}

	if todos, ok := card.Arguments["todos"].([]any); ok && card.Name == "todo" {
		return todoParams(todos)
	}

	main := ""
	mainKey := ""

	for _, key := range mainArguments {
		if value, ok := card.Arguments[key]; ok {
			main, mainKey = scalar(value), key

			break
		}
	}

	var rest []string

	for key, value := range card.Arguments {
		if key != mainKey {
			rest = append(rest, key+"="+scalar(value))
		}
	}

	slices.Sort(rest)

	switch {
	case len(rest) == 0:
		return main
	case main == "":
		return "(" + strings.Join(rest, ", ") + ")"
	default:
		return main + " (" + strings.Join(rest, ", ") + ")"
	}
}

func scalar(value any) string {
	if value == nil {
		return ""
	}

	text := fmt.Sprint(value)

	return strings.Join(strings.Fields(text), " ")
}

// toolBody is the rows as plain text: the result a tool's renderer drew (the crush extension's bodies) when there is
// one, else PiG's output. Tabs and carriage returns are resolved and no trailing blank row is kept.
func toolBody(card fe.ToolCard) []string {
	text := cmp.Or(strings.Join(card.Result, "\n"), card.Output)
	text = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(text)
	text = strings.TrimRight(text, "\n ")

	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// toolTitles are Crush's names for the tools it shares with PiG.
//
//nolint:gochecknoglobals // read-only table
var toolTitles = map[string]string{
	toolRead:          "View",
	toolFind:          "Glob",
	"ls":              "List",
	"web_fetch":       "Fetch",
	"web_search":      "Search",
	"lsp_diagnostics": "Diagnostics",
	"todo":            "To-Do",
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
		text += " · " + current
	}

	return text
}

func titleCase(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return name
	}

	runes[0] = unicode.ToUpper(runes[0])

	return string(runes)
}
