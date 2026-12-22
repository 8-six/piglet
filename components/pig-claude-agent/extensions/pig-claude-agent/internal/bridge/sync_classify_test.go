package bridge

import "testing"

func TestClassifySync_Rows(t *testing.T) {
	state := func(dirty bool) *SessionState { return &SessionState{Model: "m", DirtyTail: dirty} }

	for _, tt := range []struct {
		id           string
		state        *SessionState
		compared     Comparison
		priors       int
		model        string
		prompt, cwd  bool
		want         syncRow
		wantedReason string
	}{
		{"", state(false), Comparison{Equal: true}, 1, "m", false, false, rowUnattributed, "unattributed-history"},
		{"p", nil, Comparison{}, 2, "m", false, false, rowNoState, "no-state"},
		{"p", nil, Comparison{}, 0, "m", false, false, rowCleanStart, "no-state"},
		{"p", state(false), Comparison{}, 1, "other", false, false, rowModelOrPrompt, "model-changed"},
		{"p", state(false), Comparison{}, 1, "m", true, false, rowModelOrPrompt, "prompt-changed"},
		{"p", state(false), Comparison{}, 1, "m", false, true, rowRebuild, "cwd-changed"},
		{"p", state(false), Comparison{Equal: true, CutCount: 1}, 1, "m", false, false, rowReuse, "equal-digests"},
		{"p", state(true), Comparison{Equal: true, CutCount: 1}, 1, "m", false, false, rowFork, "dirty-tail"},
		{"p", state(false), Comparison{}, 1, "m", false, false, rowRebuild, "history-difference"},
		{"p", state(false), Comparison{CutCount: 1}, 3, "m", false, false, rowPrefixWrite, "history-difference"},
	} {
		row := classifySync(tt.id, tt.state, tt.compared, tt.priors, tt.model, tt.prompt, tt.cwd)
		reason := syncReason(tt.id, tt.state, tt.compared, row, tt.model, false, tt.prompt, tt.cwd)

		if row != tt.want || reason != tt.wantedReason {
			t.Errorf("row %d %q, want %d %q", row, reason, tt.want, tt.wantedReason)
		}
	}
}
