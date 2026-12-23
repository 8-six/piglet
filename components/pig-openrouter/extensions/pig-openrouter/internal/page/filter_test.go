package page

import "testing"

func TestShown_MatchesEveryWord(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)

	for filter, want := range map[string]int{
		"": 3, "zdr": 1, "tools": 3, "cache": 1, "<0.5": 1, "<$0.5": 1, "<": 3, "us": 1, "fp8": 1, "TURBO": 1, "beta zdr": 0,
	} {
		p.filter = filter
		if got := len(p.shown()); got != want {
			t.Errorf("%q shows %d, want %d", filter, got, want)
		}
	}
}
