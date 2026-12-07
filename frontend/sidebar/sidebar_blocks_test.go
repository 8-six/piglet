package sidebar

import (
	"strings"
	"testing"
)

func TestSideBySidePadsTheLeftColumnToItsWidth(t *testing.T) {
	got := sideBySide([]string{"ab", "c"}, []string{"1", "2", "3"}, 5)

	want := []string{
		"ab" + strings.Repeat(" ", 3+columnGap) + "1",
		"c" + strings.Repeat(" ", 4+columnGap) + "2",
		strings.Repeat(" ", 5+columnGap) + "3",
	}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sideBySide = %q, want %q", got, want)
	}
}

func TestHeadShiftsColourOnlyWhileHovered(t *testing.T) {
	p := palette()

	if idle, hover := head(p, "SPEED", blockState{}), head(p, "SPEED", blockState{hover: true}); idle == hover {
		t.Errorf("a hovered header looks like an idle one: %q", idle)
	}

	if got := plain([]string{head(p, "SPEED", blockState{hover: true})})[0]; got != "SPEED" {
		t.Errorf("hovered header text = %q", got)
	}
}

func TestPairIsANameThenItsValue(t *testing.T) {
	if got := plain([]string{pair(palette(), "avg", "12")})[0]; got != "avg 12" {
		t.Errorf("pair = %q", got)
	}
}
