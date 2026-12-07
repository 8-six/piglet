package permission

import "testing"

func TestSubjectForShellAndFile(t *testing.T) {
	command, _ := Subject("bash", map[string]any{"command": "ls"})

	path, _ := Subject("read", map[string]any{"path": "a.go"})
	if command != "ls" || path != "a.go" {
		t.Fatalf("subjects = %q, %q", command, path)
	}
}
