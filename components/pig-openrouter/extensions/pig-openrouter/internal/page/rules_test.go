package page

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

func TestRules_TurnAndClear(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")

	for _, row := range []int{ruleFallbacks, ruleZDR, ruleData, ruleSort, ruleQuantization, ruleParameters} {
		p.at[tabRouting] = row
		press(t, p, Enter)

		if rows := p.ruleRows(); !rows[row].set {
			t.Errorf("row %q is not set", rows[row].label)
		}
	}

	own := p.own()
	if *own.AllowFallbacks || !*own.ZDR || own.DataCollection != "deny" || own.SortName() != "price" ||
		len(own.Quantizations) == 0 || !*own.RequireParameters {
		t.Errorf("the rule is %+v", own)
	}

	p.at[tabRouting] = ruleZDR
	press(t, p, Delete)

	if own := p.own(); own.ZDR != nil {
		t.Error("delete did not clear the row")
	}

	p.at[tabRouting] = ruleClear
	press(t, p, Enter)

	if own := p.own(); !own.Empty() {
		t.Errorf("the rules stay: %+v", own)
	}
}

func TestRules_TypeAPrice(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")
	p.at[tabRouting] = rulePrompt
	press(t, p, Enter)
	p.Press(Text, "x")
	p.Press(Text, "0.5")
	contains(t, screen(p), "$0.5▏", "enter save")
	press(t, p, Enter)

	if own := p.own(); own.MaxPrice == nil || *own.MaxPrice.Prompt != 0.5 {
		t.Fatalf("the rule is %+v", own)
	}

	press(t, p, Enter, Backspace, Backspace, Backspace, Enter)

	if own := p.own(); own.MaxPrice != nil {
		t.Error("an empty price stays")
	}
}

func TestRules_TheAccountsRetentionStays(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	view.Key = &api.Key{Policy: api.Policy{ZDR: map[string]bool{"other": true}}}

	p.Show("routing")
	p.at[tabRouting] = ruleZDR
	press(t, p, Enter)

	contains(t, screen(p), "Your OpenRouter account requires it.")
}
