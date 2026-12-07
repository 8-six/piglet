package crush

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func assistantEvent(output int, delta string) map[string]any {
	return map[string]any{
		"message":               map[string]any{"role": "assistant", "usage": map[string]any{"output": output}},
		"assistantMessageEvent": map[string]any{"delta": delta},
	}
}

func TestMessageUsage(t *testing.T) {
	data := map[string]any{"message": map[string]any{"role": "assistant", "usage": map[string]any{"output": 12}}}

	if role, out := messageUsage(data); role != "assistant" || out != 12 {
		t.Errorf("messageUsage = %q, %d", role, out)
	}

	if role, out := messageUsage(map[string]any{"message": 5}); role != "" || out != 0 {
		t.Errorf("messageUsage of garbage = %q, %d", role, out)
	}
}

func TestOnlyAssistantMessagesStartTheLogs(t *testing.T) {
	var s state

	s.messageStarted(map[string]any{"message": map[string]any{"role": "user"}})

	s.mu.Lock()
	idle := s.stream.File(time.Now()) == nil && s.speed.File(stats.Totals{}) == nil
	s.mu.Unlock()

	if !idle {
		t.Error("a user message started the logs")
	}

	s.messageStarted(map[string]any{"message": map[string]any{"role": "assistant"}})

	s.mu.Lock()
	due := s.stream.Add(time.Now(), 40, stats.DeltaUsage{})
	s.mu.Unlock()

	if !due {
		t.Error("the first delta of a started message must be due")
	}

	if f := s.stream.File(time.Now()); f == nil || f.Out != 10 || !f.Guess {
		t.Errorf("stream = %+v, want a guess of 10 tokens", f)
	}

	s.messageEnded(map[string]any{"message": map[string]any{"role": "user"}})

	if s.stream.File(time.Now()) == nil {
		t.Error("a user message ended the assistant's stream")
	}

	s.messageEnded(assistantEvent(10, ""))

	if s.stream.File(time.Now()) != nil {
		t.Error("the stream survives the end of the message")
	}
}

func TestMessageUpdatedPublishesTheStreamingFigures(t *testing.T) {
	var s state

	path := filepath.Join(t.TempDir(), "live.json")

	s.mu.Lock()
	err := s.publish(path, liveFile{})
	s.mu.Unlock()

	if err != nil {
		t.Fatal(err)
	}

	s.messageUpdated(assistantEvent(0, "abcdefgh"), "")

	data, err := os.ReadFile(path) //nolint:gosec // path is in the test directory
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), `"streaming":{"out":2`) && strings.Contains(string(data), `"guess":true`) {
		t.Errorf("live file = %s, want a guessed streaming figure of 2 tokens", data)
	}
}

func TestLiveUsageSettingStopsTheStream(t *testing.T) {
	var s state

	settings := filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(settings, []byte(`{"liveUsage":false}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	s.messageUpdated(assistantEvent(0, "abcdefgh"), settings)

	if s.stream.File(time.Now()) != nil {
		t.Error("figures were collected with liveUsage off")
	}

	s.mu.Lock()
	on := s.liveUsageOn(time.Now(), settings)
	s.mu.Unlock()

	if on {
		t.Error("liveUsage reads on with the setting off")
	}
}

func TestLiveUsageIsOnByDefaultAndTheFileIsReadRarely(t *testing.T) {
	var s state

	now := time.Now()

	if !s.liveUsageOn(now, "") {
		t.Error("liveUsage is off without a settings file")
	}

	settings := filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(settings, []byte(`{"liveUsage":false}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if !s.liveUsageOn(now.Add(liveCheck/2), settings) {
		t.Error("the setting was read again inside liveCheck")
	}

	if s.liveUsageOn(now.Add(liveCheck), settings) {
		t.Error("the setting was not read after liveCheck")
	}
}
