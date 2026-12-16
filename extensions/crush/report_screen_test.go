package crush

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestReportScreenClosesOnEscapeEnterQAndLeftClick(t *testing.T) {
	for _, key := range []string{"q", "\x1b", "\r"} {
		screen := &reportScreen{title: "Tools"}

		res, err := screen.HandleInput(key)
		if err != nil || !res.Done {
			t.Errorf("%q: done %v, err %v; want it to close", key, res.Done, err)
		}
	}

	screen := &reportScreen{title: "Tools"}

	if res, _ := screen.HandleInput("\x1b[<0;5;5M"); res.Done {
		t.Error("a mouse report closed the screen")
	}

	res, err := screen.HandleMouse(sdk.MouseEvent{Type: sdk.MouseClick, Button: sdk.MouseButtonLeft})
	if err != nil || !res.Done {
		t.Errorf("left click: done %v, err %v; want it to close", res.Done, err)
	}

	res, err = screen.HandleMouse(sdk.MouseEvent{Type: sdk.MouseMove, Button: sdk.MouseButtonNone})
	if err != nil || res.Done {
		t.Errorf("move: done %v, err %v; want it to stay open", res.Done, err)
	}
}

func TestReportScreenMarksItsTitleAndClose(t *testing.T) {
	rows := (&reportScreen{title: "Tools"}).Render(68)
	if len(rows) != 3 || rows[0] != "Tools" || rows[1] != "" || rows[2] != "esc close" {
		t.Errorf("screen rows = %q", rows)
	}
}

// reportHost serves the extension in a session that has a prompt, tools, a priced model and one assistant message that
// used a million input and half a million output tokens.
func reportHost(t *testing.T, opts hosttest.Options) *hosttest.Host {
	t.Helper()

	h, _ := session(t, opts)
	h.Answers["getSystemPrompt"] = `{"result":{"prompt":"You are PiG.\nBe brief."}}`
	h.Answers["getContextUsage"] = `{"result":{"tokens":1200,"contextWindow":4000}}`
	h.Answers["getActiveTools"] = `{"result":{"tools":["read"]}}`
	h.Answers["getAllTools"] = `{"result":{"tools":[` +
		`{"name":"read","description":"Read files","parameters":{},"sourceInfo":{"source":"builtin"}},` +
		`{"name":"mcp__fs__ls","description":"List","parameters":{},"sourceInfo":{"source":"fs"}}]}}`
	h.Queued["watchSessionLog"] = []string{
		`{"result":{"entries":[{"id":"a","type":"message","message":{"role":"assistant",` +
			`"usage":{"input":1000000,"output":500000},"content":[{"type":"toolCall","name":"read"}]}}],` +
			`"entryCount":1,"hasMore":false,"leafId":"a"}}`,
		`{"result":{"entries":[],"entryCount":1,"hasMore":false,"leafId":"a"}}`,
	}

	return h
}

// noticeText is the text of the one notice the extension showed.
func noticeText(t *testing.T, h *hosttest.Host) string {
	t.Helper()

	notes := h.Called("ui.notify")
	if len(notes) != 1 {
		t.Fatalf("notify calls = %+v, want one", notes)
	}

	var note struct {
		Message string `json:"message"`
	}

	err := json.Unmarshal(notes[0].Args, &note)
	if err != nil {
		t.Fatal(err)
	}

	return note.Message
}

func TestReportCommandsPrintTheirScreenWithoutAUI(t *testing.T) {
	tests := []struct {
		command string
		want    []string
	}{
		{"context", []string{"Context\n", "1.2K of 4.0K (30%)", "Free space", "$10.50", "1 active"}},
		{"tools", []string{"Tools\n", "builtin", "● read", "1 calls", "fs ", "○ mcp__fs__ls"}},
		{"cost", []string{"Cost\n", "1.0M × $3.00/M = $3.00", "500.0K × $15.00/M = $7.50", "1 assistant messages"}},
		{"prompts", []string{"Prompts\nYou are PiG.\nBe brief."}},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			h := reportHost(t, hosttest.Options{NoUI: true})

			if res := h.Command(tt.command, ""); res.Error != nil {
				t.Fatalf("/%s failed: %s", tt.command, res.Error.Message)
			}

			text := noticeText(t, h)
			for _, want := range tt.want {
				if !strings.Contains(text, want) {
					t.Errorf("/%s printed %q, want it to contain %q", tt.command, text, want)
				}
			}

			if got := h.Called("ui.custom"); len(got) != 0 {
				t.Errorf("ui.custom calls = %+v, want no dialog without a UI", got)
			}
		})
	}
}

