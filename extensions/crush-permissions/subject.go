package crushpermissions

import (
	"os"
	"path"
	"slices"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"mvdan.cc/sh/v3/syntax"
)

// Subjects are what a call's rules match: each command of a bash line, the path of a file tool, the pattern of a
// search, or "" for a tool decided by its name alone.
func Subjects(tool string, input map[string]any) []string {
	if tool == "bash" {
		if commands := Commands(strings.TrimSpace(value.As[string](input["command"]))); len(commands) > 0 {
			return commands
		}

		return []string{strings.TrimSpace(value.As[string](input["command"]))}
	}

	for _, key := range []string{"path", "file_path", "pattern", "url", "query"} {
		if s := strings.TrimSpace(value.As[string](input[key])); s != "" {
			return []string{s}
		}
	}

	return []string{""}
}

// Commands are the simple commands of a shell line, each with its words joined by one space, so "a && b | c" is three.
// A line the parser cannot read is one command, matched as written.
//
// A command run through a wrapper is also listed bare, so a rule on it still applies: "sudo rm x" gives "sudo rm x" and
// "rm x", "/bin/rm x" gives "rm x" too, and the script of "bash -c" or "eval" is split as a line of its own. Each is
// decided and the most restrictive wins, so unwrapping can only make a call stricter.
func Commands(line string) []string {
	return splitLine(line, 0)
}

// maxNesting bounds how deep "bash -c" scripts are unwrapped.
const maxNesting = 4

func splitLine(line string, depth int) []string {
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
		out = append(out, unwrapped(call, words, depth)...)

		return true
	})

	return out
}

// unwrapped is what a call runs under its wrappers: the bare command, and the commands of a script it runs.
func unwrapped(call *syntax.CallExpr, words []string, depth int) []string {
	inner := strip(words)

	var out []string

	if len(inner) > 0 && !slices.Equal(inner, words) {
		out = append(out, strings.Join(inner, " "))
	}

	if script, ok := scriptOf(call, len(words)-len(inner)); ok && depth < maxNesting {
		out = append(out, splitLine(script, depth+1)...)
	}

	return out
}

// strip drops the wrappers and their options from the front of words and the directory from the program's name.
func strip(words []string) []string {
	for len(words) > 0 {
		name := path.Base(words[0])

		switch {
		case wrappers[name] != nil:
			words = skipOptions(words[1:], wrappers[name])
		case name == "timeout" && len(words) > 1:
			words = skipOptions(words[1:], []string{"-s", "-k"})
			if len(words) > 0 {
				words = words[1:] // the duration
			}
		default:
			return append([]string{name}, words[1:]...)
		}
	}

	return words
}

// skipOptions drops the options and variable assignments at the front of words; an option in valued also drops the
// word after it, its value.
func skipOptions(words, valued []string) []string {
	for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
		if slices.Contains(valued, words[0]) && len(words) > 1 {
			words = words[1:]
		}

		words = words[1:]
	}

	return words
}

// wrappers run the command after their options, each with the options that take a separate value.
//
//nolint:gochecknoglobals // a fixed set
var wrappers = map[string][]string{
	"sudo": {"-u", "-g", "-h", "-p", "-C", "-D", "-U", "-r", "-t", "-T"}, "doas": {"-u", "-C"},
	"env": {"-u", "-C", "-S"}, "command": {}, "builtin": {}, "exec": {"-a"}, "nice": {"-n"}, "nohup": {},
	"time": {"-f", "-o"}, "stdbuf": {"-i", "-o", "-e"}, "ionice": {"-c", "-n", "-p"}, "setsid": {},
}

// scriptOf is the script a call runs as a string: the argument of "bash -c" (or sh, zsh, dash) or of eval, when it is a
// plain or quoted literal. skip is how many wrapper words lead the call.
func scriptOf(call *syntax.CallExpr, skip int) (string, bool) {
	args := call.Args[skip:]
	if len(args) < 2 { //nolint:mnd // a program and its script
		return "", false
	}

	name := path.Base(args[0].Lit())
	if name == "" {
		name = path.Base(literal(args[0]))
	}

	switch {
	case name == "eval":
		return literal(args[1]), true
	case shells[name] && len(args) > 2 && strings.HasPrefix(literal(args[1]), "-") &&
		strings.Contains(literal(args[1]), "c"):
		return literal(args[2]), true
	default:
		return "", false
	}
}

//nolint:gochecknoglobals // a fixed set
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// literal is a word's text with its quotes removed, "" when part of it is expanded at run time.
func literal(w *syntax.Word) string {
	var b strings.Builder

	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			_, _ = b.WriteString(p.Value) // writes to a [strings.Builder] cannot fail
		case *syntax.SglQuoted:
			_, _ = b.WriteString(p.Value) // writes to a [strings.Builder] cannot fail
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return ""
				}

				_, _ = b.WriteString(lit.Value) // writes to a [strings.Builder] cannot fail
			}
		default:
			return ""
		}
	}

	return b.String()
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
