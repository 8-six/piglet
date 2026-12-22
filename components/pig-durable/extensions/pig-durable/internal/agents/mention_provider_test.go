package agents

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestMentionProvider_SuggestsAndApplies(t *testing.T) {
	s := serve(t)
	p := s.a.mentionProvider(&sdk.AutocompleteProvider{TriggerCharacters: []string{"/"}})

	if len(p.TriggerCharacters) != 2 {
		t.Errorf("triggers = %v", p.TriggerCharacters)
	}

	got, err := p.GetSuggestions(sdk.Context{}, []string{"@expl"}, 0, 5, false)
	if err != nil || got == nil || got.Prefix != "@expl" || got.Items[0].Value != "@explore" {
		t.Fatalf("suggestions = %+v, %v", got, err)
	}

	for _, line := range []string{"plain", "@zzz"} {
		got, err = p.GetSuggestions(sdk.Context{}, []string{line}, 0, len(line), false)
		if err != nil || got != nil {
			t.Errorf("%q = %+v, %v", line, got, err)
		}
	}
}

func TestMentionProvider_AppliesItsOwnItems(t *testing.T) {
	s := serve(t)
	p := s.a.mentionProvider(nil)
	item := sdk.AutocompleteItem{Value: "@explore"}

	done, err := p.ApplyCompletion(sdk.Context{}, []string{"@expl"}, 0, 5, item, "@expl")
	if err != nil || done.Lines[0] != "@explore " {
		t.Errorf("applied = %+v, %v", done, err)
	}

	ok, err := p.ShouldTriggerFileCompletion(sdk.Context{}, nil, 0, 0)
	if err != nil || !ok {
		t.Errorf("file completion = %v, %v", ok, err)
	}

	if !s.a.subagentNames()["explore"] {
		t.Error("explore is not a subagent name")
	}
}
