package crushpermissions

import (
	"os"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Subjects are what a call's rules match: each command of a bash line, the path of a file tool, the pattern of a
// search, or "" for a tool decided by its name alone.
func Subjects(tool string, input map[string]any) []string {
	if tool == "bash" {
		if commands := Commands(text(input["command"])); len(commands) > 0 {
			return commands
		}

		return []string{text(input["command"])}
	}

	for _, key := range []string{"path", "file_path", "pattern", "url", "query"} {
		if s := text(input[key]); s != "" {
			return []string{s}
		}
	}

	return []string{""}
}

// Commands are the simple commands of a shell line, each with its words joined by one space, so "a && b | c" is three.
// A line the parser cannot read is one command, matched as written.
func Commands(line string) []string {
	f, err := syntax.NewParser().Parse(strings.NewReader(line), "")
	if err != nil {
		return []string{strings.TrimSpace(line)}
	}

	var out []string

	syntax.Walk(f, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}

		words := make([]string, 0, len(call.Args))
		for _, w := range call.Args {
			words = append(words, line[w.Pos().Offset():w.End().Offset()])
		}

		out = append(out, strings.Join(words, " "))

		return true
	})

	return out
}

// Match reports whether s matches pattern: "*" is any run of characters, "?" one character, a trailing " *" also
// matches the bare command, and a leading "~" or "$HOME" is the home directory.
func Match(pattern, s string) bool {
	pattern = home(pattern)

	if strings.HasSuffix(pattern, " *") && s == strings.TrimSuffix(pattern, " *") {
		return true
	}

	return wildcard(pattern, s)
}

func home(pattern string) string {
	dir, err := os.UserHomeDir()
	if err != nil || dir == "" {
		return pattern
	}

	switch {
	case pattern == "~" || strings.HasPrefix(pattern, "~/"):
		return dir + pattern[1:]
	case strings.HasPrefix(pattern, "$HOME"):
		return dir + strings.TrimPrefix(pattern, "$HOME")
	default:
		return pattern
	}
}

// wildcard matches "*" and "?" over runes, with backtracking on the last star only.
func wildcard(pattern, s string) bool {
	p, t := []rune(pattern), []rune(s)
	pi, ti, star, mark := 0, 0, -1, 0

	for ti < len(t) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}

	for pi < len(p) && p[pi] == '*' {
		pi++
	}

	return pi == len(p)
}

func text(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}

	return strings.TrimSpace(s)
}
