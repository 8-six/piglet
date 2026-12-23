package corestate

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestStreaming_ApplyAddsTheMessageInFlight(t *testing.T) {
	foot := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 100, ContextWindow: 1000, Percent: 10}}

	got := (&Streaming{Out: 100}).Apply(foot).ContextUsage
	if got.Tokens != 200 || got.Percent != 20 {
		t.Errorf("usage = %+v", got)
	}

	var none *Streaming

	if none.Apply(foot).ContextUsage != foot.ContextUsage {
		t.Error("no message changed the usage")
	}
}
