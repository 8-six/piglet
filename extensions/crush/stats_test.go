package crush

import (
	"encoding/json"
	"testing"
	"time"
)

func TestStatsJSONFormat(t *testing.T) {
	want := `{"speeds":[19.7,30],"avg":25,"peak":30,"out":2700,"read":900,"write":5,"new":10,"endedAt":42}`

	data, err := json.Marshal(statsFile{
		Speeds: []float64{19.7, 30}, Avg: 25, Peak: 30, Out: 2700, CacheRead: 900, CacheWrite: 5, NewInput: 10, EndedAt: 42,
	})
	if err != nil || string(data) != want {
		t.Errorf("json = %s, %v; want %s", data, err, want)
	}
}

func TestSpeedLog(t *testing.T) {
	start := time.Unix(1000, 0)

	tests := []struct {
		name      string
		elapsed   time.Duration
		output    int
		wantCount int
		wantPeak  float64
	}{
		{name: "sample", elapsed: 2 * time.Second, output: 100, wantCount: 1, wantPeak: 50},
		{name: "too short", elapsed: 50 * time.Millisecond, output: 100, wantCount: 0},
		{name: "no output", elapsed: 2 * time.Second, output: 0, wantCount: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var log speedLog

			log.start(start)
			log.end(start.Add(tt.elapsed), tt.output)

			f := log.file(totals{Messages: 1})
			if f == nil || len(f.Speeds) != tt.wantCount || f.Peak != tt.wantPeak || f.EndedAt == 0 {
				t.Errorf("file = %+v, want %d samples, peak %v", f, tt.wantCount, tt.wantPeak)
			}
		})
	}

	var empty speedLog
	if empty.file(totals{}) != nil {
		t.Error("an empty log must give no stats")
	}
}

func TestSpeedLogKeepsTheRecentSamples(t *testing.T) {
	var log speedLog

	now := time.Unix(1000, 0)

	for range maxSpeeds + 4 {
		log.start(now)
		log.end(now.Add(time.Second), 10)
	}

	if f := log.file(totals{}); len(f.Speeds) != maxSpeeds || f.Avg != 10 {
		t.Errorf("speeds = %d, avg %v", len(f.Speeds), f.Avg)
	}
}

func TestMessageUsage(t *testing.T) {
	data := map[string]any{"message": map[string]any{"role": "assistant", "usage": map[string]any{"output": 12}}}

	if role, out := messageUsage(data); role != "assistant" || out != 12 {
		t.Errorf("messageUsage = %q, %d", role, out)
	}
}
