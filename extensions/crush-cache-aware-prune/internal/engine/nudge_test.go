//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

//nolint:cyclop // checks the threshold, boundary, disabled mode, step and text
func TestNudgeThresholdsNaturalBoundaryAndLargestRanges(t *testing.T) {
	cfg := testSettings(func(s *Settings) { s.Compress.Enabled = true })
	messages := testMessages(4000, "u", "c:a:read:a.txt", "c:b:read:b.txt", "u")
	messages = append(messages, testMessages(12000, "c:c:read:c.txt")...)
	messages = append(messages, map[string]any{"role": "user", "content": "next"})

	conv := index(messages)
	s := testState(cfg)
	now := time.Unix(1_700_000_000, 0)

	s.SetClock(func() time.Time { return now })

	if n := s.maybeNudge(conv, cfg, 149_999, Queued{}); n != nil {
		t.Fatal("below threshold must not nudge")
	}

	noBoundary := index(testMessages(4000, "u", "c:a:read:a.txt"))
	if n := s.maybeNudge(noBoundary, cfg, 150_000, Queued{}); n != nil {
		t.Fatal("non-user boundary must not nudge")
	}

	disabled := testSettings()
	if n := testState(disabled).maybeNudge(conv, disabled, 150_000, Queued{}); n != nil {
		t.Fatal("compress disabled must not nudge")
	}

	n := s.maybeNudge(conv, cfg, 150_000, Queued{})
	if n == nil {
		t.Fatal("expected a nudge")
	}

	if n.Tokens != 150_000 || n.Text == "" || n.At != now.UnixMilli() {
		t.Fatalf("nudge = %+v", n)
	}

	for _, want := range []string{"crush_compress", "turn 2", "turn 1", "c", "a", "b"} {
		if !strings.Contains(n.Text, want) {
			t.Errorf("nudge text missing %q:\n%s", want, n.Text)
		}
	}

	if strings.Index(n.Text, "turn 2") > strings.Index(n.Text, "turn 1") {
		t.Errorf("largest range should be listed first:\n%s", n.Text)
	}

	if len(s.nudgesCopy()) != 1 {
		t.Fatal("nudge should be stored")
	}

	if again := s.maybeNudge(conv, cfg, 224_999, Queued{}); again != nil {
		t.Fatal("less than +75k must not nudge again")
	}

	if again := s.maybeNudge(conv, cfg, 225_000, Queued{}); again == nil {
		t.Fatal("+75k must nudge again")
	}

	if len(s.nudgesCopy()) != 2 {
		t.Fatalf("nudges = %d", len(s.nudgesCopy()))
	}
}

func TestNudgeExcludesProtectedPrunedRestoredAndQueued(t *testing.T) {
	cfg := testSettings(func(s *Settings) {
		s.Compress.Enabled = true
		s.Strategies.Dedupe = false
		s.Strategies.Superseded = false
		s.Strategies.Errors = false
	})
	messages := testMessages(4000, "u", "c:a:read:a.txt", "c:b:read:b.txt", "c:c:edit:c.txt", "u")
	conv := index(messages)
	s := testState(cfg)
	s.ledger.apply(map[string]string{"a": "done"}, map[string]string{"a": kindDuplicate})
	s.ledger.add(Entry{Restored: []string{"b"}})

	queue := Queued{Order: []string{"c"}, Calls: map[string]string{"c": "x"}}

	n := s.maybeNudge(conv, cfg, 150_000, queue)
	if n != nil {
		t.Fatalf("no eligible range should remain: %+v", n)
	}
}

func TestNudgeDeterministicWithInjectedClock(t *testing.T) {
	cfg := testSettings(func(s *Settings) { s.Compress.Enabled = true })
	messages := testMessages(4000, "u", "c:a:read:a.txt", "c:b:read:b.txt", "u")
	messages = append(messages, testMessages(12000, "c:c:read:c.txt")...)
	messages = append(messages, map[string]any{"role": "user", "content": "next"})
	conv := index(messages)
	now := time.Unix(1_700_000_000, 0)

	first := testState(cfg)
	first.SetClock(func() time.Time { return now })
	n1 := first.maybeNudge(conv, cfg, 150_000, Queued{})

	second := testState(cfg)
	second.SetClock(func() time.Time { return now })
	n2 := second.maybeNudge(conv, cfg, 150_000, Queued{})

	if n1 == nil || n2 == nil || *n1 != *n2 {
		t.Fatalf("nudges differ: %+v vs %+v", n1, n2)
	}
}

func TestNudgePersistsAcrossRestore(t *testing.T) {
	n := Nudge{Text: "nudge", Tokens: 150_000, At: 5}

	raw, err := json.Marshal(map[string]any{"type": "custom", "customType": NudgeType, "data": n})
	if err != nil {
		t.Fatal(err)
	}

	s := NewState()
	s.Restore([]json.RawMessage{raw})

	got := s.nudgesCopy()
	if len(got) != 1 || got[0] != n {
		t.Fatalf("restored nudges = %+v", got)
	}
}
