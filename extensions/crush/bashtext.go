package crush

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// heredoc is the body of a << or <<- redirection, if any.
func (w *bashWalker) heredoc(redirs []*syntax.Redirect) string {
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

func (w *bashWalker) text(n syntax.Node) string {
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

func (w *bashWalker) stmtsText(stmts []*syntax.Stmt) string {
	if len(stmts) == 0 {
		return ""
	}

	start, end := int(stmts[0].Pos().Offset()), int(stmts[len(stmts)-1].End().Offset())

	return strings.TrimRight(w.src[start:end], "; ")
}

// words are the arguments as written, with plain quotes removed.
//
//nolint:gocognit // a switch over the shapes of a word
func (w *bashWalker) words(ws []*syntax.Word) []string {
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
