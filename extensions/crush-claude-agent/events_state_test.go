package crushclaudeagent

import (
	"encoding/json"
	"testing"
)

func TestStateFollowsFastModeAndTheAccount(t *testing.T) {
	a := newApp()

	if got := a.state(); got.Fast || got.Account != "" {
		t.Fatalf("fresh state = %+v, want fast off and the default login", got)
	}

	a.bridge.SetFastMode(nil, true)
	a.setAccount("work")

	got := a.state()
	if !got.Fast || got.Account != "work" || got.Plan != a.bridge.Plan() {
		t.Errorf("state = %+v, want fast on, account work and the bridge's plan", got)
	}
}

func TestStateJSONKeepsFastWhenOff(t *testing.T) {
	data, err := json.Marshal(State{})
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `{"fast":false}` {
		t.Errorf("empty state = %s, want only fast", data)
	}
}
