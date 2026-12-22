package dialog

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// bodyText is the call as drawn, without its styles.
func bodyText(a Ask, v View) (string, Body) {
	rows, body := a.rows(style.Palette{}, v, 4)

	return ansi.Strip(strings.Join(rows, "\n")), body
}

func TestAskRows_WrapALongCommandInsteadOfCuttingIt(t *testing.T) {
	ask := Ask{Tool: toolBash, Subject: "echo " + strings.Repeat("a", 90) + " && rm -rf /tmp/x"}

	text, body := bodyText(ask, View{Width: 40, Rows: 24})
	if !strings.Contains(strings.ReplaceAll(text, " \n ", ""), "rm -rf /tmp/x") || body.Last != 0 {
		t.Errorf("rows =\n%s", text)
	}

	ask.Subject = strings.Repeat("x ", 600) + "END"

	text, body = bodyText(ask, View{Width: 40, Rows: 24})
	if !strings.Contains(text, "rows hidden") || !strings.Contains(text, "END") || body.Last == 0 {
		t.Errorf("rows =\n%s", text)
	}

	text, _ = bodyText(ask, View{Width: 40, Rows: 24, Top: 5})
	if strings.Contains(text, "hidden") || !strings.Contains(text, "rows 6-17 of ") {
		t.Errorf("scrolled =\n%s", text)
	}
}

func TestAskRows_ShowTheChangeAndScroll(t *testing.T) {
	ask, ok := ParseAsk(fe.Selector{
		Title: "Allow edit? notes.txt (rule edit)", Description: "- old\n+ new" + strings.Repeat("\n  same", 20),
	})
	if !ok || ask.Subject != "notes.txt" {
		t.Fatalf("ask = %+v", ask)
	}

	text, body := bodyText(ask, View{Width: 40, Rows: 9})
	for _, want := range []string{"notes.txt", "+ new", "rows 1-2 of 22"} {
		if !strings.Contains(text, want) {
			t.Errorf("rows lack %q:\n%s", want, text)
		}
	}

	if got := strings.Count(text, "\n") + 1; got != 5 || body != (Body{Last: 20, Page: 2}) {
		t.Errorf("%d rows, body %+v", got, body)
	}

	if _, body = bodyText(ask, View{Width: 40, Rows: 9, Top: 99}); body.Top != 20 {
		t.Errorf("top = %d", body.Top)
	}
}
