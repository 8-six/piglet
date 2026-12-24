package style

// Token is a colour of the design kit, named for its use.
type Token string

// The tokens. A layer is the page or an overlay on it.
const (
	Base         Token = "base"         // the layer's background; on the page it is the terminal's and never painted
	Surface      Token = "surface"      // a field, code, a card
	Hover        Token = "hover"        // the row under the pointer, the cursor of a list without focus
	Overlay      Token = "overlay"      // a dialog, a menu, a notice
	Border       Token = "border"       // rules and borders between areas
	BorderStrong Token = "borderStrong" // the border of an overlay

	Text         Token = "text"
	TextMuted    Token = "textMuted"
	TextSubtle   Token = "textSubtle"   // a placeholder, a hint
	TextDisabled Token = "textDisabled" // what cannot be used now

	Accent     Token = "accent"     // the focus bar, the cursor, the spinner, the focused button
	AccentText Token = "accentText" // what is active or can be opened
	OnAccent   Token = "onAccent"
	Selected   Token = "selected" // the cursor of the focused list, selected text

	Success   Token = "success"
	Warning   Token = "warning"
	Danger    Token = "danger"
	Info      Token = "info"
	SuccessBg Token = "successBg"
	WarningBg Token = "warningBg"
	DangerBg  Token = "dangerBg"
	InfoBg    Token = "infoBg"

	SyntaxKeyword  Token = "syntaxKeyword"
	SyntaxFunction Token = "syntaxFunction"
	SyntaxType     Token = "syntaxType"
	SyntaxString   Token = "syntaxString"
	SyntaxNumber   Token = "syntaxNumber"
)

// Series are the colours of the categories of a chart, in the order to use them.
func Series() [8]Token {
	return [8]Token{"series1", "series2", "series3", "series4", "series5", "series6", "series7", "series8"}
}
