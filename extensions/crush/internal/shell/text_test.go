package shell

import (
	"slices"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"
)

func parseCall(t *testing.T, src string) (*walker, *syntax.Stmt) {
	t.Helper()

	f, err := syntax.NewParser().Parse(strings.NewReader(src), "")
	if err != nil || len(f.Stmts) != 1 {
		t.Fatalf("parse %q: %v", src, err)
	}

	return &walker{src: src}, f.Stmts[0]
}

func TestWalkerWordsRemovePlainQuotes(t *testing.T) {
	w, st := parseCall(t, `grep 'a b' "c d" plain "x$HOME"`)

	call, ok := st.Cmd.(*syntax.CallExpr)
	if !ok {
		t.Fatal("not a call")
	}

	got := w.words(call.Args)
	want := []string{"grep", "a b", "c d", "plain", `"x$HOME"`}

	if !slices.Equal(got, want) {
		t.Errorf("words = %q, want %q", got, want)
	}
}

func TestWalkerHeredocDropsTheDelimiter(t *testing.T) {
	w, st := parseCall(t, "cat > a.txt <<EOF\none\ntwo\nEOF")

	if got := w.heredoc(st.Redirs); got != "one\ntwo" {
		t.Errorf("heredoc = %q, want one\\ntwo", got)
	}

	w, st = parseCall(t, "cat > a.txt")
	if got := w.heredoc(st.Redirs); got != "" {
		t.Errorf("heredoc without one = %q", got)
	}
}

func TestWalkerTextOutsideTheSourceMarksTheWalkBad(t *testing.T) {
	w, st := parseCall(t, "ls")
	w.src = ""

	if got := w.text(st.Cmd); got != "" || !w.bad {
		t.Errorf("text = %q, bad = %v; want empty and bad", got, w.bad)
	}
}

func TestWalkerStmtsText(t *testing.T) {
	w := &walker{src: "a; b;"}
	f, _ := syntax.NewParser().Parse(strings.NewReader(w.src), "")

	if got := w.stmtsText(f.Stmts); got != "a; b" {
		t.Errorf("stmtsText = %q, want %q", got, "a; b")
	}

	if got := w.stmtsText(nil); got != "" {
		t.Errorf("stmtsText(nil) = %q", got)
	}
}
