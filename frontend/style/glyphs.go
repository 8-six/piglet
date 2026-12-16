package style

// Glyphs Crush draws with: the single-purpose marker runes of the frontend, each named for the kind of thing it marks.
// No other non-test code writes one as a literal, and colour is the only thing that tells two uses of a glyph apart.
const (
	FocusMarker    = "›"
	PreviousMarker = "‹"
	GitBehind      = "⇣"
	GitAhead       = "⇡"
	StatusDot      = "●" // a status, coloured by it, and the separator of the quota windows
	ToolSuccess    = "✓"
	ToolError      = "×"

	ModelIcon = "◇"
	Times     = "×" // the multiplication sign in the cost report
	Check     = "✓"
	StarOn    = "★"
	StarOff   = "☆"
	Spinner   = "⋯"
	Arrow     = "→"
	ResetIcon = "↻" // before the time left to a quota window's reset

	Diagonal         = "╱"
	SectionSeparator = "─"
	Bullet           = "•"
	DetailSeparator  = "·"

	BorderThin  = "│"
	BorderThick = "▌"

	ScrollbarThumb = "┃"
	ScrollbarTrack = "│"

	RadioOn  = "◉"
	RadioOff = "○"

	TodoDone       = "✓"
	TodoPending    = "•"
	TodoInProgress = "→"

	SkillIcon   = "▲"
	RemoveIcon  = "✕"
	Ellipsis    = "…"
	WarningIcon = "⚠"
	ErrorIcon   = "×" // before an LSP's error count, as WarningIcon before its warning count
	ImageIcon   = "▣"
	TextIcon    = "≡"
	Minus       = "−"
	EmDash      = "—"
	SwatchCell  = "■"

	ArrowUp   = "↑"
	ArrowDown = "↓"
	ArrowLeft = "←"

	TreeBranch = "├─ "
	TreeEnd    = "└─ "
	TreeRail   = "│  "

	// Cell is the one glyph of the Context map and its legend; categories differ by colour only.
	Cell = "█"

	// BarTrack is the glyph of the empty part of a bar and of a sparkline's padding.
	BarTrack = "░"

	// BarFill is the glyph of the filled part of a bar.
	BarFill = "█"

	// SparkLevels are the eight heights of a sparkline cell, lowest first.
	SparkLevels = "▁▂▃▄▅▆▇█"

	// SpinnerBars, SpinnerDots and SpinnerPulse are the frame sets of the working indicator's presets.
	SpinnerBars  = "▁▂▃▄▅▆▇"
	SpinnerDots  = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	SpinnerPulse = "⠋⠉⠙⠚⠒⠂⠂⠒⠲⠴⠤⠄⠄⠤⠠⠠⠤⠦⠖⠒⠐⠐⠒⠓⠋"

	// CylonHead is the bright cell of the working indicator's scanner.
	CylonHead = "█"

	// FrameTopLeft and the other Frame glyphs draw the rounded border of an overlay.
	FrameTopLeft     = "╭"
	FrameTopRight    = "╮"
	FrameBottomLeft  = "╰"
	FrameBottomRight = "╯"
	FrameHorizontal  = "─"
	FrameVertical    = "│"

	ChevronOpen   = "▾"
	ChevronClosed = "▸"

	PromptFirst = " > "
	PromptMore  = "::: "
)
