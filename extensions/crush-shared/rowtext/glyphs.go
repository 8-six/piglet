package rowtext

// The glyphs the crush extension draws, one per kind of thing, matching the frontend's style/glyphs.go: an extension
// cannot import the frontend, so it keeps its own copy of the tokens it uses.
const (
	GlyphDone      = "✓" // a finished to-do item or check
	GlyphCurrent   = "→" // the to-do item in progress
	GlyphPending   = "•" // a to-do item not started
	GlyphOn        = "●" // a status dot that is on: an active tool, the current session, a context bucket
	GlyphOff       = "○" // a status dot that is off
	GlyphModel     = "◇" // the model in a report header
	GlyphError     = "×" // an error count
	GlyphSeparator = "·" // between parts of one line
	GlyphBullet    = "•" // between footer hints
	GlyphRule      = "─" // a section rule
	GlyphEllipsis  = "…" // text cut short
	GlyphTimes     = "×" // a multiplication in the cost report
	GlyphDiagonal  = "╱" // a dialog title's fill
	GlyphFocus     = "▸" // the focused option of a dialog
)
