package bridge

import (
	"os"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

func TestTurnStart_IsTheTrailingUserRun(t *testing.T) {
	a := map[string]any{"role": "assistant"}

	for want, messages := range map[int][]map[string]any{
		0: {user("a"), user("b")}, 2: {user("a"), a, user("b")}, 1: {a},
	} {
		if got := turnStart(messages); got != want {
			t.Errorf("turnStart(%v) = %d, want %d", messages, got, want)
		}
	}
}

func TestBridge_SyncImportsThenDropsAMissingTranscript(t *testing.T) {
	h := newHarness(t)
	messages := []map[string]any{
		user("one"),
		{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "two"}}},
		user("three"),
	}
	sync := func() SyncResult {
		r, err := h.b.syncSharedSession(h.host, "pi-1", messages, nil, h.host.cwd, "m", "d")
		if err != nil {
			t.Fatal(err)
		}

		return r
	}

	got := sync()
	if got.Path != "rebuild" || !got.Created || got.SessionID == "" || len(got.Recorded.Digests) != 2 {
		t.Fatalf("result = %+v", got)
	}

	h.b.setSessionStateFor("pi-1", &SessionState{
		CCSessionID: got.TargetSessionID, Cwd: h.host.cwd, Model: "m", PromptDigest: "d", Recording: got.Recorded,
	})

	if again := sync(); again.Path != "reuse" || again.SessionID != got.TargetSessionID {
		t.Errorf("unchanged = %+v", again)
	}

	h.b.markRebuildForSession("pi-1", "test")

	if fork := sync(); fork.Path != "fork" || fork.ForkAt != got.Recorded.UUIDs[1] {
		t.Errorf("dirty = %+v", fork)
	}

	assertReimported(t, h.host.cwd, got.TargetSessionID, sync)
}

// assertReimported removes the transcript and expects the history imported into a new session.
func assertReimported(t *testing.T, cwd, id string, sync func() SyncResult) {
	t.Helper()

	err := os.Remove(ccsession.SessionPath("", cwd, id))
	if err != nil {
		t.Fatal(err)
	}

	if fresh := sync(); fresh.Path != "rebuild" || fresh.TargetSessionID == id {
		t.Errorf("missing transcript = %+v", fresh)
	}
}

func TestBridge_SyncRewritesOnlyWhatChanged(t *testing.T) {
	h := newHarness(t)
	reply := func(s string) map[string]any {
		return map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": s}}}
	}
	messages := []map[string]any{user("1"), reply("2"), user("3"), reply("4"), user("5")}

	first, err := h.b.syncSharedSession(h.host, "pi-1", messages, nil, h.host.cwd, "m", "d")
	if err != nil {
		t.Fatal(err)
	}

	h.b.setSessionStateFor("pi-1", &SessionState{
		CCSessionID: first.TargetSessionID, Cwd: h.host.cwd, Model: "m", PromptDigest: "d", Recording: first.Recorded,
	})

	messages[3] = reply("changed")

	got, err := h.b.syncSharedSession(h.host, "pi-1", messages, nil, h.host.cwd, "m", "d")
	if err != nil {
		t.Fatal(err)
	}

	if got.Path != "prefix-write" || got.Recorded.UUIDs[1] != first.Recorded.UUIDs[1] ||
		got.Recorded.UUIDs[3] == first.Recorded.UUIDs[3] {
		t.Errorf("result = %+v\nfirst = %+v", got, first.Recorded)
	}
}
