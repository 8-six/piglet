package dialog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// SkillSource returns the skill's name and Markdown source when lines carry a skill-invocation view; PiG reports one
// only for components an extension drew.
func SkillSource(lines fe.Lines) (name, content string, ok bool) {
	if lines.View == nil || lines.View.Root.Kind != fe.ViewKindSkillInvocation || lines.View.Root.Text == "" {
		return "", "", false
	}

	return lines.View.Root.Name, lines.View.Root.Text, true
}

// SkillLines draws a skill as a `▲ name` header over its contents rendered as Markdown at width cells, indented by
// two. When rendering fails the source is shown as it is.
func SkillLines(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int, name, content string) []string {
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

const maxSkillBytes = 1 << 20

var errNoSkillPath = errors.New("the skill has no file path")

// ReadSkill returns the text of the SKILL.md at path, at most a mebibyte of it.
func ReadSkill(path string) (string, error) {
	if path == "" {
		return "", errNoSkillPath
	}

	file, err := os.Open(path) //nolint:gosec // the path PiG gave the crush extension
	if err != nil {
		return "", fmt.Errorf("read skill: %w", err)
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxSkillBytes))
	if err != nil {
		return "", fmt.Errorf("read skill %s: %w", path, err)
	}

	return string(data), nil
}

// Field is one key of a skill's frontmatter.
type Field struct{ Key, Value string }

const frontmatterFence = "---"

