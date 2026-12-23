package permission

import (
	"slices"
	"testing"
)

const (
	rmRF = "rm -rf x"
	rmX  = "rm x"
)

func TestParseLine_SplitsAndStripsWrappers(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []string
	}{
		{name: "operators", line: "a && b | c", want: []string{"a", "b", "c"}},
		{name: "quoted words", line: "echo 'a b' && rm -rf x", want: []string{"echo 'a b'", rmRF}},
		{
			name: "sudo env path", line: "sudo -u root env FOO=1 /bin/rm -rf x",
			want: []string{"sudo -u root env FOO=1 /bin/rm -rf x", rmRF},
		},
		{
			name: "nested timeout", line: "env A=1 timeout -s KILL 5 rm -rf x",
			want: []string{"env A=1 timeout -s KILL 5 rm -rf x", rmRF},
		},
		{name: "timeout", line: "timeout 5 rm x", want: []string{"timeout 5 rm x", rmX}},
		{name: "bash c", line: `bash -c "echo ok; rm x"`, want: []string{`bash -c "echo ok; rm x"`, "echo ok", rmX}},
		{name: "sh lc", line: "sh -lc 'rm x'", want: []string{"sh -lc 'rm x'", rmX}},
		{name: "eval", line: `eval "rm x"`, want: []string{`eval "rm x"`, rmX}},
		{name: "runtime script", line: `bash -c "$CMD"`, want: []string{`bash -c "$CMD"`}},
		{name: "parse failure", line: `echo "unterminated`, want: []string{`echo "unterminated`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := parseLine(tc.line); !slices.Equal(got, tc.want) {
				t.Fatalf("parseLine(%q) = %q; want %q", tc.line, got, tc.want)
			}
		})
	}
}

func TestSubject_SelectionAndShellToolDetection(t *testing.T) {
	cases := []struct {
		name  string
		tool  string
		input map[string]any
		want  string
		kind  Kind
	}{
		{
			name: "shell command", tool: toolBash, input: shellInput("echo a && rm x"),
			want: "echo a", kind: KindCommand,
		},
		{name: "cmd fallback", tool: "shell", input: map[string]any{"cmd": "ls"}, want: "ls", kind: KindCommand},
		{name: "script fallback", tool: "sh", input: map[string]any{"script": "pwd"}, want: "pwd", kind: KindCommand},
		{name: "empty shell", tool: toolBash, input: map[string]any{}, want: "", kind: KindCommand},
		{name: "path key", tool: toolWrite, input: pathInput(fileA), want: fileA, kind: KindPath},
		{name: "file path key", tool: toolEdit, input: map[string]any{"file_path": "b.txt"}, want: "b.txt", kind: KindPath},
		{name: "camel file path", tool: toolEdit, input: map[string]any{"filePath": "c.txt"}, want: "c.txt", kind: KindPath},
		{name: "file key", tool: toolRead, input: map[string]any{"file": "d.txt"}, want: "d.txt", kind: KindPath},
		{name: "pattern key", tool: "grep", input: map[string]any{"pattern": "TODO"}, want: "TODO", kind: KindPath},
		{
			name: "url key", tool: "fetch", input: map[string]any{"url": "https://example.com"},
			want: "https://example.com", kind: KindPath,
		},
		{name: "query key", tool: "search", input: map[string]any{"query": "go"}, want: "go", kind: KindPath},
		{name: "no subject", tool: "todo", input: map[string]any{}, want: "", kind: KindNone},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newCall("", tc.tool, tc.input)
			got, kind := c.subjects[0].text, c.kind

			if got != tc.want || kind != tc.kind {
				t.Fatalf("newCall(%s, %v) = %q, %d; want %q, %d", tc.tool, tc.input, got, kind, tc.want, tc.kind)
			}
		})
	}

	if !isShellTool("bash") || !isShellTool("my-shell") || !isShellTool("command-exec") {
		t.Fatal("shell tools should be detected")
	}

	if isShellTool("read") || isShellTool("todo") {
		t.Fatal("non-shell tools should not be detected as shell tools")
	}
}
