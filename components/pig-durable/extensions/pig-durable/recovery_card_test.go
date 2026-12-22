package pigdurable

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

func TestCutOff_NoticeRows(t *testing.T) {
	work := cutOff{
		agents: []journal.Record{{ID: "explore-AAAA-1", Agent: &journal.Agent{Mode: "explore"}}},
		jobs: []journal.Record{{ID: "242d810c1e28bddb", Job: &journal.Job{
			Command: "make all\nsecond line", Log: "/a/very/long/path/to/the/job/output.log",
		}}},
		turn: true,
	}

	text := strings.Join(noticeRows(nil, work.details(), 100), "\n")
	for _, want := range []string{
		"Resumed 1 subagent, 1 bash job, the last turn", "subagent explore #1", "bash job 242d810c",
		"$ make all", "output.log", "cut off",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "second line") {
		t.Error("a command shows its first line")
	}

	for _, row := range noticeRows(nil, work.details(), 30) {
		if rowtext.Visible(row) > 30 && !strings.Contains(row, "Resumed") {
			t.Errorf("row is wider than the screen: %q", row)
		}
	}
}
