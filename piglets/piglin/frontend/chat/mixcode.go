package chat

// Code blocks are one panel of the text width.

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const (
	codeMark = "\U000F7F3A" // stands for a code block in the Markdown, followed by the block's index
	markLang = "text"       // the marker's language: Chroma tries every lexer on a block that names none
	codePad  = "  "         // the cells before and after the code inside its panel
	codeTab  = "    "
)

var (
	fenceLine = regexp.MustCompile("^( {0,3})(```+|~~~+)")
	codeLang  = regexp.MustCompile(`^[a-z0-9+#-]{1,20}$`) // a fence's language as the code panel names it
)

// codeBlock is a fenced block of a message: its language, "" when unnamed, and its source.
type codeBlock struct{ lang, source string }

// cutCode replaces the source of every fenced code block of src with a marker, at the fence's indent. The blocks are
// drawn apart from the Markdown, which would wrap their lines like prose.
func cutCode(src string) (string, []codeBlock) {
	var (
		out, body     []string
		blocks        []codeBlock
		fence, indent string
	)

	closeBlock := func() {
		blocks[len(blocks)-1].source = strings.Join(body, "\n")

		out = append(out, indent+fence)
		body, fence = nil, ""
	}

	for line := range strings.SplitSeq(src, "\n") {
		m := fenceLine.FindStringSubmatch(line)

		switch {
		case fence == "" && m == nil:
			out = append(out, line)
		case fence == "":
			indent, fence = m[1], m[2]
			out = append(out, indent+fence+markLang, indent+codeMark+strconv.Itoa(len(blocks)))
			blocks = append(blocks, codeBlock{lang: fenceLang(line[len(m[0]):])})
		case m != nil && strings.HasPrefix(m[2], fence) && strings.TrimSpace(line[len(m[0]):]) == "":
			closeBlock()
		default:
			body = append(body, trimIndent(strings.ReplaceAll(line, "\t", codeTab), len(indent)))
		}
	}

	if fence != "" { // a reply that still streams, or never closed the block
		closeBlock()
	}

	return strings.Join(out, "\n"), blocks
}

// fenceLang is the language in a fence's info string, "" for one the panel cannot name.
func fenceLang(info string) string {
	lang, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(info)), " ")
	if !codeLang.MatchString(lang) {
		return ""
	}

	return lang
}

// trimIndent drops up to n leading spaces of line.
func trimIndent(line string, n int) string {
	return line[min(n, len(line)-len(strings.TrimLeft(line, " "))):]
}

// mixMarkdown is markdown with the rows of each code block marked: code[i] is the width of the panel of rows[i], 0 for
// text. Text wraps at width and code at panel, the most cells its panel takes.
func (c *Chat) mixMarkdown(width, panel int, src string) (rows []string, code []int) {
	text, blocks := cutCode(src)

	for _, row := range c.markdown(width, text) {
		mark, found := strings.CutPrefix(strings.TrimSpace(ansi.Strip(row)), codeMark)

		at, err := strconv.Atoi(mark)
		if !found || err != nil || at < 0 || at >= len(blocks) {
			// A list that ends in a sublist comes out with two blank rows under it.
			if blankText(row) && len(rows) > 0 && code[len(code)-1] == 0 && blankText(rows[len(rows)-1]) {
				continue
			}

			rows, code = append(rows, row), append(code, 0)

			continue
		}

		lines, cells := c.codeLines(blocks[at], panel)
		for _, line := range lines {
			rows, code = append(rows, line), append(code, cells)
		}
	}

	return c.stretchRules(rows, width), code
}

func blankText(row string) bool { return strings.TrimSpace(ansi.Strip(row)) == "" }

// codeLines are the panel rows of a block, its language and the code, and the panel's width: as wide as text gets, or
// as the longest line needs, up to most cells, where the code wraps.
func (c *Chat) codeLines(b codeBlock, most int) (rows []string, width int) {
	if b.lang != "" {
		rows = append(rows, c.palette.Fg(style.TextSubtle, b.lang))
	}

	const pads = 2 * len(codePad)

	rows = append(rows, style.Hardwrap(c.md.Code(c.palette, b.lang, b.source), max(1, most-pads))...)
	width = maxText

	for _, row := range rows {
		width = max(width, ansi.StringWidth(row)+pads)
	}

	return rows, min(width, most)
}

// stretchRules draws each horizontal rule across the text's width.
func (c *Chat) stretchRules(rows []string, width int) []string {
	for i, row := range rows {
		if strings.TrimSpace(ansi.Strip(row)) == style.MixRule {
			rows[i] = c.palette.Fg(style.Border, strings.Repeat(style.SectionSeparator, width))
		}
	}

	return rows
}

// codeRow is a code row as a panel width cells wide, set off from the text around it.
func (c *Chat) codeRow(row string, width int) string {
	return c.palette.Panel(style.Surface, codePad+row, width)
}
