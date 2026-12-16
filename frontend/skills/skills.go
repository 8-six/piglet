// Package skills is the skill viewer and everything that reads a skill: the SKILL.md file, its frontmatter, the table
// and the Markdown body the viewer draws, and the card a skill invocation shows in the chat.
package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/style"
)

const viewPad = 1 // cells between the border and the text

// View is the skill viewer. The zero value is ready; Open fills it.
type View struct {
	dialog.Pane

	name   string
	fields []Field
	body   string

	cacheWidth int
	cache      []string // the rendered content at cacheWidth
}

// Open sets what the viewer shows and scrolls it to the top.
func (v *View) Open(name string, fields []Field, body string) {
	*v = View{name: name, fields: fields, body: body}
}

// Reset drops the rendered content, for a theme change.
func (v *View) Reset() { v.cache, v.cacheWidth = nil, 0 }

//nolint:gochecknoglobals // fixed hints
var viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}

// Render draws the viewer centred in area.
func (v *View) Render(palette style.Palette, md *style.Markdown, theme *fe.Theme, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-viewPad*2)

	if v.cache == nil || v.cacheWidth != text {
		v.cache, v.cacheWidth = v.content(palette, md, theme, text), text
	}

	v.Fit(len(v.cache), height)
	v.Scroll(0)

	shown := v.cache[v.Offset():min(v.Offset()+v.Rows(), v.Total())]
	parts := make([]string, 0, len(shown))

	for _, line := range shown {
		parts = append(parts, strings.Repeat(" ", viewPad)+line)
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Skill " + v.name, Meta: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()), Parts: parts,
		Help: dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y}
}

// Source returns the skill's name and Markdown source when lines carry a skill-invocation view; PiG reports one only
// for components an extension drew.
func Source(lines fe.Lines) (name, content string, ok bool) {
	if lines.View == nil || lines.View.Root.Kind != fe.ViewKindSkillInvocation || lines.View.Root.Text == "" {
		return "", "", false
	}

	return lines.View.Root.Name, lines.View.Root.Text, true
}

// Lines draws a skill as a `▲ name` header over its contents rendered as Markdown at width cells, indented by two.
func Lines(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int, name, content string) []string {
	const pad = "  "

	body, err := md.Render(theme, max(1, width-len(pad)), content)
	if err != nil {
		body = content
	}

	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines)+1)
	out = append(out, palette.Fg(style.Secondary, style.SkillIcon)+" "+palette.Bold(style.FgBase, name))

	for _, line := range lines {
		out = append(out, pad+line)
	}

	return out
}

const (
	tableMinKey  = 4
	tableKeyGap  = 1 // the space dialog.KeyValue puts after the key column
	tableKeyFrac = 3 // the key column is at most 1/3 of the text width
)

// content is the table, the separator and the body, every row no wider than width.
func (v *View) content(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int) []string {
	out := v.table(palette, width)

	if len(v.fields) > 0 {
		out = append(out, palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, width)))
	}

	rendered, err := md.Render(theme, width, v.body)
	if err != nil {
		rendered = v.body
	}

	for line := range strings.SplitSeq(rendered, "\n") {
		out = append(out, ansi.Truncate(line, width, ""))
	}

	return out
}

// table is the frontmatter as a key column and a wrapped value column.
func (v *View) table(palette style.Palette, width int) []string {
	var out []string

	keyWidth := tableMinKey

	for _, f := range v.fields {
		keyWidth = max(keyWidth, ansi.StringWidth(f.Key))
	}

	keyWidth = min(keyWidth, max(tableMinKey, width/tableKeyFrac))
	valueWidth := max(1, width-keyWidth-tableKeyGap)

	for _, f := range v.fields {
		key := ansi.Truncate(f.Key, keyWidth, style.Ellipsis)

		for i, line := range strings.Split(ansi.Wrap(f.Value, valueWidth, ""), "\n") {
			if i == 0 {
				out = append(out, dialog.KeyValue(palette, key, line, keyWidth))

				continue
			}

			label := strings.Repeat(" ", keyWidth+tableKeyGap)
			out = append(out, label+palette.Fg(style.Text, line))
		}
	}

	return out
}

