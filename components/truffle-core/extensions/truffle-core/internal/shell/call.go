package shell

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// sedView reads sed -n 'A,Bp' file (and 'Ap') as a view of lines A to B.
func sedView(args []string) (string, bool) { //nolint:cyclop // sed -n A,Bp has many ways to be something else
	var (
		quiet  bool
		script string
		files  []string
	)

	for _, a := range args {
		switch {
		case a == "-n":
			quiet = true
		case strings.HasPrefix(a, "-"):
			return "", false
		case script == "":
			script = a
		default:
			files = append(files, a)
		}
	}

	if !quiet || len(files) != 1 || !strings.HasSuffix(script, "p") {
		return "", false
	}

	r := strings.TrimSuffix(script, "p")

	from, to, found := strings.Cut(r, ",")
	if !isNum(from) || found && !isNum(to) && to != "$" {
		return "", false
	}

	if !found {
		return files[0] + ":" + from, true
	}

	if to == "$" {
		return files[0] + ":" + from + "-end", true
	}

	return files[0] + ":" + from + "-" + to, true
}

// grepStep describes a grep or rg command: its pattern and where it searches.
func grepStep(args []string) Step {
	var (
		pat          string
		where, globs []string
	)

	for i := 1; i < len(args); i++ {
		a := args[i]

		switch {
		case strings.HasPrefix(a, "--include="):
			globs = append(globs, strings.TrimPrefix(a, "--include="))
		case (a == "-g" || a == "--glob" || a == "-e") && i+1 < len(args):
			if a == "-e" {
				pat = args[i+1]
			} else {
				globs = append(globs, args[i+1])
			}

			i++
		case strings.HasPrefix(a, "-"):
		case pat == "":
			pat = a
		default:
			where = append(where, a)
		}
	}

	d := quote(pat)

	if in := slices.Concat(globs, where); len(in) > 0 {
		d += " in " + strings.Join(in, ", ")
	}

	return Step{Kind: KindGrep, Detail: d}
}

// operands are args without the command name and its flags (and the count of -n or -c).
func operands(args []string) []string {
	var out []string

	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-n" || a == "-c":
			i++ // head and tail take a count
		case !strings.HasPrefix(a, "-"):
			out = append(out, a)
		default:
		}
	}

	return out
}

// firstOperand is the first operand, or "".
func firstOperand(args []string) string {
	if o := operands(args); len(o) > 0 {
		return o[0]
	}

	return ""
}

// lineCount counts content's lines: "12 lines".
func lineCount(content string) string {
	n := strings.Count(content, "\n") + 1

	if content == "" {
		n = 0
	}

	if n == 1 {
		return "1 line"
	}

	return strconv.Itoa(n) + " lines"
}

// quote wraps s in double quotes for a step detail.
func quote(s string) string { return `"` + s + `"` }

// isNum reports whether s is a plain integer.
func isNum(s string) bool {
	_, err := strconv.Atoi(s)

	return err == nil && s != ""
}

// filter names a pipe stage that only trims output: "first 20", "last 5", "sorted", "count", "matching x".
func (w *walker) filter(st *syntax.Stmt) (string, bool) { //nolint:cyclop,gocognit
	call, ok := st.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}

	args := w.words(call.Args)

	switch args[0] {
	case cmdHead, "tail":
		n := "10"

		for i, a := range args[1:] {
			switch {
			case a == "-n" && i+2 < len(args):
				n = args[i+2]
			case strings.HasPrefix(a, "-n"):
				n = a[2:]
			case strings.HasPrefix(a, "-") && isNum(a[1:]):
				n = a[1:]
			default:
			}
		}

		if args[0] == cmdHead {
			return "first " + n, true
		}

		return "last " + strings.TrimPrefix(n, "+"), true
	case "sort", "uniq":
		return "sorted", true
	case "wc":
		return "count", true
	case cmdGrep:
		if pat := firstOperand(args[1:]); pat != "" {
			if slices.Contains(args[1:], "-v") {
				return "without " + quote(pat), true
			}

			return "matching " + quote(pat), true
		}
	case cmdCat, "less", "more", "tee":
		return "", len(args) == 1
	default:
	}

	return "", false
}

//nolint:cyclop,funlen,gocognit // a switch over the commands read specially
func (w *walker) call(c *syntax.CallExpr, redirs []*syntax.Redirect) (Step, bool) {
	if len(c.Args) == 0 {
		if len(c.Assigns) > 0 {
			return Step{Kind: KindRun, Detail: w.text(c)}, true
		}

		return Step{}, false
	}

	args := w.words(c.Args)
	name := path.Base(args[0])

	// Writes: cat > f <<EOF, echo x >> f, tee f <<EOF.
	for _, r := range redirs {
		target := w.text(r.Word)

		switch r.Op { //nolint:exhaustive // only output redirections write
		case syntax.RdrOut, syntax.AppOut, syntax.RdrClob:
			if name == cmdCat || name == "echo" || name == "printf" {
				kind := KindWrite

				if r.Op == syntax.AppOut {
					kind = KindAppend
				}

				content := w.heredoc(redirs)
				if content == "" && name != cmdCat {
					content = strings.Join(args[1:], " ")
				}

				return writeStep(kind, target, content), true
			}
		default:
		}
	}

	if name == "tee" && len(args) > 1 {
		content := w.heredoc(redirs)
		kind := KindWrite

		if slices.Contains(args[1:], "-a") {
			kind = KindAppend
		}

		target := firstOperand(args[1:])

		return writeStep(kind, target, content), true
	}

	switch name {
	case "cd", "pushd":
		return Step{Kind: KindDir, Detail: strings.Join(args[1:], " ")}, true
	case cmdCat, "bat", "less":
		files := operands(args[1:])
		if len(files) == 0 {
			break
		}

		return Step{Kind: KindView, Detail: strings.Join(files, ", ")}, true
	case cmdHead, "tail":
		files := operands(args[1:])
		if len(files) == 1 {
			n, _ := w.filter(&syntax.Stmt{Cmd: c})

			return Step{Kind: KindView, Detail: files[0] + " · " + n}, true
		}
	case "sed":
		if v, ok := sedView(args[1:]); ok {
			return Step{Kind: KindView, Detail: v}, true
		}
	case cmdGrep, "rg", "egrep", "ag":
		return grepStep(args), true
	case "find", "fd":
		return Step{Kind: KindFind, Detail: strings.Join(args[1:], " ")}, true
	case "ls", "tree":
		dir := strings.Join(operands(args[1:]), " ")
		if dir == "" {
			dir = "."
		}

		return Step{Kind: KindList, Detail: dir}, true
	case "git":
		return Step{Kind: KindGit, Detail: strings.Join(args[1:], " ")}, true
	case "python", "python3", "node", "ruby", "perl", "bash", "sh":
		if content := w.heredoc(redirs); content != "" {
			lang := map[string]string{"python": "x.py", "python3": "x.py", "node": "x.js", "ruby": "x.rb", "perl": "x.pl"}[name]
			if lang == "" {
				lang = "x.sh"
			}

			return Step{Kind: KindScript, Detail: name + " (" + lineCount(content) + ")", Content: content, Lang: lang}, true
		}
	default:
	}

	return Step{Kind: KindRun, Detail: w.text(c)}, true
}

// writeStep is a Write or Append of content to target.
func writeStep(kind, target, content string) Step {
	return Step{Kind: kind, Detail: target + " (" + lineCount(content) + ")", Content: content, Lang: target}
}
