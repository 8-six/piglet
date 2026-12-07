package dialog

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
)

func TestBind(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Command
	}{
		{"up", "\x1b[A", CmdUp},
		{"down", "\x1b[B", CmdDown},
		{"enter", "\r", CmdSelect},
		{"escape", "\x1b[27u", CmdClose},
		{"home", "\x1b[H", CmdTop},
		{"end", "\x1b[F", CmdBottom},
		{"page up", "\x1b[5~", CmdPageUp},
		{"left", "\x1b[D", CmdLeft},
		{"right", "\x1b[C", CmdRight},
		{"tab", "\t", CmdNextTab},
		{"shift+tab", "\x1b[Z", CmdPrevTab},
		{"text", "x", CmdNone},
		{"release", "\x1b[27;1:3u", CmdNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, ok := keys.Parse(tt.input)
			if !ok {
				t.Fatalf("%q does not parse", tt.input)
			}

			if got := Bind(k); got != tt.want {
				t.Errorf("Bind(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestReadingCommand(t *testing.T) {
	want := map[string]Command{"j": CmdDown, "k": CmdUp, "g": CmdTop, "G": CmdBottom, "x": CmdNone, "q": CmdNone}

	for text, cmd := range want {
		if got := ReadingCommand(text); got != cmd {
			t.Errorf("ReadingCommand(%q) = %v, want %v", text, got, cmd)
		}
	}
}

func TestBoundKeysAreTheKeymap(t *testing.T) {
	got := map[keys.Name]bool{}
	for _, name := range BoundKeys() {
		got[name] = true
	}

	moved := []keys.Name{keys.Up, keys.Down, keys.PageUp, keys.PageDown, keys.Home, keys.End, keys.Enter, keys.Escape}

	for _, name := range moved {
		if !got[name] {
			t.Errorf("key %d missing from BoundKeys", name)
		}
	}
}