const maxBytes = 1 << 20

var errNoPath = errors.New("the skill has no file path")

// Read returns the text of the SKILL.md at path, at most a mebibyte of it.
func Read(path string) (string, error) {
	if path == "" {
		return "", errNoPath
	}

	file, err := os.Open(path) //nolint:gosec // the path PiG gave the truffle-core extension
	if err != nil {
		return "", fmt.Errorf("read skill: %w", err)
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return "", fmt.Errorf("read skill %s: %w", path, err)
	}

	return string(data), nil
}

// Key is what a key press does in the skill viewer.
type Key int

// The keys the viewer takes.
const (
	KeyNone Key = iota // taken, with no effect (a release, an unknown key)
	KeyClose
	KeyUp
	KeyDown
	KeyPageUp
	KeyPageDown
	KeyTop
	KeyBottom
)

// KeyOf reads input as a key for the viewer, through the same decoder and keymap as every overlay, plus j, k, space, g,
// G and q for reading.
func KeyOf(input string) (key Key, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return KeyNone, false
	}

	if k.Plain() {
		return readingKeys[k.Text], true
	}

	return viewKeys[dialog.Bind(k)], true
}

//nolint:gochecknoglobals // key tables
var (
	viewKeys = map[dialog.Command]Key{
		dialog.CmdClose: KeyClose, dialog.CmdUp: KeyUp, dialog.CmdDown: KeyDown, dialog.CmdPageUp: KeyPageUp,
		dialog.CmdPageDown: KeyPageDown, dialog.CmdTop: KeyTop, dialog.CmdBottom: KeyBottom,
	}
	readingKeys = map[string]Key{"q": KeyClose, "k": KeyUp, "j": KeyDown, " ": KeyPageDown, "g": KeyTop, "G": KeyBottom}
)

// Field is one key of a skill's frontmatter.
type Field struct{ Key, Value string }

const frontmatterFence = "---"

// Parse splits a SKILL.md into its frontmatter fields, in file order, and its body.
func Parse(src string) (fields []Field, body string) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	if len(lines) == 0 || strings.TrimSpace(lines[0]) != frontmatterFence {
		return nil, src
	}

	end := -1

	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == frontmatterFence {
			end = i

			break
		}
	}

	if end < 0 {
		return nil, src
	}

	fields = parseFields(lines[1:end])
	body = strings.TrimLeft(strings.Join(lines[end+1:], "\n"), "\n")

	return fields, body
}

func parseFields(lines []string) []Field {
	var fields []Field

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		key, value, ok := strings.Cut(line, ":")

		if !ok || strings.TrimSpace(key) == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}

		value = strings.TrimSpace(value)

		var rest []string

		for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t") ||
			strings.TrimSpace(lines[i+1]) == "") {
			rest = append(rest, strings.TrimSpace(lines[i+1]))
			i++
		}

		fields = append(fields, Field{Key: strings.TrimSpace(key), Value: scalar(value, rest)})
	}

	return fields
}

// scalar joins a value and its indented continuation lines according to its block indicator.
func scalar(value string, rest []string) string {
	for len(rest) > 0 && rest[len(rest)-1] == "" {
		rest = rest[:len(rest)-1]
	}

	switch {
	case strings.HasPrefix(value, "|"):
		return strings.Join(rest, "\n")
	case strings.HasPrefix(value, ">"):
		return strings.Join(strings.Fields(strings.Join(rest, " ")), " ")
	default:
		return unquote(strings.Join(strings.Fields(strings.Join(append([]string{value}, rest...), " ")), " "))
	}
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}

	return s
}
