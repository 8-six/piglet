package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

func TestLSPBodies(t *testing.T) {
	tests := []struct {
		name string
		body cards.Body
		args map[string]any
		res  cards.Result
		want string
	}{
		{
			name: "symbol read", body: symbolBody,
			res:  cards.Result{Text: "function Run  pkg/x.go:12-13\n12\tfunc Run() {\n13\t}"},
			want: "function Run pkg/x.go\n12  func Run() {\n13  }",
		},
		{
			name: "two symbols", body: symbolBody,
			res:  cards.Result{Text: "type A  a.go:1-1\n1\ttype A int\n\ntype B  b.go:5-5\n5\ttype B int"},
			want: "type A a.go\n1  type A int\ntype B b.go\n5  type B int",
		},
		{
			name: "symbol text it cannot read", body: symbolBody, res: cards.Result{Text: "no such symbol"},
			want: "no such symbol",
		},
		{
			name: "diagnostics", body: diagnosticsBody,
			res:  cards.Result{Text: "main.go\n  3:1 error bad\n  4:2 warning meh\n\n  5:3 plain"},
			want: "main.go\n× 3:1 bad\n▲ 4:2 meh\n× 5:3 plain",
		},
		{
			name: "diagnostics in another mode show the output", body: diagnosticsBody,
			args: map[string]any{"mode": "summary"}, res: cards.Result{Text: "3 errors"}, want: "3 errors",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(tt.body(nil, tt.args, tt.res), "\n")
			if got != tt.want {
				t.Errorf("body =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestDiagnosticsPaintErrorsAndWarningsApart(t *testing.T) {
	mark := rowtext.Paint(func(token, text string) string { return "<" + token + ">" + text })

	got := diagnosticsBody(mark, nil, cards.Result{Text: "  1:1 error a\n  2:2 warning b"})
	if got[0] != "<error>× <text>1:1 a" || got[1] != "<warning>▲ <text>2:2 b" {
		t.Errorf("rows = %q", got)
	}
}
