package cards

import (
	"slices"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestFlattenJoinsTextAndCountsImages(t *testing.T) {
	result := sdk.ToolRenderResult{
		Content: []map[string]any{
			{"type": "text", "text": "a"},
			{"type": "image"},
			{"type": "text", "text": "b"},
			{"type": "other"},
			{"type": "text", "text": 5},
		},
		Details: "d",
	}

	got := flatten(result, true)
	if got.Text != "a\nb" || got.Images != 1 || got.Details != "d" || !got.IsError {
		t.Errorf("flatten = %+v", got)
	}
}

func TestPainterWithoutAUIIsPlain(t *testing.T) {
	if p := Painter(sdk.Context{}); p != nil {
		t.Error("a context that is not running a session must paint plain")
	}
}

func TestOutput(t *testing.T) {
	tests := []struct {
		name string
		res  Result
		want []string
	}{
		{name: "empty", res: Result{}, want: []string{"No output"}},
		{name: "images only", res: Result{Images: 1}, want: nil},
		{name: "lines", res: Result{Text: "a\r\nb\n\n"}, want: []string{"a", "b"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Output(nil, nil, tt.res); !slices.Equal(got, tt.want) {
				t.Errorf("Output = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorRowsKeepEveryLine(t *testing.T) {
	if got := ErrorRows(nil, "boom\nagain\n"); !slices.Equal(got, []string{"boom", "again"}) {
		t.Errorf("ErrorRows = %q", got)
	}
}

func TestRendererDrawsItsToolsAndPassesTheRest(t *testing.T) {
	fallback := &sdk.ToolRenderers{}
	next := func() *sdk.ToolRenderers { return fallback }
	resolve := Renderer(map[string]Body{"mine": Output})

	if got := resolve("other", next); got != fallback {
		t.Error("another tool's renderer was replaced")
	}

	result := sdk.ToolRenderResult{Content: []map[string]any{{"type": "text", "text": "found"}}}
	r := resolve("mine", next)

	rows, err := r.Result(sdk.Context{}, result, sdk.ToolRenderResultOptions{}, sdk.ToolRenderContext{}, 80)
	if err != nil || strings.Join(rows, "\n") != "found" {
		t.Errorf("rows = %q, %v", rows, err)
	}

	rows, _ = r.Result(sdk.Context{}, result, sdk.ToolRenderResultOptions{IsPartial: true}, sdk.ToolRenderContext{}, 80)
	if rows != nil {
		t.Errorf("a partial result drew %q", rows)
	}
}
