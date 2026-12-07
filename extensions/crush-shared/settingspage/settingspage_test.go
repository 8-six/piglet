package settingspage_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
)

func TestAnnouncerReplaysTheLatestPageOnRequest(t *testing.T) {
	var (
		a     settingspage.Announcer
		title = "First"
	)

	ext := sdk.New("pages")
	ext.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.Announce(ctx, settingspage.Tab{ID: "p", Title: title})

		return nil, nil //nolint:nilnil // PiG handler
	})

	h := hosttest.Serve(t, ext)
	h.Event(sdk.EventSessionStart, map[string]any{})

	title = "Second"

	h.Event(sdk.EventSessionStart, map[string]any{})

	if n := len(h.Called("events.on")); n != 1 {
		t.Errorf("subscribed %d times, want once", n)
	}

	h.Publish(settingspage.Request, nil)

	emits := h.Called("events.emit")

	var last struct {
		Channel string          `json:"channel"`
		JSON    json.RawMessage `json:"json"`
	}

	err := json.Unmarshal(emits[len(emits)-1].Args, &last)
	if err != nil {
		t.Fatal(err)
	}

	if last.Channel != settingspage.Channel || !strings.Contains(string(emits[len(emits)-1].Args), "Second") {
		t.Errorf("the request replayed %s, want the page announced last", emits[len(emits)-1].Args)
	}
}
