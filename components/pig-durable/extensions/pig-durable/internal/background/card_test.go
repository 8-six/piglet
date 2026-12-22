package background

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestCardRows_KeepsTheHeadAndTail(t *testing.T) {
	got := cardRows("1\n2\n3\n4\n5\n6\n7\n")
	if strings.Join(got, "") != "1"+rowtext.GlyphEllipsis+"567" {
		t.Errorf("rows = %v", got)
	}
}

func TestCardResolver_LeavesOtherToolsAlone(t *testing.T) {
	other := &sdk.ToolRenderers{}
	resolve := cardResolver(nil)

	if resolve("read", func() *sdk.ToolRenderers { return other }) != other {
		t.Error("another tool was taken over")
	}

	bash := resolve(bashName, func() *sdk.ToolRenderers { return nil })
	text := sdk.ToolRenderResult{Content: []map[string]any{{"type": "text", "text": "a"}, {"type": "image"}}}

	rows, err := bash.Result(sdk.Context{}, text, sdk.ToolRenderResultOptions{}, sdk.ToolRenderContext{}, 80)
	if err != nil || len(rows) != 1 || rows[0] != "a" {
		t.Errorf("rows = %v, %v", rows, err)
	}
}
