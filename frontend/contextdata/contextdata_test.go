package contextdata

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

func sample() Data {
	return Data{
		Model: "m", Window: 100_000, Used: 40_000, Buffer: 10_000,
		Categories: []Category{
			{ID: "system", Label: "System Prompt", Tokens: 30_000},
			{ID: "user", Label: "User messages", Tokens: 9_990},
			{ID: "tiny", Label: "Tiny", Tokens: 10, Children: []Child{{Label: "read", Tokens: 10}}},
		},
	}
}

func TestCells(t *testing.T) {
	d := sample()

	tests := []struct {
		n    int
		want map[string]int
	}{
		{10, map[string]int{"system": 3, "user": 1, "tiny": 1, "free": 4, "buffer": 1}},
		{100, map[string]int{"system": 30, "user": 9, "tiny": 1, "free": 50, "buffer": 10}},
	}

	for _, tt := range tests {
		cells := d.Cells(tt.n)
		if len(cells) != tt.n {
			t.Fatalf("%d cells, want %d", len(cells), tt.n)
		}

		got := map[string]int{}
		for _, id := range cells {
			got[id]++
		}

		if !maps.Equal(got, tt.want) {
			t.Errorf("n=%d: cells per row = %v, want %v", tt.n, got, tt.want)
		}
	}

	if got := d.CellTokens(100); got != 1_000 {
		t.Errorf("cell tokens = %d, want 1000", got)
	}

	if (Data{}).Cells(10) != nil {
		t.Error("an empty window has no cells")
	}
}

func TestCellsOrderAndMinimum(t *testing.T) {
	cells := sample().Cells(20)

	if cells[len(cells)-1] != IDBuffer || !slices.Contains(cells, "tiny") {
		t.Errorf("cells = %v: want the buffer last and a cell for every row", cells)
	}
}

func TestPercentBasis(t *testing.T) {
	d := sample()

	if got := d.Percent(20_000, OfWindow); got != 20 {
		t.Errorf("window = %v", got)
	}

	if got := d.Percent(20_000, OfContent); got != 50 {
		t.Errorf("content = %v", got)
	}

	if (Data{}).Percent(5, OfWindow) != 0 {
		t.Error("an empty basis is 0")
	}
}

func TestFormats(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{Short(842), "842"},
		{Short(1_100), "1.1k"},
		{Short(272_000), "272k"},
		{Short(127_100), "127.1k"},
		{Short(1_200_000), "1.2M"},
		{Percent(0.4), "0.4%"},
		{Percent(47.2), "47%"},
		{(Data{Window: 272_000, Used: 127_100}).Summary(), "127.1k/272k (47%)"},
		{(Data{Used: 5}).Summary(), "5"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestText(t *testing.T) {
	text := sample().Text(OfContent)

	wants := []string{
		"Context m 40k/100k (40%)", "System Prompt", "75%", "  read", "Free space", "relative to the content",
	}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestJSONKeys(t *testing.T) {
	// extensions/crush writes the same keys; each side pins its own copy.
	raw := `{"model":"m","window":10,"used":4,"buffer":1,"categories":[{"id":"user","label":"User messages",` +
		`"tokens":4,"children":[{"label":"read","tokens":2}],"preview":[{"title":"t","tokens":3,"excerpt":"e"}]}]}`

	var d Data

	err := json.Unmarshal([]byte(raw), &d)
	if err != nil {
		t.Fatal(err)
	}

	back, err := json.Marshal(d)
	if err != nil || string(back) != raw {
		t.Errorf("round trip = %s, %v", back, err)
	}
}
