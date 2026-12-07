package crushagents

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestMentionProviderPreservesExistingTriggers(t *testing.T) {
	a := newAgents()
	p := a.mentionProvider(&sdk.AutocompleteProvider{TriggerCharacters: []string{"/"}})

	if len(p.TriggerCharacters) != 2 || p.TriggerCharacters[0] != "@" || p.TriggerCharacters[1] != "/" {
		t.Fatalf("triggers = %v", p.TriggerCharacters)
	}

	ok, err := p.ShouldTriggerFileCompletion(sdk.Context{}, nil, 0, 0)

	if err != nil || !ok {
		t.Fatalf("file completion = %v, %v", ok, err)
	}
}
