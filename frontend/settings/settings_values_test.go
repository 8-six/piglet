package settings

import (
	"testing"
	"time"
)

func TestDefaultsOnZeroValue(t *testing.T) {
	var s Settings

	if s.ToolRows() != 10 || s.ThinkingRows() != 10 || !s.SidebarAllowed() || !s.ShowGit() || !s.ShowStatuses() ||
		s.ToastLife() != 5*time.Second || s.Animation() != "shimmer" || s.Label() != "Working" {
		t.Errorf("zero value is not today's behaviour: %+v", s)
	}
}

func TestClamps(t *testing.T) {
	s := Settings{ToolLines: 5000, ToastSeconds: -3}
	if s.ToolRows() != maxLines || s.ToastLife() != 5*time.Second {
		t.Errorf("clamps: %d rows, %v", s.ToolRows(), s.ToastLife())
	}
}

func TestAnimationAndLabel(t *testing.T) {
	tests := []struct {
		name          string
		set           Settings
		wantAnimation string
		wantLabel     string
	}{
		{name: "defaults", wantAnimation: "shimmer", wantLabel: "Working"},
		{
			name: "chosen", set: Settings{WorkingAnimation: "dna", WorkingLabel: " Busy "},
			wantAnimation: "dna", wantLabel: "Busy",
		},
		{
			name: "unknown preset", set: Settings{WorkingAnimation: "zzz", WorkingLabel: "  "},
			wantAnimation: "shimmer", wantLabel: "Working",
		},
		{name: "none", set: Settings{WorkingAnimation: "none"}, wantAnimation: "none", wantLabel: "Working"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.set.Animation(); got != tt.wantAnimation {
				t.Errorf("Animation() = %q, want %q", got, tt.wantAnimation)
			}

			if got := tt.set.Label(); got != tt.wantLabel {
				t.Errorf("Label() = %q, want %q", got, tt.wantLabel)
			}
		})
	}
}

func TestGridNeverEmptyOrUnknown(t *testing.T) {
	tests := map[string]string{"": GridBlocks, "zzz": GridBlocks, GridCompact: GridCompact, GridOff: GridOff}

	for set, want := range tests {
		if got := (Settings{ContextGrid: set}).Grid(); got != want {
			t.Errorf("Grid(%q) = %q, want %q", set, got, want)
		}
	}
}

func TestSidebarAllowedOnlyBlockedByNever(t *testing.T) {
	if (Settings{Sidebar: SidebarNever}).SidebarAllowed() || !(Settings{Sidebar: "auto"}).SidebarAllowed() {
		t.Error("only \"never\" should hide the sidebar")
	}
}

func TestFlagsAreOnUnlessTurnedOff(t *testing.T) {
	off, on := false, true

	chipsOn, chipsOff := Settings{ImageBlocks: &on}, Settings{ImageBlocks: &off}
	if !chipsOn.ImageChips() || chipsOff.ImageChips() || !(Settings{}).ImageChips() {
		t.Error("ImageChips does not follow the pointer")
	}

	if (Settings{ThemeSwatches: &off}).ShowSwatches() || !(Settings{}).ShowSwatches() {
		t.Error("ShowSwatches does not follow the pointer")
	}
}
