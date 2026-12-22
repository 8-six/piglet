package truncate

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestTruncate_Helpers(t *testing.T) {
	if got := End("hello world", 8); got != "hello w…" || ansi.StringWidth(got) != 8 {
		t.Fatalf("End = %q width %d", got, ansi.StringWidth(got))
	}

	if got := Middle("abcdefghijklmnop", 9); got != "abcd…mnop" || ansi.StringWidth(got) != 9 {
		t.Fatalf("Middle = %q", got)
	}

	if got := Path("/tmp/opencode/shots/run-123/work", 14); got != "/tmp/…/work" {
		t.Fatalf("Path = %q", got)
	}

	if got := Path("~/Projects/github/8-six/truffle", 25); got != "~/Projects/…/truffle" {
		t.Fatalf("home Path = %q", got)
	}

	if got := ID("0123456789abcdef"); got != "0123456…" {
		t.Fatalf("ID = %q", got)
	}

	styled := style.Palette{style.Text: "#112233"}.Fg(style.Text, "hello world")
	got := End(styled, 8)

	if ansi.StringWidth(got) != 8 {
		t.Fatalf("styled width = %d", ansi.StringWidth(got))
	}
}
