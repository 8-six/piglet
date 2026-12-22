package editor

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestDecode_EditingKeys(t *testing.T) {
	for input, want := range map[string]Action{
		"\x1b[127;5u": DeleteWordBack, "\x1b[3;5~": DeleteWordForward, "\x1b[3;3~": DeleteWordForward,
		"\x1b[1;5H": DocStart, "\x1b[1;5F": DocEnd, "\x1b[122;5u": Undo, "\x1b[122;6u": Redo,
		"\x1b[27;5;127~": DeleteWordBack, "\x1b[127;69u": DeleteWordBack,
	} {
		if got, ok := Decode(input); !ok || got != want {
			t.Errorf("Decode(%q) = %d, %v", input, got, ok)
		}
	}

	for _, input := range []string{"", "a", "\x1b[", "\x1b[127u", "\x1b[127;5:3u", "\x1b[99;5u"} {
		if got, ok := Decode(input); ok {
			t.Errorf("Decode(%q) = %d", input, got)
		}
	}
}

func TestActionEdit_CountsUTF16Units(t *testing.T) {
	const text = "a 😀 bc"

	for _, tt := range []struct {
		action Action
		cursor int
		want   fe.Edit
	}{
		{DeleteWordBack, 7, fe.Edit{From: 5, To: 7, Cursor: 5, Len: 7}},
		{DeleteWordForward, 0, fe.Edit{From: 0, To: 1, Cursor: 0, Len: 7}},
		{DocStart, 3, fe.Edit{From: 3, To: 3, Cursor: 0, Len: 7}},
		{DocEnd, 99, fe.Edit{From: 7, To: 7, Cursor: 7, Len: 7}},
	} {
		got, ok := ActionEdit(tt.action, text, tt.cursor)
		if got != tt.want || ok == (tt.action == DocEnd) {
			t.Errorf("action %d = %+v, %v", tt.action, got, ok)
		}
	}

	if _, ok := ActionEdit(Undo, text, 0); ok {
		t.Error("undo is not an edit")
	}
}

func TestEdits_ReplaceAndNewline(t *testing.T) {
	if got := ReplaceAll("😀", "ab"); got != (fe.Edit{To: 2, Text: "ab", Cursor: 2, Len: 2}) {
		t.Errorf("replace = %+v", got)
	}

	if got := NewlineEdit("ab", 9); got != (fe.Edit{From: 2, To: 2, Text: "\n", Cursor: 3, Len: 2}) {
		t.Errorf("newline = %+v", got)
	}

	for input, want := range map[string]bool{
		"\n": true, "\x1b[13;2u": true, "\x1b[106;5u": true, "\x1b[27;2;13~": true,
		"\r": false, "\x1b[13;2:3u": false, "\x1b[13;5u": false,
	} {
		if IsNewline(input) != want {
			t.Errorf("IsNewline(%q) = %v", input, !want)
		}
	}
}
