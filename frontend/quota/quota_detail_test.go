package quota

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func detailOf(t *testing.T, kind string) string {
	t.Helper()

	v := viewOf(sample())
	v.Render(style.Palette{}, area(50), -1)

	for i, it := range v.items() {
		if it.kind == kind {
			v.Cursor = i
			v.activate()

			return plain(v.Render(style.Palette{}, area(50), -1))
		}
	}

	t.Fatalf("no %s item in the sample", kind)

	return ""
}

func TestDetailOfAWindow(t *testing.T) {
	out := detailOf(t, kindWindow)

	for _, want := range []string{"Length", "Resets in", "4h 17m"} {
		if !strings.Contains(out, want) {
			t.Errorf("window page lacks %q\n%s", want, out)
		}
	}
}

func TestDetailOfAModel(t *testing.T) {
	out := detailOf(t, kindModel)

	for _, want := range []string{"gpt-6-astra", "available"} {
		if !strings.Contains(out, want) {
			t.Errorf("model page lacks %q\n%s", want, out)
		}
	}
}

func TestDetailOfAHistory(t *testing.T) {
	out := detailOf(t, kindSeries)

	if !strings.Contains(out, "tokens") {
		t.Errorf("history page lacks the series label\n%s", out)
	}
}

func TestDetailKeepsEmptyFiguresOut(t *testing.T) {
	out := detailOf(t, kindModel)

	if strings.Contains(out, "Available ") {
		t.Errorf("a model without an availability time shows one\n%s", out)
	}
}
