package bridge

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

func rec(cuttable ...bool) Recording {
	r := emptyRecording()

	for i, c := range cuttable {
		s := string(rune('a' + i))
		r = r.append(s, "u"+s, c)
	}

	return r
}

func TestRecording_Validate(t *testing.T) {
	if rec(true).Validate() != nil || emptyRecording().Validate() != nil {
		t.Error("a good recording was rejected")
	}

	for _, r := range []Recording{
		{},
		{Digests: []string{"a"}, UUIDs: []string{}, Cuttable: []bool{}},
		{Digests: []string{"a"}, UUIDs: []string{""}, Cuttable: []bool{true}},
	} {
		if !errors.Is(r.Validate(), ErrInvalidRecording) {
			t.Errorf("%+v was accepted", r)
		}
	}
}

func TestRecording_CopyIsIndependent(t *testing.T) {
	r := rec(true, true)
	c, p := r.Copy(), r.Prefix(1)
	c.Digests[0], p.UUIDs[0] = "x", "y"

	if r.Digests[0] != "a" || r.UUIDs[0] != "ua" || (Recording{}).Copy().Digests == nil {
		t.Errorf("source changed: %+v", r)
	}
}

func TestCompareHistory_CutsAtTheLastCuttableSlot(t *testing.T) {
	r := rec(true, false, true)

	for _, tt := range []struct {
		priors []string
		want   Comparison
	}{
		{[]string{"a", "b", "c"}, Comparison{CommonPrefix: 3, CutCount: 3, Equal: true}},
		{[]string{"a", "b"}, Comparison{CommonPrefix: 2, CutCount: 1}},
		{[]string{"a", "b", "c", "d"}, Comparison{CommonPrefix: 3, CutCount: 3}},
		{[]string{"z"}, Comparison{}},
	} {
		if got := CompareHistory(tt.priors, r); got != tt.want {
			t.Errorf("CompareHistory(%v) = %+v, want %+v", tt.priors, got, tt.want)
		}
	}
}

func transcriptRecords(uuids ...string) []ccsession.Record {
	out := make([]ccsession.Record, len(uuids))
	for i, u := range uuids {
		out[i] = ccsession.Record{Type: "user", UUID: u, HasParent: true}
		if i > 0 {
			out[i].ParentUUID = uuids[i-1] //nolint:gosec // G602: i is above zero here
		}
	}

	return out
}

func TestResolveRecordingCut_RefusesUnsafeCuts(t *testing.T) {
	r := rec(true, false, true)

	// A head record has a null parent, which only decoding marks, so the chain walk ends at the missing parent.
	records := transcriptRecords("ua", "ub", "uc")
	records[0].ParentUUID = "gone"

	cut, err := ResolveRecordingCut(records, r, 1)
	if err != nil || cut.UUID != "ua" || cut.Index != 0 {
		t.Errorf("cut = %+v, %v", cut, err)
	}

	for _, count := range []int{0, 2, 4} {
		_, err = ResolveRecordingCut(records, r, count)
		if !errors.Is(err, errSessionCut) {
			t.Errorf("count %d: %v", count, err)
		}
	}

	_, err = ResolveRecordingCut(records[1:], r, 1)
	if !errors.Is(err, errBoundaryAbsent) {
		t.Errorf("absent: %v", err)
	}

	swapped := transcriptRecords("uc", "ua")
	swapped[0].ParentUUID = "gone"

	_, err = ResolveRecordingCut(swapped, r, 1)
	if !errors.Is(err, errCutLaterContent) {
		t.Errorf("later content: %v", err)
	}

	_, err = lastAnchorIndex(records, []string{""})
	if !errors.Is(err, errNullBoundary) {
		t.Errorf("no anchor: %v", err)
	}
}

func TestRecordedToolResults_KeepsOnlyUnchangedResults(t *testing.T) {
	records := []ccsession.Record{{Type: "user", Content: []json.RawMessage{
		json.RawMessage(`{"type":"tool_result","tool_use_id":"a_1"}`),
		json.RawMessage(`{"type":"tool_result","tool_use_id":"b"}`),
	}}}
	a := map[string]any{"role": "toolResult", "toolCallId": "a.1", "content": "same"}
	b := map[string]any{"role": "toolResult", "toolCallId": "b", "content": "edited"}

	digests := digestsOf(t, a)

	got, err := RecordedToolResults(records, digests, []map[string]any{a, b, user("x")})
	if err != nil || len(got) != 1 || got["a.1"] == nil {
		t.Errorf("results = %v, %v", got, err)
	}
}
