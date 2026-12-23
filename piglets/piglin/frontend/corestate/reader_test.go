package corestate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/livestate"
)

func TestReader_ReadReportsOnlyChanges(t *testing.T) {
	t.Setenv(FixtureEnv, "")

	var r Reader

	if _, changed := r.Read("s"); changed {
		t.Error("a session without a state changed")
	}

	livestate.Publish("s", []byte(`{"systemPrompt":"p"}`), nil)

	for _, want := range []bool{true, false} {
		live, changed := r.Read("s")
		if live.SystemPrompt != "p" || live.UpdatedAt == 0 || changed != want {
			t.Errorf("read = %q, version %d, changed %v; want %v", live.SystemPrompt, live.UpdatedAt, changed, want)
		}
	}

	livestate.Drop("s")

	if live, changed := r.Read("s"); live.SystemPrompt != "" || live.UpdatedAt != 0 || !changed {
		t.Errorf("dropped = %+v, %v", live, changed)
	}
}

func TestReader_ReadFollowsTheSession(t *testing.T) {
	t.Setenv(FixtureEnv, "")

	livestate.Publish("a", []byte(`{"systemPrompt":"a"}`), nil)
	livestate.Publish("b", []byte(`{"systemPrompt":"b"}`), nil)

	var r Reader

	for _, session := range []string{"a", "b", "a"} {
		if live, changed := r.Read(session); live.SystemPrompt != session || !changed {
			t.Errorf("session %s = %q, %v", session, live.SystemPrompt, changed)
		}
	}
}

func TestReader_AFixtureReplacesTheState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	t.Setenv(FixtureEnv, path)

	err := os.WriteFile(path, []byte(`{"updatedAt":7}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	Follow(func() {})

	var r Reader

	if live, changed := r.Read("s"); live.UpdatedAt != 7 || !changed || livestate.Followed() {
		t.Errorf("fixture = %d, %v, followed %v", live.UpdatedAt, changed, livestate.Followed())
	}
}

func TestText_ComesFromTheStateOrTheFixture(t *testing.T) {
	t.Setenv(FixtureEnv, "")
	livestate.Publish(t.Name(), nil, map[string]string{"id": "in memory"})

	if text, ok := Text(t.Name(), "id"); text != "in memory" || !ok {
		t.Errorf("text = %q, %v", text, ok)
	}

	path := filepath.Join(t.TempDir(), "item")
	t.Setenv(FixtureEnv, path)

	if _, ok := Text(t.Name(), path); ok {
		t.Error("a missing file has a text")
	}

	err := os.WriteFile(path, []byte("in a file"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if text, ok := Text(t.Name(), path); text != "in a file" || !ok {
		t.Errorf("fixture text = %q, %v", text, ok)
	}
}
