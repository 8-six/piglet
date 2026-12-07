package subagent

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphSeparator = "·" // between parts of one line
	glyphCurrent   = "→" // the tool running now
)
