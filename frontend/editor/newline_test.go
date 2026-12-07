package editor

import "testing"

func TestNewlineEdit(t *testing.T) {
	edit := NewlineEdit("a😀b", 3)
	if edit.From != 3 || edit.To != 3 || edit.Cursor != 4 || edit.Len != 4 || edit.Text != "\n" {
		t.Errorf("edit = %+v", edit)
	}
}

func TestIsNewline(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "line feed", input: "\n", want: true},
		{name: "shift+enter csi u", input: "\x1b[13;2u", want: true},
		{name: "shift+enter press", input: "\x1b[13;2:1u", want: true},
		{name: "shift+enter repeat", input: "\x1b[13;2:2u", want: true},
		{name: "shift+enter alternate keys", input: "\x1b[13::13;2:1u", want: true},
		{name: "shift+enter modifyOtherKeys", input: "\x1b[27;2;13~", want: true},
		{name: "ctrl+j csi u", input: "\x1b[106;5u", want: true},
		{name: "ctrl+j press", input: "\x1b[106;5:1u", want: true},
		{name: "shift+enter release", input: "\x1b[13;2:3u", want: false},
		{name: "plain enter", input: "\r", want: false},
		{name: "plain enter csi u", input: "\x1b[13u", want: false},
		{name: "ctrl+enter", input: "\x1b[13;5u", want: false},
		{name: "j", input: "j", want: false},
		{name: "ctrl+k", input: "\x1b[107;5u", want: false},
		{name: "arrow", input: "\x1b[A", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNewline(tt.input); got != tt.want {
				t.Errorf("IsNewline(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
