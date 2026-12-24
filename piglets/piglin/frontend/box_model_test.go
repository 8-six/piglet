package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestModelID_FillsInTheProviderPiGLeavesOut(t *testing.T) {
	tests := []struct {
		name, current   string
		foot            fe.Footer
		provider, model string
	}{
		{"given", "q/n", fe.Footer{Provider: "p", Model: "m"}, "p", "m"},
		{"left out", "p/m", fe.Footer{Model: "m"}, "p", "m"},
		{"model with a slash", "p/a/m", fe.Footer{Model: "a/m"}, "p", "a/m"},
		{"stale report", "q/n", fe.Footer{Model: "m"}, "", "m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if provider, model := modelID(tt.foot, tt.current); provider != tt.provider || model != tt.model {
				t.Errorf("modelID() = %q %q, want %q %q", provider, model, tt.provider, tt.model)
			}
		})
	}
}

func TestBoxModel_ModelAndThinking(t *testing.T) {
	s, _ := testSession(t)
	foot := fe.Footer{Model: "p/m", ThinkingLevel: "low"}

	chips := s.boxModel(s.palette, foot, 80, false)
	if len(chips) < 2 || ansi.Strip(chips[0].text) != "p/m" || ansi.Strip(chips[1].text) != "Low" {
		t.Errorf("chips = %+v", chips)
	}
}
