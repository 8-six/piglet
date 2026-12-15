package crush

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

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
