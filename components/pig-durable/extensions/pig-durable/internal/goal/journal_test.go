package goal

import "testing"

func TestActive_Goal(t *testing.T) {
	m := &Module{app: &app{}}
	if _, ok := m.Active(); ok {
		t.Fatal("no goal is set")
	}

	m.app.state = State{Text: "ship", Status: statusActive}

	text, ok := m.Active()
	if !ok || text != "ship" {
		t.Fatalf("Active = %q, %v", text, ok)
	}

	m.app.state.Status = statusPaused

	if _, ok := m.Active(); ok {
		t.Fatal("a paused goal is not active")
	}
}
