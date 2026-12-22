package permission

import (
	"path/filepath"
	"testing"
)

func TestCallSubjects_ShellWrappersAndScripts(t *testing.T) {
	cfg := permissionConfig(t, `{"bash":{"rm *":"deny","git push *":"ask"}}`)

	cases := []struct {
		name    string
		command string
		want    Action
	}{
		{name: "split line", command: "echo ok && git push origin main", want: Ask},
		{name: "bare trailing pattern", command: "git push", want: Ask},
		{name: "sudo env and path", command: "sudo -u root env A=1 /bin/rm -rf x", want: Deny},
		{name: "timeout", command: "timeout 5 rm -rf x", want: Deny},
		{name: "bash c", command: `bash -c "echo ok; rm -rf x"`, want: Deny},
		{name: "sh c", command: "sh -lc 'rm -rf x'", want: Deny},
		{name: "eval", command: `eval "rm -rf x"`, want: Deny},
		{name: "allowed", command: "git status", want: Allow},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := decide(cfg, toolBash, shellInput(tc.command))
			if d.Action != tc.want {
				t.Fatalf("command %q = %+v; want %s", tc.command, d, tc.want)
			}
		})
	}
}

func TestCallSubjects_ExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg := permissionConfig(t, `{"write":{"~/.ssh/*":"deny","$HOME/notes/*":"ask"}}`)
	cases := []struct {
		path string
		want Action
	}{
		{path: filepath.Join(home, ".ssh", "id_rsa"), want: Deny},
		{path: filepath.Join(home, "notes", "today.md"), want: Ask},
		{path: filepath.Join(home, "notes", "sub", "today.md"), want: Allow},
	}

	for _, tc := range cases {
		if d := decide(cfg, toolWrite, pathInput(tc.path)); d.Action != tc.want {
			t.Fatalf("%s = %+v; want %s", tc.path, d, tc.want)
		}
	}
}
