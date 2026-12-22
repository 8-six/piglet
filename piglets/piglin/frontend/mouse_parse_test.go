package frontend

import (
	"testing"
	"time"
)

func TestMouseParse_ReportsInARow(t *testing.T) {
	events, ok := mouseParse("\x1b[<0;3;4M\x1b[<0;3;4m\x1b[<65;1;1M\x1b[<35;2;2M\x1b[<bad")
	if !ok || len(events) != 4 {
		t.Fatalf("events = %+v", events)
	}

	for i, want := range []mouseKind{mousePress, mouseRelease, mouseWheel, mouseMove} {
		if events[i].Kind != want {
			t.Errorf("event %d = %+v", i, events[i])
		}
	}

	if events[0].X != 2 || events[0].Y != 3 || events[2].Delta != 1 {
		t.Errorf("events = %+v", events)
	}

	if _, ok = mouseParse("a"); ok {
		t.Error("a letter is a mouse report")
	}

	for _, body := range []string{"1;2", "x;1;1", "128;1;1"} {
		if _, ok = mouseReport(body, false); ok {
			t.Errorf("%q parsed", body)
		}
	}
}

func TestMouseClicks_CountUpToThree(t *testing.T) {
	var c mouseClicks

	now := time.Now()

	for _, want := range []int{1, 2, 3, 1} {
		if got := c.Press(now, 1, 1); got != want {
			t.Errorf("count = %d, want %d", got, want)
		}
	}

	c.Reset()

	var w mouseCoalescer

	if !w.Add(1) || w.Add(2) || w.Take() != 3 || !w.Add(-1) {
		t.Error("the wheel does not coalesce")
	}
}
