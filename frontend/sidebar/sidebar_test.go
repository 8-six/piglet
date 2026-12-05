package sidebar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func palette() style.Palette {
	return style.Palette{style.Primary: "#ff0000", style.Secondary: "#0000ff", style.FgBase: "#ffffff"}
}

func plain(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = ansi.Strip(line)
	}

	return out
}

func TestLogoByHeight(t *testing.T) {
	tests := []struct {
		name     string
		height   int
		wantRows int
	}{
		{name: "short sidebar gets the one-line form", height: 29, wantRows: 2},
		{name: "tall sidebar gets the stacked form", height: 30, wantRows: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := plain(logoLines(palette(), 29, tt.height, "0.9.5"))
			if len(lines) != tt.wantRows {
				t.Fatalf("got %d rows, want %d:\n%s", len(lines), tt.wantRows, strings.Join(lines, "\n"))
			}

			for _, line := range lines {
				if ansi.StringWidth(line) > 29 {
					t.Errorf("row %q is wider than 29", line)
				}
			}
		})
	}
}

func TestLogoHasNoCrushOrTag(t *testing.T) {
	for _, height := range []int{20, 40} {
		text := strings.Join(plain(logoLines(palette(), 29, height, "0.9.5")), "\n")

		for _, banned := range []string{"Charm", "CRUSH", "Crush", "PiG"} {
			if strings.Contains(text, banned) {
				t.Errorf("height %d: logo contains %q", height, banned)
			}
		}
	}
}

func TestBigLogoSpellsPIG(t *testing.T) {
	lines := plain(logoLines(palette(), 29, 40, "0.9.5"))
	if got, want := lines[1], "█▀▀▀▄ ▀█▀ ▄▀▀▀▀"; got != want {
		t.Errorf("first letter row = %q, want %q", got, want)
	}

	if !strings.HasSuffix(lines[0], "0.9.5") {
		t.Errorf("meta row %q lacks the version", lines[0])
	}
}

func TestLogoHasNoDiagonalFields(t *testing.T) {
	for _, height := range []int{20, 40} {
		if text := strings.Join(plain(logoLines(palette(), 29, height, "0.9.5")), "\n"); strings.Contains(text, "╱") {
			t.Errorf("height %d: logo has diagonal fields:\n%s", height, text)
		}
	}
}

func TestContentSections(t *testing.T) {
	in := Input{
		Footer: fe.Footer{
			SessionName: "Fix bug", Cwd: "~/work", GitBranch: "main", Model: "faux-1", ThinkingLevel: "xhigh",
		},
		Live: Live{
			Usage:  &Usage{Limits: []Limit{{Label: "5h", Utilization: 3}}},
			LSPs:   []LSP{{Name: "gopls", State: "ready", Errors: 2}},
			MCPs:   []MCP{{Name: "fs", Tools: 4}},
			Skills: []Skill{{Name: "commit"}},
			Stats:  &Stats{Speeds: []float64{19.7}, Avg: 56.2, CacheRead: 100, NewInput: 2},
			Tasks: []Task{
				{Content: "Plan", Status: "completed"},
				{Content: "Write tests", Status: "in_progress", ActiveForm: "Writing tests"},
				{Content: "Ship", Status: "pending"},
			},
		},
	}

	text := strings.Join(plain(content(palette(), in, 29)), "\n")

	order := []string{
		"main", "~/work", "CONTEXT", "SPEED", "CACHE", "$0.00",
		"LSPs ─", "gopls", "E2", "MCPs ─", "4 tools", "Skills ─", "▲ commit",
		"Plan usage ─", "5h", "To-do ─", "✓ Plan", "→ Writing tests", "• Ship",
	}
	last := -1

	for _, want := range order {
		at := strings.Index(text, want)
		if at <= last {
			t.Fatalf("%q missing or out of order in:\n%s", want, text)
		}

		last = at
	}

	if strings.Contains(text, "Usage ─") && !strings.Contains(text, "Plan usage ─") {
		t.Error("the usage block has a group header")
	}

	if strings.Contains(text, "Fix bug") {
		t.Error("the sidebar shows the session name")
	}

	if strings.Contains(text, "Modified Files") {
		t.Error("the sidebar lists modified files")
	}
}

