package keys

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Key
		ok    bool
	}{
		{"legacy up", "\x1b[A", Key{Name: Up}, true},
		{"kitty up", "\x1b[1;1:1A", Key{Name: Up}, true},
		{"kitty shift down", "\x1b[1;2:1B", Key{Name: Down, Shift: true}, true},
		{"kitty release", "\x1b[1;1:3A", Key{Name: Up, Release: true}, true},
		{"ss3 left", "\x1bOD", Key{Name: Left}, true},
		{"ctrl right", "\x1b[1;5C", Key{Name: Right, Ctrl: true}, true},
		{"alt left", "\x1b[1;3D", Key{Name: Left, Alt: true}, true},
		{"page down", "\x1b[6~", Key{Name: PageDown}, true},
		{"delete", "\x1b[3;1:1~", Key{Name: Delete}, true},
		{"home xterm", "\x1b[1~", Key{Name: Home}, true},
		{"enter", "\r", Key{Name: Enter}, true},
		{"kitty enter", "\x1b[13;1:1u", Key{Name: Enter}, true},
		{"escape", "\x1b", Key{Name: Escape}, true},
		{"kitty escape", "\x1b[27u", Key{Name: Escape}, true},
		{"shift tab", "\x1b[Z", Key{Name: Tab, Shift: true}, true},
		{"kitty shift tab", "\x1b[9;2u", Key{Name: Tab, Shift: true}, true},
		{"backspace", "\x7f", Key{Name: Backspace}, true},
		{"kitty ctrl c", "\x1b[99;5u", Key{Name: Text, Text: "c", Ctrl: true}, true},
		{"legacy ctrl u", "\x15", Key{Name: Text, Text: "u", Ctrl: true}, true},
		{"alt backspace", "\x1b\x7f", Key{Name: Backspace, Alt: true}, true},
		{"alt b", "\x1bb", Key{Name: Text, Text: "b", Alt: true}, true},
		{"kitty shifted letter", "\x1b[97:65;2u", Key{Name: Text, Text: "A", Shift: true}, true},
		{"keypad enter", "\x1b[57414u", Key{Name: Enter}, true},
		{"keypad digit", "\x1b[57400u", Key{Name: Text, Text: "1"}, true},
		{"keypad minus", "\x1b[57412;1:2u", Key{Name: Text, Text: "-"}, true},
		{"keypad left", "\x1b[57417u", Key{Name: Left}, true},
		{"keypad delete release", "\x1b[57426;1:3u", Key{Name: Delete, Release: true}, true},
		{"caps lock letter", "\x1b[97;65u", Key{Name: Text, Text: "A"}, true},
		{"caps lock ctrl", "\x1b[99;69u", Key{Name: Text, Text: "c", Ctrl: true}, true},
		{"num lock arrow", "\x1b[1;129A", Key{Name: Up}, true},
		{"with text field", "\x1b[97;2;65u", Key{Name: Text, Text: "a", Shift: true}, true},
		{"text", "é", Key{Name: Text, Text: "é"}, true},
		{"pasted run", "abc", Key{Name: Text, Text: "abc"}, true},
		{"device reply", "\x1b[?62;4c", Key{}, false},
		{"paste start", "\x1b[200~", Key{}, false},
		{"empty", "", Key{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Parse(tt.input)
			if ok != tt.ok || got != tt.want {
				t.Errorf("Parse(%q) = %+v, %v; want %+v, %v", tt.input, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestIsTerminalReplySeparatesDeviceAnswersFromKeys(t *testing.T) {
	replies := []string{"\x1b[?1;2;4c", "\x1b]11;rgb:0000/0000/0000\x1b\\", "\x1bP1$r0m\x1b\\"}
	for _, input := range replies {
		if !IsTerminalReply(input) {
			t.Errorf("IsTerminalReply(%q) = false, want true", input)
		}
	}

	for _, input := range []string{"/", "\r", "\x1b[A", "\x1b[97;2;65u", "\x1b[<0;5;5M"} {
		if IsTerminalReply(input) {
			t.Errorf("IsTerminalReply(%q) = true, want false", input)
		}
	}
}
