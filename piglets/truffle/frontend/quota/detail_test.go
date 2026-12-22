package quota

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

func TestView_DetailPageUsesKeyValue(t *testing.T) {
	palette := style.Palette{style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle}
	now := time.Unix(1_800_000_000, 0)
	v := View{Now: now}
	v.focus = entry{kind: kindWindow, index: 0}
	v.Data.Windows = []Window{{Label: "Weekly", Used: 91, ResetsAt: now.Unix() + 3600}}

	lines := v.detailLines(palette, 60)
	if plain := ansi.Strip(strings.Join(lines, "\n")); !strings.Contains(plain, "Window") ||
		!strings.Contains(plain, "Weekly") {
		t.Fatalf("detail = %q", plain)
	}

	if !strings.Contains(lines[0], "\x1b[38;2;80;80;80m") || !strings.Contains(lines[0], "\x1b[38;2;64;64;64m") {
		t.Fatalf("detail key/value colours missing: %q", lines[0])
	}
}

func TestView_CommandsMoveOpenAndGoBack(t *testing.T) {
	v := View{Data: Data{Provider: "p", Windows: []Window{{Label: "5h"}, {Label: "7d"}}}}

	v.command(dialog.CmdDown)
	v.command(dialog.CmdSelect)

	if !v.Detailed() || v.focus.index != 1 {
		t.Fatalf("focus = %+v", v.focus)
	}

	v.command(dialog.CmdDown)

	if v.plain("q") != None || v.Detailed() || v.plain("c") != Copy || v.plain("q") != Close {
		t.Error("q and c act wrong")
	}
}
