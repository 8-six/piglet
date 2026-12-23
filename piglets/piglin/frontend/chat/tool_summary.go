package chat

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/style"
)

// compactTools are the tools whose finished calls collapse to one header line.
var compactTools = map[string]bool{ //nolint:gochecknoglobals // read-only table
	toolRead: true, toolGrep: true, toolFind: true, "ls": true, toolBash: true, toolEdit: true, toolWrite: true,
}

// Names of the tools PiG and Crush share.
const (
	toolRead  = "read"
	toolFind  = "find"
	toolGrep  = "grep"
	toolEdit  = "edit"
	toolWrite = "write"

	// toolCompress is the pig-prune tool that replaces earlier tool outputs with a summary.
	toolCompress = "compress"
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
		s.detail = readDetail(card.Output)
	case "grep":
		s.target = scalar(args["pattern"])
		s.detail = found(card.Output, "match", "matches")
	case toolFind:
		s.target = scalar(args["pattern"])
		s.detail = found(card.Output, "file", "files")
	case "ls":
		s.target = firstOf(scalar(args["path"]), ".")
		s.detail = found(card.Output, "entry", "entries")
	case toolBash:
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

	if running(card) || card.Status != fe.ToolDone && card.Name != toolBash { // an error is not a result to count
		s.detail = ""
	}

	return s
}

// found counts the results in output, one a line. PiG writes a sentence when there are none.
func found(output, one, many string) string {
	if strings.HasPrefix(output, "No ") || strings.HasPrefix(output, "(empty") {
		return "no " + many
	}

	return plural(countLines(output), one, many)
}

// readDetail is the number of lines read, or "image".
func readDetail(output string) string {
	if strings.HasPrefix(output, "Read image file") {
		return "image"
	}

	return plural(countLines(readText(output)), "line", "lines")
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

// bashDetail is `ok · 3.2s`, or the failure PiG reports with the time. A cancelled call says so in its state word, and
// one that moved to the background is not over.
func bashDetail(card fe.ToolCard) string {
	switch {
	case card.Status == fe.ToolCancelled:
		return ""
	case startedJob.MatchString(strings.TrimSpace(card.Output)):
		return "background"
	default:
	}

	taken := ""
	if card.Elapsed > 0 {
		taken = " " + style.DetailSeparator + " " + took(card.Elapsed)
	}

	if card.Status != fe.ToolError {
		return "ok" + taken
	}

	if code := exitCode(card.Output); code != "" {
		return "exit " + code + taken
	}

	return "failed" + taken
}

// took is an elapsed duration in the shared format.
func took(d time.Duration) string { return format.Duration(d) }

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
