package subagent

import (
	"os"
	"testing"
)

func TestReport_Details(t *testing.T) {
	got := reportDetails(Snapshot{ID: "explore-1", Mode: testMode, Status: Failed, Turns: 2, Err: os.ErrClosed})

	if got[DetailID] != "explore-1" || got[DetailStatus] != string(Failed) || got[DetailError] != os.ErrClosed.Error() {
		t.Fatalf("details = %v", got)
	}

	if got[DetailSeconds] != 0 {
		t.Fatalf("a run that never started took %v", got[DetailSeconds])
	}
}
