package stats

import (
	"encoding/json"
	"testing"
	"time"
)

func TestStatsJSONFormat(t *testing.T) {
	want := `{"speeds":[19.7,30],"avg":25,"peak":30,"out":2700,"read":900,"write":5,"new":10,"endedAt":42}`

	data, err := json.Marshal(File{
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
			var log SpeedLog

			log.Start(start)
			log.End(start.Add(tt.elapsed), tt.output)

			f := log.File(Totals{Messages: 1})
			if f == nil || len(f.Speeds) != tt.wantCount || f.Peak != tt.wantPeak || f.EndedAt == 0 {
				t.Errorf("file = %+v, want %d samples, peak %v", f, tt.wantCount, tt.wantPeak)
			}
		})
	}

	var empty SpeedLog
	if empty.File(Totals{}) != nil {
		t.Error("an empty log must give no stats")
	}
}

func TestSpeedLogKeepsTheRecentSamples(t *testing.T) {
	var log SpeedLog

	now := time.Unix(1000, 0)

	for range maxSpeeds + 4 {
		log.Start(now)
		log.End(now.Add(time.Second), 10)
	}

	if f := log.File(Totals{}); len(f.Speeds) != maxSpeeds || f.Avg != 10 {
		t.Errorf("speeds = %d, avg %v", len(f.Speeds), f.Avg)
	}
}
