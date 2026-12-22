package pigdurable

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
)

func TestRecovery_OnlyOneProcessHoldsASession(t *testing.T) {
	pigmock.AgentDir(t)

	first, second := &recovery{}, &recovery{}
	held := map[*recovery]bool{}
	h := pigmock.Start(t, t.TempDir(), func(e *sdk.Extension) {
		for name, r := range map[string]*recovery{"first": first, "second": second} {
			e.Command(name, "", func(ctx sdk.Context, _ string) error {
				held[r] = r.lock(ctx)

				return nil
			})
		}
	})
	h.Answer("getSessionFile", map[string]any{"sessionFile": "/s/one.jsonl"})

	h.Command("first", "")
	h.Command("second", "")

	if !held[first] || held[second] || h.Notice() == "" {
		t.Errorf("held = %v, %v; notice %q", held[first], held[second], h.Notice())
	}

	first.unlock()
	first.unlock()
	h.Command("second", "")

	if !held[second] {
		t.Error("a released session stayed locked")
	}

	second.unlock()
}
