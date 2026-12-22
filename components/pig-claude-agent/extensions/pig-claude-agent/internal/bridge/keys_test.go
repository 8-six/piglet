package bridge

import "testing"

func TestStopReasons_MatchPiNames(t *testing.T) {
	if kindToolUseCamel != "toolUse" || kindToolUse != "tool_use" || subtypeOK != "success" || eventDone != "done" {
		t.Error("wire names changed")
	}
}
