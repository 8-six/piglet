package page

import "testing"

func TestClick_OpensTabsAndRows(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	screen(p)

	row := 0

	for at, index := range p.hits {
		if index == 1 {
			row = at
		}
	}

	p.Click(row, 5, 1)

	if p.at[tabProviders] != 1 || p.opened != "" {
		t.Fatal("one click did not only move the focus")
	}

	p.Click(row, 5, 2)

	if p.opened != "beta/turbo" {
		t.Fatalf("a second click opened %q", p.opened)
	}

	press(t, p, Escape)
	screen(p)
	p.Click(tabsRow, p.spans[tabAccount][0], 1)
	p.Wheel(1)

	if p.tab != tabAccount {
		t.Error("a click did not open the tab")
	}
}
