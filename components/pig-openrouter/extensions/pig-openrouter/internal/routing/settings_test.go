package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
)

// written is a settings file with text.
func written(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestSaveRule_KeepsWhatItDoesNotChange(t *testing.T) {
	t.Parallel()

	path := written(t, `{"read":false,"later":1,"routing":{"ZDR":true,"new":2},"models":{"c/d":{"new":3}}}`)

	_, err := SaveRule(path, "a/b:floor", func(r *Rule) { r.Order = []string{"x"} })
	if err != nil {
		t.Fatal(err)
	}

	got, err := SaveRule(path, "", func(r *Rule) { r.Only = []string{"y"} })
	rule := got.For("a/b")

	if err != nil || got.Reads() || !got.Any() || rule.ZDR == nil || len(rule.Order) != 1 || len(rule.Only) != 1 {
		t.Fatalf("SaveRule() = %+v, %v", got, err)
	}

	data, _ := os.ReadFile(path) //nolint:gosec // the test's own file

	var doc any

	_ = json.Unmarshal(data, &doc)

	want := "map[later:1 models:map[a/b:map[order:[x]] c/d:map[new:3]] read:false routing:map[new:2 only:[y] zdr:true]]"
	if fmt.Sprint(doc) != want {
		t.Errorf("the file has %v, want %s", doc, want)
	}
}

func TestSaveRule_DropsAnEmptyRule(t *testing.T) {
	t.Parallel()

	path := written(t, `{"models":{"a/b":{"order":["x"]}}}`)

	_, err := SaveRule(path, "a/b", func(r *Rule) { *r = Rule{} })
	if got, _ := Load(path); err != nil || len(got.Models) != 0 {
		t.Errorf("an empty rule stays: %+v, %v", got, err)
	}
}

func TestSaveRule_MakesTheFolder(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new", "settings.json")

	_, err := SaveRule(path, "", func(r *Rule) { r.ZDR = new(true) })
	if got, _ := Load(path); err != nil || got.Routing.ZDR == nil {
		t.Errorf("Load() = %+v, %v", got, err)
	}
}

func TestSaveRule_LeavesABrokenFileAlone(t *testing.T) {
	t.Parallel()

	path := written(t, "{")
	_, err := SaveRule(path, "", func(*Rule) {})

	data, _ := os.ReadFile(path) //nolint:gosec // the test's own file
	if !errors.Is(err, atomicfile.ErrBroken) || string(data) != "{" {
		t.Errorf("err = %v, file = %q", err, data)
	}
}

func TestFor_AVariantGoesOverItsModel(t *testing.T) {
	t.Parallel()

	s := Settings{Models: map[string]Rule{"a/b": {ZDR: new(true)}, "a/b:nitro": {Only: []string{"x"}}}}
	variant, base := s.For("a/b:nitro"), s.For("a/b")

	if variant.ZDR == nil || len(variant.Only) != 1 || len(base.Only) != 0 {
		t.Errorf("For() = %+v and %+v", variant, base)
	}
}

func TestLoad_TakesPricesAsText(t *testing.T) {
	t.Parallel()

	got, err := Load(written(t, `{"routing":{"zdr":true,"max_price":{"prompt":"0.5","completion":2,"request":"1"}}}`))
	price := got.Routing.MaxPrice

	if err != nil || price == nil || *price.Prompt != 0.5 || *price.Completion != 2 || string(price.Request) != `"1"` {
		t.Errorf("Load() = %+v, %v", price, err)
	}
}

func TestLoad_AMissingFileIsTheDefaults(t *testing.T) {
	t.Parallel()

	got, err := Load(filepath.Join(t.TempDir(), "none"))
	if err != nil || got.Any() || !got.Reads() || !got.Warns() || got.Low() != DefaultLowBalance {
		t.Errorf("Load() = %+v, %v", got, err)
	}
}
