package bridge

import (
	"errors"
	"testing"
)

func TestBridge_FailQueryAndFinishAbortedEndTheStream(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})

	failed, aborted := openQuery(), openQuery()
	failedStream, abortedStream := failed.currentPiStream, aborted.currentPiStream

	b.failQuery(failed, errors.New("boom")) //nolint:err113 // a one-off for this test
	b.finishAborted(aborted)
	b.finishAborted(aborted)

	if got := failedStream.Result(); got["errorMessage"] != "boom" || got["stopReason"] != "error" {
		t.Errorf("failed = %v", got)
	}

	if got := abortedStream.Result(); got["stopReason"] != "aborted" {
		t.Errorf("aborted = %v", got)
	}

	b.killClient(t.Context(), nil)
}
