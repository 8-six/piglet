package chat

// Code blocks in the mixed look (TRUFFLE_STYLE=mix): one panel the width of the text, in an assistant reply and in a
// user message alike, instead of a background that follows each line's text. A prototype, not part of the shipped
// frontend.

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// Markers put around a code block's body before rendering, to find its rows after; identifiers, so any lexer keeps them
// whole.
const (
	codeOpen  = "truffleCodeOpen7f3a"
	codeClose = "truffleCodeClose7f3a"
	codePad   = "  " // the cells before the code inside its panel, where Glamour's margin was
)

//nolint:gochecknoglobals // compiled once
var (
	fenceLine = regexp.MustCompile("^( {0,3})(```+|~~~+)")
	codeLang  = regexp.MustCompile(`^[a-z0-9+#-]{1,20}$`) // a fence's language as the code panel names it
)

// markCode puts the markers inside every fenced code block of src, at the fence's indent.
func markCode(src string) string {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	fence, indent := "", ""

	for _, line := range lines {
		m := fenceLine.FindStringSubmatch(line)

		switch {
		case fence == "" && m != nil:
			fence, indent = m[2], m[1]
			lang := strings.ToLower(strings.TrimSpace(line[len(m[0]):]))
			lang, _, _ = strings.Cut(lang, " ")

			if !codeLang.MatchString(lang) {
				lang = ""
			}

			out = append(out, line, indent+codeOpen+lang)

			continue
		case fence != "" && m != nil && strings.HasPrefix(m[2], fence[:1]) && len(m[2]) >= len(fence) &&
			strings.TrimSpace(line[len(m[0]):]) == "":
			out = append(out, indent+codeClose, line)
			fence = ""

			continue
		}

		out = append(out, line)
	}

	return strings.Join(out, "\n")
}

// mixMarkdown is markdown with the rows of each code block marked: rows, and code[i] true for a code row.
func (c *Chat) mixMarkdown(width int, src string) (rows []string, code []bool) {
	if !strings.Contains(src, "```") && !strings.Contains(src, "~~~") {
		rows = c.stretchRules(c.markdown(width, src), width)

		return rows, make([]bool, len(rows))
	}

	in := false

	for _, row := range c.markdown(width, markCode(src)) {
		text := strings.TrimSpace(ansi.Strip(row))

		switch {
		case strings.HasPrefix(text, codeOpen):
			in = true

			if lang := strings.TrimPrefix(text, codeOpen); lang != "" { // the panel's first row names the language
				rows = append(rows, c.palette.Fg(style.MdCodeBlockBorder, lang))
				code = append(code, true)
			}

			continue
		case text == codeClose:
			in = false

			rows = append(rows, "") // a blank panel row under the code, as the language row stands above it
			code = append(code, true)

			continue
		}

		if in {
			row = ansi.TruncateLeft(row, len(codePad), "") // Glamour's margin; the panel pads instead
		}

		rows = append(rows, row)
		code = append(code, in)
	}

	return c.stretchRules(rows, width), code
}

// stretchRules draws each horizontal rule across the text's width.
func (c *Chat) stretchRules(rows []string, width int) []string {
	for i, row := range rows {
		if strings.TrimSpace(ansi.Strip(row)) == style.MixRule {
			rows[i] = c.palette.Fg(style.MdHr, strings.Repeat(style.SectionSeparator, width))
		}
	}

	return rows
}

// codeRow is a code row as a panel width cells wide, a step lighter than the Surface of the reply around it.
func (c *Chat) codeRow(row string, width int) string {
	return c.palette.Panel(style.ToolPendingBg, codePad+row, width)
}
