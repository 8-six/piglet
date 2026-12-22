package ccproto

import (
	"context"
	"testing"
)

func TestProcess_CancelAllCancelsAndRefuses(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	p := &Process{inflight: map[string]context.CancelFunc{"a": cancel}}

	p.cancelInflight("missing")

	if ctx.Err() != nil {
		t.Fatal("an unknown id cancelled a request")
	}

	p.cancelAll()

	if ctx.Err() == nil {
		t.Error("the in-flight request was not cancelled")
	}

	p.serveRequest(frameHead{RequestID: "late"})

	if len(p.inflight) != 1 {
		t.Error("a request started after cancelAll")
	}
}
