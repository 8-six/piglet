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
		style.Error: "#e57373", style.Info: "#8ab4f8",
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

	if strings.Contains(plain, "\x1b") || !strings.Contains(plain, "│") {
		t.Fatalf("error block lacks bar: %q", plain)
	}

	if got := ansi.Strip(Loading(palette, icon.Running.String(), "Loading")); !strings.Contains(got, "Loading") {
		t.Fatalf("loading = %q", got)
	}
}

func TestToast_Draws(t *testing.T) {
	palette := style.Palette{style.Success: "#7bc48a", style.Warning: "#e0b34f", style.Error: "#e57373"}

	info := ansi.Strip(Toast(palette, "Copied to clipboard", "info", 40))
	if !strings.Contains(info, "✓ Copied to clipboard") || strings.Contains(info, "OKAY") {
		t.Fatalf("toast = %q", info)
	}

	got := ansi.Strip(Toast(palette, "watch out", "warning", 40))
	if !strings.HasPrefix(strings.TrimSpace(got), "! watch out") {
		t.Fatalf("warning toast = %q", got)
	}
}
