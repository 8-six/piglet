package frontend

import (
	"testing"
	"time"
)

type mousePressAt struct {
	at   int // milliseconds after the first press
	x, y int
}

func TestClicks(t *testing.T) {
	start := time.Unix(100, 0)
	step := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }

	tests := []struct {
		name    string
		presses []mousePressAt
		want    []int
	}{
		{name: "double", presses: []mousePressAt{{0, 1, 1}, {300, 1, 1}}, want: []int{1, 2}},
		{
			name: "triple then restart", presses: []mousePressAt{{0, 1, 1}, {100, 1, 1}, {200, 1, 1}, {300, 1, 1}},
			want: []int{1, 2, 3, 1},
		},
		{name: "too slow", presses: []mousePressAt{{0, 1, 1}, {401, 1, 1}}, want: []int{1, 1}},
		{name: "other cell", presses: []mousePressAt{{0, 1, 1}, {100, 2, 1}}, want: []int{1, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var clicks mouseClicks

			for i, p := range tt.presses {
				if got := clicks.Press(step(p.at), p.x, p.y); got != tt.want[i] {
					t.Errorf("press %d = %d, want %d", i, got, tt.want[i])
				}
			}
		})
	}
}

func TestClicksReset(t *testing.T) {
	var clicks mouseClicks

	now := time.Unix(1, 0)
	clicks.Press(now, 0, 0)
	clicks.Reset()

	if got := clicks.Press(now, 0, 0); got != 1 {
		t.Errorf("press after reset = %d, want 1", got)
	}
}

func TestCoalescer(t *testing.T) {
	var c mouseCoalescer

	if !c.Add(1) {
		t.Error("first Add must ask for a flush")
	}

	if c.Add(1) || c.Add(-3) {
		t.Error("later Adds must not ask again")
	}

	if got := c.Take(); got != -1 {
		t.Errorf("Take = %d, want -1", got)
	}

	if !c.Add(2) {
		t.Error("Add after Take must ask for a flush")
	}
}
