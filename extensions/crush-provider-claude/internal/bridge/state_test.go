package bridge

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionStateForReadsThePersistedPointerOnceAndTreatsNoIDAsNoState(t *testing.T) {
	b, _, agentDir := newTestBridge(t, false)

	err := SaveSessionState(agentDir, "pi-1", *testState("cc-1"))
	if err != nil {
		t.Fatal(err)
	}

	got := b.sessionStateFor("pi-1")
	if got == nil || got.CCSessionID != "cc-1" || !got.DirtyTail {
		t.Fatalf("state = %+v, want the saved one, loaded dirty", got)
	}

	err = DeleteSessionState(agentDir, "pi-1")
	if err != nil {
		t.Fatal(err)
	}

	if b.sessionStateFor("pi-1") != got {
		t.Error("a second read went back to the disk")
	}

	if b.sessionStateFor("") != nil || b.sessionStateFor("unknown") != nil {
		t.Error("a session with no state, or no id, got one")
	}
}

func TestSetSessionStateForPlantsAndRemoves(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	state := testState("cc-1")

	b.setSessionStateFor("pi-1", state)

	if b.sessionStateFor("pi-1") != state {
		t.Fatal("the planted state was not returned")
	}

	b.setSessionStateFor("pi-1", nil)

	if b.sessionStateFor("pi-1") != nil {
		t.Error("nil did not remove the state")
	}

	b.setSessionStateFor("", state)

	if b.sessionStateFor("") != nil {
		t.Error("a session with no id got a state")
	}
}

func writeSessionHeader(t *testing.T, id string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "session.jsonl")

	err := os.WriteFile(path, []byte(`{"type":"session","id":"`+id+`"}`+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestInheritSessionStateGivesAForkTheParentsMirrorDirty(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	parent := testState("cc-parent")
	b.setSessionStateFor("pi-parent", parent)

	err := b.inheritSessionState(writeSessionHeader(t, "pi-parent"), "pi-child")
	if err != nil {
		t.Fatal(err)
	}

	child := b.sessionStateFor("pi-child")
	if child == nil || child.CCSessionID != "cc-parent" || !child.DirtyTail || parent.DirtyTail {
		t.Fatalf("child %+v, parent %+v: want a dirty copy and an untouched parent", child, parent)
	}
}

func TestInheritSessionStateToleratesAParentWithoutAFileOrState(t *testing.T) {
	b, _, _ := newTestBridge(t, false)

	err := b.inheritSessionState(filepath.Join(t.TempDir(), "missing.jsonl"), "pi-child")
	if err != nil {
		t.Errorf("a parent with no file: %v", err)
	}

	err = b.inheritSessionState(writeSessionHeader(t, "pi-parent"), "pi-child")
	if err != nil || b.sessionStateFor("pi-child") != nil {
		t.Errorf("a parent with no state: %v", err)
	}

	bad := filepath.Join(t.TempDir(), "bad.jsonl")

	err = os.WriteFile(bad, []byte("not a header\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = b.inheritSessionState(bad, "pi-child")
	if err == nil {
		t.Error("a file with no session header was accepted")
	}
}

func TestMarkRebuildForSessionMarksOnlyThatSessionAndItsParkedQueries(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	mine, other := testState("cc-1"), testState("cc-2")
	b.setSessionStateFor("pi-1", mine)
	b.setSessionStateFor("pi-2", other)

	parked, otherParked := b.addContext("pi-1"), b.addContext("pi-2")

	b.markRebuildForSession("pi-1", "session_compact")

	if !mine.DirtyTail || other.DirtyTail {
		t.Errorf("dirty tails: mine %t, other %t", mine.DirtyTail, other.DirtyTail)
	}

	if !b.isStale(parked) || b.isStale(otherParked) || !b.historyRewrittenFor("pi-1") || b.historyRewrittenFor("pi-2") {
		t.Error("the rewrite mark did not reach exactly the session's own queries")
	}

	b.markRebuildForSession("", "session_tree")

	if b.historyRewrittenFor("") {
		t.Error("an unattributed rewrite marked a session")
	}
}

func TestShortCutsLongIDsToEightCharacters(t *testing.T) {
	if short("abcdefghij") != "abcdefgh" || short("abc") != "abc" || short("") != "" {
		t.Errorf("short = %q %q %q", short("abcdefghij"), short("abc"), short(""))
	}
}

func TestLockSyncSerialisesOneSessionAndLeavesOthersFree(t *testing.T) {
	b, _, _ := newTestBridge(t, false)

	unlock := b.lockSync("pi-1")

	entered := make(chan struct{})

	go func() {
		defer close(entered)

		b.lockSync("pi-1")()
	}()

	select {
	case <-entered:
		t.Fatal("a second sync of the same session entered while the first held the lock")
	case <-time.After(50 * time.Millisecond):
	}

	b.lockSync("pi-2")() // another session is not blocked

	unlock()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the second sync never ran after the unlock")
	}
}

func TestWaitForSessionWriterWaitsForTheRealExit(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	exited := make(chan struct{})
	b.setWriter("cc-1", exited)

	err := b.waitForSessionWriter(context.Background(), "")
	if err != nil {
		t.Errorf("waiting on no session: %v", err)
	}

	err = b.waitForSessionWriter(context.Background(), "cc-other")
	if err != nil {
		t.Errorf("waiting on a session with no writer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = b.waitForSessionWriter(ctx, "cc-1")
	if err == nil {
		t.Error("a cancelled wait returned nil while the writer lives")
	}

	close(exited)

	err = b.waitForSessionWriter(context.Background(), "cc-1")
	if err != nil {
		t.Errorf("after the exit: %v", err)
	}
}

// A later query may already hold the slot, so a stale release must leave it alone.
func TestReleaseWriterOnlyForgetsItsOwnChannel(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	first, second := make(chan struct{}), make(chan struct{})

	b.setWriter("cc-1", first)
	b.setWriter("cc-1", second)
	b.releaseWriter("cc-1", first)

	if b.writers["cc-1"] != (<-chan struct{})(second) {
		t.Error("a stale release removed the newer writer")
	}

	b.releaseWriter("cc-1", second)

	if _, ok := b.writers["cc-1"]; ok {
		t.Error("the writer was not released")
	}
}
