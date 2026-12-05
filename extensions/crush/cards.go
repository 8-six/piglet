package crush

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// toolResult is what a tool returned, flattened for drawing.
type toolResult struct {
	Text    string
	Images  int
	Details any
	IsError bool
}

// bodyFunc draws the rows under a tool card's header. The frontend frames them and cuts them to ten rows until the
// card is expanded, so a body is always complete.
type bodyFunc func(p paint, args map[string]any, r toolResult) []string

// bodies are the tools with a body of their own. Every other tool keeps the plain output PiG reports.
//
//nolint:gochecknoglobals // read-only table
var bodies = map[string]bodyFunc{
	"bash":               bashBody,
	"todo":               todoBody,
	"read":               readBody,
	"write":              writeBody,
	"edit":               editBody,
	cmdGrep:              outputBody,
	"find":               outputBody,
	"ls":                 outputBody,
	"web_search":         outputBody,
	"web_fetch":          outputBody,
	"lsp_navigate":       outputBody,
	"lsp_outline":        outputBody,
	"lsp_symbols":        outputBody,
	"ast_grep":           outputBody,
	"lsp_read_symbol":    symbolBody,
	"lsp_read_enclosing": symbolBody,
	"lsp_diagnostics":    diagnosticsBody,
}

// resolveRenderer gives the tools in bodies a result renderer; the call header is the frontend's.
func resolveRenderer(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
	body, ok := bodies[name]
	if !ok {
		return next()
	}

	return &sdk.ToolRenderers{
		Shell: sdk.ToolRenderShellSelf,
		Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, _ int,
		) ([]string, error) {
			if opts.IsPartial {
				return nil, nil
			}

			r := flatten(result, render.IsError)
			if r.IsError {
				return errorRows(painter(ctx), r.Text), nil
			}

			return body(painter(ctx), render.Args, r), nil
		},
	}
}

// painter colours with the active theme; without a UI, or after the session was replaced, text stays plain.
func painter(ctx sdk.Context) (p paint) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()

	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		if text == "" {
			return text
		}

		return theme.Fg(token, text)
	}
}

// flatten joins the text blocks of a result and counts its images.
func flatten(result sdk.ToolRenderResult, isError bool) toolResult {
	out := toolResult{Details: result.Details, IsError: isError}

	var texts []string

	for _, block := range result.Content {
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		case "image":
			out.Images++
		default:
		}
	}

	out.Text = strings.Join(texts, "\n")

	return out
}

// str is v as a string, or "" when it is not one.
func str(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}

	return s
}

func errorRows(p paint, text string) []string {
	var rows []string

	for line := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		rows = append(rows, p.do(tokenError, line))
	}

	return rows
}

// outputBody is the result text, or a dim "No output".
func outputBody(p paint, _ map[string]any, r toolResult) []string {
	if strings.TrimSpace(r.Text) == "" {
		if r.Images > 0 {
			return nil
		}

		return []string{p.do(tokenDim, "No output")}
	}

	return splitRows(r.Text)
}

func splitRows(text string) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "").Replace(text)

	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// numbered puts a dim line number before each line, numbering from first.
func numbered(p paint, lines []string, first int) []string {
	width := len(strconv.Itoa(first + len(lines) - 1))
	rows := make([]string, len(lines))

	for i, line := range lines {
		rows[i] = p.do(tokenDim, fmt.Sprintf("%*d", width, first+i)) + "  " + line
	}

	return rows
}

// readBody is a read as numbered lines, from the call's offset. The note read appends after a blank line ("[43 more
// lines in file. ...]") is not a file line and is not numbered.
func readBody(p paint, args map[string]any, r toolResult) []string {
	if strings.TrimSpace(r.Text) == "" {
		return outputBody(p, args, r)
	}

	first := 1
	if offset, ok := args["offset"].(float64); ok && offset > 1 {
		first = int(offset)
	}

	code, note := splitReadNote(r.Text)
	rows := numbered(p, splitRows(code), first)

	if note != "" {
		rows = append(rows, p.do(tokenDim, note))
	}

	return rows
}

func splitReadNote(text string) (code, note string) {
	i := strings.LastIndex(text, "\n\n[")
	if i < 0 || !strings.HasSuffix(strings.TrimRight(text, "\n"), "]") {
		return text, ""
	}

	return text[:i], strings.TrimSpace(text[i+2:])
}

