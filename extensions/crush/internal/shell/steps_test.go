package shell

import (
	"strings"
	"testing"
)

func lines(steps []Step) string {
	out := make([]string, 0, len(steps))

	for _, s := range steps {
		line := strings.Repeat("  ", s.Depth) + s.Kind + " " + s.Detail
		if s.Op != "" && s.Op != ";" {
			line = s.Op + " " + line
		}

		out = append(out, line)
	}

	return strings.Join(out, "\n")
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
	}{
		{"plain program", "go test ./...", "Run go test ./..."},
		{"view", "cat main.go", "View main.go"},
		{"sed range", "sed -n '10,20p' main.go", "View main.go:10-20"},
		{"head trims", "cat a.go | head -5", "View a.go · first 5"},
		{"filters chain", "grep -rn x . | sort | wc -l", `Grep "x" in . · sorted · count`},
		{"pipe into a program", "cat a | jq .", "View a\n| Run jq ."},
		{"grep with glob", `grep -rn "TODO" --include=*.go src`, `Grep "TODO" in *.go, src`},
		{"chain", "cd src && go build", "Dir src\n&& Run go build"},
		{"or", "make || echo failed", "Run make\n|| Run echo failed"},
		{"sequence", "ls; pwd", "List .\nRun pwd"},
		{"heredoc write", "cat > a.txt <<EOF\nhi\nthere\nEOF", "Write a.txt (2 lines)"},
		{"append", "echo hi >> log.txt", "Append log.txt (1 line)"},
		{"for loop nests", "for f in a b; do cat $f; done", "Run for f in a b\n  View $f"},
		{"if with else", "if true; then ls; else pwd; fi", "Run if true\n  List .\nRun else\n  Run pwd"},
		{"unreadable", "echo 'unterminated", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lines(Parse(tt.command)); got != tt.want {
				t.Errorf("Parse(%q) =\n%s\nwant\n%s", tt.command, got, tt.want)
			}
		})
	}
}

func TestParseKeepsTheHeredocContent(t *testing.T) {
	steps := Parse("python3 <<EOF\nprint(1)\nEOF")
	if len(steps) != 1 || steps[0].Kind != KindScript || steps[0].Content != "print(1)" || steps[0].Lang != "x.py" {
		t.Errorf("steps = %+v", steps)
	}
}
