package crushpermissions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writePolicy(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "permissions.json")

	err := os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoadKeepsFileOrderAndPutsTheDefaultFirst(t *testing.T) {
	p, err := Load(writePolicy(t, `{"enabled": true, "permission": {
		"bash": {"*": "ask", "git status": "allow", "npm *": {"action": "deny", "reason": "Use pnpm"}},
		"write": "deny",
		"*": "allow"}}`))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, tool, command string
		want                Action
	}{
		{name: "allowed command", tool: "bash", command: "git status", want: Allow},
		{name: "bare npm matches npm *", tool: "bash", command: "npm", want: Deny},
		{name: "other command asks", tool: "bash", command: "make", want: Ask},
		{name: "most restrictive part wins", tool: "bash", command: "git status && npm i", want: Deny},
		{name: "denied tool", tool: "write", want: Deny},
		{name: "default after other tools", tool: "read", want: Allow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := p.Decide(tt.tool, map[string]any{"command": tt.command})
			if got.Action != tt.want {
				t.Errorf("Decide = %+v, want %s", got, tt.want)
			}
		})
	}

	if d := p.Decide("bash", map[string]any{"command": "npm i"}); d.Rule == nil || d.Rule.Reason != "Use pnpm" {
		t.Errorf("deny reason lost: %+v", d)
	}
}

func TestDisabledMissingAndYolo(t *testing.T) {
	p, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || p.Decide("write", nil).Action != Allow {
		t.Errorf("missing file = %+v, %v", p, err)
	}

	p, _ = Load(writePolicy(t, `{"enabled": false, "permission": {"*": "deny"}}`))
	if p.Decide("write", nil).Action != Allow {
		t.Error("a disabled policy gates")
	}

	p, _ = Load(writePolicy(t, `{"enabled": true, "yoloMode": true, "permission": {"*": "ask", "rm": "deny"}}`))
	if p.Decide("write", nil).Action != Allow || p.Decide("rm", nil).Action != Deny {
		t.Error("yolo must allow asks and keep denies")
	}
}

func TestLoadReadsAToolSetToOneActionObject(t *testing.T) {
	p, err := Load(writePolicy(t, `{"enabled": true, "permission": {"todo": {"action": "deny", "reason": "Off today"}}}`))
	if err != nil {
		t.Fatal(err)
	}

	if d := p.Decide("todo", nil); d.Action != Deny || d.Rule.Reason != "Off today" {
		t.Errorf("Decide = %+v", d)
	}
}

func TestLoadRejectsAnUnknownAction(t *testing.T) {
	_, err := Load(writePolicy(t, `{"permission": {"bash": "maybe"}}`))
	if !errors.Is(err, ErrAction) {
		t.Errorf("err = %v, want ErrAction", err)
	}
}
