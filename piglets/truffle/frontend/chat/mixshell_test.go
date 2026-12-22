package chat

import (
	"strconv"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestChat_ShellRunDrawsAsACard(t *testing.T) {
	rule := strings.Repeat(style.FrameHorizontal, 40)
	lines := fe.Lines{Lines: []string{"", rule, " $ make all", "", " built", "", "", " (exit 2)", rule}}
	c := &Chat{}
	got := ansi.Strip(strings.Join(c.noticeLines(lines, 60), "\n"))

	if got != " │ bash  $ make all  exit 2\n │ built" {
		t.Fatalf("card:\n%q", got)
	}

	for _, other := range [][]string{{rule, plainWord, rule}, {"$ x"}, {rule, " $ x"}} {
		if _, ok := parseShellRun(other); ok {
			t.Errorf("%q is not a shell run", other)
		}
	}
}

const plainWord = "hello"

// Reopening a session replays it before startup ends: its cards must show, and only PiG's banner stays out.
func TestChat_ReplayedLinesShowAfterReopen(t *testing.T) {
	c := &Chat{}
	for i, node := range []fe.Node{
		fe.Lines{Lines: []string{"the banner"}},
		fe.MarkdownText{Text: plainWord},
		fe.Lines{Lines: []string{"a replayed card"}},
	} {
		c.Apply(fe.Op{Kind: fe.Insert, ID: strconv.Itoa(i), Index: i, Node: node})
	}

	for _, finished := range []bool{false, true} {
		if finished {
			c.FinishStartup()
		}

		text := ansi.Strip(strings.Join(c.Render(60, 20), "\n"))
		if !strings.Contains(text, "a replayed card") || strings.Contains(text, "the banner") {
			t.Fatalf("finished=%v:\n%s", finished, text)
		}
	}
}
