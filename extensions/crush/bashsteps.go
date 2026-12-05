package crush

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Commands the parser reads specially.
const (
	cmdHead = "head"
	cmdGrep = "grep"
	cmdCat  = "cat"
)

// Kinds of step.
const (
	stepView   = "View"
	stepWrite  = "Write"
	stepAppend = "Append"
	stepGrep   = "Grep"
	stepFind   = "Find"
	stepList   = "List"
	stepDir    = "Dir"
	stepScript = "Script"
	stepGit    = "Git"
	stepRun    = "Run"
)

// writeStep is a Write or Append of content to target.
func writeStep(kind, target, content string) bashStep {
	return bashStep{Kind: kind, Detail: target + " (" + lineCount(content) + ")", Content: content, Lang: target}
}

// bashStep is one operation.
type bashStep struct {
	// Kind is the operation: one of the step constants above.
	Kind string
	// Detail is what it acts on: "file.go:1-80", `"x" in *.go`, "go test ./...".
	Detail string
	// Content is a heredoc's text, for Write, Append and Script; Lang names its highlighting by file name.
	Content, Lang string
	// Op is how the step joins the one before: "", "&&", "||", ";" or "|".
	Op string
	// Depth is the nesting inside loops, subshells and functions.
	Depth int
}

// parseBash returns the steps of command, or nil when it cannot be read.
func parseBash(command string) []bashStep {
	f, err := syntax.NewParser(syntax.KeepComments(false)).Parse(strings.NewReader(command), "")
	if err != nil {
		return nil
	}

	w := bashWalker{src: command}

	for i, st := range f.Stmts {
		op := ""

		if i > 0 {
			op = ";"
		}

		w.stmt(st, op, 0)
	}

	if w.bad {
		return nil
	}

	return w.steps
}

type bashWalker struct {
	// src is the command's source, for the text of a statement.
	src string
	// steps are the steps found so far.
	steps []bashStep
	// bad is set when a part cannot be shown as steps, so the caller falls back to the plain command.
	bad bool
}

func (w *bashWalker) add(s bashStep, op string, depth int) {
	s.Op, s.Depth = op, depth
	w.steps = append(w.steps, s)
}

//nolint:cyclop // a switch over the shapes of a shell command
func (w *bashWalker) stmt(st *syntax.Stmt, op string, depth int) {
	if st == nil || st.Cmd == nil {
		return
	}

	switch c := st.Cmd.(type) {
	case *syntax.CallExpr:
		if s, ok := w.call(c, st.Redirs); ok {
			w.add(s, op, depth)
		}
	case *syntax.BinaryCmd:
		switch c.Op { //nolint:exhaustive // && and || share the default
		case syntax.Pipe, syntax.PipeAll:
			w.pipe(c, op, depth)
		default:
			w.stmt(c.X, op, depth)
			w.stmt(c.Y, c.Op.String(), depth)
		}
	case *syntax.Subshell:
		w.block(c.Stmts, op, depth)
	case *syntax.Block:
		w.block(c.Stmts, op, depth)
	case *syntax.ForClause:
		w.add(bashStep{Kind: stepRun, Detail: "for " + w.text(c.Loop)}, op, depth)
		w.block(c.Do, "", depth+1)
	case *syntax.WhileClause:
		w.add(bashStep{Kind: stepRun, Detail: "while " + w.stmtsText(c.Cond)}, op, depth)
		w.block(c.Do, "", depth+1)
	case *syntax.IfClause:
		w.add(bashStep{Kind: stepRun, Detail: "if " + w.stmtsText(c.Cond)}, op, depth)
		w.block(c.Then, "", depth+1)

		if c.Else != nil {
			w.add(bashStep{Kind: stepRun, Detail: "else"}, "", depth)
			w.block(c.Else.Then, "", depth+1)
		}
	default:
		w.add(bashStep{Kind: stepRun, Detail: w.text(st.Cmd)}, op, depth)
	}
}

func (w *bashWalker) block(stmts []*syntax.Stmt, op string, depth int) {
	for i, st := range stmts {
		if i > 0 {
			op = ";"
		}

		w.stmt(st, op, depth)
	}
}

