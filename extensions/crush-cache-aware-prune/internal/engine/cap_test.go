//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompactionSettingsFromPiG(t *testing.T) {
	tests := []struct {
		name      string
		all       map[string]any
		err       error
		provider  string
		model     string
		wantOK    bool
		wantRes   int
		wantAllow bool
	}{
		{
			name: "absent defaults to PiG reserve", all: map[string]any{}, provider: "p", model: "m",
			wantOK: true, wantRes: 16_384, wantAllow: true,
		},
		{
			name: "explicit reserve", all: map[string]any{"compaction": map[string]any{"reserveTokens": 50_000}},
			provider: "p", model: "m", wantOK: true, wantRes: 50_000, wantAllow: true,
		},
		{
			name: "disabled", all: map[string]any{"compaction": map[string]any{"enabled": false}},
			provider: "p", model: "m", wantOK: false, wantRes: 0, wantAllow: false,
		},
		{name: "exact model override", all: map[string]any{"compaction": map[string]any{
			"reserveTokens":  60_000,
			"modelOverrides": map[string]any{"p/m": map[string]any{"reserveTokens": 20_000}},
		}}, provider: "p", model: "m", wantOK: true, wantRes: 20_000, wantAllow: true},
		{name: "override without reserve uses base", all: map[string]any{"compaction": map[string]any{
			"reserveTokens":  60_000,
			"modelOverrides": map[string]any{"p/m": map[string]any{"keepRecentTokens": 1_000}},
		}}, provider: "p", model: "m", wantOK: true, wantRes: 60_000, wantAllow: true},
		{name: "other model override does not apply", all: map[string]any{"compaction": map[string]any{
			"modelOverrides": map[string]any{"p/other": map[string]any{"reserveTokens": 20_000}},
		}}, provider: "p", model: "m", wantOK: true, wantRes: 16_384, wantAllow: true},
		{name: "read error fails closed", err: os.ErrPermission, all: map[string]any{}, provider: "p", model: "m"},
		{name: "compaction not object fails closed", all: map[string]any{"compaction": "bad"}, provider: "p", model: "m"},
		{name: "enabled not bool fails closed", all: map[string]any{"compaction": map[string]any{"enabled": "yes"}}},
		{name: "negative reserve fails closed", all: map[string]any{"compaction": map[string]any{"reserveTokens": -1}}},
		{name: "fractional reserve fails closed", all: map[string]any{"compaction": map[string]any{"reserveTokens": 1.5}}},
		{name: "string reserve fails closed", all: map[string]any{"compaction": map[string]any{"reserveTokens": "100"}}},
		{name: "null reserve fails closed", all: map[string]any{"compaction": map[string]any{"reserveTokens": nil}}},
		{name: "overrides not object fails closed", all: map[string]any{"compaction": map[string]any{
			"modelOverrides": []any{},
		}}, provider: "p", model: "m"},
		{name: "override entry not object fails closed", all: map[string]any{"compaction": map[string]any{
			"modelOverrides": map[string]any{"p/m": "bad"},
		}}, provider: "p", model: "m"},
		{name: "override reserve invalid fails closed", all: map[string]any{"compaction": map[string]any{
			"modelOverrides": map[string]any{"p/m": map[string]any{"reserveTokens": -5}},
		}}, provider: "p", model: "m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := PiGCompaction(tt.all, tt.err, tt.provider, tt.model)
			if ok != tt.wantOK || got.ReserveTokens != tt.wantRes || got.Enabled != tt.wantAllow {
				t.Fatalf("PiGCompaction() = %+v, %v; want ok=%v reserve=%d enabled=%v",
					got, ok, tt.wantOK, tt.wantRes, tt.wantAllow)
			}
		})
	}
}

