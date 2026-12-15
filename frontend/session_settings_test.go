package frontend

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
)

func TestResetKeyEncodings(t *testing.T) {
	for _, input := range []string{"\x12", "\x1b[114;5u"} {
		key, ok := keys.Parse(input)
		if !ok || !key.Char("r") {
			t.Errorf("Parse(%q) = %+v, %v", input, key, ok)
		}
	}

	key, ok := keys.Parse("r")
	if !ok || !key.Plain() || key.Char("r") {
		t.Errorf("plain r = %+v, %v", key, ok)
	}
}