func TestContentEmptySections(t *testing.T) {
	lines := plain(content(palette(), Input{}, 29))
	text := strings.Join(lines, "\n")

	if strings.Contains(text, "Plan usage") || strings.Contains(text, "To-do") {
		t.Error("plan usage or the to-do list shows without data")
	}

	if got := strings.Count(text, none); got != 3 {
		t.Errorf("None shown %d times, want 3 (LSPs, MCPs, Skills):\n%s", got, text)
	}
}

func TestShortenPath(t *testing.T) {
	const home = "/home/me"

	tests := []struct {
		name, path string
		width      int
		want       string
	}{
		{name: "fits", path: home + "/Projects/pig", width: 30, want: "~/Projects/pig"},
		{name: "outside home fits", path: "/srv/www/site", width: 30, want: "/srv/www/site"},
		{name: "home itself", path: home, width: 5, want: "~"},
		{name: "a sibling of home is not home", path: "/home/meow/x/y", width: 30, want: "/home/meow/x/y"},
		{name: "left first", path: home + "/Projects/github/8-six/pig-crush", width: 29, want: "~/P/github/8-six/pig-crush"},
		{name: "two shortened", path: home + "/Projects/github/8-six/pig-crush", width: 24, want: "~/P/g/8-six/pig-crush"},
		{name: "all shortened", path: home + "/Projects/github/8-six/pig-crush", width: 17, want: "~/P/g/8/pig-crush"},
		{name: "hidden keeps its dot", path: home + "/.config/nvim/lua/plugins", width: 18, want: "~/.c/n/lua/plugins"},
		{name: "absolute", path: "/usr/local/share/applications", width: 22, want: "/u/l/s/applications"},
		{name: "ellipsis last", path: home + "/Projects/github/8-six/pig-crush", width: 10, want: "…pig-crush"},
		{name: "no room", path: home + "/x", width: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShortenPath(tt.path, home, tt.width)
			if got != tt.want || ansi.StringWidth(got) > tt.width {
				t.Errorf("ShortenPath(%q, %d) = %q, want %q", tt.path, tt.width, got, tt.want)
			}
		})
	}
}

func TestPathLinesShortenTheDirectory(t *testing.T) {
	lines := plain(pathLines(palette(), fe.Footer{Cwd: "/srv/a/very/long/path/to/project"}, nil, 20))
	got := lines[0]

	if ansi.StringWidth(got) > 20 || !strings.HasSuffix(got, "/project") || !strings.HasPrefix(got, "/s/") {
		t.Errorf("path = %q", got)
	}
}

