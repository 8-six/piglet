package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestDecodeKey(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   Key
		wantOK bool
	}{
		{name: "legacy up", input: "\x1b[5~", want: KeyPageUp, wantOK: true},
		{name: "legacy down", input: "\x1b[6~", want: KeyPageDown, wantOK: true},
		{name: "modifier one", input: "\x1b[5;1~", want: KeyPageUp, wantOK: true},
		{name: "press event", input: "\x1b[6;1:1~", want: KeyPageDown, wantOK: true},
		{name: "repeat event", input: "\x1b[5;1:2~", want: KeyPageUp, wantOK: true},
		{name: "release ignored", input: "\x1b[5;1:3~", want: 0, wantOK: true},
		{name: "shift page", input: "\x1b[5;2~", want: KeyPageUp, wantOK: true},
		{name: "csi u keypad up", input: "\x1b[57421u", want: KeyPageUp, wantOK: true},
		{name: "csi u keypad down", input: "\x1b[57422;1:1u", want: KeyPageDown, wantOK: true},
		{name: "csi u release", input: "\x1b[57422;1:3u", want: 0, wantOK: true},
		{name: "csi u alternate", input: "\x1b[57421:57421;1u", want: KeyPageUp, wantOK: true},
		{name: "ctrl home", input: "\x1b[1;5H", want: KeyTop, wantOK: true},
		{name: "ctrl end event", input: "\x1b[1;5:1F", want: KeyBottom, wantOK: true},
		{name: "ctrl home tilde", input: "\x1b[1;5~", want: KeyTop, wantOK: true},
		{name: "ctrl end release", input: "\x1b[1;5:3F", want: 0, wantOK: true},
		{name: "plain home stays with the editor", input: "\x1b[H", wantOK: false},
		{name: "plain end tilde", input: "\x1b[4~", wantOK: false},
		{name: "ctrl alt home", input: "\x1b[1;7H", wantOK: false},
		{name: "arrow", input: "\x1b[A", wantOK: false},
		{name: "letter", input: "a", wantOK: false},
		{name: "mouse", input: "\x1b[<0;1;1M", wantOK: false},
		{name: "empty csi", input: "\x1b[", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DecodeKey(tt.input)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("DecodeKey(%q) = %v, %v; want %v, %v", tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestHandleKeyScrollsOnEveryPageKeyForm(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool // the key was taken
		up    bool // the view left the bottom
	}{
		{name: "legacy", input: "\x1b[5~", want: true, up: true},
		{name: "kitty modifier", input: "\x1b[5;1~", want: true, up: true},
		{name: "kitty keypad", input: "\x1b[57421u", want: true, up: true},
		{name: "kitty event", input: "\x1b[5;1:1~", want: true, up: true},
		{name: "release is swallowed", input: "\x1b[5;1:3~", want: true},
		{name: "down alone stays", input: "\x1b[6~", want: true},
		{name: "ctrl+home is the editor's", input: "\x1b[1;5H", want: false},
		{name: "arrow", input: "\x1b[A", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Chat

			for i := range 30 {
				c.Apply(fe.Op{Kind: fe.Insert, ID: strings.Repeat("a", i+1), Index: i, Node: user("line")})
			}

			c.Render(40, 10)

			if got := c.HandleKey(tt.input); got != tt.want {
				t.Errorf("HandleKey = %v, want %v", got, tt.want)
			}

			if c.view.detached != tt.up {
				t.Errorf("detached = %v, want %v", c.view.detached, tt.up)
			}
		})
	}
}

func TestPressJumpsToTheEnds(t *testing.T) {
	var c Chat

	for i := range 30 {
		c.Apply(fe.Op{Kind: fe.Insert, ID: strings.Repeat("a", i+1), Index: i, Node: user("line")})
	}

	c.Render(40, 10)
	c.Press(KeyTop)

	if !c.view.detached || c.view.offset != 0 {
		t.Errorf("top: detached %v, offset %d", c.view.detached, c.view.offset)
	}

	c.Press(KeyBottom)

	if c.view.detached {
		t.Error("bottom still detached")
	}
}
