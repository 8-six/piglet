package crushask

import "testing"

func TestKeyOf(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		want      key
		wantTyped string
	}{
		{"arrow up", "\x1b[A", keyUp, ""},
		{"shift tab goes back", "\x1b[Z", keyLeft, ""},
		{"tab goes on", "\t", keyRight, ""},
		{"enter", "\r", keyEnter, ""},
		{"ctrl+c leaves", "\x03", keyEscape, ""},
		{"printable text", "x", keyText, "x"},
		{"nothing", "", keyNone, ""},
		{"delete is backspace", "\x7f", keyBackspace, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, typed := keyOf(tt.data)
			if got != tt.want || typed != tt.wantTyped {
				t.Errorf("keyOf(%q) = %v, %q; want %v, %q", tt.data, got, typed, tt.want, tt.wantTyped)
			}
		})
	}
}
