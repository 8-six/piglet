package crushtodo

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

const openBranch = `{"result":[{"message":{"role":"toolResult","toolName":"todo","details":{"todos":[` +
	`{"content":"Plan","status":"completed","activeForm":"Planning"},` +
	`{"content":"Write","status":"in_progress","activeForm":"Writing"}]}}}]}`

// published is the lists the extension emitted on the to-do channel, in order.
func published(t *testing.T, h *hosttest.Host) []list {
	t.Helper()

	var out []list

	for _, c := range h.Called("events.emit") {
		var args struct {
			Channel string          `json:"channel"`
			JSON    json.RawMessage `json:"json"`
		}

		err := json.Unmarshal(c.Args, &args)
		if err != nil {
			t.Fatal(err)
		}

		if args.Channel != channel {
			continue
		}

		var l list

		err = json.Unmarshal(args.JSON, &l)
		if err != nil {
			t.Fatal(err)
		}

		out = append(out, l)
	}

	return out
}

func TestSessionEventsRebuildTheListFromTheBranch(t *testing.T) {
	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact} {
		t.Run(event, func(t *testing.T) {
			h := hosttest.Serve(t, Extension())
			h.Answers["sessionRead:getBranch"] = openBranch

			if res := h.Event(event, map[string]any{}); res.Error != nil {
				t.Fatalf("handler failed: %s", res.Error.Message)
			}

			lists := published(t, h)
			if len(lists) != 1 || len(lists[0].Items) != 2 || lists[0].Items[1].Content != "Write" {
				t.Fatalf("published = %+v, want the two branch items", lists)
			}

			widgets := h.Called("ui.setWidget")
			if len(widgets) != 1 || !strings.Contains(string(widgets[0].Args), "Writing") {
				t.Fatalf("widget calls = %+v, want the pill with the active item", widgets)
			}
		})
	}
}

func TestSessionStartWithoutAListClearsThePill(t *testing.T) {
	h := hosttest.Serve(t, Extension())
	h.Answers["sessionRead:getBranch"] = `{"result":[]}`

	h.Event(sdk.EventSessionStart, map[string]any{})

	widgets := h.Called("ui.setWidget")
	if len(widgets) != 1 || !strings.Contains(string(widgets[0].Args), `"content":null`) {
		t.Fatalf("widget calls = %+v, want the pill removed", widgets)
	}
}

func TestSessionStartWithoutAUIDrawsNoPill(t *testing.T) {
	h := hosttest.ServeWith(t, Extension(), hosttest.Options{NoUI: true})
	h.Answers["sessionRead:getBranch"] = openBranch

	h.Event(sdk.EventSessionStart, map[string]any{})

	if got := h.Called("ui.setWidget"); len(got) != 0 {
		t.Fatalf("widget calls = %+v, want none without a UI", got)
	}

	if lists := published(t, h); len(lists) != 1 {
		t.Fatalf("published = %+v, want the list still published", lists)
	}
}

func TestTurnEndPublishesTheCurrentList(t *testing.T) {
	h := hosttest.Serve(t, Extension())

	h.Tool(toolName, map[string]any{"todos": []any{
		map[string]any{"content": "Ship", "status": "pending", "activeForm": "Shipping"},
	}})

	before := len(published(t, h))

	if res := h.Event(sdk.EventTurnEnd, map[string]any{}); res.Error != nil {
		t.Fatalf("handler failed: %s", res.Error.Message)
	}

	lists := published(t, h)
	if len(lists) != before+1 || lists[len(lists)-1].Items[0].Content != "Ship" {
		t.Fatalf("published = %+v, want the list again after the turn", lists)
	}
}
