package pigopenrouter

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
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

func TestLoad_ConcurrentLoadsHookOnce(t *testing.T) {
	ext := sdk.New("test")
	a := newApp(ext)
	a.path = filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(a.path, []byte(`{"routing":{"zdr":true}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var loads sync.WaitGroup

	for range 50 {
		loads.Go(func() { a.reload() })
	}

	loads.Wait()

	// The SDK does not say which handlers there are.
	if n := reflect.ValueOf(ext).Elem().FieldByName("handlers").Len(); n != 1 {
		t.Errorf("a request is changed by %d handlers", n)
	}
}

func TestLoad_ABrokenFileBlocksUntilItIsFixed(t *testing.T) {
	a := newApp(sdk.New("test"))
	a.path = filepath.Join(t.TempDir(), "settings.json")

	for _, step := range []struct {
		file          string
		blocks, hooks bool
	}{
		{`{"routing":`, true, true},
		{`{}`, false, false},
		{`{"routing":`, true, true}, // the rule being written is not known
		{`{"routing":{"zdr":true}}`, false, true},
		{`{"routing":`, false, true}, // the last rules stay
	} {
		err := os.WriteFile(a.path, []byte(step.file), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		a.reload()

		if blocks := a.blocked() != nil; blocks != step.blocks || (a.unhook != nil) != step.hooks {
			t.Errorf("after %s: blocks = %v, hooked = %v", step.file, blocks, a.unhook != nil)
		}
	}

	if cfg := a.config(); !cfg.Any() {
		t.Error("the last rules are gone")
	}
}

func TestLoad_AFileThatCannotBeOpenedBlocks(t *testing.T) {
	a := newApp(sdk.New("test"))
	a.path = t.TempDir() // a directory fails for root too, unlike a file without permission

	a.reload()

	if a.blocked() == nil || a.unhook == nil {
		t.Error("requests go without the rules")
	}
}

func TestSave_PutsTheRuleInForce(t *testing.T) {
	a := newApp(sdk.New("test"))
	a.path = filepath.Join(t.TempDir(), "settings.json")

	got, err := a.save("a/b", func(r *routing.Rule) { r.Ignore = []string{"x"} })
	if err != nil || len(got.Models) != 1 || a.unhook == nil {
		t.Errorf("save() = %+v, %v", got, err)
	}
}
