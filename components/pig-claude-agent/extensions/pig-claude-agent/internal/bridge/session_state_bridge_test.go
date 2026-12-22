package bridge

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBridge_ForkInheritsTheParentMirrorDirty(t *testing.T) {
	h := newHarness(t)
	h.b.setSessionStateFor("parent", &SessionState{CCSessionID: "cc", Recording: rec(true)})

	file := filepath.Join(t.TempDir(), "s.jsonl")

	err := os.WriteFile(file, []byte(`{"type":"session","id":"parent"}`+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = h.b.inheritSessionState(file, "child")
	if err != nil {
		t.Fatal(err)
	}

	child := h.b.sessionStateFor("child")
	if child == nil || child.CCSessionID != "cc" || !child.DirtyTail {
		t.Fatalf("child = %+v", child)
	}

	child.Digests[0] = "changed"

	if h.b.sessionStateFor("parent").Digests[0] != "a" || h.b.sessionStateFor("parent").DirtyTail {
		t.Error("the parent was changed")
	}

	err = h.b.inheritSessionState(file+".none", "other")
	if err != nil {
		t.Errorf("a missing parent file: %v", err)
	}

	err = os.WriteFile(file, []byte("{}\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = h.b.inheritSessionState(file, "other")
	if !errors.Is(err, errNoSessionHeader) {
		t.Errorf("no header: %v", err)
	}
}

func TestBridge_MarkRebuildArmsOnlyThatSession(t *testing.T) {
	h := newHarness(t)
	mine, other := newQueryContext(), newQueryContext()
	mine.piSessionID, other.piSessionID = "pi-1", "pi-2"
	h.b.registerContext(mine)
	h.b.registerContext(other)
	h.b.markRebuildForSession("pi-1", "test")

	if !h.b.contextStale(mine) || h.b.contextStale(other) || !h.b.hasRewriteMark("pi-1") {
		t.Error("the wrong contexts were armed")
	}

	h.b.clearRewriteMark("pi-1")

	if h.b.hasRewriteMark("pi-1") {
		t.Error("the mark stayed")
	}

	h.b.unregisterContext(mine)
	h.b.unregisterContext(other)

	if short("123456789") != "12345678" || short("1") != "1" {
		t.Error("short ids are wrong")
	}
}
