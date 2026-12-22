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
