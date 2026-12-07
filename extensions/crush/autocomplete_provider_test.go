package crush

import (
	"slices"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestWrapProviderAddsTheAtTriggerOnce(t *testing.T) {
	base := &sdk.AutocompleteProvider{TriggerCharacters: []string{"/"}}

	wrapped, err := wrapProvider(sdk.Context{}, base)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"/", "@"}; !slices.Equal(wrapped.TriggerCharacters, want) {
		t.Errorf("triggers = %q, want %q", wrapped.TriggerCharacters, want)
	}

	if !slices.Equal(base.TriggerCharacters, []string{"/"}) {
		t.Error("the wrapped provider changed the original's triggers")
	}

	again, _ := wrapProvider(sdk.Context{}, wrapped)
	if !slices.Equal(again.TriggerCharacters, []string{"/", "@"}) {
		t.Errorf("wrapping twice gave %q", again.TriggerCharacters)
	}
}

func TestApplyWithSkillsRoutesSkillsAndFiles(t *testing.T) {
	fromBase := false
	base := func(
		_ sdk.Context, lines []string, _, _ int, _ sdk.AutocompleteItem, _ string,
	) (sdk.AutocompleteCompletion, error) {
		fromBase = true

		return sdk.AutocompleteCompletion{Lines: lines}, nil
	}

	apply := applyWithSkills(base)

	skill := sdk.AutocompleteItem{Value: "@commit", Label: "@commit"}

	got, err := apply(sdk.Context{}, []string{"@com"}, 0, 4, skill, "@com")
	if err != nil || fromBase || got.Lines[0] != "/skill:commit " {
		t.Errorf("skill item: %q, base used %v, err %v", got.Lines, fromBase, err)
	}

	_, err = apply(sdk.Context{}, []string{"@s"}, 0, 2, sdk.AutocompleteItem{Value: "@src/a.go", Label: "a.go"}, "@s")
	if err != nil || !fromBase {
		t.Errorf("a file item must go to PiG's own completion (base used %v, err %v)", fromBase, err)
	}
}

func TestSuggestWithSkillsPassesFilesThroughWhenThereIsNoToken(t *testing.T) {
	files := &sdk.AutocompleteSuggestions{Prefix: "x", Items: []sdk.AutocompleteItem{{Value: "x"}}}
	base := func(sdk.Context, []string, int, int, bool) (*sdk.AutocompleteSuggestions, error) { return files, nil }

	got, err := suggestWithSkills(base)(sdk.Context{}, []string{"plain text"}, 0, 5, false)
	if err != nil || got != files {
		t.Errorf("suggestions = %+v, %v; want PiG's own", got, err)
	}

	got, err = suggestWithSkills(base)(sdk.Context{}, []string{"a"}, 3, 0, false)
	if err != nil || got != files {
		t.Errorf("an out of range line changed the suggestions: %+v, %v", got, err)
	}
}
