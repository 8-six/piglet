package skills

import (
	"strings"
	"testing"
)

func TestKeyOf(t *testing.T) {
	tests := []struct {
		input     string
		want      Key
		wantTaken bool
	}{
		{"\x1b", KeyClose, true},
		{"\x1b[27u", KeyClose, true},
		{"\x1b[27;1:1u", KeyClose, true},
		{"\x1b[27;1:3u", KeyNone, true},
		{"\x1b[A", KeyUp, true},
		{"\x1b[1;1:2B", KeyDown, true},
		{"\x1b[5~", KeyPageUp, true},
		{"\x1b[6~", KeyPageDown, true},
		{"\x1b[F", KeyBottom, true},
		{"q", KeyClose, true},
		{"j", KeyDown, true},
		{"k", KeyUp, true},
		{" ", KeyPageDown, true},
		{"g", KeyTop, true},
		{"G", KeyBottom, true},
		{"x", KeyNone, true},
		{"\x1b[108;5u", KeyNone, true},
		{"\x03", KeyNone, false},
		{"\x1b[?62;c", KeyNone, false},
		{"\x1b]11;rgb:0000/0000/0000\x1b\\", KeyNone, false},
	}

	for _, tt := range tests {
		t.Run(strings.ReplaceAll(tt.input, "\x1b", "ESC"), func(t *testing.T) {
			got, taken := KeyOf(tt.input)
			if got != tt.want || taken != tt.wantTaken {
				t.Errorf("KeyOf(%q) = %v, %v; want %v, %v", tt.input, got, taken, tt.want, tt.wantTaken)
			}
		})
	}
}
