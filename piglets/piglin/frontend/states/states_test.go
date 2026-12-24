package states

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestDraw_States(t *testing.T) {
	palette := style.Palette{
		style.TextMuted: "#b9b7c4", style.TextSubtle: "#9693a3",
		style.Danger: "#e57373", style.Info: "#8ab4f8",
	}

	empty := Empty(palette, "Nothing here", "Add something first.", 20)
	if len(empty) < 2 || !strings.Contains(ansi.Strip(empty[0]), "Nothing here") {
		t.Fatalf("empty = %#v", empty)
	}

	block := Error(palette, "Error", "ext-tool-error: something failed\nmore", 20)

	plain := ansi.Strip(strings.Join(block, "\n"))
	if strings.Contains(plain, "ext-tool-error:") || !strings.Contains(plain, "something failed") {
		t.Fatalf("error block = %q", plain)
	}

	if rows := strings.Split(plain, "\n"); rows[0] != icon.Failed.Lead()+"Error" || !strings.HasPrefix(rows[1], "  ") {
		t.Fatalf("error block = %q", rows)
	}

	if got := ansi.Strip(Loading(palette, icon.Running.String(), "Loading")); !strings.Contains(got, "Loading") {
		t.Fatalf("loading = %q", got)
	}
}

func TestToastMark_TellsTheLevel(t *testing.T) {
	for level, want := range map[string]icon.Icon{
		"info": icon.Done, "note": icon.Info, "warning": icon.Warning, "error": icon.Failed,
	} {
		if got, _ := ToastMark(level); got != want.String() {
			t.Errorf("%s = %q, want %q", level, got, want)
		}
	}
}