func TestGitMarks(t *testing.T) {
	tests := []struct {
		name string
		git  *Git
		want string
	}{
		{name: "not a repository", git: nil, want: ""},
		{name: "clean", git: &Git{}, want: ""},
		{name: "only what is not zero", git: &Git{Ahead: 2, Untracked: 1}, want: "⇡2 ?1"},
		{
			name: "everything",
			git: &Git{
				State: "rebase", Behind: 1, Ahead: 2, Stashes: 3, Conflicts: 4, Staged: 5, Unstaged: 6, Untracked: 7,
			},
			want: "rebase ⇣1 ⇡2 *3 ~4 +5 !6 ?7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(gitMarks(palette(), tt.git)); got != tt.want {
				t.Errorf("marks = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBranchLineCarriesGitMarks(t *testing.T) {
	f := fe.Footer{Cwd: "~/w", GitBranch: "main"}

	got := plain(pathLines(palette(), f, &Git{Staged: 1, Unstaged: 2}, 40))
	if got[0] != "main +1 !2" {
		t.Errorf("branch line = %q", got[0])
	}
}

func TestLiveReadsGitFromJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	writeLive(t, path, `{"git":{"state":"merge","behind":1,"ahead":2,"stashes":3,"conflicts":4,"staged":5,`+
		`"unstaged":6,"untracked":7}}`)

	var reader Reader

	live, _ := reader.Read(path)
	want := Git{State: "merge", Behind: 1, Ahead: 2, Stashes: 3, Conflicts: 4, Staged: 5, Unstaged: 6, Untracked: 7}

	if live.Git == nil || *live.Git != want {
		t.Errorf("git = %+v, want %+v", live.Git, want)
	}
}

func TestUsageBlockAlignsAndEndsWithCost(t *testing.T) {
	f := fe.Footer{
		ContextUsage: fe.ContextUsage{Percent: 91, Tokens: 24500, ContextWindow: 128000},
		UsageTotals:  fe.UsageTotals{Cost: 0.031},
	}
	stats := &Stats{Speeds: []float64{10, 19.7}, Peak: 125, CacheRead: 90, NewInput: 10}

	for _, width := range []int{28, 29, 30, 38} {
		rows, _ := usageRows(palette(), f, stats, time.Unix(0, 0), width, usageOptions{})
		got := plain(rows)

		if !strings.HasPrefix(got[0], "CONTEXT") || !strings.Contains(got[0], style.WarningIcon+" 91%") {
			t.Errorf("width %d: context row %q", width, got[0])
		}

		if last := got[len(got)-1]; last != "$0.03" {
			t.Errorf("width %d: last row %q, want the cost", width, last)
		}

		for i, row := range got[:len(got)-2] {
			if ansi.StringWidth(row) > width {
				t.Errorf("width %d: row %d is %d cells: %q", width, i, ansi.StringWidth(row), row)
			}
		}

		bars := got[len(got)-3] // SPEED and CACHE bars share the context bar's right edge
		if ansi.StringWidth(strings.TrimRight(bars, " ")) != width {
			t.Errorf("width %d: bars row %q does not span the block", width, bars)
		}
	}
}

func TestTokens(t *testing.T) {
	tests := map[int]string{950: "950", 1000: "1K", 24500: "24.5K", 3_000_000: "3M", 1_250_000: "1.2M"}
	for n, want := range tests {
		if got := tokens(n); got != want {
			t.Errorf("tokens(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestUntil(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	tests := []struct {
		name     string
		deadline int64
		want     string
	}{
		{"unknown", 0, ""},
		{"past", now.Unix() - 5, ""},
		{"minutes", now.Add(12 * time.Minute).Unix(), "12m"},
		{"hours", now.Add(4*time.Hour + 5*time.Minute).Unix(), "4h"},
		{"days", now.Add(5*24*time.Hour + time.Hour).Unix(), "5d"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := until(tt.deadline, now); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRowGivesWayBeforeTitle(t *testing.T) {
	r := row{icon: "●", title: "gopls", desc: "starting...", extra: "E12"}

	tests := []struct {
		width int
		want  string
	}{
		{29, "● gopls starting... E12"},
		{12, "● gopls E12"},
		{8, "● g… E12"},
		{6, "● gop…"},
	}

	for _, tt := range tests {
		if got := ansi.Strip(r.render(palette(), tt.width)); got != tt.want {
			t.Errorf("width %d: got %q, want %q", tt.width, got, tt.want)
		}
	}
}

func TestScrollbarQuietAtRest(t *testing.T) {
	var bar Sidebar

	now := time.Unix(100, 0)
	in := Input{Now: now, Live: Live{Skills: slices.Repeat([]Skill{{Name: "s"}}, 60)}}
	joined := func(lines []string) string { return strings.Join(lines, "") }

	bar.Render(palette(), in, 31, 30)
	bar.Scroll(5, now)

	in.Now = now.Add(time.Second)

	if !strings.Contains(joined(bar.Render(palette(), in, 31, 30)), style.ScrollbarTrack) {
		t.Error("track not shown right after scrolling")
	}

	in.Now = now.Add(scrollbarHold + time.Millisecond)

	lines := bar.Render(palette(), in, 31, 30)
	if strings.Contains(joined(lines), style.ScrollbarTrack) {
		t.Error("track still shown after the hold")
	}

	if !strings.Contains(joined(lines), style.ScrollbarThumb) {
		t.Error("resting thumb missing")
	}
}

func TestScrollClampsAndKeepsLogo(t *testing.T) {
	var bar Sidebar

	in := Input{Live: Live{Skills: slices.Repeat([]Skill{{Name: "skill"}}, 50)}}
	first := plain(bar.Render(palette(), in, 31, 40))

	bar.Scroll(1000, time.Now())

	last := plain(bar.Render(palette(), in, 31, 40))
	if len(last) != 40 {
		t.Fatalf("rendered %d rows, want 40", len(last))
	}

	if !slices.Equal(first[:5], last[:5]) {
		t.Error("the logo scrolled")
	}

	if got := strings.TrimRight(last[39], " ┃│"); !strings.HasSuffix(got, "skill") {
		t.Errorf("last row = %q, want the final skill", got)
	}

	bar.Scroll(-5000, time.Now())

	in.Now = time.Now().Add(time.Hour)

	if again := plain(bar.Render(palette(), in, 31, 40)); !slices.Equal(first, again) {
		t.Error("scrolling back to the top does not restore the first view")
	}
}

func TestHeaderDetails(t *testing.T) {
	f := fe.Footer{Cwd: "~/a/b/c/d/e/f", GitBranch: "main", ContextUsage: fe.ContextUsage{Percent: 12}}
	got := plain(HeaderDetails(palette(), f, Live{LSPs: []LSP{{Errors: 2}, {Errors: 1}}, Git: &Git{Ahead: 1}}, 40))
	want := []string{"main ⇡1 ~/a/b/c/d/e/f", "E3", "12%"}

	if !slices.Equal(got, want) {
		t.Errorf("details = %q, want %q", got, want)
	}
}

func TestHeaderDetailsShortenThePathToTheRoom(t *testing.T) {
	f := fe.Footer{Cwd: "~/Projects/github/8-six/pig-crush", GitBranch: "main", ContextUsage: fe.ContextUsage{Percent: 12}}

	got := plain(HeaderDetails(palette(), f, Live{}, 38))
	if got[0] != "main ~/P/g/8-six/pig-crush" {
		t.Errorf("details = %q", got)
	}
}

func writeLive(t *testing.T, path, text string) {
	t.Helper()

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestReaderToleratesMissingAndPartialFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")

	var reader Reader

	if live, changed := reader.Read(path); changed || live.Usage != nil {
		t.Fatalf("missing file: live=%+v changed=%v", live, changed)
	}

	writeLive(t, path, `{"mcps":[{"name":"fs","tools":2}]}`)

	live, changed := reader.Read(path)
	if !changed || len(live.MCPs) != 1 || live.Usage != nil || len(live.Skills) != 0 {
		t.Fatalf("partial file: live=%+v changed=%v", live, changed)
	}

	if _, changed := reader.Read(path); changed {
		t.Error("unchanged file reported as changed")
	}

	writeLive(t, path, `{"mcps": [`)

	if live, changed := reader.Read(path); !changed || len(live.MCPs) != 0 {
		t.Errorf("broken file: live=%+v changed=%v", live, changed)
	}
}

func TestReaderReportsRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	writeLive(t, path, `{}`)

	var reader Reader

	reader.Read(path)

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, changed := reader.Read(path); !changed {
		t.Error("removing the file is a change")
	}

	if _, changed := reader.Read(path); changed {
		t.Error("a file that stays missing is not a change")
	}
}

func TestPath(t *testing.T) {
	if Path("", "s.jsonl") != "" || Path("/agent", "") != "" {
		t.Error("an unknown directory or session must give no path")
	}

	a, b := Path("/agent", "a.jsonl"), Path("/agent", "b.jsonl")
	if a == b || filepath.Dir(a) != "/agent/pig-crush/live" {
		t.Errorf("paths %q, %q", a, b)
	}

	// The crush extension writes to this path (extensions/crush TestLivePath pins the same value).
	if got, want := Path("/agent", "/s/a.jsonl"), "/agent/pig-crush/live/97b4892a2cfd3e40.json"; got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestSkillAcceptsNameOrObject(t *testing.T) {
	var live Live

	err := json.Unmarshal([]byte(`{"skills":["plain",{"name":"full","path":"/s/full/SKILL.md"}]}`), &live)
	if err != nil {
		t.Fatal(err)
	}

	want := []Skill{{Name: "plain"}, {Name: "full", Path: "/s/full/SKILL.md"}}
	if !slices.Equal(live.Skills, want) {
		t.Errorf("skills = %v, want %v", live.Skills, want)
	}
}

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

func TestSectionToggleFoldsToTheHeader(t *testing.T) {
	var bar Sidebar

	live := Live{Skills: []Skill{{Name: "a"}, {Name: "b"}}, MCPs: []MCP{{Name: "fs", Tools: 2}}}
	in := Input{Now: time.Now(), Live: live}
	text := func() string { return strings.Join(plain(bar.Render(style.Palette{}, in, 32, 60)), "\n") }

	if got := text(); !strings.Contains(got, "▲ a") || !strings.Contains(got, "fs") {
		t.Fatalf("expanded sidebar lacks rows:\n%s", got)
	}

	bar.Toggle("Skills")

	got := text()
	if strings.Contains(got, "▲ a") || !strings.Contains(got, "Skills ─") || !strings.Contains(got, "fs") {
		t.Errorf("collapsed Skills should show its header only:\n%s", got)
	}

	if _, ok := bar.SkillAt(40); ok {
		t.Error("a collapsed Skills section still answers SkillAt")
	}

	bar.Toggle("Skills")

	if !strings.Contains(text(), "▲ b") {
		t.Error("toggling twice did not unfold the section")
	}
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

func TestUsageHeadersToggleDetails(t *testing.T) {
	var bar Sidebar

	in := Input{Now: time.Now(), Live: Live{Stats: &Stats{Speeds: []float64{5}, Avg: 4, CacheRead: 9, NewInput: 1}}}
	shown := func() string { return strings.Join(plain(bar.Render(palette(), in, 40, 60)), "\n") }

	if strings.Contains(shown(), "avg") {
		t.Fatal("details are open by default")
	}

	row, col := -1, 0

	for r, line := range plain(bar.Render(palette(), in, 40, 60)) {
		if at := strings.Index(line, "CACHE"); at >= 0 {
			row, col = r, at
		}
	}

	title, ok := bar.SectionAt(row, col)
	if !ok || title != "CACHE" {
		t.Fatalf("SectionAt = %q, %v, want CACHE", title, ok)
	}

	if speed, _ := bar.SectionAt(row, 0); speed != "SPEED" {
		t.Errorf("the left column is %q, want SPEED", speed)
	}

	bar.Toggle(title)

	if got := shown(); !strings.Contains(got, "read 9") || strings.Contains(got, "avg") {
		t.Errorf("CACHE did not open alone:\n%s", got)
	}
}

func TestDimSidebarRecedesAndNormalDoesNot(t *testing.T) {
	var bar Sidebar

	p := style.Palette{style.BgBase: "#000000", style.FgSubtle: "#ffffff", style.Separator: "#ffffff"}
	in := Input{Now: time.Now(), Footer: fe.Footer{GitBranch: "main"}}
	normal := strings.Join(bar.Render(p, in, 32, 60), "\n")

	in.Dim = true
	dim := strings.Join(bar.Render(p, in, 32, 60), "\n")

	if !strings.Contains(normal, "38;2;255;255;255") || strings.Contains(dim, "38;2;255;255;255") {
		t.Error("dim contrast does not move the text colours toward the background")
	}

	system := strings.Join(bar.Render(style.Palette{}, in, 32, 60), "\n")
	if !strings.Contains(system, "\x1b[2m") {
		t.Error("the system palette has no dim fallback")
	}
}

// The crush extension writes this exact text (extensions/crush TestModelFileJSONFormat).
func TestLiveDecodesModels(t *testing.T) {
	text := `{"models":{"current":"anthropic/opus","thinking":"high","levels":["off","high"],` +
		`"available":[{"provider":"anthropic","id":"opus","name":"Opus","reasoning":true}],"pinned":["anthropic/opus"]}}`

	var live Live

	err := json.Unmarshal([]byte(text), &live)
	if err != nil {
		t.Fatal(err)
	}

	got := live.Models
	if got == nil || got.Current != "anthropic/opus" || got.Thinking != "high" || len(got.Levels) != 2 ||
		len(got.Available) != 1 || got.Available[0].Name != "Opus" || !got.Available[0].Reasoning ||
		len(got.Pinned) != 1 {
		t.Errorf("decoded models = %+v", got)
	}
}

func TestShortenPathWideRunes(t *testing.T) {
	//nolint:gosmopolitan // wide runes are the point
	for _, path := range []string{"/home/用户/项目/代码/应用", "/home/🎉party/🎉🎉/deep/leaf", "/data/ア/イ/ウ/エ"} {
		for width := 2; width <= 40; width++ {
			if got := ShortenPath(path, "", width); ansi.StringWidth(got) > width {
				t.Fatalf("ShortenPath(%q, %d) = %q is %d cells", path, width, got, ansi.StringWidth(got))
			}
		}
	}
}

func TestInitialKeepsGraphemes(t *testing.T) {
	//nolint:gosmopolitan // wide runes are the point
	for dir, want := range map[string]string{"projects": "p", ".config": ".c", "👨‍👩‍👧home": "👨‍👩‍👧", "用户": "用", ".": "."} {
		if got := initial(dir); got != want {
			t.Errorf("initial(%q) = %q, want %q", dir, got, want)
		}
	}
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
	if len(context) != 1 || !strings.HasPrefix(lines[context[0].Row], "CONTEXT") {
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

func TestResizeWhileScrolledClampsAndKeepsTheBarInside(t *testing.T) {
	var bar Sidebar

	skills := make([]Skill, 80)
	for i := range skills {
		skills[i] = Skill{Name: "skill-" + strconv.Itoa(i)}
	}

	in := Input{Now: time.Now(), Live: Live{Skills: skills}}

	for _, size := range []struct{ width, height int }{{40, 30}, {60, 45}, {48, 33}, {55, 90}, {40, 35}} {
		bar.Scroll(1000, time.Now())

		lines := bar.Render(style.Palette{}, in, size.width, size.height)

		if len(lines) != size.height {
			t.Fatalf("%dx%d drew %d rows", size.width, size.height, len(lines))
		}

		for i, line := range plain(lines) {
			if ansi.StringWidth(line) > size.width {
				t.Fatalf("%dx%d row %d is %d cells wide", size.width, size.height, i, ansi.StringWidth(line))
			}
		}

		if bar.offset > max(0, bar.total-bar.view) {
			t.Errorf("%dx%d: offset %d beyond %d", size.width, size.height, bar.offset, bar.total-bar.view)
		}
	}

	bar.Render(style.Palette{}, in, 40, 200) // taller than the content: nothing to scroll

	if bar.offset != 0 {
		t.Errorf("offset = %d after growing past the content, want 0", bar.offset)
	}
}

func TestToggleLeavesContextAlone(t *testing.T) {
	var bar Sidebar

	bar.Toggle(TitleContext)

	if len(bar.Collapsed()) != 0 || len(bar.open) != 0 {
		t.Errorf("CONTEXT folded: %v %v", bar.Collapsed(), bar.open)
	}
}
