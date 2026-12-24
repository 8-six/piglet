package style

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func environment(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestProfile_ReadsTheEnvironment(t *testing.T) {
	for _, tt := range []struct {
		vars map[string]string
		want colorprofile.Profile
	}{
		{map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, colorprofile.TrueColor},
		{map[string]string{"TERM": "tmux-256color", "COLORTERM": "truecolor"}, colorprofile.TrueColor},
		{map[string]string{"TERM": "xterm"}, colorprofile.ANSI256},
		{map[string]string{"TERM": "screen-256color"}, colorprofile.ANSI256},
		{map[string]string{"TERM": "xterm-kitty"}, colorprofile.TrueColor},
		{map[string]string{"TERM": "linux"}, colorprofile.ANSI},
		{map[string]string{"TERM": "xterm-kitty", "COLORTERM": "truecolor", "NO_COLOR": "yes"}, colorprofile.ASCII},
	} {
		if got := profile(environment(tt.vars)); got != tt.want {
			t.Errorf("%v = %v, want %v", tt.vars, got, tt.want)
		}
	}
}

func TestScreen_ConvertsColours(t *testing.T) {
	const text = "\x1b[2K\x1b[1;38;2;255;0;0;48;5;3mx\x1b[0m\x1b[38;5;9;7my\x1b[39;49m\x1b[91mz\x1b[4:3m"

	for term, want := range map[string]string{
		"xterm": "\x1b[1;38;5;196;48;5;3mx\x1b[m",
		"linux": "\x1b[1;91;43mx\x1b[m",
		"dumb":  "\x1b[2K\x1b[1mx\x1b[0m\x1b[7myz\x1b[4:3m",
	} {
		var out strings.Builder

		screen := NewScreen(&out, environment(map[string]string{"TERM": term}))

		n, err := screen.Write([]byte(text))
		if err != nil || n != len(text) || !strings.Contains(out.String(), want) {
			t.Errorf("%s: %q, %v", term, out.String(), err)
		}
	}
}

func TestScreen_LimitsTheColours(t *testing.T) {
	var out strings.Builder

	screen := NewScreen(&out, environment(map[string]string{"COLORTERM": "truecolor"}))
	screen.Limit(colorprofile.ASCII)

	_, err := screen.Write([]byte("\x1b[1;38;2;1;2;3mx"))
	if err != nil || out.String() != "\x1b[1mx" || screen.Profile() != colorprofile.TrueColor {
		t.Errorf("wrote %q, %v", out.String(), err)
	}
}
