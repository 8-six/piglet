// Package shell reads a shell command into the operations it performs, so a tool card can list "View", "Grep" or
// "Write" steps instead of the raw command line.
package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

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
