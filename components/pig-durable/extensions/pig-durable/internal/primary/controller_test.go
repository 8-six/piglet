package primary

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
)

func TestSelectTools_AllowThenDeny(t *testing.T) {
	all := []string{"read", "write", "bash"}

	if got := SelectTools(all, all[:2], nil, []string{"w*"}); !slices.Equal(got, []string{"read"}) {
		t.Errorf("deny = %v", got)
	}

	if got := SelectTools(all, nil, []string{"BASH"}, nil); !slices.Equal(got, []string{"bash"}) {
		t.Errorf("allow = %v", got)
	}
}

func TestCycle_DefaultThenPlanThenTheRest(t *testing.T) {
	modes := []mode.Mode{{Name: "build"}, {Name: "Plan"}}
	name := Default

	got := make([]string, 0, 4)

	for range 4 {
		name = Cycle(modes, name)
		got = append(got, name)
	}

	if !slices.Equal(got, []string{"Plan", "build", Default, "Plan"}) || Cycle(modes, "gone") != Default {
		t.Errorf("cycle = %v", got)
	}
}

func TestController_SwitchThenReset(t *testing.T) {
	c := &Controller{}
	review := mode.Mode{
		Name: "review", Role: mode.RolePrimary, Thinking: "high", Tools: []string{"read"},
		Prompt: "Review.", PromptMode: mode.PromptAppend,
	}
	h := pigmock.Start(t, t.TempDir(), func(e *sdk.Extension) {
		e.Command("on", "", func(ctx sdk.Context, _ string) error { return c.Switch(ctx, review) })
		e.Command("off", "", func(ctx sdk.Context, _ string) error {
			c.Reset(ctx)

			return nil
		})
		e.Command("sub", "", func(ctx sdk.Context, _ string) error { return c.Switch(ctx, mode.Mode{Name: "s"}) })
	})
	h.Answer("getThinkingLevel", map[string]any{"level": "low"})
	h.Answer("getActiveTools", map[string]any{"tools": []string{"read", "bash"}})
	h.Answer("getAllTools", map[string]any{"tools": []map[string]any{{"name": "read"}, {"name": "bash"}}})

	if failure := h.Command("on", ""); failure != "" {
		t.Fatal(failure)
	}

	if c.CurrentName() != "review" || c.SystemPrompt("base") != "base\n\nReview." || c.SystemPrompt("") != "Review." {
		t.Errorf("mode = %q", c.CurrentName())
	}

	if failure := h.Command("off", ""); failure != "" || c.CurrentName() != Default || c.SystemPrompt("b") != "" {
		t.Errorf("reset = %q, %q", failure, c.CurrentName())
	}

	if len(h.Called("setActiveTools")) != 2 || len(h.Called("setThinkingLevel")) != 2 {
		t.Errorf("calls = %v", h.Methods())
	}

	if h.Command("sub", "") == "" {
		t.Error("a subagent mode was switched to")
	}
}
