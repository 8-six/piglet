package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestEveryToolWithACardDrawsItsResult(t *testing.T) {
	names := []string{
		"bash", "read", "write", "edit", "grep", "find", "ls", "lsp_navigate",
		"lsp_outline", "lsp_symbols", "ast_grep", "lsp_read_symbol", "lsp_read_enclosing", "lsp_diagnostics",
	}

	if len(bodies) != len(names) {
		t.Errorf("%d tools have a body, want %d", len(bodies), len(names))
	}

	result := sdk.ToolRenderResult{Content: []map[string]any{{"type": "text", "text": "findings here"}}}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			renderers := cards.Renderer(bodies)(name, func() *sdk.ToolRenderers { return nil })
			if renderers == nil {
				t.Fatal("no card for the tool")
			}

			rows, err := renderers.Result(sdk.Context{}, result, sdk.ToolRenderResultOptions{},
				sdk.ToolRenderContext{Args: map[string]any{"content": "findings here"}}, 80)
			if err != nil || !strings.Contains(strings.Join(rows, "\n"), "findings here") {
				t.Errorf("rows = %q, %v, want the result drawn", rows, err)
			}

			rows, err = renderers.Result(sdk.Context{}, result, sdk.ToolRenderResultOptions{},
				sdk.ToolRenderContext{IsError: true}, 80)
			if err != nil || !strings.Contains(strings.Join(rows, "\n"), "findings here") {
				t.Errorf("error rows = %q, %v, want the error text", rows, err)
			}
		})
	}

	if cards.Renderer(bodies)("todo", func() *sdk.ToolRenderers { return nil }) != nil {
		t.Error("crush draws the todo card, which is crush-todo's")
	}
}

func TestResolveRendererTakesOnlyTheToolsWithABody(t *testing.T) {
	fallback := &sdk.ToolRenderers{}
	next := func() *sdk.ToolRenderers { return fallback }

	if got := cards.Renderer(bodies)("something_else", next); got != fallback {
		t.Error("a tool without a body must keep PiG's renderer")
	}

	got := cards.Renderer(bodies)("read", next)
	if got == fallback || got.Shell != sdk.ToolRenderShellSelf || got.Result == nil {
		t.Fatalf("renderers for read = %+v", got)
	}

	rows, err := got.Result(sdk.Context{}, sdk.ToolRenderResult{}, sdk.ToolRenderResultOptions{IsPartial: true},
		sdk.ToolRenderContext{}, 0)
	if rows != nil || err != nil {
		t.Errorf("a partial result drew %q, %v", rows, err)
	}
}
