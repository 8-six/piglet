package chat

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestThinkingLines_LabelsAndCut(t *testing.T) {
	c := Chat{thinkingRows: 1}

	for _, tt := range []struct {
		thinking fe.Thinking
		want     string
	}{
		{fe.Thinking{Hidden: true}, "Thought for 2s"},
		{fe.Thinking{Streaming: true}, "Thinking…"},
		{fe.Thinking{Text: "one\n\ntwo\n\nthree"}, "Thought for 2s"},
	} {
		if got := plainText(c.thinkingLines("a", tt.thinking, 40, 2*time.Second)); !strings.Contains(got, tt.want) {
			t.Errorf("%+v = %q", tt.thinking, got)
		}
	}

	if c.thinkingLines("a", fe.Thinking{Text: "rt1.2.AbC="}, 40, 0) != nil {
		t.Error("opaque reasoning is shown")
	}

	if got := plainText(c.toastLines(fe.Toast{Text: "saved"}, 40)); got != "  saved" {
		t.Errorf("toast = %q", got)
	}
}

func TestToastLines_DrawsAFailureAsACard(t *testing.T) {
	t.Parallel()

	c := &Chat{}

	for name, toast := range map[string]fe.Toast{
		"error": {Text: "nothing here", Level: fe.ToastError}, "compaction": {Text: compactionFailed + "nothing here"},
	} {
		if got := plainText(c.toastLines(toast, 40)); got != "✗ Error\n    nothing here" {
			t.Errorf("%s = %q", name, got)
		}
	}
}
