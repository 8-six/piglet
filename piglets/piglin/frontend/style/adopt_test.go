package style

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/colorprofile"
)

func TestAdopter_PaintsRowsOfTheThemeInOurColours(t *testing.T) {
	t.Parallel()

	theme := &fe.Theme{Dark: true, Colors: map[string]string{"error": "#010203", "selectedBg": "#040506"}}
	p := Resolve(Request{PiG: theme, Profile: colorprofile.TrueColor}).Page
	a := NewAdopter(theme, p)
	band := "\x1b[48;2;4;5;6m"

	for name, tt := range map[string][2]string{
		"plain":            {"plain", "plain"},
		"a colour of ours": {"\x1b[38;2;1;2;3mno\x1b[39m", p.Fg(Danger, "no")},
		"another colour":   {"\x1b[38;2;9;9;9mno\x1b[39m", "\x1b[38;2;9;9;9mno\x1b[39m"},
		"a focused row":    {" " + band + "\x1b[38;2;1;2;3m→ a\x1b[39m\x1b[49m ", " " + p.Fill(Selected, Text, "→ a") + " "},
		"our cursor":       {band + icon.Cursor.Lead() + "a \x1b[49m", p.Focus(" a ", 4)},
	} {
		if got := a.Row(tt[0]); got != tt[1] {
			t.Errorf("%s = %q, want %q", name, got, tt[1])
		}
	}

	if got := a.Rows([]string{"a", "b"}); len(got) != 2 || got[1] != "b" {
		t.Errorf("rows = %q", got)
	}
}

func TestAdopter_ReversesOnlyTheCursorWithoutColours(t *testing.T) {
	t.Parallel()

	theme := &fe.Theme{Colors: map[string]string{"selectedBg": "#040506"}}
	a := NewAdopter(theme, monoPalette())

	if got, want := a.Row("\x1b[48;2;4;5;6mcode\x1b[49m"), "code"; got != want {
		t.Errorf("a band without the cursor = %q", got)
	}

	want := icon.Cursor.String() + Reverse(" a")
	if got := a.Row("\x1b[48;2;4;5;6m" + icon.Cursor.Lead() + "a\x1b[49m"); got != want {
		t.Errorf("the focused row = %q, want %q", got, want)
	}
}

func TestAdopter_ZeroLeavesRowsAlone(t *testing.T) {
	t.Parallel()

	const row = "\x1b[38;2;1;2;3mx\x1b[39m"
	if got := (Adopter{}).Row(row); got != row {
		t.Errorf("row = %q", got)
	}
}