func TestCapLimitDerivesFromWindowAndReserve(t *testing.T) {
	host := CompactionSettings{Enabled: true, ReserveTokens: 16_384}
	tests := []struct {
		name   string
		cfg    Settings
		window int
		host   CompactionSettings
		want   int
	}{
		{
			name: "default derives window minus reserve", cfg: Defaults(), window: 500_000, host: host,
			want: 483_616,
		},
		{name: "zero window clamps", cfg: Defaults(), window: 10_000, host: host, want: 0},
		{
			name: "explicit override wins", cfg: Settings{ContextCap: contextCap{Enabled: true, MaxTokens: 120_000}},
			window: 500_000, host: host, want: 120_000,
		},
		{
			name: "settings read failure derives zero", cfg: Defaults(), window: 500_000,
			host: CompactionSettings{}, want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.CapLimit(tt.window, tt.host); got != tt.want {
				t.Fatalf("CapLimit = %d, want %d", got, tt.want)
			}
		})
	}

	file := filepath.Join(t.TempDir(), "prune.json")
	writeTestFile(t, file, `{"contextCap":{"maxTokens":90000}}`)

	cfg, err := load(file)
	if err != nil {
		t.Fatal(err)
	}

	if got := cfg.CapLimit(500_000, host); got != 90_000 {
		t.Errorf("file override = %d", got)
	}
}

//nolint:cyclop,funlen // checks nil tokens, window, cap boundary, fail-closed, duplicate and disabled
func TestBeginCap(t *testing.T) {
	s := testState(Defaults())
	window := 500_000
	limit := window - defaultReserveTokens
	over := limit + 1
	atLimit := limit
	model := Model{Provider: "p", ID: "m"}
	allow := func() (CompactionSettings, bool) {
		return CompactionSettings{Enabled: true, ReserveTokens: defaultReserveTokens}, true
	}

	if _, ok := s.BeginCap(nil, window, allow); ok {
		t.Fatal("nil tokens")
	}

	noReserve := func() (CompactionSettings, bool) {
		return CompactionSettings{Enabled: true, ReserveTokens: 0}, true
	}
	if _, ok := s.BeginCap(&over, window, noReserve); ok {
		t.Fatal("window not larger than cap")
	}

	if _, ok := s.BeginCap(&atLimit, window, allow); ok {
		t.Fatal("tokens at the cap must not compact")
	}

	deny := func() (CompactionSettings, bool) { return CompactionSettings{}, false }
	if _, ok := s.BeginCap(&over, window, deny); ok {
		t.Fatal("failed settings read must fail closed")
	}

	start, ok := s.BeginCap(&over, window, allow)
	if !ok || start.Tokens != over || start.Limit != limit {
		t.Fatalf("start = %+v %v", start, ok)
	}

	if _, ok := s.BeginCap(&over, window, allow); ok {
		t.Fatal("second compaction while running must skip")
	}

	s.EndCap()

	if _, ok := s.BeginCap(&over, window, allow); !ok {
		t.Fatal("after EndCap a cap compaction should start")
	}

	cfg := Defaults()
	cfg.ContextCap.Enabled = false

	off := testState(cfg)
	if _, ok := off.BeginCap(&over, window, allow); ok {
		t.Fatal("disabled cap must not start")
	}

	host := CompactionSettings{Enabled: true, ReserveTokens: defaultReserveTokens}

	figures := s.Figures(model, window, &over, host)
	if figures.MaxTokens != limit || !figures.CapActive || figures.Compactions != 2 {
		t.Fatalf("figures = %+v", figures)
	}

	explicit := testState(testSettings(func(st *Settings) { st.ContextCap.MaxTokens = 90_000 }))
	if start, ok := explicit.BeginCap(&over, window, allow); !ok || start.Limit != 90_000 {
		t.Fatalf("explicit cap = %+v %v", start, ok)
	}
}

func TestSettingsReadFailureDoesNotCompact(t *testing.T) {
	s := testState(Defaults())
	tokens := 490_000
	model := Model{Provider: "p", ID: "m"}

	allowed := func() (CompactionSettings, bool) {
		_, ok := PiGCompaction(nil, os.ErrPermission, model.Provider, model.ID)

		return CompactionSettings{}, ok
	}
	if _, ok := s.BeginCap(&tokens, 500_000, allowed); ok {
		t.Fatal("cap compaction started despite settings read failure")
	}
}
