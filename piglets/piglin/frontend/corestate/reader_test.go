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

	livestate.Publish("s", []byte(`{"systemPrompt":"p"}`))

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

	livestate.Publish("a", []byte(`{"systemPrompt":"a"}`))
	livestate.Publish("b", []byte(`{"systemPrompt":"b"}`))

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
