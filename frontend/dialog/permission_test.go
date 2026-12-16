package dialog

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestPermissionSelectorDrawsAsCrushsDialog(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title: "Allow bash? git push (rule bash git *)",
		Items: []fe.SelectorItem{{ID: "Allow", Label: "Allow"}, {ID: "Deny", Label: "Deny"}},
	}

	text := ansi.Strip(strings.Join(modal.Selector(style.Palette{}, "s", sel, area(100, 40)).Lines, "\n"))

	want := []string{"Permission Required", "Tool     bash", "Subject  git push", "Rule     bash git *", "esc deny"}
	for _, want := range want {
		if !strings.Contains(text, want) {
			t.Errorf("dialog lacks %q:\n%s", want, text)
		}
	}
}

func TestOtherSelectorsKeepTheirTitle(t *testing.T) {
	var modal Modal

	sel := fe.Selector{Title: "Allow it?", Items: []fe.SelectorItem{{ID: "a", Label: "a"}}}
	text := ansi.Strip(strings.Join(modal.Selector(style.Palette{}, "s", sel, area(100, 40)).Lines, "\n"))

	if !strings.Contains(text, "Allow it?") || strings.Contains(text, "Permission Required") {
		t.Errorf("a plain selector was redrawn:\n%s", text)
	}
}

func TestPermissionSelectorKeepsAMultiLineSubjectOnOneRow(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title: "Allow bash? cat <<EOF\nhi\nEOF (rule bash *)",
		Items: []fe.SelectorItem{{ID: "Allow", Label: "Allow"}},
	}

	text := ansi.Strip(strings.Join(modal.Selector(style.Palette{}, "s", sel, area(100, 40)).Lines, "\n"))
	if !strings.Contains(text, "Subject  cat <<EOF^Jhi^JEOF") {
		t.Errorf("dialog did not keep the subject on one row:\n%s", text)
	}
}
