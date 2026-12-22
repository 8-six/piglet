package style

import "testing"

func TestTokens_StatusIcons(t *testing.T) {
	cases := map[string]StatusSpec{
		"done":      {StatusSuccessGlyph, Success},
		"failed":    {StatusFailedGlyph, Error},
		"denied":    {StatusFailedGlyph, Error},
		"paused":    {StatusWarningGlyph, Warning},
		"running":   {StatusRunningGlyph, Info},
		"active":    {StatusCurrentGlyph, Info},
		"pending":   {StatusPendingGlyph, TextMuted},
		"not known": {StatusPendingGlyph, TextMuted},
	}
	for status, want := range cases {
		if got := Status(status); got != want {
			t.Errorf("Status(%q) = %+v, want %+v", status, got, want)
		}
	}
}
