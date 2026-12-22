package trufflecore

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/8-six/truffle/extensions/pig-kit/value"

	"github.com/8-six/truffle/extensions/truffle-core/internal/shell"
)

// bashBody lists the operations a command performs, then its output.
func bashBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	command := value.As[string](args["command"])

	steps := shell.Parse(command)
	if len(steps) == 0 || len(steps) == 1 && steps[0].Kind == shell.KindRun {
		return cards.Output(p, args, r)
	}

	var rows []string

	for _, s := range steps {
		op := "  "
		if s.Op != "" && s.Op != ";" {
			op = fmt.Sprintf("%-2s", s.Op)
		}

		indent := "  " + strings.Repeat("  ", s.Depth)
		head := p.Do(rowtext.TokenDim, op) + " " + p.Do(rowtext.TokenAccent, fmt.Sprintf("%-6s", s.Kind)) + " "
		rows = append(rows, indent+head+p.Do(rowtext.TokenText, s.Detail))

		if s.Content != "" {
			for _, row := range numbered(p, cards.SplitRows(s.Content), 1) {
				rows = append(rows, indent+"     "+row)
			}
		}
	}

	if strings.TrimSpace(r.Text) == "" {
		return rows
	}

	return append(append(rows, ""), cards.SplitRows(r.Text)...)
}

// symbolHead matches the first line of a symbol read: "function Run  pkg/x.go:12-30".
var symbolHead = regexp.MustCompile(`^(.*\S)\s{2}(\S+):(\d+)-\d+$`)

// symbolBody draws each symbol as a dim "kind path" line over its numbered code; text it cannot read is shown as is.
func symbolBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	var rows []string

	for block := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n\n") {
		head, rest, _ := strings.Cut(block, "\n")

		m := symbolHead.FindStringSubmatch(head)
		if m == nil {
			return cards.Output(p, args, r)
		}

		first, _ := strconv.Atoi(m[3]) // a malformed count stays 0

		var code []string

		for line := range strings.SplitSeq(rest, "\n") {
			_, source, found := strings.Cut(line, "\t")
			if !found {
				source = line
			}

			code = append(code, source)
		}

		rows = append(rows, p.Do(rowtext.TokenMuted, m[1])+" "+p.Do(rowtext.TokenDim, m[2]))
		rows = append(rows, numbered(p, code, first)...)
	}

	return rows
}

// diagnosticLine matches a line of pig-lsp's listing: "  12:4 error message" or "  12:4 message".
var diagnosticLine = regexp.MustCompile(`^\s*(\d+):(\d+)\s+(?:(error|warning)\s+)?(.*)$`)

// diagnosticsBody marks each diagnostic with Crush's error or warning icon; other lines (file names) stay as they are.
func diagnosticsBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	if mode := value.As[string](args["mode"]); mode != "" && mode != "full" && mode != "delta" {
		return cards.Output(p, args, r)
	}

	var rows []string

	for line := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		m := diagnosticLine.FindStringSubmatch(line)
		if m == nil {
			rows = append(rows, p.Do(rowtext.TokenMuted, strings.TrimSpace(line)))

			continue
		}

		icon, token := rowtext.GlyphError, rowtext.TokenError
		if m[3] == "warning" {
			icon, token = "▲", rowtext.TokenWarning
		}

		rows = append(rows, p.Do(token, icon)+" "+p.Do(rowtext.TokenText, m[1]+":"+m[2]+" "+m[4]))
	}

	return rows
}

// numbered puts a dim line number before each line, numbering from first.
func numbered(p rowtext.Paint, lines []string, first int) []string {
	width := len(strconv.Itoa(first + len(lines) - 1))
	rows := make([]string, len(lines))

	for i, line := range lines {
		rows[i] = p.Do(rowtext.TokenDim, fmt.Sprintf("%*d", width, first+i)) + "  " + line
	}

	return rows
}

// readBody is a read as numbered lines, from the call's offset.
func readBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	if strings.TrimSpace(r.Text) == "" {
		return cards.Output(p, args, r)
	}

	first := 1
	if offset, ok := args["offset"].(float64); ok && offset > 1 {
		first = int(offset)
	}

	code, note := splitReadNote(r.Text)
	rows := numbered(p, cards.SplitRows(code), first)

	if note != "" {
		rows = append(rows, p.Do(rowtext.TokenDim, note))
	}

	return rows
}

// splitReadNote separates the note read appends after the code, "" when there is none.
func splitReadNote(text string) (code, note string) {
	i := strings.LastIndex(text, "\n\n[")
	if i < 0 || !strings.HasSuffix(strings.TrimRight(text, "\n"), "]") {
		return text, ""
	}

	return text[:i], strings.TrimSpace(text[i+2:])
}

// writeBody is the content the call wrote, numbered.
func writeBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	content := value.As[string](args["content"])
	if content == "" {
		return cards.Output(p, args, r)
	}

	return numbered(p, cards.SplitRows(content), 1)
}

// editBody is PiG's display diff from the result details, added lines green and removed lines red; without one, the
// result text.
func editBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	details, _ := r.Details.(map[string]any)

	diff := value.As[string](details["diff"])
	if diff == "" {
		return cards.Output(p, args, r)
	}

	rows := cards.SplitRows(diff)

	for i, row := range rows {
		switch {
		case strings.HasPrefix(row, "+"):
			rows[i] = p.Do("toolDiffAdded", row)
		case strings.HasPrefix(row, "-"):
			rows[i] = p.Do("toolDiffRemoved", row)
		default:
			rows[i] = p.Do("toolDiffContext", row)
		}
	}

	return rows
}

// bodies are the tools with a body of their own.
var bodies = map[string]cards.Body{ //nolint:gochecknoglobals // read-only table
	"bash": bashBody, "read": readBody, "write": writeBody, "edit": editBody, "grep": cards.Output,
	"find": cards.Output, "ls": cards.Output, "lsp_navigate": cards.Output, "lsp_outline": cards.Output,
	"lsp_symbols": cards.Output, "ast_grep": cards.Output, "lsp_read_symbol": symbolBody,
	"lsp_read_enclosing": symbolBody, "lsp_diagnostics": diagnosticsBody,
}
