package page

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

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

func TestRules_TheAccountsRetentionStays(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	view.Key = &api.Key{Policy: api.Policy{ZDR: map[string]bool{"other": true}}}

	p.Show("routing")
	p.at[tabRouting] = ruleZDR
	press(t, p, Enter)

	contains(t, screen(p), "Your OpenRouter account requires it.")
}

func TestRules_SayWhereAValueComesFrom(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	p.Settings.Routing.Only = []string{"alpha"}
	p.Show("routing")

	contains(t, screen(p), "Alpha, from all models")

	view.Key = &api.Key{Policy: api.Policy{ZDR: map[string]bool{"other": true}}}

	contains(t, screen(p), "required by your account")
}

func TestRules_HelpFitsANarrowScreen(t *testing.T) {
	t.Parallel()

	const width, rows = 30, 2 // of a terminal of 40 cells

	p, _ := testPage(t)
	list := p.ruleRows()

	for _, row := range append(list[:], p.actionRows()...) {
		if lines := rowtext.Wrap(row.help, width); len(lines) > rows {
			t.Errorf("the help of %q takes %d rows", row.label, len(lines))
		}
	}
}
