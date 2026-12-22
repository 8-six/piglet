package editor

import "testing"

func TestPlaceholder_FollowsTheState(t *testing.T) {
	if Placeholder(Ready, 0) != readyPlaceholders[0] || Placeholder(Working, 1) != workingPlaceholders[1] {
		t.Error("the placeholder ignores the state")
	}

	if Placeholder(Ready, len(readyPlaceholders)) != readyPlaceholders[0] {
		t.Error("the pick does not wrap")
	}
}
