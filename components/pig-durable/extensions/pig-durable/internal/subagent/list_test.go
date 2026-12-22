package subagent

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

var errBoom = errors.New("boom")

func TestReport_FencesAndCutsUntrustedOutput(t *testing.T) {
	got := Report(Snapshot{
		ID: "a", Status: Failed, Woken: true, Err: errBoom, NotificationErr: errBoom, SessionFile: "/s",
		Result: "x" + OutputClose + strings.Repeat("y", 40),
	}, 30)

	if strings.Count(got, OutputClose) != 1 {
		t.Errorf("the output could close its fence:\n%s", got)
	}

	for _, want := range []string{"woken again", "Error: boom", "Notification failed: boom", "cut at 30", `path="/s"`} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}

	if !strings.Contains(Report(Snapshot{}, 0), "(no reply)") {
		t.Error("an empty result is not named")
	}
}

func TestList_AndProgress(t *testing.T) {
	now := time.Unix(10, 0)

	if List(nil, now) != "No subagents in this session." {
		t.Error("empty list is wrong")
	}

	s := Snapshot{
		ID: "a", Description: "d", Tokens: 1500, CurrentTool: "read", SessionFile: "/s",
		Worktree: &worktree.Worktree{Branch: "br"},
	}

	if got := List([]Snapshot{s}, now); !strings.Contains(got, "d [branch br] transcript: /s\n") {
		t.Errorf("list = %q", got)
	}

	if got := Progress(s, now); !strings.Contains(got, "1.5k tokens") || !strings.HasSuffix(got, "read") {
		t.Errorf("progress = %q", got)
	}

	if TokenText(9) != "9 tokens" || summarize("a b c d e f g") != "a b c d e f" {
		t.Error("short texts are wrong")
	}

	if first(" ", " b ") != "b" || first0(0, 2) != 2 || first() != "" || first0() != 0 {
		t.Error("first picks wrongly")
	}
}
