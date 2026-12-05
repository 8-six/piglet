package chat

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// compactTools are the tools whose finished calls collapse to one header line.
//
//nolint:gochecknoglobals // read-only table
var compactTools = map[string]bool{
	toolRead: true, "grep": true, toolFind: true, "ls": true, "bash": true, "edit": true, "write": true,
}

// Names of the tools PiG and Crush share.
const (
	toolRead = "read"
	toolFind = "find"
)

// summary is the parts of a compact header after the tool's name.
type summary struct {
	target string // the file, pattern or command
	detail string // a dim note such as "80 lines"
	added  int    // lines a diff adds
	gone   int    // lines a diff removes
}

// summarize reads a card's arguments and output into its compact header parts.
func summarize(card fe.ToolCard) summary {
	s := summary{target: toolParams(card)}
	args := card.Arguments

	switch card.Name {
	case toolRead:
		s.target = readTarget(args, s.target)
		s.detail = plural(countLines(readText(card.Output)), "line", "lines")
	case "grep":
		s.target = scalar(args["pattern"])
		s.detail = plural(countLines(card.Output), "match", "matches")
	case toolFind:
		s.target = scalar(args["pattern"])
		s.detail = plural(countLines(card.Output), "file", "files")
	case "ls":
		s.target = firstOf(scalar(args["path"]), ".")
		s.detail = plural(countLines(card.Output), "entry", "entries")
	case "bash":
		s.target = firstOf(scalar(args["command"]), s.target)
		s.detail = bashDetail(card)
	case "edit":
		s.target = firstOf(scalar(args["path"]), scalar(args["file_path"]), s.target)
		s.added, s.gone = diffStat(card)
	case "write":
		s.target = firstOf(scalar(args["path"]), scalar(args["file_path"]), s.target)
		s.added = countLines(scalarRaw(args["content"]))
	default:
	}

	if card.Status == fe.ToolPending || card.Status == fe.ToolRunning {
		s.detail = ""
	}

	return s
}

// readTarget is the path with the line range the call asked for, `main.go:1-80`.
func readTarget(args map[string]any, fallback string) string {
	path := firstOf(scalar(args["path"]), scalar(args["file_path"]), fallback)

	offset, hasOffset := number(args["offset"])
	limit, hasLimit := number(args["limit"])

	switch {
	case hasOffset && hasLimit && limit > 0:
		return fmt.Sprintf("%s:%d-%d", path, offset, offset+limit-1)
	case hasLimit && limit > 0:
		return fmt.Sprintf("%s:1-%d", path, limit)
	case hasOffset && offset > 1:
		return fmt.Sprintf("%s:%d-", path, offset)
	default:
		return path
	}
}

// readText is a read's output without the note PiG appends after a blank line, "[43 more lines in file. ...]".
func readText(output string) string {
	trimmed := strings.TrimRight(output, "\n ")

	i := strings.LastIndex(trimmed, "\n\n[")
	if i < 0 || !strings.HasSuffix(trimmed, "]") {
		return output
	}

	return trimmed[:i]
}

// bashDetail is `ok in 3.2s`, or the failure PiG reports with the time.
func bashDetail(card fe.ToolCard) string {
	taken := ""
	if card.Elapsed > 0 {
		taken = " in " + took(card.Elapsed)
	}

	if card.Status != fe.ToolError {
		return "ok" + taken
	}

	if code := exitCode(card.Output); code != "" {
		return "exit " + code + taken
	}

	return "failed" + taken
}

// took is a duration with a decimal under ten seconds, `3.2s`, and whole after that.
func took(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}

	return formatDuration(d)
}

// exitCode is N from PiG's "Command exited with code N" line, or "".
func exitCode(output string) string {
	const marker = "exited with code "

	_, rest, found := strings.Cut(output, marker)
	if !found {
		return ""
	}

	digits := strings.TrimRight(strings.Fields(rest + " ")[0], ".]")

	_, err := strconv.Atoi(digits)
	if err != nil {
		return ""
	}

	return digits
}

// diffStat counts the lines a card's diff adds and removes; a diff header does not count.
func diffStat(card fe.ToolCard) (added, removed int) {
	var rows []string

	if card.Diff != nil {
		rows = strings.Split(card.Diff.Text, "\n")
	} else {
		for _, row := range card.Result {
			rows = append(rows, ansi.Strip(row))
		}
	}

	for _, row := range rows {
		switch {
		case strings.HasPrefix(row, "+++") || strings.HasPrefix(row, "---"):
		case strings.HasPrefix(row, "+"):
			added++
		case strings.HasPrefix(row, "-"):
			removed++
		default:
		}
	}

	return added, removed
}

// countLines counts the non-empty lines of text.
func countLines(text string) int {
	count := 0

	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}

	return count
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return strconv.Itoa(n) + " " + many
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// scalarRaw is a string argument as it is, with its line breaks.
func scalarRaw(value any) string {
	text, _ := value.(string) //nolint:revive // other types are not content

	return text
}

func number(value any) (int, bool) {
	n, ok := value.(float64)

	return int(n), ok
}
