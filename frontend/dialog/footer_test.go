package dialog

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestEveryOverlayDrawsTheSharedFooter keeps the footer standard: a Frame with a title (an overlay of ours) sets Help,
// and Help is always a call of HelpLine, never a hand-made string.
func TestEveryOverlayDrawsTheSharedFooter(t *testing.T) {
	var files []string

	globs := []string{
		"../*.go", "*.go", "../quota/*.go", "../checkpoints/*.go", "../agents/*.go", "../context/*.go", "../prune/*.go",
		"../skills/*.go", "../keybinds/*.go",
	}

	for _, glob := range globs {
		found, err := filepath.Glob(glob)
		if err != nil {
			t.Fatal(err)
		}

		files = append(files, found...)
	}

	frames := 0

	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		for _, fields := range frameFields(file) {
			frames++

			if _, titled := fields["Title"]; titled && !callsHelpLine(fields["Help"]) {
				t.Errorf("%s: a titled Frame must set Help: HelpLine(...)", path)
			}
		}
	}

	if frames == 0 {
		t.Fatal("found no Frame literal; the test is looking in the wrong place")
	}
}

// frameFields is the keyed fields of every Frame literal in file.
func frameFields(file *ast.File) []map[string]ast.Expr {
	var out []map[string]ast.Expr

	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || !isFrame(lit.Type) {
			return true
		}

		fields := map[string]ast.Expr{}

		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}

			if key, ok := kv.Key.(*ast.Ident); ok {
				fields[key.Name] = kv.Value
			}
		}

		out = append(out, fields)

		return true
	})

	return out
}

func isFrame(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name == "Frame"
	case *ast.SelectorExpr:
		return e.Sel.Name == "Frame"
	default:
		return false
	}
}

func callsHelpLine(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}

	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name == "HelpLine"
	case *ast.SelectorExpr:
		return fn.Sel.Name == "HelpLine"
	default:
		return false
	}
}

func TestFooterLooksTheSameEverywhere(t *testing.T) {
	got := HelpLine(nil, []Hint{HintChoose, {KeyEnter, "preview"}, HintClose}, 80)
	if want := " ↑/↓ choose • enter preview • esc close"; ansi.Strip(got) != want {
		t.Errorf("footer = %q, want %q", ansi.Strip(got), want)
	}
}
