package settings

import (
	"slices"
	"testing"
	"time"
)

func TestSettings_ZeroValueUsesTheDefaults(t *testing.T) {
	var zero Settings

	got := []any{
		zero.WarnAt(), zero.CriticalAt(), zero.QuotaEvery(), zero.ToolRows(), zero.ThinkingRows(), zero.Grid(),
		zero.Blocks(), zero.ImageChips(), zero.ShowSwatches(), zero.ShowGit(), zero.ShowStatuses(),
		zero.ShowLiveUsage(), zero.FetchQuota(), zero.ToastLife(),
	}
	want := []any{
		defaultWarnAt, defaultCriticalAt, DefaultQuotaMinutes, DefaultToolLines, DefaultThinkingLines, GridBlocks,
		BlocksCompact, true, true, true, true, true, false, DefaultToastSeconds * time.Second,
	}

	if !slices.Equal(got, want) {
		t.Errorf("zero = %v, want %v", got, want)
	}
}

func TestSettings_OutOfRangeValuesAreClamped(t *testing.T) {
	high := Settings{QuotaWarnAt: 500, QuotaMinutes: 999, ThinkingLines: 9999, ToastSeconds: 1 << 40, WorkingLabel: " "}
	got := []any{high.WarnAt(), high.QuotaEvery(), high.ThinkingRows(), high.ToastLife(), high.Label()}
	want := []any{maxPercent, MaxQuotaMinutes, maxLines, maxSeconds * time.Second, Settings{}.Label()}

	if !slices.Equal(got, want) {
		t.Errorf("clamped = %v, want %v", got, want)
	}

	if (Settings{QuotaWarnAt: -1}).WarnAt() != 1 || (Settings{ContextGrid: GridOff}).Grid() != GridOff ||
		(Settings{ToolBlocks: BlocksFull}).Blocks() != BlocksFull {
		t.Error("a set value is ignored")
	}
}

func TestSettings_HiddenQuotaSections(t *testing.T) {
	off, on := false, true

	got := Settings{QuotaCredits: &off, QuotaModels: &on}.HiddenQuotaSections()
	if len(got) != 1 || !got["credits"] {
		t.Errorf("hidden = %v", got)
	}
}