// pipe reads a | b | c as one step when the tail only trims the head's output (head, tail, sort, wc, grep);
// otherwise each part is a step joined by "|".
func (w *bashWalker) pipe(c *syntax.BinaryCmd, op string, depth int) {
	var parts []*syntax.Stmt

	var flatten func(s *syntax.Stmt)

	flatten = func(s *syntax.Stmt) {
		if b, ok := s.Cmd.(*syntax.BinaryCmd); ok && (b.Op == syntax.Pipe || b.Op == syntax.PipeAll) {
			flatten(b.X)
			flatten(b.Y)

			return
		}

		parts = append(parts, s)
	}
	flatten(c.X)
	flatten(c.Y)

	first := len(w.steps)
	w.stmt(parts[0], op, depth)

	if len(w.steps) == first+1 {
		var notes []string

		filters := true

		for _, p := range parts[1:] {
			n, ok := w.filter(p)
			if !ok {
				filters = false

				break
			}

			notes = append(notes, n)
		}

		if filters {
			w.steps[first].Detail += " · " + strings.Join(notes, " · ")

			return
		}
	}

	for _, p := range parts[1:] {
		w.stmt(p, "|", depth)
	}
}

// filter names a pipe stage that only trims output: "first 20", "last 5", "sorted", "count", "matching x".
//
//nolint:cyclop,gocognit // a switch over the shapes of a shell command
func (w *bashWalker) filter(st *syntax.Stmt) (string, bool) {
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
func (w *bashWalker) call(c *syntax.CallExpr, redirs []*syntax.Redirect) (bashStep, bool) {
	if len(c.Args) == 0 {
		if len(c.Assigns) > 0 {
			return bashStep{Kind: stepRun, Detail: w.text(c)}, true
		}

		return bashStep{}, false
	}

	args := w.words(c.Args)
	name := path.Base(args[0])

	// Writes: cat > f <<EOF, echo x >> f, tee f <<EOF.
	for _, r := range redirs {
		target := w.text(r.Word)

		switch r.Op { //nolint:exhaustive // only output redirections write
		case syntax.RdrOut, syntax.AppOut, syntax.RdrClob:
			if name == cmdCat || name == "echo" || name == "printf" {
				kind := stepWrite

				if r.Op == syntax.AppOut {
					kind = stepAppend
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
		kind := stepWrite

		if slices.Contains(args[1:], "-a") {
			kind = stepAppend
		}

		target := firstOperand(args[1:])

		return writeStep(kind, target, content), true
	}

	switch name {
	case "cd", "pushd":
		return bashStep{Kind: stepDir, Detail: strings.Join(args[1:], " ")}, true
	case cmdCat, "bat", "less":
		files := operands(args[1:])
		if len(files) == 0 {
			break
		}

		return bashStep{Kind: stepView, Detail: strings.Join(files, ", ")}, true
	case cmdHead, "tail":
		files := operands(args[1:])
		if len(files) == 1 {
			n, _ := w.filter(&syntax.Stmt{Cmd: c})

			return bashStep{Kind: stepView, Detail: files[0] + " · " + n}, true
		}
	case "sed":
		if v, ok := sedView(args[1:]); ok {
			return bashStep{Kind: stepView, Detail: v}, true
		}
	case cmdGrep, "rg", "egrep", "ag":
		return grepStep(args), true
	case "find", "fd":
		return bashStep{Kind: stepFind, Detail: strings.Join(args[1:], " ")}, true
	case "ls", "tree":
		dir := strings.Join(operands(args[1:]), " ")
		if dir == "" {
			dir = "."
		}

		return bashStep{Kind: stepList, Detail: dir}, true
	case "git":
		return bashStep{Kind: stepGit, Detail: strings.Join(args[1:], " ")}, true
	case "python", "python3", "node", "ruby", "perl", "bash", "sh":
		if content := w.heredoc(redirs); content != "" {
			lang := map[string]string{"python": "x.py", "python3": "x.py", "node": "x.js", "ruby": "x.rb", "perl": "x.pl"}[name]
			if lang == "" {
				lang = "x.sh"
			}

			return bashStep{Kind: stepScript, Detail: name + " (" + lineCount(content) + ")", Content: content, Lang: lang}, true
		}
	default:
	}

	return bashStep{Kind: stepRun, Detail: w.text(c)}, true
}
