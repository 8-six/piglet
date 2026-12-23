package style

import "testing"

const plain = "abc"

func TestPalette_FadesTextAndLinesApart(t *testing.T) {
	t.Parallel()

	p := Resolve(nil)
	want := p.Fg(Separator, "│") + p.Fg(TextSubtle, " "+plain+" ") + p.Fg(Separator, "│")

	if got := p.Faded("│ " + plain + " │"); got != want {
		t.Errorf("Faded = %q, want %q", got, want)
	}

	if got := p.Faded(""); got != "" {
		t.Errorf("Faded of nothing = %q", got)
	}
}
