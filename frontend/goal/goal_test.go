package goal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func fixture() Data {
	return Data{
		Text: "Ship the goal overlay with a readable objective and usage", Status: "active",
		Turns: 2, MaxTurns: 20, Tokens: 1500, MaxTokens: 200000, CreatedAt: 1000, UpdatedAt: 1010,
	}
}

func renderText(t *testing.T, v *View, width, height int) string {
	t.Helper()

	blk := v.Render(style.Palette{}, dialog.Area{X: 0, W: width, Rows: height})

	for _, line := range blk.Lines {
		if w := ansi.StringWidth(ansi.Strip(line)); w > width {
			t.Errorf("line wider than %d: %d %q", width, w, ansi.Strip(line))
		}
	}

	if len(blk.Lines) > height {
		t.Errorf("block taller than %d: %d", height, len(blk.Lines))
	}

	lines := make([]string, 0, len(blk.Lines))
	for _, line := range blk.Lines {
		lines = append(lines, ansi.Strip(line))
	}

	return strings.Join(lines, "\n")
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing\n%s", want, got)
		}
	}
}

func TestRenderAtBothSizesAndEmptyState(t *testing.T) {
	for _, size := range []struct{ w, h int }{{140, 40}, {119, 30}} {
		v := &View{Data: fixture()}
		v.Open()

		assertContains(t, renderText(t, v, size.w, size.h),
			"Goal", "active", "2/20", "1500/200000", "Ship the goal overlay", "p pause", "c clear", "e edit",
			"esc close")
	}

	empty := &View{}
	empty.Open()
	assertContains(t, renderText(t, empty, 119, 30), "Goal", "No goal set", "esc close")
}

//nolint:cyclop,gocognit // walks through every overlay key
func TestKeyDispatchAndStateTransitions(t *testing.T) {
	v := &View{Data: fixture()}
	v.Open()

	act, taken := v.Key("p")
	if act != Send || !taken || v.Command() != "/goal pause" {
		t.Fatalf("p active = %v taken=%v cmd=%q", act, taken, v.Command())
	}

	v.Data.Status = "paused"

	act, taken = v.Key("p")
	if act != Send || !taken || v.Command() != "/goal resume" {
		t.Fatalf("p paused = %v taken=%v cmd=%q", act, taken, v.Command())
	}

	act, taken = v.Key("c")
	if act != Send || !taken || v.Command() != "/goal clear" {
		t.Fatalf("c = %v taken=%v cmd=%q", act, taken, v.Command())
	}

	act, taken = v.Key("e")
	if act != None || !taken || !v.Editing() {
		t.Fatalf("e = %v taken=%v editing=%v", act, taken, v.Editing())
	}

	assertContains(t, renderText(t, v, 119, 30), "Edit goal", "Ship the goal overlay")
	assertContains(t, renderText(t, v, 119, 30), "enter save", "esc cancel")

	for _, ch := range " v2" {
		v.Key(string(ch))
	}

	act, taken = v.Key("\r")
	if act != Send || !taken || v.Command() != "/goal edit Ship the goal overlay with a readable objective and usage v2" {
		t.Fatalf("edit enter = %v taken=%v cmd=%q", act, taken, v.Command())
	}

	if v.Editing() {
		t.Fatal("edit input stayed open after enter")
	}

	v.Key("e")

	act, taken = v.Key("\x1b")
	if act != None || !taken || v.Editing() {
		t.Fatalf("esc edit = %v taken=%v editing=%v", act, taken, v.Editing())
	}

	act, taken = v.Key("\x1b")
	if act != Close || !taken {
		t.Fatalf("esc = %v taken=%v", act, taken)
	}

	v.Data.Status = "cleared"
	assertContains(t, renderText(t, v, 119, 30), "No goal set")
}

//nolint:cyclop // checks every field and the Shown cases
func TestReportSchemaMatchesExtension(t *testing.T) {
	raw := `{"text":"Ship it","status":"paused","turns":3,"maxTurns":20,"tokens":1234,"maxTokens":200000,` +
		`"createdAt":100,"updatedAt":200,"stopReason":"blocked","reason":"need credentials"}`

	var d Data

	err := json.Unmarshal([]byte(raw), &d)
	if err != nil {
		t.Fatal(err)
	}

	if !d.Shown() || d.Text != "Ship it" || d.Status != "paused" || d.Turns != 3 || d.MaxTurns != 20 ||
		d.Tokens != 1234 || d.MaxTokens != 200000 || d.CreatedAt != 100 || d.UpdatedAt != 200 ||
		d.StopReason != "blocked" || d.Reason != "need credentials" {
		t.Fatalf("decoded = %+v", d)
	}

	if (Data{Status: "cleared"}).Shown() || (Data{}).Shown() {
		t.Fatal("cleared or empty goal is shown")
	}
}
