package trufflecore

import (
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

func TestState_MessageStartedFollowsOnlyTheAssistant(t *testing.T) {
	t.Parallel()

	s := &state{}
	message := func(role string) map[string]any { return map[string]any{"message": map[string]any{"role": role}} }

	s.messageStarted(message("user"))
	s.stream.Add(time.Now(), 40, stats.DeltaUsage{})
	s.messageStarted(message(stats.RoleAssistant))

	if s.stream.File() != nil {
		t.Error("a new assistant message starts empty")
	}

	s.stream.Add(time.Now(), 40, stats.DeltaUsage{})
	s.messageEnded(message(stats.RoleAssistant))

	if s.stream.File() != nil {
		t.Error("an ended message streams nothing")
	}
}

func TestState_LiveUsageOnReadsTheSetting(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/settings.json"
	off := false

	err := writeSettings(path, settingsFile{LiveUsage: &off})
	if err != nil {
		t.Fatal(err)
	}

	s := &state{}
	if s.liveUsageOn(time.Now(), path) {
		t.Error("the setting is off")
	}
}
