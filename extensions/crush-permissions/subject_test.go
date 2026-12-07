package crushpermissions

import (
	"slices"
	"testing"
)

func TestCommandsSplitsALine(t *testing.T) {
	got := Commands(`git status && npm  i | grep "a b"; echo ok`)
	want := []string{"git status", "npm i", `grep "a b"`, "echo ok"}

	if !slices.Equal(got, want) {
		t.Errorf("Commands = %q, want %q", got, want)
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, s string
		want       bool
	}{
		{"git *", "git", true},
		{"git *", "git push", true},
		{"git *", "gitk", false},
		{"*.go", "main.go", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"*", "", true},
	}

	for _, tt := range tests {
		if got := Match(tt.pattern, tt.s); got != tt.want {
			t.Errorf("Match(%q, %q) = %v", tt.pattern, tt.s, got)
		}
	}
}

func TestSubjectsReadTheToolsInput(t *testing.T) {
	if got := Subjects("read", map[string]any{"path": "/a"}); !slices.Equal(got, []string{"/a"}) {
		t.Errorf("read = %q", got)
	}

	if got := Subjects("todo", nil); !slices.Equal(got, []string{""}) {
		t.Errorf("todo = %q", got)
	}
}

func TestCommandsListWrappedCommandsBare(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{line: "/bin/rm x", want: "rm x"},
		{line: "sudo -u root rm -rf x", want: "rm -rf x"},
		{line: "env FOO=1 rm x", want: "rm x"},
		{line: "command rm x", want: "rm x"},
		{line: "timeout 5 rm x", want: "rm x"},
		{line: "nice -n 5 nohup rm x", want: "rm x"},
		{line: `bash -c 'cd /tmp && rm x'`, want: "rm x"},
		{line: `sh -ec "rm x"`, want: "rm x"},
		{line: `eval "rm x"`, want: "rm x"},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got := Commands(tt.line)
			if !slices.Contains(got, tt.want) {
				t.Errorf("Commands(%q) = %q, want it to hold %q", tt.line, got, tt.want)
			}
		})
	}
}

func TestADenyRuleCatchesAWrappedCommand(t *testing.T) {
	p := Policy{Enabled: true, Rules: []Rule{{Tool: "bash", Pattern: "rm *", Action: Deny}}}

	for _, line := range []string{"sudo rm -rf /", "/usr/bin/rm x", `bash -c "rm x"`} {
		if d := p.Decide("bash", map[string]any{"command": line}); d.Action != Deny {
			t.Errorf("Decide(%q) = %s, want deny", line, d.Action)
		}
	}
}

func TestPlainCommandsAreListedOnce(t *testing.T) {
	got := Commands("git status")
	if len(got) != 1 {
		t.Errorf("Commands = %q, want one command", got)
	}
}
