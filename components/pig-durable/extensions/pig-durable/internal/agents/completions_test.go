package agents

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

func TestCommandCompletion_OffersModesAndRuns(t *testing.T) {
	s := serve(t)

	items, err := commandCompletion(s.a, SwitchCommand)("def")
	if err != nil || len(items) != 1 || items[0].Value != "default" {
		t.Errorf("switch = %v, %v", items, err)
	}

	items, err = commandCompletion(s.a, StopCommand)("")
	if err != nil || len(items) != 0 {
		t.Errorf("no runs = %v, %v", items, err)
	}

	items, err = commandCompletion(s.a, ReloadCommand)("")
	if err != nil || len(items) != 0 {
		t.Errorf("reload = %v, %v", items, err)
	}

	_, err = s.a.completionItems(CleanCommand)
	if err == nil {
		t.Error("worktrees were listed outside a repository")
	}

	if modeNames(s.a.catalogNow().Primaries()) == "" || subagent.ToolAgent == "" {
		t.Error("no primary modes")
	}
}
