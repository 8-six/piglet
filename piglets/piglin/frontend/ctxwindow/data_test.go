package ctxwindow

import (
	"slices"
	"strings"
	"testing"
)

const (
	catSystem = "system"
	catCalls  = "calls"
)

func sample() Data {
	return Data{
		Model: "m", Window: 1000, Used: 400, Buffer: 100,
		Categories: []Category{
			{
				ID: catCalls, Label: "Tool calls", Tokens: 300,
				Children: []Child{{Label: "bash", Tokens: 200}},
				Preview:  []Item{{Title: "bash", Tokens: 200, Excerpt: "a\nb", TextID: "p"}, {Title: "read", Tokens: 100}},
			},
			{ID: catSystem, Label: "System prompt", Tokens: 100},
		},
	}
}

func TestData_PercentBasis(t *testing.T) {
	d := sample()

	if d.Percent(100, OfWindow) != 10 || d.Percent(100, OfContent) != 25 || (Data{}).Percent(1, OfWindow) != 0 {
		t.Error("percent is wrong")
	}

	if OfWindow.Toggled() != OfContent || OfContent.Toggled() != OfWindow || OfContent.Name() != "content" {
		t.Error("the basis does not toggle")
	}
}

func TestData_RowsAreOrderedWithBufferAndFree(t *testing.T) {
	rows := sample().ChartRows()
	ids := make([]string, 0, len(rows))

	for _, r := range rows {
		ids = append(ids, r.ID)
	}

	if !slices.Equal(ids, []string{catSystem, catCalls, IDFree, IDBuffer}) {
		t.Errorf("ids = %v", ids)
	}

	if got := sample().Free(); got != 500 {
		t.Errorf("free = %d", got)
	}
}

func TestData_CellsFillExactlyAndShowSmallRows(t *testing.T) {
	for _, n := range []int{1, 4, 7, 100} {
		got := sample().Cells(n)
		if n >= 4 && (len(got) != n || !slices.Contains(got, catSystem)) {
			t.Errorf("Cells(%d) = %v", n, got)
		}
	}

	if sample().Cells(0) != nil || (Data{}).Cells(10) != nil || sample().CellTokens(10) != 100 {
		t.Error("cells are wrong")
	}
}

func TestData_TextAndSummary(t *testing.T) {
	d := sample()
	d.Estimated = true

	got := d.Text(OfWindow)

	wants := []string{"Context m ~400/1k (40%)", "Tool calls", "bash", "relative to the window", "approximate"}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q:\n%s", want, got)
		}
	}

	if (Data{Used: 5}).Summary() != "5" || !(Data{}).Empty() {
		t.Error("summary without a window")
	}
}

func TestData_KnownSumsTheCategoriesBeforeTheFirstTurn(t *testing.T) {
	d := Data{Categories: []Category{{Tokens: 900}, {Tokens: 100}}}
	if got := d.Known(); got.Used != 1000 || !got.Estimated {
		t.Errorf("used = %d, estimated = %v", got.Used, got.Estimated)
	}

	d.Used = 5
	if got := d.Known(); got.Used != 5 || got.Estimated {
		t.Errorf("a real count changed: %d", got.Used)
	}
}
