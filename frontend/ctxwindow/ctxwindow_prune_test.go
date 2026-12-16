package ctxwindow

import (
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/style"
)

func pruneSample(now time.Time) *prune.Data {
	return &prune.Data{
		Enabled: true, Requests: 12,
		Profile: prune.Profile{TTLSeconds: 300},
		Cache:   prune.Cache{State: "warm", LastResponseAt: now.Add(-90 * time.Second).UnixMilli()},
		Applied: prune.Applied{
			Tokens: 18_400, LastRequest: 2_100, ByKind: map[string]int{"duplicate": 12_000, "failed": 6_400},
		},
		Pending:  prune.Pending{Results: 3, Tokens: 900},
		Decision: prune.Decision{Reason: "waiting for the cache to cool"},
		Cap:      prune.Cap{Enabled: true, Active: true, MaxTokens: 350_000, Used: 210_000, Percent: 60},
	}
}

func TestContextShowsPruning(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	v := viewOf("off")
	v.Prune, v.Now = pruneSample(now), now
	v.Open()

	out := plain(v.Render(style.Palette{}, area(140, 70), -1))

	for _, want := range []string{
		"Pruning", "18.4k tokens over 12 requests", "Repeated calls", "12k tokens", "Failed calls",
		"3 results, 900 tokens", "warm · 1m 30s old · 3m 30s left", "waiting for the cache to cool", "210k/350k", "60%",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("overlay lacks %q\n%s", want, out)
		}
	}

	if strings.Contains(out, "Superseded reads") {
		t.Error("a kind that saved nothing is listed")
	}
}

func TestContextOmitsPruningWithoutReport(t *testing.T) {
	out := plain(viewOf("off").Render(style.Palette{}, area(140, 60), -1))

	if strings.Contains(out, "Pruning") {
		t.Errorf("a session without crush-cache-aware-prune shows the section\n%s", out)
	}
}

func TestContextPruningScrollsIntoView(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	v := viewOf("blocks")
	v.Prune, v.Now = pruneSample(now), now
	v.Open()
	v.ShowPruning()

	out := plain(v.Render(style.Palette{}, area(100, 18), -1))
	body := strings.SplitN(out, "\n", 3)[2]

	if !strings.Contains(strings.Join(strings.Split(body, "\n")[:2], "\n"), "Pruning") {
		t.Errorf("the section is not at the top of the view\n%s", out)
	}
}
