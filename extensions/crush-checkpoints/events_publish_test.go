package crushcheckpoints

import (
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

func turn(id int, label string, files ...store.FileInfo) store.TurnInfo {
	t := store.TurnInfo{ID: id, Label: label, Time: time.UnixMilli(int64(id) * 1000), Files: files}
	for _, f := range files {
		t.Size += f.Size
	}

	return t
}

func TestReportListsNewestFirstWithRelativePaths(t *testing.T) {
	sum := store.Summary{
		Turns: []store.TurnInfo{
			turn(1, "one", store.FileInfo{Path: "/w/a.go", Change: store.Modified, Size: 10}),
			turn(2, "two", store.FileInfo{Path: "/etc/x", Change: store.Created, Size: 5}),
		},
		Undone: []store.TurnInfo{turn(3, "three")},
	}

	r := reportOf(sum, true, nil, "/w")

	if len(r.Checkpoints) != 2 || r.Checkpoints[0].ID != 2 || r.Checkpoints[1].Files[0].Path != "a.go" {
		t.Errorf("checkpoints = %+v", r.Checkpoints)
	}

	if r.Checkpoints[0].Files[0].Path != "/etc/x" || r.Size != 15 || r.Checkpoints[1].Time != 1000 {
		t.Errorf("report = %+v", r)
	}

	if len(r.Undone) != 1 || r.Tools == nil {
		t.Errorf("undone %+v, tools %v", r.Undone, r.Tools)
	}
}

func TestReportCapsTheListAndCountsTheRest(t *testing.T) {
	var sum store.Summary

	for id := 1; id <= MaxListed+7; id++ {
		sum.Turns = append(sum.Turns, turn(id, "t", store.FileInfo{Path: "/w/f", Size: 1}))
	}

	r := reportOf(sum, true, []string{"edit"}, "/w")

	if len(r.Checkpoints) != MaxListed || r.Older != 7 || r.Size != MaxListed+7 {
		t.Errorf("listed %d, older %d, size %d", len(r.Checkpoints), r.Older, r.Size)
	}
}

func TestReportCapsUndone(t *testing.T) {
	sum := store.Summary{Undone: make([]store.TurnInfo, MaxListed+3)}
	report := reportOf(sum, true, nil, ".")

	if len(report.Undone) != MaxListed || report.UndoneOlder != 3 {
		t.Fatalf("undone = %d, older = %d", len(report.Undone), report.UndoneOlder)
	}
}

func TestReportCarriesSkippedFilesWithTheirReason(t *testing.T) {
	sum := store.Summary{Turns: []store.TurnInfo{{
		ID: 1, Label: "x",
		Skipped: []store.Skip{
			{Path: "/w/sub/big", Reason: "too large to keep"},
			{Path: "/etc/x", Reason: "outside the workspace"},
		},
	}}}

	r := reportOf(sum, true, nil, "/w")

	want := []SkippedFile{{"sub/big", "too large to keep"}, {"/etc/x", "outside the workspace"}}
	if got := r.Checkpoints[0].Skipped; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("skipped = %+v", got)
	}
}
