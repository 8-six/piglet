package sidebar

import (
	"strings"
	"testing"
	"time"
)

func TestIdleText(t *testing.T) {
	tests := map[time.Duration]string{
		5 * time.Second: "5s", time.Minute: "1m", 3 * time.Hour: "3h", 49 * time.Hour: "2d", -time.Second: "0s",
	}

	for d, want := range tests {
		if got := idleText(d); got != want {
			t.Errorf("idleText(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestCacheBlockShowsTheHitRateAndDetailsWhenOpen(t *testing.T) {
	now := time.Unix(1_000, 0)
	stats := &Stats{CacheRead: 90, NewInput: 10, CacheWrite: 5, EndedAt: 970}

	closed := plain(cacheBlock(palette(), stats, now, 40, blockState{}))
	if len(closed) != 2 || closed[0] != "CACHE" || closed[1] != "90.00% hit" {
		t.Errorf("closed = %q", closed)
	}

	open := plain(cacheBlock(palette(), stats, now, 40, blockState{open: true}))
	if len(open) != 6 || !strings.Contains(open[5], "idle 30s") || !strings.Contains(open[3], "write 5") {
		t.Errorf("open = %q", open)
	}

	card := plain(cacheBlock(palette(), stats, now, 40, blockState{open: true, card: true}))
	if len(card) != 4 {
		t.Errorf("card = %q, want the header, hit rate, read and new", card)
	}
}

func TestCacheBlockWithoutDataShowsADash(t *testing.T) {
	rows := plain(cacheBlock(palette(), &Stats{}, time.Now(), 40, blockState{open: true}))

	if rows[1] != dash || !strings.HasSuffix(rows[5], "idle "+dash) {
		t.Errorf("rows = %q, want dashes with no cache figures", rows)
	}
}
