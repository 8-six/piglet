package page

import (
	"slices"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

func TestTurnProvider_PrefersBlocksAndUndoes(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	press(t, p, Enter, Enter)

	if got := p.Settings.Models["a/m"].Order; !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("order = %v", got)
	}

	contains(t, screen(p), "Alpha", "$0.3 in", "yes, number 1", "may answer")

	p.action = actionBlock
	press(t, p, Enter)

	if own := p.Settings.Models["a/m"]; len(own.Order) != 0 || !slices.Equal(own.Ignore, []string{"alpha"}) {
		t.Fatalf("after a block the rule is %+v", own)
	}

	press(t, p, Enter)

	if own := p.Settings.Models["a/m"]; !own.Empty() {
		t.Errorf("a second press leaves %+v", own)
	}
}

func TestDrawProvider_KeepsTheLabelsWhenNarrow(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.opened = "beta/turbo"
	text := strings.Join(p.Render(narrowWidth), "\n")

	contains(t, text, "Price   $2 in", "$4 out", "Rules   it may answer")

	if strings.Contains(text, "cached") {
		t.Errorf("a fact that does not fit is not dropped:\n%s", text)
	}
}

func TestTurnProvider_NamesTheOfferOnlyForThisModel(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.opened, p.action = "beta/turbo", actionOnly
	press(t, p, Enter)

	if got := p.Settings.Models["a/m"].Only; !slices.Equal(got, []string{"beta/turbo"}) {
		t.Errorf("only = %v", got)
	}

	p.all = true
	press(t, p, Enter)

	if got := p.Settings.Routing.Only; !slices.Equal(got, []string{"beta"}) {
		t.Errorf("only for all = %v", got)
	}
}

func TestTurnProvider_CannotUndoTheRulesForAll(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Settings.Routing = routing.Rule{Ignore: []string{"alpha"}, Order: []string{"alpha"}}

	for _, action := range []int{actionBlock, actionPrefer} {
		p.opened, p.action = "alpha", action
		press(t, p, Enter)

		if p.problem != inheritedProblem {
			t.Errorf("action %d says %q", action, p.problem)
		}
	}
}

func TestVerdict_SaysHowToUseATier(t *testing.T) {
	t.Parallel()

	r := routing.Route{Out: routing.OutTier}
	r.Tag, r.Tier = "openai/fast", api.TierPriority

	contains(t, verdict(&r), "priority tier", "prefer or allow openai/fast", "its own price")
}

func TestPrivacy_TellsSafetyRetentionFromNone(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	safe := routing.Route{Safety: true}

	if got := p.privacy(&safe); got != "may keep prompts to detect abuse" {
		t.Errorf("privacy = %q", got)
	}
}
