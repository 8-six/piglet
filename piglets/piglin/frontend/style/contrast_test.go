package style

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestNewStyles_LightTextReadsOnEveryCard(t *testing.T) {
	colors := map[string]string{"pageBg": "#ffffff", "toolPendingBg": "#e4e5e6", "muted": "#879095", "dim": "#a0a0a0"}
	p := NewStyles(&fe.Theme{Colors: colors}).Palette

	for _, token := range textTokens {
		if got := contrast(p[ToolPendingBg], p[token]); got < minContrast {
			t.Errorf("%s %s has %.2f:1", token, p[token], got)
		}
	}

	if dark := NewStyles(&fe.Theme{Dark: true, Colors: colors}).Palette; dark[TextMuted] != "#879095" {
		t.Errorf("a dark theme's muted became %s", dark[TextMuted])
	}

	if got := p.readable("no colour"); got != "no colour" {
		t.Errorf("readable = %q", got)
	}
}

func TestLuminance_Ends(t *testing.T) {
	if luminance([3]int{}) != 0 || luminance([3]int{255, 255, 255}) < 0.999 {
		t.Error("black is not 0 or white is not 1")
	}
}