// ParseSkill splits a SKILL.md into its frontmatter fields, in file order, and its body. The frontmatter is the block
// between two `---` lines at the top; without one every line is body. Values are plain `key: value` pairs; `>` folds
// the indented lines after it into one line and `|` keeps their breaks; surrounding quotes are dropped.
func ParseSkill(src string) (fields []Field, body string) {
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

const (
	// SkillMaxWidth is the widest the skill viewer gets, border included.
	SkillMaxWidth = 100

	skillShare   = 80 // percent of the screen the viewer takes
	skillChrome  = 4  // top border, title, help line and bottom border
	skillPad     = 1  // cells between the border and the text
	skillMinKey  = 4
	skillKeyGap  = 2
	skillKeyFrac = 3 // the key column is at most 1/3 of the text width
)

// SkillView is the skill viewer: the frontmatter as a table, a separator, then the body as Markdown, scrolled. The
// zero value is ready; Open fills it.
type SkillView struct {
	name   string
	fields []Field
	body   string

	offset      int
	total, view int // measured by the last Render, so scrolling can clamp

	cacheWidth int
	cache      []string // the rendered content at cacheWidth
}

// Open sets what the viewer shows and scrolls it to the top.
func (v *SkillView) Open(name string, fields []Field, body string) {
	*v = SkillView{name: name, fields: fields, body: body}
}

// Scroll moves the content by delta rows.
func (v *SkillView) Scroll(delta int) {
	v.offset = min(max(v.offset+delta, 0), max(0, v.total-v.view))
}

// Page scrolls by whole pages; a negative count goes up.
func (v *SkillView) Page(pages int) { v.Scroll(pages * max(1, v.view-1)) }

// Top and Bottom jump to either end.
func (v *SkillView) Top() { v.offset = 0 }

// Bottom jumps to the last row.
func (v *SkillView) Bottom() { v.offset = max(0, v.total-v.view) }

// Reset drops the rendered content, for a theme change.
func (v *SkillView) Reset() { v.cache, v.cacheWidth = nil, 0 }

// Size is the viewer's width and height in a columns x rows screen: 80% of it, at most SkillMaxWidth wide.
func Size(columns, rows int) (width, height int) {
	width = min(columns, SkillMaxWidth, max(columns*skillShare/percent, 1))
	height = max(min(rows, skillChrome+1), rows*skillShare/percent)

	return width, height
}

const percent = 100

//nolint:gochecknoglobals // fixed hints
var skillHints = []Hint{{keyArrows, "scroll"}, {"pgup/pgdn", "page"}, {keyEsc, "close"}}

// Render draws the viewer centred in the screen.
func (v *SkillView) Render(palette style.Palette, md *style.Markdown, theme *fe.Theme, columns, rows int) Block {
	width, height := Size(columns, rows)
	text := max(1, width-borderCells-skillPad*2)

	if v.cache == nil || v.cacheWidth != text {
		v.cache, v.cacheWidth = v.content(palette, md, theme, text), text
	}

	v.total, v.view = len(v.cache), max(1, height-skillChrome)
	v.Scroll(0)

	shown := v.cache[min(v.offset, v.total):min(v.offset+v.view, v.total)]
	parts := make([]string, 0, len(shown))

	for _, line := range shown {
		parts = append(parts, strings.Repeat(" ", skillPad)+line)
	}

	for len(parts) < v.view {
		parts = append(parts, "")
	}

	info := ""
	if v.total > v.view {
		info = palette.Fg(style.FgMostSubtle, strconv.Itoa((v.offset+v.view)*percent/v.total)+"%")
	}

	lines := Render(palette, width, Frame{
		Title:     "Skill " + v.name,
		TitleInfo: info,
		Parts:     parts,
		Help:      HelpLine(palette, skillHints, width-borderCells),
	})
	x, y := Place("", columns, rows, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// content is the table, the separator and the body, every row no wider than width.
func (v *SkillView) content(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int) []string {
	var out []string

	keyWidth := skillMinKey

	for _, f := range v.fields {
		keyWidth = max(keyWidth, ansi.StringWidth(f.Key))
	}

	keyWidth = min(keyWidth, max(skillMinKey, width/skillKeyFrac))
	valueWidth := max(1, width-keyWidth-skillKeyGap)

	for _, f := range v.fields {
		key := ansi.Truncate(f.Key, keyWidth, style.Ellipsis)
		pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(key)+skillKeyGap)

		for i, line := range strings.Split(ansi.Wrap(f.Value, valueWidth, ""), "\n") {
			label := strings.Repeat(" ", keyWidth+skillKeyGap)
			if i == 0 {
				label = palette.Fg(style.FgMoreSubtle, key) + pad
			}

			out = append(out, label+palette.Fg(style.FgBase, line))
		}
	}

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

// ViewKey reads input as a key for the viewer. taken is false for what must reach PiG: terminal replies (`CSI ?`,
// OSC, DCS) and ctrl+c. Every other key is taken, so nothing types into the editor under the viewer.
func ViewKey(input string) (key Key, taken bool) {
	switch input {
	case "", "\x03":
		return KeyNone, false
	case "\x1b", "q":
		return KeyClose, true
	case "k":
		return KeyUp, true
	case "j":
		return KeyDown, true
	case " ":
		return KeyPageDown, true
	case "g":
		return KeyTop, true
	case "G":
		return KeyBottom, true
	}

	if !strings.HasPrefix(input, "\x1b[") && !strings.HasPrefix(input, "\x1bO") {
		return KeyNone, !strings.HasPrefix(input, "\x1b")
	}

	if strings.HasPrefix(input, "\x1b[?") {
		return KeyNone, false
	}

	return csiKey(input[2:]), true
}

// csiKey reads "params final" of a CSI or SS3 key, with the kitty event type: releases do nothing.
func csiKey(seq string) Key {
	if seq == "" {
		return KeyNone
	}

	final := seq[len(seq)-1]
	params := seq[:len(seq)-1]
	codes, mods, _ := strings.Cut(params, ";")
	code, _, _ := strings.Cut(codes, ":")
	_, event, _ := strings.Cut(mods, ":")

	if event == "3" {
		return KeyNone
	}

	switch final {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'H':
		return KeyTop
	case 'F':
		return KeyBottom
	case 'u':
		if code == "27" {
			return KeyClose
		}
	case '~':
		return tildeKey(code)
	default:
	}

	return KeyNone
}

func tildeKey(code string) Key {
	switch code {
	case "5":
		return KeyPageUp
	case "6":
		return KeyPageDown
	case "1", "7":
		return KeyTop
	case "4", "8":
		return KeyBottom
	default:
		return KeyNone
	}
}
