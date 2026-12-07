package crushagents

import (
	"errors"
	"testing"
)

var errTestLoad = errors.New("load problem")

func TestAgentsState(t *testing.T) {
	a := newAgents()

	if _, ok := a.context(); ok {
		t.Fatal("context available before an event")
	}

	a.loadErr = errTestLoad

	if !errors.Is(a.takeLoadErr(), errTestLoad) || a.takeLoadErr() != nil {
		t.Fatal("load error was not consumed")
	}
}
