package agents

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
)

func TestSubcommands_OfferModesAndRuns(t *testing.T) {
	s := serve(t)
	complete := subcommand.Completions(s.a.subcommands())

	items, err := complete("mode def")
	if err != nil || len(items) != 1 || items[0].Value != "mode default" {
		t.Errorf("mode = %v, %v", items, err)
	}

	items, err = complete("stop ")
	if err != nil || len(items) != 0 {
		t.Errorf("no runs = %v, %v", items, err)
	}

	_, err = complete("clean ")
	if err == nil {
		t.Error("worktrees were listed outside a repository")
	}
}

func TestModeNames_JoinsTheNames(t *testing.T) {
	if s := serve(t); modeNames(s.a.catalogNow().Primaries()) == "" {
		t.Error("no primary modes")
	}
}
