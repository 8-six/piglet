package checkpoints

import (
	"encoding/json"
	"testing"
)

func TestSummaryAndLookup(t *testing.T) {
	d := &Data{
		Enabled: true, Size: 2048, Older: 1,
		Checkpoints: []Checkpoint{{ID: 3}, {ID: 2}},
		Undone:      []Checkpoint{{ID: 4}},
	}

	if got := d.Summary(); got != "3 checkpoints · 2.0 KiB · 1 undone" {
		t.Errorf("summary = %q", got)
	}

	if _, undone, ok := d.ByID(4); !ok || !undone {
		t.Errorf("4 is undone: %v %v", undone, ok)
	}

	if _, _, ok := d.ByID(9); ok {
		t.Error("9 is unknown")
	}

	if (*Data)(nil).Shown() || (&Data{Enabled: true}).Shown() || !d.Shown() {
		t.Error("Shown follows enabled and having checkpoints")
	}
}

func TestCountIncludesOlderAndNilIsZero(t *testing.T) {
	d := &Data{Checkpoints: []Checkpoint{{ID: 1}, {ID: 2}}, Older: 3}

	if d.Count() != 5 || (*Data)(nil).Count() != 0 {
		t.Errorf("count = %d", d.Count())
	}
}

func TestReportDecodesFromTheLiveFileJSON(t *testing.T) {
	var d Data

	raw := `{"enabled":true,"size":9,"checkpoints":[{"id":7,"label":"p",` +
		`"files":[{"path":"a","change":"created","incomplete":true}],` +
		`"skipped":[{"path":"b","reason":"big"}]}],"older":2}`

	err := json.Unmarshal([]byte(raw), &d)
	if err != nil {
		t.Fatal(err)
	}

	cp := d.Checkpoints[0]
	if !d.Enabled || d.Older != 2 || cp.ID != 7 || !cp.Files[0].Incomplete || cp.Skipped[0].Reason != "big" {
		t.Errorf("decoded %+v", d)
	}
}
