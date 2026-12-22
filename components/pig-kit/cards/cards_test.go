package cards

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestOutput_SaysWhenThereIsNone(t *testing.T) {
	t.Parallel()

	if got := Output(nil, nil, Result{}); !slices.Equal(got, []string{"No output"}) {
		t.Errorf("rows = %q", got)
	}

	if got := Output(nil, nil, Result{Images: 1}); got != nil {
		t.Errorf("rows = %q", got)
	}

	if got := SplitRows("a\r\nb\x1b[5;5H\n\n"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("rows = %q", got)
	}
}

func TestRenderer_LeavesOtherToolsToNext(t *testing.T) {
	t.Parallel()

	resolve := Renderer(map[string]Body{"x": Output})
	next := func() *sdk.ToolRenderers { return nil }

	if resolve("y", next) != nil || resolve("x", next) == nil {
		t.Error("wrong tools rendered")
	}
}

func TestFlatten_JoinsTextAndCountsImages(t *testing.T) {
	t.Parallel()

	got := flatten(sdk.ToolRenderResult{Content: []map[string]any{
		{"type": "text", "text": "a"}, {"type": "image"}, {"type": "text", "text": "\x1b[2Jb"},
	}}, true)

	if got.Text != "a\nb" || got.Images != 1 || !got.IsError || len(ErrorRows(nil, got.Text)) != 2 {
		t.Errorf("result = %+v", got)
	}
}
