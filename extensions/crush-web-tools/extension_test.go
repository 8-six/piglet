package crushwebtools

import (
	"context"
	"encoding/json"
	"testing"
)

// answerBus is a fake event bus for the webbus: it answers the Ask with the answers it was given.
func answerBus(t *testing.T, a *answers, reply ...Answer) func(channel string, data any) error {
	t.Helper()

	return func(channel string, data any) error {
		if channel != AskChannel {
			t.Fatalf("emitted on %q, want %q", channel, AskChannel)
		}

		ask, ok := data.(Ask)
		if !ok || ask.ToolCallID == "" {
			t.Fatalf("ask = %#v", data)
		}

		if len(reply) == 0 {
			a.deliver(Answer{ToolCallID: ask.ToolCallID})

			return nil
		}

		for i, r := range reply {
			r.ToolCallID = ask.ToolCallID
			if i == 0 && !r.Pending && r.Text == "" && !r.IsError {
				r.Pending = true
			}

			a.deliver(r)
		}

		return nil
	}
}

func TestNativeClaimedCallReturnsProviderResult(t *testing.T) {
	a := &answers{}
	res := resolved{Provider: claudeProvider, Mode: modeAuto, BackendAllowed: true, Enabled: true}
	emit := answerBus(t, a,
		Answer{Pending: true, Handled: true},
		Answer{Handled: true, Text: "native result"},
	)

	got, ok := a.native(context.Background(), res, "call-1", emit)
	if !ok || got.IsError || got.Content != "native result" {
		t.Fatalf("native() = %+v, %v", got, ok)
	}
}

func TestNativeUnclaimedFallsBackToBackend(t *testing.T) {
	a := &answers{}
	res := resolved{Provider: claudeProvider, Mode: modeAuto, BackendAllowed: true, Enabled: true}

	got, ok := a.native(context.Background(), res, "call-2", answerBus(t, a))
	if ok {
		t.Fatalf("native() = %+v, true; want unclaimed", got)
	}
}

func TestNativeErrorFallsBackWhenBackendAllowed(t *testing.T) {
	a := &answers{}
	emit := answerBus(t, a,
		Answer{Pending: true, Handled: true},
		Answer{Handled: true, Text: "provider failed", IsError: true},
	)

	res := resolved{Provider: claudeProvider, Mode: modeAuto, BackendAllowed: true, Enabled: true}
	if got, ok := a.native(context.Background(), res, "call-3", emit); ok {
		t.Fatalf("native() = %+v, true; want backend fallback", got)
	}

	a = &answers{}
	emit = answerBus(t, a,
		Answer{Pending: true, Handled: true},
		Answer{Handled: true, Text: "provider failed", IsError: true},
	)
	res.BackendAllowed = false

	if got, ok := a.native(context.Background(), res, "call-4", emit); !ok || !got.IsError {
		t.Fatalf("native() = %+v, %v; want provider error when no backend", got, ok)
	}
}

func TestNativeModesAndProviders(t *testing.T) {
	a := &answers{}
	emit := func(string, any) error {
		t.Fatal("emitted on a non-native path")

		return nil
	}

	for _, res := range []resolved{
		{Provider: testOpenAI, Mode: modeAuto, BackendAllowed: true},
		{Provider: claudeProvider, Mode: modeBackend, BackendAllowed: true},
		{Provider: claudeProvider, Mode: modeOff, BackendAllowed: true},
	} {
		_, ok := a.native(context.Background(), res, "call", emit)
		if ok {
			t.Fatalf("native(%+v) claimed", res)
		}
	}
}

func TestWebbusWireShapeUnchanged(t *testing.T) {
	if AskChannel != "pig-crush:web:ask" || AnswerChannel != "pig-crush:web:answer" {
		t.Fatalf("channels = %q, %q", AskChannel, AnswerChannel)
	}

	ask, err := json.Marshal(Ask{ToolCallID: "c1"})
	if err != nil {
		t.Fatal(err)
	}

	if string(ask) != `{"toolCallId":"c1"}` {
		t.Fatalf("ask = %s", ask)
	}

	ans, err := json.Marshal(Answer{ToolCallID: "c1", Handled: true, Pending: true})
	if err != nil {
		t.Fatal(err)
	}

	if string(ans) != `{"toolCallId":"c1","handled":true,"pending":true}` {
		t.Fatalf("answer = %s", ans)
	}
}
