package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestViewport(t *testing.T) {
	tests := []struct {
		name       string
		total      int
		height     int
		scrolls    []int
		wantTop    int
		wantFollow bool
	}{
		{name: "short list starts at the top", total: 3, height: 10, wantTop: 0, wantFollow: true},
		{name: "long list follows the bottom", total: 30, height: 10, wantTop: 20, wantFollow: true},
		{name: "scroll up releases follow", total: 30, height: 10, scrolls: []int{-5}, wantTop: 15},
		{name: "scroll past the top clamps", total: 30, height: 10, scrolls: []int{-100}},
		{name: "back down follows again", total: 30, height: 10, scrolls: []int{-5, 5}, wantTop: 20, wantFollow: true},
		{name: "scroll down at the bottom stays", total: 30, height: 10, scrolls: []int{7}, wantTop: 20, wantFollow: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var v viewport

			for _, delta := range tt.scrolls {
				v.scroll(delta, tt.total, tt.height)
			}

			if got := v.top(tt.total, tt.height); got != tt.wantTop {
				t.Errorf("top = %d, want %d", got, tt.wantTop)
			}

			if follows := !v.detached; follows != tt.wantFollow {
				t.Errorf("follows = %t, want %t", follows, tt.wantFollow)
			}
		})
	}
}

func TestViewportKeepsPlaceWhileContentGrows(t *testing.T) {
	var v viewport

	v.scroll(-3, 30, 10)

	before := v.top(30, 10)

	if got := v.top(45, 10); got != before {
		t.Errorf("top after growth = %d, want %d", got, before)
	}
}

func TestRenderFollowsTheBottomUntilScrolledUp(t *testing.T) {
	var c Chat

	for i := range 30 {
		id := string(rune('a' + i))
		c.Apply(fe.Op{Kind: fe.Insert, ID: id, Index: i, Node: user(id + "-msg")})
	}

	rows := c.Render(40, 10)
	if !strings.Contains(strings.Join(rows, "\n"), string(rune('a'+29))+"-msg") {
		t.Fatalf("following view misses the newest message: %q", rows)
	}

	c.Scroll(-1000)

	rows = c.Render(40, 10)
	if !strings.Contains(rows[1], "a-msg") {
		t.Errorf("scrolled view shows %q, want the first message under its header", rows[1])
	}
}
