package shell

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// filter names a pipe stage that only trims output: "first 20", "last 5", "sorted", "count", "matching x".
//
//nolint:cyclop,gocognit // a switch over the shapes of a shell command
func (w *walker) filter(st *syntax.Stmt) (string, bool) {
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
