package sidebar

import (
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestSkillAtFollowsScroll(t *testing.T) {
	var bar Sidebar

	skills := []Skill{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	in := Input{Now: time.Now(), Live: Live{Skills: skills}}

	lines := bar.Render(style.Palette{}, in, 32, 60)

	for row, line := range lines {
		if strings.HasSuffix(strings.TrimRight(ansi.Strip(line), " "), "▲ b") {
			if got, ok := bar.SkillAt(row); !ok || got.Name != "b" {
				t.Errorf("SkillAt(%d) = %v, %v, want b", row, got, ok)
			}

			if _, ok := bar.SkillAt(row - 2); ok {
				t.Error("SkillAt above the skills found one")
			}

			return
		}
	}

	t.Fatal("no row drawn for skill b")
}

func TestSectionAtFindsTheHeaderRow(t *testing.T) {
	var bar Sidebar

	lines := bar.Render(style.Palette{}, Input{Now: time.Now()}, 32, 60)

	for row, line := range plain(lines) {
		if strings.HasPrefix(line, "MCPs") {
			if got, ok := bar.SectionAt(row, 0); !ok || got != "MCPs" {
				t.Errorf("SectionAt(%d) = %q, %v, want MCPs", row, got, ok)
			}

			if _, ok := bar.SectionAt(row+1, 0); ok {
				t.Error("the row under a header is not a header")
			}

			return
		}
	}

	t.Fatal("no MCPs header drawn")
}

func hitsByName(t *testing.T, bar *Sidebar, rows int) map[string][]Hit {
	t.Helper()

	got := map[string][]Hit{}

	for _, h := range bar.Hits() {
		got[h.Section+h.Skill] = append(got[h.Section+h.Skill], h)

		if h.To > 40 || h.From >= h.To || h.Row < 0 || h.Row >= rows {
			t.Errorf("hit %+v lies outside the pane", h)
		}
	}

	return got
}

func TestHitsListSkillRowsAndHeadersOnTheirRows(t *testing.T) {
	var bar Sidebar

	live := Live{
		Skills: []Skill{{Name: "a"}, {Name: "b"}}, MCPs: []MCP{{Name: "fs", Tools: 2}},
		Stats: &Stats{Speeds: []float64{5}, Avg: 4, CacheRead: 9, NewInput: 1},
	}
	lines := plain(bar.Render(palette(), Input{Now: time.Now(), Live: live}, 40, 60))
	got := hitsByName(t, &bar, len(lines))

	for _, name := range []string{"a", "b"} {
		hit := got[name]
		if len(hit) != 1 || !strings.Contains(lines[hit[0].Row], "▲ "+name) {
			t.Errorf("skill %s hit = %+v", name, hit)
		}
	}

	speed, cache := got["SPEED"], got["CACHE"]
	if len(speed) != 1 || len(cache) != 1 || speed[0].Row != cache[0].Row || speed[0].To > cache[0].From {
		t.Errorf("SPEED %+v and CACHE %+v should share a row side by side", speed, cache)
	}

	context := got[TitleContext]
	if !headerAndBar(lines, context) {
		t.Errorf("CONTEXT hit = %+v", context)
	}

	if len(got["MCPs"]) != 1 || !strings.HasPrefix(lines[got["MCPs"][0].Row], "MCPs") {
		t.Errorf("MCPs hit = %+v", got["MCPs"])
	}
}

func TestHitsStayInTheScrollingArea(t *testing.T) {
	var bar Sidebar

	live := Live{Skills: []Skill{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}}
	in := Input{Now: time.Now(), Live: live}

	bar.Render(palette(), in, 40, 60)
	bar.Scroll(1000, time.Now())
	bar.Render(palette(), in, 40, 12)

	for _, h := range bar.Hits() {
		if h.Row < bar.head || h.Row >= bar.head+bar.view {
			t.Errorf("scrolled hit %+v is outside the scrolling area", h)
		}
	}
}

// headerAndBar reports whether hits are the CONTEXT header and the bar under it.
func headerAndBar(lines []string, hits []Hit) bool {
	return len(hits) == 2 && strings.HasPrefix(lines[hits[0].Row], "CONTEXT") && hits[1].Row == hits[0].Row+1
}

func TestPlanUsageRowsAreClickableHits(t *testing.T) {
	in := Input{
		Footer: fe.Footer{Cwd: "~/work"},
		Live: Live{Quota: &quota.Data{Provider: "p", Windows: []quota.Window{
			{Label: "5h", Used: 3}, {Label: "Weekly", Used: 40},
		}}},
	}

	var bar Sidebar

	bar.Render(palette(), in, 31, 60)

	count := 0

	for _, hit := range bar.Hits() {
		if hit.Quota {
			count++
		}
	}

	if count != 0 {
		t.Errorf("%d plan usage hits, want none", count)
	}

	bar.Toggle(titlePlan)
	bar.Render(palette(), in, 31, 60)

	for _, hit := range bar.Hits() {
		if hit.Quota {
			t.Error("a folded block still has plan usage hits")
		}
	}
}