func TestReportCommandsOpenTheReportOverlayWithAUI(t *testing.T) {
	for _, command := range []string{"context", "tools", "cost", "prompts"} {
		t.Run(command, func(t *testing.T) {
			h := reportHost(t, hosttest.Options{})

			if res := h.Command(command, ""); res.Error != nil {
				t.Fatalf("/%s failed: %s", command, res.Error.Message)
			}

			custom := h.Called("ui.custom")
			if len(custom) != 1 || !strings.Contains(string(custom[0].Args), `"anchor":"center"`) ||
				!strings.Contains(string(custom[0].Args), `"width":68`) {
				t.Fatalf("ui.custom calls = %+v, want one centred dialog of %d cells", custom, screenWidth+borderCells)
			}

			if got := h.Called("ui.notify"); len(got) != 0 {
				t.Errorf("notify calls = %+v, want the dialog alone", got)
			}
		})
	}
}

func liveReportHost(t *testing.T) (*hosttest.Host, string) {
	t.Helper()

	h, path := session(t, hosttest.Options{})
	h.Answers["getSystemPrompt"] = `{"result":{"prompt":"You are PiG."}}`
	h.Answers["getActiveTools"] = `{"result":{"tools":["read"]}}`
	h.Answers["getAllTools"] = `{"result":{"tools":[` +
		`{"name":"read","description":"Read files","parameters":{},"sourceInfo":{"source":"builtin"}}]}}`
	h.Queued["watchSessionLog"] = []string{
		`{"result":{"entries":[{"id":"a","type":"message","message":{"role":"assistant",` +
			`"usage":{"input":1000000,"output":500000},"content":[{"type":"toolCall","name":"read"}]}}],` +
			`"entryCount":1,"hasMore":false,"leafId":"a"}}`,
		`{"result":{"entries":[],"entryCount":1,"hasMore":false,"leafId":"a"}}`,
	}

	return h, path
}

func TestReportCommandsPublishTheScreensToTheLiveFile(t *testing.T) {
	h, path := liveReportHost(t)

	for _, command := range []string{"tools", "cost", "prompts"} {
		if res := h.Command(command, ""); res.Error != nil {
			t.Fatalf("/%s failed: %s", command, res.Error.Message)
		}
	}

	checkLiveReports(t, readLive(t, path))
}

func checkLiveReports(t *testing.T, live liveFile) {
	t.Helper()

	if len(live.Tools) != 1 || live.Tools[0].Name != "read" || !live.Tools[0].Active || live.Tools[0].Calls != 1 {
		t.Errorf("live tools = %+v", live.Tools)
	}

	if live.Cost == nil || live.Cost.Input != 1000000 || live.Cost.Output != 500000 || live.Cost.Messages != 1 ||
		live.Cost.InputRate != 3 || live.Cost.OutputRate != 15 {
		t.Errorf("live cost = %+v", live.Cost)
	}

	if live.SystemPrompt != "You are PiG." {
		t.Errorf("live system prompt = %q", live.SystemPrompt)
	}
}

func TestReportCommandsReadEveryFigureFromPiG(t *testing.T) {
	h := reportHost(t, hosttest.Options{NoUI: true})

	h.Command("context", "")

	for _, method := range []string{
		"getSystemPrompt", "getSystemPromptOptions", "getActiveTools", "getAllTools", "getThinkingLevel",
		"getContextUsage",
	} {
		if len(h.Called(method)) == 0 {
			t.Errorf("the report did not ask PiG for %s", method)
		}
	}
}
