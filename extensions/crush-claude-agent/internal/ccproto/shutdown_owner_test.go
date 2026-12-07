package ccproto

import (
	"os/exec"
	"testing"
	"time"
)

// TestShutdownOwnerKillsOnlyThatOwnersChildren pins the fix for instances sharing one process: a subagent's
// session_shutdown must not kill the main session's Claude Code.
func TestShutdownOwnerKillsOnlyThatOwnersChildren(t *testing.T) {
	start := func(owner any) (*Process, chan error) {
		cmd := exec.Command("sleep", "30")

		err := cmd.Start()
		if err != nil {
			t.Skip("no sleep binary:", err)
		}

		p := &Process{cmd: cmd}

		trackedMu.Lock()
		tracked[p] = owner
		trackedMu.Unlock()

		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		t.Cleanup(func() {
			_ = cmd.Process.Kill()

			trackedMu.Lock()
			delete(tracked, p)
			trackedMu.Unlock()
		})

		return p, done
	}

	main, child := new(int), new(int)
	_, mainDone := start(main)
	_, childDone := start(child)

	ShutdownOwner(child)

	select {
	case <-childDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the owner's child was not killed")
	}

	select {
	case <-mainDone:
		t.Fatal("another owner's child was killed")
	case <-time.After(200 * time.Millisecond):
	}

	ShutdownOwner(nil)

	select {
	case <-mainDone:
		t.Fatal("a nil owner must kill nothing")
	case <-time.After(100 * time.Millisecond):
	}
}
