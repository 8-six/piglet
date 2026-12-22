package bridge

import (
	"errors"
	"testing"
)

func TestBridge_ResultTextFillsAStreamWithNoEvents(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := openQuery()
	b.pushResultText(q, map[string]any{"subtype": "success", "result": "only"})

	blocks := q.blocksLocked()
	if len(blocks) != 1 || obj(blocks[0])["text"] != "only" {
		t.Errorf("blocks = %v", blocks)
	}
}

func TestExitError_Unwraps(t *testing.T) {
	err := &exitError{err: errQueryEnded}

	if !errors.Is(err, errQueryEnded) || err.Error() != "query ended" || (&resultError{"r"}).Error() != "r" {
		t.Error("the error types lose their text")
	}
}
