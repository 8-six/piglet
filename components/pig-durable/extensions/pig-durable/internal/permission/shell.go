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
// A command with an output redirect also carries it: "echo a > f".
func Commands(line string) []string {
	commands, _ := parseLine(line)

	return commands
}

// parseLine returns the commands of a line and the files it redirects output to.
func parseLine(line string) (commands, writes []string) {
	p := &parsed{}
	p.split(line, 0)

	return p.commands, p.writes
}

type parsed struct{ commands, writes []string }

func (p *parsed) split(line string, depth int) {
	f, err := syntax.NewParser().Parse(strings.NewReader(line), "")
	if err != nil {
		p.commands = append(p.commands, strings.TrimSpace(line))

		return
	}

	redirected := map[*syntax.CallExpr]string{}

	syntax.Walk(f, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Stmt:
			p.redirects(line, n, redirected)
		case *syntax.CallExpr:
			p.call(line, n, redirected[n], depth)
		default:
		}

		return true
	})
}

// redirects records the files a statement writes to, and the redirect text of its command.
func (p *parsed) redirects(line string, stmt *syntax.Stmt, redirected map[*syntax.CallExpr]string) {
	var text strings.Builder

	for _, r := range stmt.Redirs {
		if !writesFile(r) {
			continue
		}

		target := literal(r.Word)
		if target == "" {
			target = line[r.Word.Pos().Offset():r.Word.End().Offset()]
		}

		p.writes = append(p.writes, target)
		_, _ = text.WriteString(" " + r.Op.String() + " " + target) // writes to a [strings.Builder] cannot fail
	}

	if call, ok := stmt.Cmd.(*syntax.CallExpr); ok && text.Len() > 0 {
		redirected[call] = text.String()
	}
}

// writesFile reports whether a redirect writes a file, not another descriptor.
func writesFile(r *syntax.Redirect) bool {
	switch r.Op { //nolint:exhaustive // the rest read
	case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.AppClob, syntax.RdrAll, syntax.AppAll:
		return true
	case syntax.DplOut: // ">&2" copies a descriptor, ">&file" writes
		target := literal(r.Word)

		return target != "-" && strings.Trim(target, "0123456789") != ""
	default:
		return false
	}
}

func (p *parsed) call(line string, call *syntax.CallExpr, redirect string, depth int) {
	if len(call.Args) == 0 {
		return
	}

	words := make([]string, 0, len(call.Args))
	for _, w := range call.Args {
		words = append(words, line[w.Pos().Offset():w.End().Offset()])
	}

	p.commands = append(p.commands, strings.Join(words, " ")+redirect)
	p.unwrapped(call, words, depth)
}

// unwrapped adds what a call runs under its wrappers: the bare command, and the commands of a script it runs.
func (p *parsed) unwrapped(call *syntax.CallExpr, words []string, depth int) {
	inner := strip(words)
	if len(inner) > 0 && !slices.Equal(inner, words) {
		p.commands = append(p.commands, strings.Join(inner, " "))
	}

	if script, ok := scriptOf(call, len(words)-len(inner)); ok && depth < maxNesting {
		p.split(script, depth+1)
	}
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

// skipOptions drops leading options and assignments; an option in valued takes the next word.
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

// scriptOf returns the literal script of bash -c or eval, and how many wrapper words lead it.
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
