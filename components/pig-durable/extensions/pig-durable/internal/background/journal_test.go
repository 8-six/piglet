package background

import (
	"os/exec"
	"testing"
)

func TestAliveMatchesTheCommand(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "bash", "-c", "sleep 30")

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill() // the test is over
		_ = cmd.Wait()
	})

	if !alive(cmd.Process.Pid, "sleep 30") {
		t.Fatal("the running command reads as gone")
	}

	if alive(cmd.Process.Pid, "make test") || alive(0, "sleep 30") {
		t.Fatal("another command reads as the job")
	}
}
