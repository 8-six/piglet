package page

import "testing"

func TestEditPrice_SavesAndClears(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")
	p.at[tabRouting] = rulePrompt
	press(t, p, Enter)
	p.Press(Text, "x")
	p.Press(Text, "0.5")
	contains(t, screen(p), "$0.5", "enter save")
	press(t, p, Enter)

	if own := p.own(); own.MaxPrice == nil || *own.MaxPrice.Prompt != 0.5 {
		t.Fatalf("the rule is %+v", own)
	}

	press(t, p, Enter, Backspace, Backspace, Backspace, Enter)

	if own := p.own(); own.MaxPrice != nil {
		t.Error("an empty price stays")
	}
}

func TestTypePrice_RefusesWhatIsNoPrice(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")
	p.at[tabRouting] = ruleCompletion
	press(t, p, Enter)

	for _, typed := range []string{"0", ".", ".", "-", "5"} {
		p.Press(Text, typed)
	}

	if *p.editing != "0.5" {
		t.Errorf("typed %q", *p.editing)
	}

	p.Press(Text, "e")
	contains(t, screen(p), badPrice)
}
