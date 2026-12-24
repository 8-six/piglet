package style

import (
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func TestTokens_EveryOneHasAColour(t *testing.T) {
	t.Parallel()

	set := Resolve(Request{Profile: colorprofile.TrueColor})

	series := Series()
	tokens := append([]Token{
		Base, Surface, Hover, Overlay, Border, BorderStrong, Text, TextMuted, TextSubtle, TextDisabled, Accent, AccentText,
		OnAccent, Selected, Success, Warning, Danger, Info, SuccessBg, WarningBg, DangerBg, InfoBg, SyntaxKeyword,
		SyntaxFunction, SyntaxType, SyntaxString, SyntaxNumber,
	}, series[:]...)

	for _, token := range tokens {
		if set.Page.Color(token) == "" || set.Raised.Color(token) == "" {
			t.Errorf("%s has no colour", token)
		}
	}
}
