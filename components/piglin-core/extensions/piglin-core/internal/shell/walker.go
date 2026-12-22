package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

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
