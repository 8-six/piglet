package routing

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestOver_TheModelWinsAndBlocksAddUp(t *testing.T) {
	t.Parallel()

	all := Rule{
		Order: []string{"a"}, Ignore: []string{"x"}, ZDR: new(true),
		MaxPrice: &MaxPrice{Prompt: new(1.0), Completion: new(2.0)},
	}
	top := Rule{Order: []string{"b"}, Ignore: []string{"x", "y"}, ZDR: new(false), MaxPrice: &MaxPrice{Prompt: new(3.0)}}
	got := all.Over(&top)

	if !slices.Equal(got.Order, []string{"b"}) || !slices.Equal(got.Ignore, []string{"x", "y"}) || *got.ZDR {
		t.Errorf("Over() = %+v", got)
	}

	if *got.MaxPrice.Prompt != 3 || *got.MaxPrice.Completion != 2 || *all.MaxPrice.Prompt != 1 {
		t.Errorf("prices = %v, %v", *got.MaxPrice.Prompt, *got.MaxPrice.Completion)
	}
}

func TestFields_AreOpenRoutersNames(t *testing.T) {
	t.Parallel()

	r := Rule{Only: []string{"a"}, AllowFallbacks: new(false), DataCollection: Deny}
	r.SetSort("price")

	got, err := json.Marshal(r.Fields())
	want := `{"allow_fallbacks":false,"data_collection":"deny","only":["a"],"sort":"price"}`

	if err != nil || string(got) != want {
		t.Errorf("Fields() = %s, %v", got, err)
	}

	if r.SortName() != "price" || r.Empty() || !new(Rule).Empty() {
		t.Error("the rule does not say what it has")
	}
}

func TestPlace_MatchesTheStartOfATag(t *testing.T) {
	t.Parallel()

	list := []string{"DeepInfra", "azure/eu"}
	for tag, want := range map[string]int{
		"deepinfra": 0, "deepinfra/turbo": 0, "deepinfra2": -1, "azure": -1, "azure/eu/flex": 1,
	} {
		if got := Place(list, tag); got != want {
			t.Errorf("Place(%q) = %d, want %d", tag, got, want)
		}
	}
}
