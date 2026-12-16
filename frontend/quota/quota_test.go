package quota

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func sampleNow() time.Time { return time.Unix(1_000_000, 0) }

func sample() Data {
	limit, used := 100.0, 40.0

	return Data{
		Provider: "openai-codex", Plan: "Plus", UpdatedAt: sampleNow().Unix() - 300,
		Windows: []Window{
			{Label: "5h", Used: 23, ResetsAt: sampleNow().Unix() + 4*3600 + 17*60, Seconds: 18000},
			{Label: "Weekly", Used: 91, ResetsAt: sampleNow().Unix() + 3*86400},
		},
		Credits:   &Credits{Has: true, Balance: "12.5"},
		Spend:     &Spend{Used: &used, Limit: &limit, Currency: "USD", Period: "month"},
		Models:    []ModelLimit{{Model: "gpt-6-astra", Status: "available"}},
		History:   []Series{{Label: "tokens", Points: []Point{{Value: 1}, {Value: 4}, {Value: 9}}}},
		Cache:     &Cache{Read: 1500, Write: 300},
		Analytics: []Metric{{Label: "Messages", Value: "5 to 10"}},
	}
}

func viewOf(data Data) *View {
	v := &View{Data: data, Now: sampleNow()}
	v.Open()

	return v
}

func plain(b dialog.Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestQuotaWithoutDataSaysSo(t *testing.T) {
	text := plain(viewOf(Data{}).Render(style.Palette{}, area(50), -1))
	if !strings.Contains(text, "No quota data yet") {
		t.Error(text)
	}
}

func TestQuotaHeightFollowsContent(t *testing.T) {
	short := viewOf(Data{Provider: "p", Windows: []Window{{Label: "5h", Used: 1}}})

	if got := len(short.Render(style.Palette{}, area(50), -1).Lines); got >= 12 {
		t.Errorf("one window made a %d-line overlay", got)
	}

	tall := len(viewOf(sample()).Render(style.Palette{}, area(50), -1).Lines)
	capped := len(viewOf(sample()).Render(style.Palette{}, area(12), -1).Lines)

	if tall <= len(short.Render(style.Palette{}, area(50), -1).Lines) || capped > 12 {
		t.Errorf("tall = %d, capped = %d in 12 rows", tall, capped)
	}
}

// area is a test pane 120 cells wide and rows tall, set at the left edge.
func area(rows int) dialog.Area { return dialog.Area{W: 120, Rows: rows} }
