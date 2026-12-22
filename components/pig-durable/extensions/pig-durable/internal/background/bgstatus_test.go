package background

import (
	"testing"
)

func TestFirstLine_TrimsTheCommand(t *testing.T) {
	if firstLine("\n  make test\nmore") != "make test" || firstLine("") != "" {
		t.Error("first line is wrong")
	}
}

func TestPublishJobs_ShowsRunningBackgroundJobs(t *testing.T) {
	h, _ := served(t, false)

	_, failure := h.Tool("bash", map[string]any{"command": "sleep 30", "background": true})
	if failure != "" {
		t.Fatal(failure)
	}

	calls := h.Called("ui.setStatus")
	if len(calls) == 0 || calls[len(calls)-1]["text"] != "bg: 1 job · sleep 30" {
		t.Errorf("status = %v", calls)
	}
}