// writeBody is the content the call wrote, numbered.
func writeBody(p paint, args map[string]any, r toolResult) []string {
	content := str(args["content"])
	if content == "" {
		return outputBody(p, args, r)
	}

	return numbered(p, splitRows(content), 1)
}

// editBody is PiG's display diff from the result details, added lines green and removed lines red; without one, the
// result text.
func editBody(p paint, args map[string]any, r toolResult) []string {
	details, _ := r.Details.(map[string]any) //nolint:revive // absent details are fine

	diff := str(details["diff"])
	if diff == "" {
		return outputBody(p, args, r)
	}

	rows := splitRows(diff)

	for i, row := range rows {
		switch {
		case strings.HasPrefix(row, "+"):
			rows[i] = p.do("toolDiffAdded", row)
		case strings.HasPrefix(row, "-"):
			rows[i] = p.do("toolDiffRemoved", row)
		default:
			rows[i] = p.do("toolDiffContext", row)
		}
	}

	return rows
}

// bashBody lists the operations a command performs, then its output. A command of one plain program, or one that
// cannot be read, shows the output only. Heredoc contents show under their step.
func bashBody(p paint, args map[string]any, r toolResult) []string {
	command := str(args["command"])

	steps := parseBash(command)
	if len(steps) == 0 || len(steps) == 1 && steps[0].Kind == stepRun {
		return outputBody(p, args, r)
	}

	var rows []string

	for _, s := range steps {
		op := "  "
		if s.Op != "" && s.Op != ";" {
			op = fmt.Sprintf("%-2s", s.Op)
		}

		indent := "  " + strings.Repeat("  ", s.Depth)
		head := p.do(tokenDim, op) + " " + p.do(tokenAccent, fmt.Sprintf("%-6s", s.Kind)) + " "
		rows = append(rows, indent+head+p.do(tokenText, s.Detail))

		if s.Content != "" {
			for _, row := range numbered(p, splitRows(s.Content), 1) {
				rows = append(rows, indent+"     "+row)
			}
		}
	}

	if strings.TrimSpace(r.Text) == "" {
		return rows
	}

	return append(append(rows, ""), splitRows(r.Text)...)
}

// symbolHead matches the first line of a symbol read: "function Run  pkg/x.go:12-30".
var symbolHead = regexp.MustCompile(`^(.*\S)\s{2}(\S+):(\d+)-\d+$`)

// symbolBody draws each symbol as a dim "kind path" line over its numbered code; text it cannot read is shown as is.
func symbolBody(p paint, args map[string]any, r toolResult) []string {
	var rows []string

	for block := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n\n") {
		head, rest, _ := strings.Cut(block, "\n")

		m := symbolHead.FindStringSubmatch(head)
		if m == nil {
			return outputBody(p, args, r)
		}

		first, _ := strconv.Atoi(m[3])

		var code []string

		for line := range strings.SplitSeq(rest, "\n") {
			_, source, found := strings.Cut(line, "\t")
			if !found {
				source = line
			}

			code = append(code, source)
		}

		rows = append(rows, p.do(tokenMuted, m[1])+" "+p.do(tokenDim, m[2]))
		rows = append(rows, numbered(p, code, first)...)
	}

	return rows
}

// diagnosticLine matches a line of pig-lsp's listing: "  12:4 error message" or "  12:4 message".
var diagnosticLine = regexp.MustCompile(`^\s*(\d+):(\d+)\s+(?:(error|warning)\s+)?(.*)$`)

// diagnosticsBody marks each diagnostic with Crush's error or warning icon; other lines (file names) stay as they are.
func diagnosticsBody(p paint, args map[string]any, r toolResult) []string {
	if mode := str(args["mode"]); mode != "" && mode != "full" && mode != "delta" {
		return outputBody(p, args, r)
	}

	var rows []string

	for line := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		m := diagnosticLine.FindStringSubmatch(line)
		if m == nil {
			rows = append(rows, p.do(tokenMuted, strings.TrimSpace(line)))

			continue
		}

		icon, token := "×", tokenError
		if m[3] == "warning" {
			icon, token = "▲", tokenWarning
		}

		rows = append(rows, p.do(token, icon)+" "+p.do(tokenText, m[1]+":"+m[2]+" "+m[4]))
	}

	return rows
}
