package crushproviderclaude

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/promptcapture"
)

func TestBeforeAgentStartInputReadsPromptAndOrderedSections(t *testing.T) {
	sections := &sdk.SystemPromptSections{}
	sections.Set("zeta", "z")
	sections.Set("alpha", "a")

	data := map[string]any{
		"systemPrompt":        "base prompt",
		"systemPromptOptions": map[string]any{"cwd": "/p", "sections": sections},
	}

	prompt, options := beforeAgentStartInput(data)
	if prompt != "base prompt" {
		t.Errorf("prompt = %q", prompt)
	}

	want := []promptcapture.Section{{Name: "zeta", Text: "z"}, {Name: "alpha", Text: "a"}}
	if !reflect.DeepEqual(options["sections"], want) {
		t.Errorf("sections = %v, want %v", options["sections"], want)
	}

	if options["cwd"] != "/p" {
		t.Errorf("cwd = %v", options["cwd"])
	}
}

func TestPromptOptionsKeepsTheCallersMapAndTakesSectionsByValue(t *testing.T) {
	if promptOptions(nil) != nil || promptOptions("not a map") != nil {
		t.Error("a missing or mistyped options value must give nil")
	}

	byValue := sdk.SystemPromptSections{{Name: "a", Value: "1"}}
	src := map[string]any{"sections": byValue, "x": 1}

	out := promptOptions(src)
	if want := []promptcapture.Section{{Name: "a", Text: "1"}}; !reflect.DeepEqual(out["sections"], want) {
		t.Errorf("sections = %v, want %v", out["sections"], want)
	}

	if !reflect.DeepEqual(src["sections"], byValue) || out["x"] != 1 {
		t.Errorf("the source was changed or a key lost: %v, %v", src, out)
	}
}

// A usable *sdk.SystemPrompt cannot be built outside the SDK, so a nil one only proves the typed case is taken without
// a panic and yields no text.
func TestBeforeAgentStartInputAcceptsTypedSystemPrompt(t *testing.T) {
	prompt, _ := beforeAgentStartInput(map[string]any{"systemPrompt": (*sdk.SystemPrompt)(nil)})
	if prompt != "" {
		t.Errorf("prompt = %q", prompt)
	}
}

type fakePrompt struct {
	text string
	err  error
}

func (p fakePrompt) Get() (string, error) { return p.text, p.err }

// The typed prompt's Get path, through a stand-in: the SDK offers no constructor.
func TestBeforeAgentStartInputRendersAPromptGetter(t *testing.T) {
	prompt, _ := beforeAgentStartInput(map[string]any{"systemPrompt": fakePrompt{text: "rendered"}})
	if prompt != "rendered" {
		t.Errorf("prompt = %q", prompt)
	}

	//nolint:err113 // test double; the text is the point
	partial := fakePrompt{text: "partial", err: errors.New("bad section")}

	prompt, _ = beforeAgentStartInput(map[string]any{"systemPrompt": partial})
	if prompt != "partial" {
		t.Errorf("prompt = %q", prompt)
	}
}

func TestCompactTagRendersMissingValuesAsTheTypeScriptDoes(t *testing.T) {
	tests := []struct {
		name string
		data map[string]any
		want string
	}{
		{"both given", map[string]any{
			"reason": "threshold", "willRetry": false,
		}, "session_compact:threshold:willRetry=false"},
		{"absent", map[string]any{}, "session_compact:undefined:willRetry=undefined"},
		{"null", map[string]any{"reason": nil, "willRetry": true}, "session_compact:null:willRetry=true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compactTag(tt.data); got != tt.want {
				t.Errorf("compactTag(%v) = %q, want %q", tt.data, got, tt.want)
			}
		})
	}
}
