package crush

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

func numberedRows(n int) func(int) []string {
	return func(int) []string {
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf("row%d", i)
		}

		return rows
	}
}

func TestPagerShowsOnlyTheRowsThatFit(t *testing.T) {
	g := &pager{title: "T", height: 3, body: numberedRows(10)}

	got := strings.Join(g.Render(40), "|")
	if want := "T||row0|row1|row2||↑↓ scroll • pgup/pgdn page • esc close"; got != want {
		t.Errorf("render = %q, want %q", got, want)
	}

	short := &pager{title: "T", height: 20, body: numberedRows(2)}
	if got := strings.Join(short.Render(40), "|"); got != "T||row0|row1||esc close" {
		t.Errorf("short render = %q", got)
	}
}

func TestPagerScrollsAndClamps(t *testing.T) {
	g := &pager{title: "T", height: 3, body: numberedRows(10)}

	keys := []struct {
		key  string
		want string
	}{
		{"j", "row1"},
		{"j", "row2"},
		{"k", "row1"},
		{"k", "row0"},
		{"k", "row0"},
		{" ", "row3"},
		{"G", "row7"},
		{"j", "row7"},
		{"g", "row0"},
	}

	for _, k := range keys {
		res, err := g.HandleInput(k.key)
		if err != nil || res.Done {
			t.Fatalf("%q: %v, done %v", k.key, err, res.Done)
		}

		if rows := g.Render(40); rows[2] != k.want {
			t.Errorf("after %q the first row is %q, want %q", k.key, rows[2], k.want)
		}
	}
}

func TestPagerClosesOnEscapeEnterAndQ(t *testing.T) {
	for _, key := range []string{"q", "\x1b", "\r"} {
		g := &pager{height: 3, body: numberedRows(1)}

		res, err := g.HandleInput(key)
		if err != nil || !res.Done {
			t.Errorf("%q: done %v, err %v; want it to close", key, res.Done, err)
		}
	}

	g := &pager{height: 3, body: numberedRows(1)}

	if res, _ := g.HandleInput("\x1b[<0;5;5M"); res.Done {
		t.Error("a mouse report closed the screen")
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

// notice is the text of the one notice the extension showed.
func notice(t *testing.T, h *hosttest.Host) string {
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

			text := notice(t, h)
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

func TestReportCommandsOpenADialogWithAUI(t *testing.T) {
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
