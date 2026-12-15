package promptcapture

import "testing"

func TestClosestKnownReturnsTheLongestSharedPrefix(t *testing.T) {
	c := NewCaptures(0, nil)
	c.Record("abcdef", Input{}, "agent_start")
	c.Record("abcxyz", Input{}, "turn_start")
	c.Record("zzz", Input{}, "agent_start")

	got := c.closestKnown("abcdeX")
	if len(got) != 1 || got[0].Key != "abcdef" || got[0].FirstDivergent != 5 {
		t.Fatalf("closestKnown = %+v, want one match on abcdef diverging at 5", got)
	}
}

func TestClosestKnownKeepsEveryTie(t *testing.T) {
	c := NewCaptures(0, nil)
	c.Record("abc1", Input{}, "agent_start")
	c.Record("abc2", Input{}, "turn_start")

	if got := c.closestKnown("abc3"); len(got) != 2 {
		t.Fatalf("closestKnown = %+v, want both ties", got)
	}
}
