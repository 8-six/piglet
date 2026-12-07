package crush

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestSessionStartPublishesTheLiveFile(t *testing.T) {
	h, path := session(t, hosttest.Options{})

	res := h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})
	if res.Error != nil || (len(res.Result) != 0 && string(res.Result) != "null") {
		t.Fatalf("handler = %s, %+v, want no result and no error", res.Result, res.Error)
	}

	live := readLive(t, path)
	if live.Models == nil || live.Models.Current != "anthropic/opus" {
		t.Errorf("models = %+v, want the current model", live.Models)
	}

	if live.UpdatedAt == 0 {
		t.Error("the live file has no time")
	}
}

func TestSessionStartListensOnTheChannelsOtherExtensionsPublishOn(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	listened := map[string]bool{}

	for _, call := range h.Called("events.on") {
		for _, channel := range []string{
			quotaChannel, todoChannel, pruneChannel, checkpointsChannel, agentsChannel, settingsChannel, lspChannel,
		} {
			listened[channel] = listened[channel] || strings.Contains(string(call.Args), `"`+channel+`"`)
		}
	}

	for channel, ok := range listened {
		if !ok {
			t.Errorf("no listener on %s", channel)
		}
	}

	asked := h.Called("events.emit")

	for _, request := range []string{settingsRequest, pruneRequest, checkpointsRequest, agentsRequest} {
		found := false

		for _, call := range asked {
			found = found || strings.Contains(string(call.Args), `"`+request+`"`)
		}

		if !found {
			t.Errorf("the extension did not ask for %s", request)
		}
	}

	if len(h.Called("ui.addAutocompleteProvider")) != 1 {
		t.Error("the skill completion was not registered")
	}
}

func TestPublishedReportsReachTheLiveFile(t *testing.T) {
	h, path := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	h.Publish(todoChannel, map[string]any{"todos": []any{
		map[string]any{"content": "Ship", "status": "in_progress", "activeForm": "Shipping"},
	}})
	h.Publish(pruneChannel, map[string]any{"saved": 42})
	h.Publish(settingsChannel, map[string]any{"id": "b", "order": 2})
	h.Publish(settingsChannel, map[string]any{"id": "a", "order": 2})
	h.Publish(settingsChannel, map[string]any{"id": "first", "order": 1})
	h.Publish(settingsChannel, map[string]any{"order": 0}) // without an id it is dropped

	live := readLive(t, path)

	if len(live.Todos) != 1 || live.Todos[0].ActiveForm != "Shipping" {
		t.Errorf("todos = %+v", live.Todos)
	}

	if string(live.Prune) != `{"saved":42}` {
		t.Errorf("prune = %s, want the report as it came", live.Prune)
	}

	ids := make([]string, 0, len(live.SettingsTabs))

	for _, tab := range live.SettingsTabs {
		ids = append(ids, strings.Split(string(tab), `"`)[3])
	}

	if strings.Join(ids, ",") != "first,a,b" {
		t.Errorf("settings pages = %v, want them sorted by order and id", ids)
	}
}

func TestSessionShutdownRemovesTheLiveFile(t *testing.T) {
	h, path := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})
	readLive(t, path)

	if res := h.Event(sdk.EventSessionShutdown, map[string]any{}); res.Error != nil {
		t.Fatalf("handler failed: %s", res.Error.Message)
	}

	_, err := os.Stat(path)
	if !os.IsNotExist(err) {
		t.Errorf("the live file is still there: %v", err)
	}
}

func TestSessionWithoutAFileWritesNoLiveFile(t *testing.T) {
	dir := agentDir(t)
	h := hosttest.Serve(t, Extension())

	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	// The checkpoint store may exist; the live directory must not.
	_, err := os.Stat(filepath.Join(dir, "pig-crush", "live"))
	if !os.IsNotExist(err) {
		t.Errorf("live directory exists: %v", err)
	}
}
