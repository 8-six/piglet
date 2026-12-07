package frontend

import (
	"testing"
)

func TestWheelTurnIgnoresZero(t *testing.T) {
	s := &session{}
	s.wheelTurn(0, mousePoint{Row: 4, Col: 4})

	if s.mouse.wheelAt != (mousePoint{}) {
		t.Error("a zero turn moved the wheel's cell")
	}
}

func TestFlushWheelTakesTheGatheredTurns(t *testing.T) {
	s := &session{columns: 80, rows: 24}
	s.mouse.wheel.Add(3)
	s.flushWheel()

	if s.mouse.wheel.Take() != 0 {
		t.Error("the flushed turns were left for the next window")
	}
}
