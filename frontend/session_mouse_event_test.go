package frontend

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    []mouseEvent
		isMouse bool
	}{
		{name: "left press", data: "\x1b[<0;10;5M", isMouse: true, want: []mouseEvent{
			{Kind: mousePress, Button: mouseLeft, X: 9, Y: 4},
		}},
		{name: "left release", data: "\x1b[<0;10;5m", isMouse: true, want: []mouseEvent{
			{Kind: mouseRelease, Button: mouseLeft, X: 9, Y: 4},
		}},
		{name: "drag", data: "\x1b[<32;3;4M", isMouse: true, want: []mouseEvent{
			{Kind: mouseDrag, Button: mouseLeft, X: 2, Y: 3},
		}},
		{name: "move", data: "\x1b[<35;3;4M", isMouse: true, want: []mouseEvent{
			{Kind: mouseMove, Button: mouseNone, X: 2, Y: 3},
		}},
		{name: "wheel up", data: "\x1b[<64;1;1M", isMouse: true, want: []mouseEvent{
			{Kind: mouseWheel, Button: mouseNone, Delta: -1},
		}},
		{name: "wheel down", data: "\x1b[<65;1;1M", isMouse: true, want: []mouseEvent{
			{Kind: mouseWheel, Button: mouseNone, Delta: 1},
		}},
		{name: "horizontal wheel", data: "\x1b[<66;1;1M", isMouse: true, want: []mouseEvent{
			{Kind: mouseWheel, Button: mouseNone},
		}},
		{name: "modifiers", data: "\x1b[<28;1;1M", isMouse: true, want: []mouseEvent{
			{Kind: mousePress, Button: mouseLeft, Shift: true, Alt: true, Ctrl: true},
		}},
		{name: "batched", data: "\x1b[<0;2;2M\x1b[<0;2;2m", isMouse: true, want: []mouseEvent{
			{Kind: mousePress, Button: mouseLeft, X: 1, Y: 1}, {Kind: mouseRelease, Button: mouseLeft, X: 1, Y: 1},
		}},
		{name: "extra button is dropped", data: "\x1b[<128;3;4M", isMouse: true},
		{name: "damaged is swallowed", data: "\x1b[<0;x;2M", isMouse: true},
		{name: "cut short is swallowed", data: "\x1b[<0;2", isMouse: true},
		{name: "typed text", data: "a", isMouse: false},
		{name: "arrow key", data: "\x1b[A", isMouse: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := mouseParse(tt.data)
			if ok != tt.isMouse {
				t.Fatalf("Parse(%q) mouse = %v, want %v", tt.data, ok, tt.isMouse)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.data, got, tt.want)
			}
		})
	}
}
