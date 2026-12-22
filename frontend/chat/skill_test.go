package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSkill_DrawsOnlyFromItsView(t *testing.T) {
	if _, _, ok := skillSource(fe.Lines{}); ok {
		t.Error("lines without a view are a skill")
	}

	c := Chat{}
	got := plainText(c.skillLines(40, "go", "body"))

	if !strings.Contains(got, "go") || !strings.Contains(got, "body") {
		t.Errorf("skill = %q", got)
	}
}
