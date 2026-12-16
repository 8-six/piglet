// Package shell reads a shell command into the operations it performs, so a tool card can list "View", "Grep" or
// "Write" steps instead of the raw command line.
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

// Step is one operation of a shell command, such as viewing a file or running a program.
type Step struct {
	// Kind is the operation: one of the Kind constants.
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

// The kinds of [Step].
const (
	KindView   = "View"
	KindWrite  = "Write"
	KindAppend = "Append"
	KindGrep   = "Grep"
	KindFind   = "Find"
	KindList   = "List"
	KindDir    = "Dir"
	KindScript = "Script"
	KindGit    = "Git"
	KindRun    = "Run"
)

// Commands the parser reads specially.
const (
	cmdHead = "head"
	cmdGrep = "grep"
	cmdCat  = "cat"
)

// Parse returns the steps of command, or nil when it cannot be read.
func Parse(command string) []Step {
	f, err := syntax.NewParser(syntax.KeepComments(false)).Parse(strings.NewReader(command), "")
	if err != nil {
		return nil
	}

	w := walker{src: command}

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

type walker struct {
	// src is the command's source, for the text of a statement.
	src string
	// steps are the steps found so far.
	steps []Step
	// bad is set when a part cannot be shown as steps, so the caller falls back to the plain command.
	bad bool
}

func (w *walker) add(s Step, op string, depth int) {
	s.Op, s.Depth = op, depth
	w.steps = append(w.steps, s)
}

//nolint:cyclop // a switch over the shapes of a shell command
func (w *walker) stmt(st *syntax.Stmt, op string, depth int) {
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
		w.add(Step{Kind: KindRun, Detail: "for " + w.text(c.Loop)}, op, depth)
		w.block(c.Do, "", depth+1)
	case *syntax.WhileClause:
		w.add(Step{Kind: KindRun, Detail: "while " + w.stmtsText(c.Cond)}, op, depth)
		w.block(c.Do, "", depth+1)
	case *syntax.IfClause:
		w.add(Step{Kind: KindRun, Detail: "if " + w.stmtsText(c.Cond)}, op, depth)
		w.block(c.Then, "", depth+1)

		if c.Else != nil {
			w.add(Step{Kind: KindRun, Detail: "else"}, "", depth)
			w.block(c.Else.Then, "", depth+1)
		}
	default:
		w.add(Step{Kind: KindRun, Detail: w.text(st.Cmd)}, op, depth)
	}
}

func (w *walker) block(stmts []*syntax.Stmt, op string, depth int) {
	for i, st := range stmts {
		if i > 0 {
			op = ";"
		}

		w.stmt(st, op, depth)
	}
}

// pipe reads a | b | c as one step when the tail only trims the head's output (head, tail, sort, wc, grep); otherwise
// each part is a step joined by "|".
func (w *walker) pipe(c *syntax.BinaryCmd, op string, depth int) {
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

// heredoc is the body of a << or <<- redirection, if any.
func (w *walker) heredoc(redirs []*syntax.Redirect) string {
	for _, r := range redirs {
		if (r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc) && r.Hdoc != nil {
			// The node ends after the closing delimiter's line; drop it.
			body := strings.TrimSuffix(w.text(r.Hdoc), "\n")
			if i := strings.LastIndex(body, "\n"); i >= 0 {
				return body[:i]
			}

			return ""
		}
	}

	return ""
}

// text is the source of n, or "" for a node without a position; a position outside the source marks the walk bad.
func (w *walker) text(n syntax.Node) string {
	if n == nil || !n.Pos().IsValid() || !n.End().IsValid() {
		return ""
	}

	start, end := int(n.Pos().Offset()), int(n.End().Offset())
	if start < 0 || end > len(w.src) || start > end {
		w.bad = true

		return ""
	}

	return w.src[start:end]
}

// stmtsText is the source of stmts from the first to the last, without trailing separators.
func (w *walker) stmtsText(stmts []*syntax.Stmt) string {
	if len(stmts) == 0 {
		return ""
	}

	start, end := int(stmts[0].Pos().Offset()), int(stmts[len(stmts)-1].End().Offset())

	return strings.TrimRight(w.src[start:end], "; ")
}

// words are the arguments as written, with plain quotes removed.
func (w *walker) words(ws []*syntax.Word) []string { //nolint:gocognit // a switch over the shapes of a word
	out := make([]string, len(ws))

	for i, word := range ws {
		if lit := word.Lit(); lit != "" {
			out[i] = lit

			continue
		}

		if len(word.Parts) == 1 {
			switch q := word.Parts[0].(type) {
			case *syntax.SglQuoted:
				out[i] = q.Value

				continue
			case *syntax.DblQuoted:
				if len(q.Parts) == 1 {
					if l, ok := q.Parts[0].(*syntax.Lit); ok {
						out[i] = l.Value

						continue
					}
				}
			default:
			}
		}

		out[i] = w.text(word)
	}

	return out
}
