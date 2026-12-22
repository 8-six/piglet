package chat

import (
	"slices"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestScalars_Format(t *testing.T) {
	n, ok := number(float64(3))
	if !ok || n != 3 || scalar(nil) != "" || scalar(" a \n b ") != "a b" || scalarRaw(1) != "" {
		t.Error("scalars are wrong")
	}
}

func TestWords_PickAndCount(t *testing.T) {
	if firstOf("", "b") != "b" || firstOf() != "" || plural(1, "x", "xs") != "1 x" || plural(2, "x", "xs") != "2 xs" {
		t.Error("words are wrong")
	}

	if countLines("") != 0 || countLines("a\nb\n") != 2 || tokenUsage("plain") != "plain" {
		t.Error("counts are wrong")
	}
}

func TestTurnFigures_SkipWhatIsZero(t *testing.T) {
	if got := turnFigures(&fe.TurnUsage{Duration: time.Second}); !slices.Equal(got, []string{"in 1s"}) {
		t.Errorf("bare = %v", got)
	}

	got := turnFigures(&fe.TurnUsage{Duration: time.Second, Input: 10, Output: 20, CacheRead: 30})
	if len(got) != 5 || got[4] != "cache 75%" {
		t.Errorf("full = %v", got)
	}
}
