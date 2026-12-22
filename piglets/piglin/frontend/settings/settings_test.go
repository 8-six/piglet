package settings

import "testing"

func TestDefaults_AreWithinTheirLimits(t *testing.T) {
	for name, got := range map[string][2]int{
		"tool lines":     {DefaultToolLines, maxLines},
		"thinking lines": {DefaultThinkingLines, maxLines},
		"toast seconds":  {DefaultToastSeconds, maxSeconds},
		"git seconds":    {DefaultGitSeconds, maxGitSeconds},
	} {
		if got[0] < 1 || got[0] > got[1] {
			t.Errorf("%s: default %d, limit %d", name, got[0], got[1])
		}
	}
}
