package mcp

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	testDocs     = "docs"
	testRemote   = "remote"
	testDisabled = "disabled"
)

func fixture() Data {
	return Data{
		UserFile: "/agent/mcp.json", ProjectFile: "/work/.pig/mcp.json", ProjectTrusted: true,
		Servers: []Server{
			{
				Name: testDocs, Scope: "user", Source: "/agent/mcp.json", Enabled: true, Exposure: "codemode",
				Tools: 2, ToolNames: []string{"search", "fetch"}, State: "connected", Description: "Docs search",
				Command: "npx", Args: []string{"-y", "docs-mcp"},
			},
			{
				Name: testRemote, Scope: "project", Source: "/work/.pig/mcp.json", Enabled: false, Exposure: "hidden",
				State: testDisabled, Override: true, Command: "old-cmd",
			},
		},
		LSPs:    []LSP{{Name: "gopls", State: "ready", Errors: 2, Warnings: 1}},
		LSPNote: "PiG 0.9.5 has no LSP configuration API; LSP status comes from pig-lsp:status.",
	}
}

func renderText(v *View, width, height int) string {
	blk := v.Render(style.Palette{}, dialog.Area{X: 0, W: width, Rows: height}, -1)

	for _, line := range blk.Lines {
		if w := ansi.StringWidth(ansi.Strip(line)); w > width {
			panic("line wider than the area")
		}
	}

	if len(blk.Lines) > height {
		panic("block taller than the area")
	}

	lines := make([]string, 0, len(blk.Lines))

	for _, line := range blk.Lines {
		lines = append(lines, ansi.Strip(line))
	}

	return strings.Join(lines, "\n")
}

func press(t *testing.T, v *View, inputs ...string) Action {
	t.Helper()

	act := None

	for _, input := range inputs {
		act, _ = v.Key(input)
		if act == Send {
			return act
		}
	}

	return act
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing\n%s", want, got)
		}
	}
}

func TestRenderListAndDetailAtBothSizes(t *testing.T) {
	for _, size := range []struct{ w, h int }{{140, 40}, {119, 30}} {
		v := &View{Data: fixture()}
		v.Open()

		got := renderText(v, size.w, size.h)
		assertContains(t, got, "MCP & LSP", "2 servers", "1 connected", "MCP servers", testDocs, "2 tools",
			testRemote, testDisabled, "project override", "LSPs", "gopls", "ready", "× 2", "⚠ 1",
			"no LSP configuration API")

		// Open the detail page and check every field the overlay names.
		press(t, v, "\x1b[B", "\r")

		if !v.Detailed() {
			t.Fatal("enter did not open the detail page")
		}

		got = renderText(v, size.w, size.h)
		assertContains(t, got, testRemote, "Scope", "project", "State", testDisabled, "Enabled", "off",
			"Exposure", "hidden", "Tools", "Transport", "old-cmd", "Override", "Auth", "pig mcp login")
	}
}

func TestRenderEmptyAndErrorStates(t *testing.T) {
	v := &View{Data: Data{LSPNote: "note"}}
	v.Open()

	assertContains(t, renderText(v, 119, 30), "No MCP servers configured", "None", "note")

	v = &View{Data: Data{Error: "mcp.json: bad JSON"}}
	v.Open()

	assertContains(t, renderText(v, 140, 40), "Report: mcp.json: bad JSON")
}

//nolint:cyclop // table of actions on detail page and confirmation
func TestListNavigationClickAndDetailActions(t *testing.T) {
	v := &View{Data: fixture()}
	v.Open()

	if act := press(t, v, "\x1b[B"); act != None || v.Cursor != 1 {
		t.Fatalf("down: act=%v cursor=%d", act, v.Cursor)
	}

	v.Click(0)

	if !v.Detailed() {
		t.Fatal("Click(0) did not open docs")
	}

	assertContains(t, renderText(v, 140, 40), "npx -y docs-mcp", "Description")

	press(t, v, "\x1b") // back to the list

	if v.Detailed() {
		t.Fatal("escape did not return to the list")
	}

	press(t, v, "\x1b[B", "\r") // remote detail

	act := press(t, v, "e")
	if act != Send || v.Command() != "/mcp-lsp enable -l remote" {
		t.Fatalf("enable command = %q, act=%v", v.Command(), act)
	}

	act = press(t, v, "x")
	if act != Send || v.Command() != "/mcp-lsp exposure -l remote codemode" {
		t.Fatalf("exposure command = %q, act=%v", v.Command(), act)
	}

	if act = press(t, v, "d"); act != None || v.confirm != testRemote {
		t.Fatalf("d = %v, confirm=%q", act, v.confirm)
	}

	got := renderText(v, 119, 30)
	assertContains(t, got, "Remove remote", "cannot be undone")

	if act = press(t, v, "n"); act != None || v.confirm != "" {
		t.Fatalf("n = %v, confirm=%q", act, v.confirm)
	}

	press(t, v, "d")

	act = press(t, v, "y")
	if act != Send || v.Command() != "/mcp-lsp remove -l remote" {
		t.Fatalf("remove command = %q, act=%v", v.Command(), act)
	}

	press(t, v, "\x1b") // detail back to the list

	if act = press(t, v, "\x1b"); act != Close {
		t.Fatalf("escape on list = %v; want Close", act)
	}
}

func TestFilterAndAdd(t *testing.T) {
	v := &View{Data: fixture()}
	v.Open()

	// Filter narrows the list and keeps the matching server.
	press(t, v, "/", "d", "o", "c")

	if len(v.visible()) != 1 || v.visible()[0].server.Name != testDocs {
		t.Fatalf("visible = %+v", v.visible())
	}

	if got := renderText(v, 140, 40); strings.Contains(got, testRemote) {
		t.Fatalf("filtered list shows remote\n%s", got)
	}

	press(t, v, "\r") // apply filter, back to normal keys

	if v.filterOn {
		t.Fatal("enter did not leave the filter row")
	}

	// Add to the user file.
	press(t, v, "a")

	for _, r := range "extra npx -y extra-mcp" {
		press(t, v, string(r))
	}

	act := press(t, v, "\r")
	if act != Send || v.Command() != "/mcp-lsp add extra npx -y extra-mcp" {
		t.Fatalf("add command = %q act=%v", v.Command(), act)
	}

	// Add to the trusted project file.
	press(t, v, "/", "\x1b") // clear the filter
	press(t, v, "s", "a", "z", " ", "c", "m", "d")

	act = press(t, v, "\r")
	if act != Send || v.Command() != "/mcp-lsp add -l z cmd" {
		t.Fatalf("project add command = %q act=%v", v.Command(), act)
	}
}

func TestEditAndUntrustedScope(t *testing.T) {
	// Edit prefills the focused server's transport; the project server keeps its -l flag.
	v := &View{Data: fixture()}
	v.Open()
	press(t, v, "\x1b[B", "\r", "i")
	press(t, v, " ", "e", "x", "t", "r", "a")

	act := press(t, v, "\r")
	if act != Send || v.Command() != "/mcp-lsp add -l remote old-cmd extra" {
		t.Fatalf("edit command = %q act=%v", v.Command(), act)
	}

	// An untrusted workspace cannot pick the project scope.
	data := fixture()
	data.ProjectTrusted = false
	v = &View{Data: data}
	v.Open()
	press(t, v, "s", "a", "x", " ", "c", "m", "d")

	if act = press(t, v, "\r"); act != Send || v.Command() != "/mcp-lsp add x cmd" {
		t.Fatalf("untrusted add command = %q act=%v", v.Command(), act)
	}
}
