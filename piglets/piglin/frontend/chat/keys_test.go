package chat

import "testing"

func TestDecodeKey_ScrollKeys(t *testing.T) {
	for input, want := range map[string]Key{
		"\x1b[5~": KeyPageUp, "\x1b[6~": KeyPageDown, "\x1b[1;5H": KeyTop, "\x1b[1;5F": KeyBottom,
		"\x1b[57421u": KeyPageUp, "\x1b[7;5~": KeyTop, "\x1b[5;1:3~": 0,
	} {
		if got, ok := DecodeKey(input); !ok || got != want {
			t.Errorf("DecodeKey(%q) = %d, %v", input, got, ok)
		}
	}

	for _, input := range []string{"", "a", "\x1b[", "\x1b[H", "\x1b[1;7H", "\x1b[A"} {
		if got, ok := DecodeKey(input); ok {
			t.Errorf("DecodeKey(%q) = %d", input, got)
		}
	}
}
