package subagent

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
)

func TestParseRequest_KeepsUnsetBooleansNil(t *testing.T) {
	r := ParseRequest(map[string]any{"prompt": "p", "subagent_type": "t", "run_in_background": false})

	if r.Prompt != "p" || r.Mode != "t" || r.Background == nil || *r.Background || r.Worktree != nil {
		t.Errorf("request = %+v", r)
	}
}

func TestPick_CallThenModeThenDefault(t *testing.T) {
	yes, no := true, false

	if !pick(&yes, &no, false) || pick(nil, &no, true) || !pick(nil, nil, true) {
		t.Error("precedence is wrong")
	}

	if names([]mode.Mode{{Name: "a"}, {Name: "b"}}) != "a, b" {
		t.Error("names are wrong")
	}
}
