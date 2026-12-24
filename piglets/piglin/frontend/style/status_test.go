package style

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
)

func TestTokens_StatusIcons(t *testing.T) {
	cases := map[string]StatusSpec{
		"done":      {icon.Done.String(), Success},
		"failed":    {icon.Failed.String(), Danger},
		"denied":    {icon.Failed.String(), Danger},
		"paused":    {icon.Warning.String(), Warning},
		"running":   {icon.Running.String(), Accent},
		"active":    {icon.Current.String(), Accent},
		"pending":   {icon.Pending.String(), TextMuted},
		"not known": {icon.Pending.String(), TextMuted},
	}
	for status, want := range cases {
		if got := Status(status); got != want {
			t.Errorf("Status(%q) = %+v, want %+v", status, got, want)
		}
	}
}
