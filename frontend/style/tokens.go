package style

// Token is a Crush colour name.
type Token string

// Crush colour tokens. The design-pattern names are canonical; the older names stay aliases so existing screens and
// extensions keep compiling while they move to the canonical set.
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

	SuccessMoreSubtle Token = "successMoreSubtle"
	SuccessMostSubtle Token = "successMostSubtle"
	DestructiveSubtle Token = "destructiveSubtle"
	WarningSubtle     Token = "warningSubtle"
	InfoMoreSubtle    Token = "infoMoreSubtle"
	InfoMostSubtle    Token = "infoMostSubtle"

	// DiffAdded, DiffRemoved and DiffContext colour the lines of a diff as PiG's tool cards do: added, removed, and the
	// unchanged context around them.
	DiffAdded   Token = "diffAdded"
	DiffRemoved Token = "diffRemoved"
	DiffContext Token = "diffContext"

	// ToolPendingBg and the tokens after it are Pi's own roles, used as Pi uses them: the tool cards'
	// backgrounds and text, and Markdown.
	ToolPendingBg     Token = "toolPendingBg"
	ToolSuccessBg     Token = "toolSuccessBg"
	ToolErrorBg       Token = "toolErrorBg"
	ToolTitle         Token = "toolTitle"
	ToolOutput        Token = "toolOutput"
	MdHeading         Token = "mdHeading"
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
