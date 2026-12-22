package quota

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

func TestView_RenderKeepsTheTextForTheClipboard(t *testing.T) {
	v := &View{Data: Data{Provider: "openai", Windows: []Window{{Label: "5h", Used: 10}}}}
	v.Open()

	block := v.Render(style.Palette{}, dialog.Area{W: 80, Rows: 20}, -1)
	if len(block.Lines) == 0 || !strings.Contains(v.Text(), "Plan usage") {
		t.Fatalf("text = %q", v.Text())
	}

	v.Click(0)

	if !v.Detailed() {
		t.Error("a click did not open the detail")
	}

	if _, taken := v.Key("\x1b"); !taken || v.Detailed() {
		t.Error("esc did not go back")
	}

	if act, taken := v.Key("\x1b"); act != Close || !taken {
		t.Errorf("esc = %v", act)
	}
}

func TestView_RenderWithoutDataSaysSo(t *testing.T) {
	v := &View{}
	v.Open()
	v.Render(style.Palette{}, dialog.Area{W: 80, Rows: 20}, -1)

	if !strings.Contains(v.Text(), "No quota data yet") {
		t.Errorf("text = %q", v.Text())
	}
}
