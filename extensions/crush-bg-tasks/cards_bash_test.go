package crushbash

import (
	"slices"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
)

func TestCardRowsKeepTheHeadAndTheTail(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"short text stays whole", "a\nb\nc", []string{"a", "b", "c"}},
		{"surrounding blank lines go", "\n a \n", []string{"a"}},
		{"long text keeps the first row and the last three", "id\na\nb\nc\nd\ntail", []string{"id", "…", "c", "d", "tail"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cardRows(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("cardRows = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCardTextJoinsTheTextBlocks(t *testing.T) {
	result := sdk.ToolRenderResult{Content: []map[string]any{
		{"type": "text", "text": "one"}, {"type": "image"}, {"type": "text", "text": 5}, {"type": "text", "text": "two"},
	}}

	if got := cardText(result); got != "one\ntwo" {
		t.Errorf("cardText = %q, want only the text blocks", got)
	}
}

func TestCardResolverDrawsBackgroundJobsAsCards(t *testing.T) {
	resolve := cardResolver(jobs.New(1))

	builtin := func() *sdk.ToolRenderers {
		return &sdk.ToolRenderers{Result: func(
			sdk.Context, sdk.ToolRenderResult, sdk.ToolRenderResultOptions, sdk.ToolRenderContext, int,
		) ([]string, error) {
			return []string{"built-in"}, nil
		}}
	}

	text := func(s string) sdk.ToolRenderResult {
		return sdk.ToolRenderResult{Content: []map[string]any{{"type": "text", "text": s}}}
	}

	render := func(name, output string, args map[string]any, next func() *sdk.ToolRenderers) []string {
		renderers := resolve(name, next)

		rows, err := renderers.Result(sdk.Context{}, text(output), sdk.ToolRenderResultOptions{},
			sdk.ToolRenderContext{Args: args}, 80)
		if err != nil {
			t.Fatal(err)
		}

		return rows
	}

	started := "Started background job x"
	if got := render("bash", started, nil, builtin); !slices.Equal(got, []string{started}) {
		t.Errorf("a started job drew %q, want its own card", got)
	}

	if got := render("bash", "out", map[string]any{"background": true}, builtin); !slices.Equal(got, []string{"out"}) {
		t.Errorf("a background call drew %q, want its own card", got)
	}

	if got := render("bash", "out", nil, builtin); !slices.Equal(got, []string{"built-in"}) {
		t.Errorf("a foreground call drew %q, want the built-in card", got)
	}

	bare := func() *sdk.ToolRenderers { return nil }
	if got := render("bash", "a\nb", nil, bare); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("without a built-in card drew %q, want the plain lines", got)
	}

	if got := resolve("read", func() *sdk.ToolRenderers { return nil }); got != nil {
		t.Errorf("another tool got %+v, want the next resolver's answer", got)
	}
}
