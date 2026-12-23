package style

// Token is a Crush colour name.
type Token string

// Crush color tokens. The design names are canonical; old names are aliases.
const (
	Text        Token = "text"
	TextMuted   Token = "textMuted"
	TextSubtle  Token = "textSubtle"
	Accent      Token = "accent"
	Info        Token = "info"
	Success     Token = "success"
	Warning     Token = "warning"
	Error       Token = "error"
	Border      Token = "border"
	BorderFocus Token = "borderFocus"
	Surface     Token = "surface"
	SelBg       Token = "selBg"
	themeSelBg  Token = "~themeSelBg" // the band of the theme itself, which extensions paint with
	SelFg       Token = "selFg"
	Chip        Token = "chip"

	Primary              = Accent
	Secondary            = Border
	FgBase               = Text
	FgSubtle             = TextMuted
	FgMoreSubtle         = TextSubtle
	FgMostSubtle   Token = "fgMostSubtle"
	OnPrimary      Token = "onPrimary"
	BgBase         Token = "bgBase"
	BgLessVisible  Token = "bgLessVisible"
	BgLeastVisible       = Surface
	Separator      Token = "separator"
	BashMode       Token = "bashMode"

	SuccessMoreSubtle Token = "successMoreSubtle"
	SuccessMostSubtle Token = "successMostSubtle"
	DestructiveSubtle Token = "destructiveSubtle"
	WarningSubtle     Token = "warningSubtle"
	InfoMoreSubtle    Token = "infoMoreSubtle"
	InfoMostSubtle    Token = "infoMostSubtle"

	// DiffAdded, DiffRemoved and DiffContext color diff lines, as in PiG's cards.
	DiffAdded   Token = "diffAdded"
	DiffRemoved Token = "diffRemoved"
	DiffContext Token = "diffContext"

	// ToolPendingBg and the tokens below are Pi's tool card and Markdown roles.
	ToolPendingBg     Token = "toolPendingBg"
	ToolSuccessBg     Token = "toolSuccessBg"
	ToolErrorBg       Token = "toolErrorBg"
	ToolTitle         Token = "toolTitle"
	ToolOutput        Token = "toolOutput"
	MdLink            Token = "mdLink"
	MdLinkURL         Token = "mdLinkUrl"
	MdCode            Token = "mdCode"
	MdCodeBlock       Token = "mdCodeBlock"
	MdCodeBlockBorder Token = "mdCodeBlockBorder"
	MdQuote           Token = "mdQuote"
	MdQuoteBorder     Token = "mdQuoteBorder"
	MdHr              Token = "mdHr"
	MdListBullet      Token = "mdListBullet"
)
