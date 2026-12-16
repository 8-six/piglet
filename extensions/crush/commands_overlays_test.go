package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

// overlayCommandCases are the slash commands that open a frontend overlay, with the marker title each one shows.
func overlayCommandCases() []struct{ command, title string } {
	return []struct{ command, title string }{
		{"quota", "Quota"},
		{"checkpoints", "Checkpoints"},
		{"agents", "Agents"},
		{"todo", "To-Do"},
		{"pruned", "Pruned Results"},
	}
}

func TestOverlayCommandsOpenAMarkerOverlayWithAUI(t *testing.T) {
	for _, tt := range overlayCommandCases() {
		t.Run(tt.command, func(t *testing.T) {
			h := reportHost(t, hosttest.Options{})

			if res := h.Command(tt.command, ""); res.Error != nil {
				t.Fatalf("/%s failed: %s", tt.command, res.Error.Message)
			}

			custom := h.Called("ui.custom")
			if len(custom) != 1 || !strings.Contains(string(custom[0].Args), `"anchor":"center"`) ||
				!strings.Contains(string(custom[0].Args), `"width":68`) {
				t.Fatalf("ui.custom calls = %+v, want one centred marker overlay", custom)
			}

			if got := h.Called("ui.notify"); len(got) != 0 {
				t.Errorf("notify calls = %+v, want the overlay alone", got)
			}
		})
	}
}

func TestOverlayCommandsNotifyWithoutAUI(t *testing.T) {
	for _, tt := range overlayCommandCases() {
		t.Run(tt.command, func(t *testing.T) {
			h := reportHost(t, hosttest.Options{NoUI: true})

			if res := h.Command(tt.command, ""); res.Error != nil {
				t.Fatalf("/%s failed: %s", tt.command, res.Error.Message)
			}

			text := noticeText(t, h)
			if !strings.Contains(text, tt.title) {
				t.Errorf("/%s printed %q, want it to name %q", tt.command, text, tt.title)
			}

			if got := h.Called("ui.custom"); len(got) != 0 {
				t.Errorf("ui.custom calls = %+v, want no marker overlay without a UI", got)
			}
		})
	}
}
