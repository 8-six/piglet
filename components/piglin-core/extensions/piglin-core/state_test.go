package piglincore

import (
	"encoding/json"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/livestate"
)

func TestState_PublishSkipsAnUnchangedState(t *testing.T) {
	t.Parallel()

	s := &state{}

	version := func(prompt string) uint64 {
		err := s.publish(t.Name(), liveState{SystemPrompt: prompt})
		if err != nil {
			t.Fatal(err)
		}

		_, v := livestate.Read(t.Name())

		return v
	}

	first := version("a")
	if first == 0 || version("a") != first {
		t.Error("the same content was not published once")
	}

	if version("b") == first {
		t.Error("new content was not published")
	}

	s.remove()

	if body, _ := livestate.Read(t.Name()); body != nil || s.session != "" {
		t.Errorf("after the end: %q, session %q", body, s.session)
	}
}

func TestState_AClosedStatePublishesNothing(t *testing.T) {
	t.Parallel()

	s := &state{closed: true}

	for _, want := range []bool{false, true} {
		err := s.publish(t.Name(), liveState{})
		if err != nil {
			t.Fatal(err)
		}

		if body, _ := livestate.Read(t.Name()); (body != nil) != want {
			t.Errorf("published %q; want a state: %v", body, want)
		}

		s.open()
	}
}

func TestState_RepublishAddsWhatChangedToTheLastWrite(t *testing.T) {
	t.Parallel()

	s := &state{last: liveState{SystemPrompt: "p"}}

	err := s.republish("")
	if err != nil || s.lastBytes != nil {
		t.Fatalf("a session not written yet published %s: %v", s.lastBytes, err)
	}

	s.todos = []todoItem{{Content: "a"}}

	err = s.republish(t.Name())
	if err != nil {
		t.Fatal(err)
	}

	var live liveState

	err = json.Unmarshal(s.lastBytes, &live)
	if err != nil || live.SystemPrompt != "p" || len(live.Todos) != 1 {
		t.Errorf("live = %+v, %v", live, err)
	}
}
