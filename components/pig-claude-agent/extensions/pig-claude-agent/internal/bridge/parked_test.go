package bridge

import "testing"

func TestBridge_DivergenceReason(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := newQueryContext()

	err := q.recording.Users([]map[string]any{user("a")}, 0, "p", true, false)
	if err != nil {
		t.Fatal(err)
	}

	for text, want := range map[string]string{"a": "", "b": "history-diverged at message 0"} {
		got, reasonErr := b.divergenceReason(q, []map[string]any{user(text)})
		if reasonErr != nil || got != want {
			t.Errorf("reason(%q) = %q, %v", text, got, reasonErr)
		}
	}

	q.historyStale = true

	got, err := b.divergenceReason(q, nil)
	if err != nil || got != "rewrite-event" {
		t.Errorf("stale = %q, %v", got, err)
	}
}
