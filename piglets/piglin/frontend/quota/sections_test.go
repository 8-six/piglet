package quota

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

const (
	testText   = "#404040"
	testMuted  = "#505050"
	testSubtle = "#606060"
)

func TestView_PlanUsageBarsUseThresholdTokens(t *testing.T) {
	palette := style.Palette{
		style.Accent: "#101010", style.Warning: "#202020", style.Danger: "#303030",
		style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
	}
	v := View{Data: Data{
		Provider: "openai-codex",
		Windows:  []Window{{Label: "5h", Used: 10}, {Label: "Weekly", Used: 85}},
	}}

	rows := v.windowRows(palette, v.Data.Windows, 60, 6, 0, true)
	for row, want := range []string{"16;16;16", "32;32;32"} {
		if !strings.Contains(rows[row].text, want) {
			t.Errorf("window %d lacks threshold colour %s: %q", row, want, rows[row].text)
		}
	}

	v.Data.Windows[1].Used = 96

	rows = v.windowRows(palette, v.Data.Windows, 60, 6, 0, true)
	if !strings.Contains(rows[1].text, "48;48;48") {
		t.Errorf("96%% window lacks error colour: %q", rows[1].text)
	}

	if !strings.Contains(rows[1].text, style.Cell) || !strings.Contains(rows[1].text, style.SectionSeparator) {
		t.Errorf("window lacks progress bar glyphs: %q", rows[1].text)
	}
}

func TestView_HistoryBarsUseSparklineAndMutedLabel(t *testing.T) {
	palette := style.Palette{
		style.Accent: "#101010", style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
	}
	v := View{Data: Data{History: []Series{{Label: "tokens", Points: []Point{{Value: 1}, {Value: 4}, {Value: 9}}}}}}

	rows := v.historyRows(palette, 60)
	if len(rows) != 1 || !strings.Contains(rows[0].text, "80;80;80") || !strings.Contains(rows[0].text, "16;16;16") {
		t.Fatalf("history row = %q", rows[0].text)
	}

	if !strings.Contains(ansi.Strip(rows[0].text), "▁▄█") {
		t.Fatalf("history row lacks sparkline bars: %q", ansi.Strip(rows[0].text))
	}
}

func TestCreditAndSpendText(t *testing.T) {
	for c, want := range map[Credits]string{
		{Unlimited: true}: "unlimited", {Has: true, Balance: "5"}: "5", {Balance: "0"}: "0 (none left)",
		{Has: true}: "available", {}: "none",
	} {
		if got := creditText(&c); got != want {
			t.Errorf("%+v = %q", c, got)
		}
	}

	used, limit := 1.5, 10.0
	for want, s := range map[string]Spend{
		"1.5 USD of 10 USD per month": {Used: &used, Limit: &limit, Currency: "USD", Period: "month"},
		"1.5":                         {Used: &used},
		"limit 10":                    {Limit: &limit},
		"no limit set":                {},
	} {
		if got := spendText(&s); got != want {
			t.Errorf("spend = %q, want %q", got, want)
		}
	}

	if formatValue(12000, "tok") != "12k tok" || formatValue(2, "") != "2" {
		t.Error("values are formatted wrong")
	}
}

func TestView_CursorKeepsTheColorOfTheLevel(t *testing.T) {
	palette := style.Resolve(style.Request{Background: "#17181a", Profile: colorprofile.TrueColor}).Raised
	v := &View{Data: Data{Provider: "openai", Windows: []Window{{Label: "5h", Used: 95}}}}
	v.Open()

	block := v.Render(palette, dialog.Area{W: 80, Rows: 20}, -1)
	color, _, _ := strings.Cut(palette.Fg(style.Danger, style.Cell), style.Cell)

	for _, line := range block.Lines {
		if strings.Contains(ansi.Strip(line), "95%") {
			if !strings.Contains(line, color+style.Cell) {
				t.Errorf("the bar under the cursor lost its colour: %q", line)
			}

			return
		}
	}

	t.Fatal("no row shows the window")
}
