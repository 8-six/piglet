package background

import (
	"os/exec"
	"testing"
	"time"
)

func TestAlive_MatchesTheCommand(t *testing.T) {
	// bash stays running: executing the sleep in its place would change its cmdline.
	cmd := exec.CommandContext(t.Context(), "bash", "-c", "sleep 30; true")

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill() // the test is over
		_ = cmd.Wait()
	})

	// The kernel shows an empty cmdline for a moment after the start.
	deadline := time.Now().Add(5 * time.Second)
	for !alive(cmd.Process.Pid, "sleep 30") {
		if time.Now().After(deadline) {
			t.Fatal("the running command reads as gone")
		}

		time.Sleep(time.Millisecond)
	}

	if alive(cmd.Process.Pid, "make test") || alive(0, "sleep 30") {
		t.Fatal("another command reads as the job")
	}
}
