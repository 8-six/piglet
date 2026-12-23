package pigopenrouter

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

func TestUse_ChangesRequestsOnlyWhileThereAreRules(t *testing.T) {
	a := newApp(sdk.New("test"))

	a.use(routing.Settings{})

	if a.unhook != nil {
		t.Error("requests are changed without a rule")
	}

	a.use(routing.Settings{Routing: routing.Rule{Only: []string{"a"}}})

	if a.unhook == nil {
		t.Error("a rule does not change requests")
	}

	a.use(routing.Settings{})

	if a.unhook != nil {
		t.Error("requests are changed after the last rule")
	}
}

func TestSave_PutsTheRuleInForce(t *testing.T) {
	a := newApp(sdk.New("test"))
	a.path = filepath.Join(t.TempDir(), "settings.json")

	got, err := a.save("a/b", routing.Rule{Ignore: []string{"x"}})
	if err != nil || len(got.Models) != 1 || a.unhook == nil {
		t.Errorf("save() = %+v, %v", got, err)
	}
}
