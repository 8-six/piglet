package permission

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// maxNesting bounds how deep "bash -c" scripts are unwrapped.
const maxNesting = 4

// Commands are the simple commands of a shell line, each with its words joined by one space, so "a && b | c" is three.
func Commands(line string) []string {
	return splitLine(line, 0)
}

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
var wrappers = map[string][]string{ //nolint:gochecknoglobals // fixed set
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

func isShellTool(tool string) bool {
	t := strings.ToLower(tool)

	return t == "bash" || t == "shell" || t == "sh" || strings.Contains(t, "bash") ||
		strings.Contains(t, "shell") || strings.HasSuffix(t, "exec")
}
