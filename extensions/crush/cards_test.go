package crush

import (
	"slices"
	"strings"
	"testing"
)

func TestParseBash(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    []string // "Kind detail", with the joining op in front when there is one
	}{
		{name: "plain program", command: "go test ./...", want: []string{"Run go test ./..."}},
		{name: "view", command: "cat main.go", want: []string{"View main.go"}},
		{name: "sed range", command: "sed -n '10,20p' main.go", want: []string{"View main.go:10-20"}},
		{name: "head trims", command: "cat a.go | head -5", want: []string{"View a.go · first 5"}},
		{name: "grep with glob", command: `grep -rn "TODO" --include=*.go src`, want: []string{`Grep "TODO" in *.go, src`}},
		{name: "chain", command: "cd src && go build", want: []string{"Dir src", "&& Run go build"}},
		{name: "heredoc write", command: "cat > a.txt <<EOF\nhi\nthere\nEOF", want: []string{"Write a.txt (2 lines)"}},
		{name: "unreadable", command: "echo 'unterminated", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string

			for _, s := range parseBash(tt.command) {
				line := s.Kind + " " + s.Detail
				if s.Op != "" && s.Op != ";" {
					line = s.Op + " " + line
				}

				got = append(got, line)
			}

			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("steps = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBodies(t *testing.T) {
	tests := []struct {
		name string
		body bodyFunc
		args map[string]any
		res  toolResult
		want string
	}{
		{name: "empty output", body: outputBody, res: toolResult{}, want: "No output"},
		{
			name: "read numbers from the offset and leaves the note unnumbered", body: readBody,
			args: map[string]any{"offset": float64(9)},
			res:  toolResult{Text: "a\nb\n\n[3 more lines in file. Use offset=11 to continue.]"},
			want: " 9  a\n10  b\n[3 more lines in file. Use offset=11 to continue.]",
		},
		{
			name: "write numbers the content", body: writeBody, args: map[string]any{"content": "x\ny"},
			want: "1  x\n2  y",
		},
		{
			name: "edit without a diff shows the text", body: editBody, res: toolResult{Text: "done"}, want: "done",
		},
		{
			name: "edit diff", body: editBody,
			res:  toolResult{Details: map[string]any{"diff": "-1 old\n+1 new"}},
			want: "-1 old\n+1 new",
		},
		{
			name: "bash steps then output", body: bashBody,
			args: map[string]any{"command": "cd src && ls"}, res: toolResult{Text: "a.go"},
			want: "     Dir    src\n  && List   .\n\na.go",
		},
		{
			name: "bash single program shows output only", body: bashBody,
			args: map[string]any{"command": "go test"}, res: toolResult{Text: "ok"}, want: "ok",
		},
		{
			name: "symbol read", body: symbolBody,
			res:  toolResult{Text: "function Run  pkg/x.go:12-13\n12\tfunc Run() {\n13\t}"},
			want: "function Run pkg/x.go\n12  func Run() {\n13  }",
		},
		{
			name: "diagnostics", body: diagnosticsBody,
			res:  toolResult{Text: "main.go\n  3:1 error bad\n  4:2 warning meh"},
			want: "main.go\n× 3:1 bad\n▲ 4:2 meh",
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

func TestTodoBodyOrdersByStatus(t *testing.T) {
	args := map[string]any{"todos": []any{
		map[string]any{"content": "later", "status": "pending"},
		map[string]any{"content": "now", "status": "in_progress", "activeForm": "Doing now"},
		map[string]any{"content": "done", "status": "completed"},
	}}

	got := todoBody(nil, args, toolResult{})
	want := []string{"✓ done", "→ Doing now", "• later"}

	if !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}
