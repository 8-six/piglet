package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
)

func TestBashBody(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		res  cards.Result
		want string
	}{
		{
			name: "steps then output", args: map[string]any{"command": "cd src && ls"}, res: cards.Result{Text: "a.go"},
			want: "     Dir    src\n  && List   .\n\na.go",
		},
		{
			name: "single program shows output only", args: map[string]any{"command": "go test"},
			res: cards.Result{Text: "ok"}, want: "ok",
		},
		{
			name: "unreadable command shows output only", args: map[string]any{"command": "echo 'x"},
			res: cards.Result{Text: "?"}, want: "?",
		},
		{
			name: "steps without output end at the steps", args: map[string]any{"command": "cd a && cd b"},
			want: "     Dir    a\n  && Dir    b",
		},
		{
			name: "heredoc content shows numbered under its step",
			args: map[string]any{"command": "cat > f.txt <<EOF\nhi\nyo\nEOF"},
			want: "     Write  f.txt (2 lines)\n       1  hi\n       2  yo",
		},
		{
			name: "loop body is indented", args: map[string]any{"command": "for f in a; do cat $f; done"},
			want: "     Run    for f in a\n       View   $f",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(bashBody(nil, tt.args, tt.res), "\n")
			if got != tt.want {
				t.Errorf("body =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}
