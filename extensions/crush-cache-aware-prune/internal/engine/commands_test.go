//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func handState(cfg Settings, messages []any) (*State, Model) {
	s, model := compressState(cfg, messages)
	s.mu.Lock()
	s.prof = resolve(model, 0)
	s.mu.Unlock()

	return s, model
}

//nolint:gocognit,cyclop // checks completions and every command
func TestCompletionsAndCommand(t *testing.T) {
	all := Completions("")

	for _, want := range []string{"now", "on", "off", "reload", "set", "restore", "hand", "status", "stats"} {
		found := false

		for _, item := range all {
			if item.Value == want {
				found = true
			}
		}

		if !found {
			t.Errorf("missing completion %q in %+v", want, all)
		}
	}

	if items := Completions("on"); len(items) != 0 {
		t.Errorf("exact prefix should not complete: %+v", items)
	}

	if items := Completions("re"); len(items) != 2 {
		t.Errorf("re completions = %+v", items)
	}

	if Completions("now extra") != nil {
		t.Error("spaces should not complete")
	}

	s := testState(testSettings())

	err := s.Command("now")
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	forced := s.forced
	s.mu.Unlock()

	if !forced {
		t.Fatal("now should set forced")
	}

	err = s.Command("off")
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	paused := s.paused
	s.mu.Unlock()

	if !paused {
		t.Fatal("off should pause")
	}

	err = s.Command("relax")
	if !errors.Is(err, ErrSubcommand) {
		t.Fatalf("unknown command err = %v", err)
	}
}

//nolint:gocognit,cyclop,funlen // covers hand target checks, hand prune, stats and restore
func TestHandTargetAndPruneWarmThenRestore(t *testing.T) {
	cfg := testSettings()
	messages := testMessages(4000, "u", "c:a:read:a.txt", "c:b:edit:b.txt", "u")
	s, _ := handState(cfg, messages)

	target, err := s.HandTarget("a")
	if err != nil || target.ID != "a" || target.Tool != "read" || target.Target != "a.txt" ||
		target.Tokens != 1000 || !target.Warm {
		t.Fatalf("target = %+v, %v", target, err)
	}

	_, err = s.HandTarget("missing")
	if !errors.Is(err, ErrUnknownCall) {
		t.Fatalf("unknown err = %v", err)
	}

	_, err = s.HandTarget("b")
	if !errors.Is(err, ErrProtectedCall) {
		t.Fatalf("protected err = %v", err)
	}

	entry, err := s.HandPrune("a")
	if err != nil {
		t.Fatal(err)
	}

	if entry.Kinds["a"] != kindHand || !strings.Contains(entry.Calls["a"], "by hand") {
		t.Fatalf("entry = %+v", entry)
	}

	s.mu.Lock()
	invalidated := s.invalidated
	s.mu.Unlock()

	if !invalidated {
		t.Fatal("hand prune must invalidate the cache")
	}

	if _, kind, ok := s.ledger.get("a"); !ok || kind != kindHand {
		t.Fatalf("ledger = %q %v", kind, ok)
	}

	st := s.ledger.snapshot()
	if st.WarmApplies != 1 || st.RebuildCost != 0 {
		t.Fatalf("warm hand stats before usage = %+v", st)
	}

	_, err = s.HandPrune("a")
	if !errors.Is(err, ErrAlreadyPruned) {
		t.Fatalf("already pruned err = %v", err)
	}

	restored, err := s.Unprune("a")
	if err != nil || len(restored.Restored) != 1 || restored.Restored[0] != "a" {
		t.Fatalf("unprune = %+v, %v", restored, err)
	}

	s.mu.Lock()
	invalidated = s.invalidated
	s.mu.Unlock()

	if !invalidated {
		t.Fatal("unprune must invalidate the cache")
	}

	_, err = s.HandTarget("a")
	if !errors.Is(err, ErrRestoredCall) {
		t.Fatalf("restored err = %v", err)
	}

	_, err = s.Unprune("missing")
	if !errors.Is(err, ErrNotPruned) {
		t.Fatalf("unprune missing err = %v", err)
	}
}

func TestStatusTextFooter(t *testing.T) {
	s := testState(testSettings())
	s.ledger.request(map[string]int{kindDuplicate: 1200})
	s.mu.Lock()
	s.pending, s.pendingToks = 2, 500
	s.queue = Queued{Order: []string{"a", "b"}, Tokens: 300}
	s.mu.Unlock()

	got := s.StatusText()
	for _, want := range []string{"pruned 1.2k", "pending 500", "compress queued 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("footer %q missing %q", got, want)
		}
	}

	err := s.Command("off")
	if err != nil {
		t.Fatal(err)
	}

	if got := s.StatusText(); got != "prune off" {
		t.Fatalf("paused footer = %q", got)
	}

	err = s.Command("on")
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	s.pending, s.pendingToks, s.queue = 0, 0, Queued{}
	s.mu.Unlock()
	s.ledger.reset()

	if got := s.StatusText(); got != "" {
		t.Fatalf("empty footer = %q", got)
	}
}

func TestStatusAndStatsReports(t *testing.T) {
	base := t.TempDir()
	agent := filepath.Join(base, "agent")
	file := GlobalPath(agent)
	writeTestFile(t, file, `{"unknownKey":true}`)

	s := NewState()
	s.UseSettings(agent, "")

	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	now := time.Unix(1_700_000_000, 0)

	s.SetClock(func() time.Time { return now })

	s.mu.Lock()
	s.prof = resolve(model, 0)
	s.ttls[modelKey(model.Provider, model.ID)] = time.Hour
	s.lastAt = now
	s.queue = Queued{Order: []string{"a"}, Tokens: 300}
	s.nudges = []Nudge{{Text: "n", Tokens: 150_000, At: now.UnixMilli()}}
	s.verdict = verdict{
		Apply: true, Warm: true, Reason: "saving passes", Horizon: 10, Removed: 500, Tail: 1000, Margin: 2,
		Saving: 50, Rebuild: 40, Paid: 20,
	}
	s.mu.Unlock()

	s.ledger.apply(map[string]string{"a": "text"}, map[string]string{"a": kindHand})
	s.ledger.request(map[string]int{kindHand: 80, kindCompress: 40})
	s.ledger.noteWarmApply()
	s.ledger.noteRebuild(20)

	used := 250_000

	status := s.StatusReport(model, 500_000, &used, CompactionSettings{})
	for _, want := range []string{
		"Profile:", "claude-sonnet-5-5", "read", "write", "observed", "Cache: warm",
		"horizon=10", "removed=500", "tail=1000", "margin=2", "saving=50", "rebuild=40", "rebuildCost=20",
		"Queued compress: 1", "Last nudge: 1", "Settings errors:", "unknownKey",
	} {
		if !strings.Contains(status, want) {
			t.Errorf("status missing %q:\n%s", want, status)
		}
	}

	stats := s.StatsReport()
	for _, want := range []string{"Requests: 1", "hand:", "compress:", "rebuild cost paid 20", "net savings", "1 warm"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats missing %q:\n%s", want, stats)
		}
	}

	missing := testState(testSettings()).StatusReport(model, 0, nil, CompactionSettings{})
	if !strings.Contains(missing, "Settings errors: none") || !strings.Contains(missing, "Last nudge: none") {
		t.Errorf("empty status:\n%s", missing)
	}
}
