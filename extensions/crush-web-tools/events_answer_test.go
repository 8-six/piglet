package crushwebtools

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestDeliverReachesOnlyTheWaitingCall(t *testing.T) {
	a := &answers{waiting: map[string]chan Answer{"c1": make(chan Answer, 1)}}

	a.deliver(Answer{ToolCallID: "other", Handled: true})
	a.deliver(Answer{ToolCallID: "c1", Handled: true, Text: "r"})

	select {
	case got := <-a.waiting["c1"]:
		if got.Text != "r" {
			t.Errorf("delivered %+v", got)
		}
	default:
		t.Fatal("nothing delivered")
	}
}

func TestClaimedCallEndsWithAnErrorWhenNoResultComes(t *testing.T) {
	claimTimeout, resultTimeout = time.Second, 20*time.Millisecond

	t.Cleanup(func() { claimTimeout, resultTimeout = 2*time.Second, 2*time.Minute })

	a := &answers{}
	emit := func(string, any) error {
		go a.deliver(Answer{ToolCallID: "c1", Handled: true, Pending: true})

		return nil
	}

	ans, ok := a.claimed(context.Background(), emit, "c1")
	if !ok || !ans.IsError || !strings.Contains(ans.Text, "no result") {
		t.Errorf("claimed = %+v, %v, want an error answer after the result timeout", ans, ok)
	}
}

func TestClaimedCallStopsWhenCancelled(t *testing.T) {
	a := &answers{}
	ctx, cancel := context.WithCancel(context.Background())
	emit := func(string, any) error {
		go func() {
			a.deliver(Answer{ToolCallID: "c2", Handled: true, Pending: true})
			cancel()
		}()

		return nil
	}

	ans, ok := a.claimed(ctx, emit, "c2")
	if !ok || !ans.IsError || !strings.Contains(ans.Text, "cancelled") {
		t.Errorf("claimed = %+v, %v, want the cancelled answer", ans, ok)
	}
}

func TestUnclaimedCallFallsBackToTheExtension(t *testing.T) {
	claimTimeout = 20 * time.Millisecond

	t.Cleanup(func() { claimTimeout = 2 * time.Second })

	if _, ok := (&answers{}).claimed(context.Background(), func(string, any) error { return nil }, "c3"); ok {
		t.Error("a call nobody claims must run in the extension")
	}
}

// The full exchange as crush-provider-claude sends it: the claim, then the result, each as it reaches the bus, a map.
func TestClaimedCallReturnsTheProvidersResult(t *testing.T) {
	a := &answers{}
	emit := func(string, any) error {
		go func() {
			a.deliver(decodeAnswer(map[string]any{"toolCallId": "c4", "handled": true, "pending": true}))
			a.deliver(decodeAnswer(map[string]any{"toolCallId": "c4", "handled": true, "text": "3 results"}))
		}()

		return nil
	}

	ans, ok := a.claimed(context.Background(), emit, "c4")
	if !ok || ans.IsError || ans.Text != "3 results" {
		t.Errorf("claimed = %+v, %v, want the provider's result", ans, ok)
	}
}
