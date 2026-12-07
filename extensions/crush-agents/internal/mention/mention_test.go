package mention_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mention"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestMentionNames(t *testing.T) {
	got := mention.Names("ask @explore-3 and (@General) about it, mail me@x.io, see @explore-3.")
	want := []string{"explore-3", "General"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMentionNote(t *testing.T) {
	now := time.Now()
	runs := []subagent.Snapshot{
		{
			ID: "explore-3", Mode: "explore", Status: subagent.Done, Description: "find usages",
			Ended: now.Add(-time.Minute), SessionFile: "/s/c.jsonl",
		},
		{ID: "general-4", Mode: "general", Status: subagent.Running, Description: "fix build"},
	}

	modes := []mode.Mode{{Name: "explore", Description: "reads"}}

	note := mention.Note("what did @explore-3 find? tell @general-4 to stop; try @explore; open @src/main.go",
		runs, modes, now)

	for _, want := range []string{
		"@explore-3 is a subagent of this session (mode explore, done 1m0s ago",
		`agent action=status id="explore-3"`,
		`read_session path="/s/c.jsonl"`,
		`agent action=steer id="general-4"`,
		`subagent_type="explore"`,
	} {
		if !strings.Contains(note, want) {
			t.Errorf("note lacks %q:\n%s", want, note)
		}
	}

	if strings.Contains(note, "src") {
		t.Errorf("file mention should be ignored:\n%s", note)
	}

	if mention.Note("plain text", runs, modes, now) != "" {
		t.Error("note without mentions")
	}
}
