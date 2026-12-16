// Package sidebar draws Crush's sidebar: logo, session title, working directory, model info and resource sections.
package sidebar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/ctxwindow"
	goalview "github.com/8-six/pig-crush/frontend/goal"
	"github.com/8-six/pig-crush/frontend/layout"
	mcpview "github.com/8-six/pig-crush/frontend/mcp"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/report"
	"github.com/8-six/pig-crush/frontend/settings"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	padding       = 2 // the content is the sidebar's width less this, leaving the scrollbar column and a gap
	scrollbarHold = 1500 * time.Millisecond
)

// Sidebar holds the scroll state; the zero value is ready.
type Sidebar struct {
	offset      int
	shownUntil  time.Time
	total, view int // measured by the last Render, so Scroll can clamp

	// Measured by the last Render, so SkillAt can map a pane row to a skill.
	head, skillTop int
	width          int // of the pane, scrollbar column included
	skills         []Skill
	heads          map[string]int // line of each section header in the content
	planTop        int            // line of the first plan usage row, 0 when the rows are absent or folded
	planCount      int
	checkpointTop  int // line of the first checkpoint row, 0 when the rows are absent or folded
	checkpointRows int
	agentsTop      int // line of the first agents row, 0 when the rows are absent or folded
	agentsRows     int
	lspTop         int // line of the first LSP row, 0 when the rows are absent or folded
	lspRows        int
	mcpTop         int // line of the first MCP row, 0 when the rows are absent or folded
	mcpRows        int
	goalTop        int // line of the first goal row, 0 when the rows are absent or folded
	goalRows       int

	collapsed map[string]bool // titles of the sections folded to their header
	open      map[string]bool // SPEED and CACHE titles unfolded to their details
	spots     []spot          // the SPEED and CACHE headers, in content lines
}

// Collapsed is the titles of the folded sections, for Input.
func (s *Sidebar) Collapsed() map[string]bool { return s.collapsed }

// Toggle folds a section to its header, or unfolds it; for SPEED and CACHE it shows or hides their details.
func (s *Sidebar) Toggle(title string) {
	if title == TitleContext {
		return
	}

	if title == titleSpeed || title == titleCache {
		if s.open == nil {
			s.open = map[string]bool{}
		}

		s.open[title] = !s.open[title]

		return
	}

	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}

	if s.collapsed[title] {
		delete(s.collapsed, title)
	} else {
		s.collapsed[title] = true
	}
}

// Scroll moves the content by delta rows and shows the scrollbar for a moment.
func (s *Sidebar) Scroll(delta int, now time.Time) {
	s.offset = clamp(s.offset+delta, s.total, s.view)
	s.shownUntil = now.Add(scrollbarHold)
}

// Page moves the content by whole pages and shows the scrollbar for a moment.
func (s *Sidebar) Page(pages int, now time.Time) {
	s.Scroll(pages*max(1, s.view-1), now)
}

// Top moves the content to its first row and shows the scrollbar for a moment.
func (s *Sidebar) Top(now time.Time) { s.Scroll(-s.total, now) }

// Bottom moves the content to its last row and shows the scrollbar for a moment.
func (s *Sidebar) Bottom(now time.Time) { s.Scroll(s.total, now) }

// Animating reports whether a repaint at now may change the scrollbar: it lasts until a second after the bar hides, so
// a poll never misses the repaint that removes it.
func (s *Sidebar) Animating(now time.Time) bool { return now.Before(s.shownUntil.Add(time.Second)) }

// Render draws the sidebar in width x height cells: the fixed logo, then the scrolling content with its scrollbar in
// the last column.
func (s *Sidebar) Render(p style.Palette, in Input, width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}

	inner := max(width-padding, 1)
	in.Collapsed, in.UsageOpen = s.collapsed, s.open

	lit := p
	if in.Dim {
		p = p.Recede()
	}

	lines := logoLines(p, inner, height, in.Version)
	lines = lines[:min(len(lines), height)]

	laid := build(p, lit, in, inner)
	body, heads := laid.lines, laid.heads
	view := height - len(lines)

	atBottom := s.total > s.view && s.offset == s.total-s.view
	s.total, s.view, s.width = len(body), view, width

	if atBottom {
		s.offset = max(0, s.total-s.view)
	}

	s.head, s.skills, s.skillTop, s.heads, s.spots = len(lines), in.Live.Skills, laid.skillTop, heads, laid.spots

	if s.collapsed["Skills"] {
		s.skills = nil
	}

	s.planTop, s.planCount = laid.planTop, 0
	if laid.planTop > 0 && !s.collapsed[titlePlan] {
		s.planCount = len(in.Live.Quota.Windows)
	}

	s.measureReports(laid)

	s.offset = clamp(s.offset, s.total, s.view)

	start, end := s.offset, min(s.offset+view, len(body))
	visible := body[min(start, end):end]

	bar := style.Scrollbar{Total: len(body), View: view, Offset: s.offset}.Cells(p,
		in.Focused || in.Now.Before(s.shownUntil))

	for i, line := range visible {
		line = ansi.Truncate(line, inner, "")

		if bar != nil {
			line = style.Scrollbar{}.Append(line, width-1, bar[i])
		}

		lines = append(lines, line)
	}

	return lines
}

// measureReports records the visible rows of the clickable report sections.
func (s *Sidebar) measureReports(laid built) {
	s.checkpointTop, s.checkpointRows = laid.cpTop, s.shownRows(titleCheckpoints, laid.cpTop, laid.cpRows)
	s.agentsTop, s.agentsRows = laid.agTop, s.shownRows(titleAgents, laid.agTop, laid.agRows)
	s.lspTop, s.lspRows = laid.lspTop, s.shownRows(titleLSPs, laid.lspTop, laid.lspRows)
	s.mcpTop, s.mcpRows = laid.mcpTop, s.shownRows(titleMCPs, laid.mcpTop, laid.mcpRows)
	s.goalTop, s.goalRows = laid.goalTop, s.shownRows(titleGoal, laid.goalTop, laid.goalRows)
}

func clamp(offset, total, view int) int {
	return min(max(offset, 0), max(0, total-view))
}

const percentOf = 100

// blockState is how a SPEED or CACHE block draws: its details open, the pointer over its header, the card layout.
type blockState struct{ open, hover, card, guess bool }

// head is a block's header, shifted in colour while the pointer is over it.
func head(p style.Palette, title string, st blockState) string {
	if st.hover {
		return style.Strong(p.FgHover(style.Primary, title))
	}

	return p.Bold(style.Primary, title)
}

func pair(p style.Palette, name, value string) string {
	return p.Fg(style.FgMoreSubtle, name) + " " + p.Fg(style.FgSubtle, value)
}

// sideBySide puts two blocks in columns, the left one padded to width cells.
func sideBySide(left, right []string, width int) []string {
	rows := make([]string, max(len(left), len(right)))

	for i := range rows {
		var l, r string
		if i < len(left) {
			l = left[i]
		}

		if i < len(right) {
			r = right[i]
		}

		pad := max(0, width-ansi.StringWidth(l))
		rows[i] = l + strings.Repeat(" ", pad+columnGap) + r
	}

	return rows
}

func cacheBlock(p style.Palette, s *Stats, now time.Time, width int, st blockState) []string {
	value := dash

	if total := s.CacheRead + s.NewInput; total > 0 {
		hit := float64(s.CacheRead) * percentOf / float64(total)
		value = fmt.Sprintf("%.2f%% hit", hit)
	}

	rows := []string{head(p, titleCache, st), p.Bold(style.FgBase, ansi.Truncate(value, width, ""))}

	if !st.open {
		return rows
	}

	idle := dash
	if s.EndedAt > 0 {
		idle = idleText(now.Sub(time.Unix(s.EndedAt, 0)))
	}

	if st.card {
		return append(rows, pair(p, "read", style.Compact(s.CacheRead)), pair(p, "new", style.Compact(s.NewInput)))
	}

	return append(
		rows,
		pair(p, "read", style.Compact(s.CacheRead)),
		pair(p, "write", style.Compact(s.CacheWrite)),
		pair(p, "new", style.Compact(s.NewInput)),
		pair(p, "idle", idle),
	)
}

// idleText is the time since the last turn ended: 30s, 1m, 3h, 2d.
func idleText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < day:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d/day))
	}
}

// Input is everything the sidebar draws from.
type Input struct {
	Footer  fe.Footer
	Live    Live
	Version string
	Now     time.Time
	// HoverSkill is the name of the skill under the pointer, "" for none.
	HoverSkill string
	// HoverCheckpoints is set while the pointer is over the checkpoint rows.
	HoverCheckpoints bool
	// HoverAgents is set while the pointer is over the agents rows.
	HoverAgents bool
	// HoverGoal is set while the pointer is over the goal rows.
	HoverGoal bool
	// HoverSection is the title of the section header under the pointer, "" for none.
	HoverSection string
	// Collapsed holds the titles of the sections folded to their header.
	Collapsed map[string]bool
	// UsageOpen holds the titles of the SPEED and CACHE blocks unfolded to their details.
	UsageOpen map[string]bool
	// Card draws the usage block as a card, always open.
	Card bool
	// Dim paints the sidebar close to the background.
	Dim bool
	// Focused keeps the scrollbar visible while the sidebar has keyboard focus.
	Focused bool
}

// Titles of the sections that fold.
const (
	titlePlan        = "Plan usage"
	titleCheckpoints = "Checkpoints"
	titleAgents      = "Agents"
	titleTodo        = "To-do"
	titleLSPs        = "LSPs"
	titleMCPs        = "MCPs"
	titleSkills      = "Skills"
	titleGoal        = "Goal"
)

// Titles of the clickable MCP, LSP and goal section headers, for the frontend.
const (
	TitleMCPs = titleMCPs
	TitleLSPs = titleLSPs
	TitleGoal = titleGoal
)

// built is the content with where its clickable parts sit.
type built struct {
	lines    []string
	heads    map[string]int // line of each section header, by title
	spots    []spot         // SPEED and CACHE headers, in content lines
	skillTop int            // line of the first skill row
	planTop  int            // line of the first plan usage row, 0 when the block is absent
	cpTop    int            // line of the first checkpoint row, 0 when the section is absent
	cpRows   int            // checkpoint rows drawn
	agTop    int            // line of the first agents row, 0 when the section is absent
	agRows   int            // agents rows drawn
	lspTop   int            // line of the first LSP row, 0 when the section is absent
	lspRows  int            // LSP rows drawn
	mcpTop   int            // line of the first MCP row, 0 when the section is absent
	mcpRows  int            // MCP rows drawn
	goalTop  int            // line of the first goal row, 0 when the section is absent
	goalRows int            // goal rows drawn
}

// build draws the content in p; lit is the palette of what the pointer is over.
func build(p, lit style.Palette, in Input, width int) built {
	var out built

	out.lines = append(out.lines, pathLines(p, in.Footer, in.Live.Git, width)...)
	out.lines = append(out.lines, "")

	foot, stats := in.Live.Streaming.Apply(in.Footer, in.Live.Stats)

	rows, spots := usageRows(p, foot, stats, in.Now, width, usageOptions{
		card: in.Card, guess: in.Live.Streaming.Guessed(), open: in.UsageOpen, hover: in.HoverSection,
		prune: in.Live.Prune,
	})

	for _, sp := range spots {
		sp.line += len(out.lines)
		out.spots = append(out.spots, sp)
	}

	out.lines = append(out.lines, rows...)
	out.lines = append(out.lines, "")
	out.heads = map[string]int{}

	add := func(title string, rows []string, blankAfter bool) {
		out.heads[title] = len(out.lines)
		out.lines = append(out.lines, section(p, lit, title, width, rows, sectionState{
			collapsed: in.Collapsed[title], hover: in.HoverSection == title,
		})...)

		if blankAfter {
			out.lines = append(out.lines, "")
		}
	}

	out.lspTop = len(out.lines) + 2 //nolint:mnd // the header and a blank row
	lsps := lspRows(p, in.Live.LSPs, width)
	out.lspRows = len(lsps)
	add(titleLSPs, lsps, true)

	out.mcpTop = len(out.lines) + 2 //nolint:mnd // the header and a blank row
	mcps := mcpRows(p, in.Live.MCPs, width)
	out.mcpRows = len(mcps)
	add(titleMCPs, mcps, true)

	out.skillTop = len(out.lines) + 2 //nolint:mnd // the header and a blank row

	add(titleSkills, skillRows(p, lit, in.Live.Skills, in.HoverSkill, width), true)

	out.reportSections(p, in, width, add)

	if len(in.Live.Tasks) > 0 {
		add(titleTodo, TodoRows(p, in.Live.Tasks, width), false)
	}

	for len(out.lines) > 0 && out.lines[len(out.lines)-1] == "" {
		out.lines = out.lines[:len(out.lines)-1]
	}

	return out
}

const (
	warnPercent = 80 // Crush flags context use above this
	hotPercent  = 90
)

// contextBlock is the context bar with its header, the pruning line when there is one, and the spots that open the
// Context overlay.
func contextBlock(p style.Palette, f fe.Footer, width int, opt usageOptions) ([]string, []spot) {
	var rows []string
	if opt.card {
		rows = []string{cardContext(p, f.ContextUsage, width, opt.hover, opt.guess)}
	} else {
		rows = contextRows(p, f.ContextUsage, width, opt.hover, opt.guess)
	}

	top := []spot{{TitleContext, 0, 0, width}}

	if !opt.card { // the bar under the header opens the overlay too
		top = append(top, spot{TitleContext, 1, 0, width})
	}

	if opt.prune != nil && opt.prune.Shown() {
		top = append(top, spot{TitleContext, len(rows), 0, width})
		rows = append(rows, pruneRow(p, *opt.prune, width))
	}

	return rows, top
}

// contextLabel is the CONTEXT title, lit while hover, the title under the pointer, is it.
func contextLabel(p style.Palette, hover string) string {
	if hover == TitleContext {
		return style.Strong(p.FgHover(style.Primary, TitleContext))
	}

	return p.Bold(style.Primary, TitleContext)
}

// contextRows is the CONTEXT header with the percentage and tokens right-aligned, and a bar of width cells.
func contextRows(p style.Palette, u fe.ContextUsage, width int, hover string, guess bool) []string {
	label := contextLabel(p, hover)
	percent, figures, fill := contextFigures(u, guess)

	right := p.Bold(style.FgBase, percent)
	if u.Percent > warnPercent {
		right = p.Fg(style.Warning, style.WarningIcon) + " " + right
	}

	if figures != "" && width >= ansi.StringWidth("CONTEXT "+percent+" "+figures) {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	gap := max(1, width-ansi.StringWidth(label)-ansi.StringWidth(right))

	return []string{label + strings.Repeat(" ", gap) + right, bar(p, fill, width)}
}

func contextFigures(u fe.ContextUsage, guess bool) (percent, figures string, fill float64) {
	if u.Unknown || u.ContextWindow <= 0 {
		return dash, "", 0
	}

	return estimate(fmt.Sprintf("%d%%", int(u.Percent)), guess),
		estimate(style.Compact(u.Tokens), guess) + "/" + style.Compact(u.ContextWindow), u.Percent
}

// cardContext is the card layout's one row: CONTEXT, the bar, then percent and total right-aligned.
func cardContext(p style.Palette, u fe.ContextUsage, width int, hover string, guess bool) string {
	percent, figures, fill := contextFigures(u, guess)

	right := p.Bold(style.FgBase, percent)
	if figures != "" {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	label := contextLabel(p, hover)
	room := width - ansi.StringWidth(label) - ansi.StringWidth(right) - 2 //nolint:mnd // a gap each side of the bar

	if room < minBar {
		return label + " " + right
	}

	return label + " " + bar(p, fill, room) + " " + right
}

const minBar = 4

// pruneRow is the compact pruning line under the context bar, dim, or in the warning colour while pruning is paused.
func pruneRow(p style.Palette, d prune.Data, width int) string {
	token := style.FgMostSubtle
	if d.Paused {
		token = style.Warning
	}

	return p.Fg(token, ansi.Truncate(d.Brief(), width, style.Ellipsis))
}

// bar is a full-width bar filled to percent in the accent colour over a dim track; the fill turns to the error colour
// from hotPercent.
func bar(p style.Palette, percent float64, width int) string {
	token := style.Primary
	if percent >= hotPercent {
		token = style.Error
	}

	return style.Bar(p, percent, width, token)
}

const (
	headerFixed = 6 // cells of the wordmark and the spaces layout.Header puts around the details
	separators  = 3 // cells of a " • " between two details
)

// HeaderDetails are the parts of the compact header after the wordmark: branch, git status and working directory, the
// language server error count, and the context percentage. The header joins them with bullets; width is the header's.
func HeaderDetails(p style.Palette, f fe.Footer, live Live, width int) []string {
	var rest []string

	if errs := lspErrors(live.LSPs); errs > 0 {
		rest = append(rest, p.Fg(style.Error, fmt.Sprintf("%s %d", style.ErrorIcon, errs)))
	}

	f, _ = live.Streaming.Apply(f, nil)

	if !f.ContextUsage.Unknown {
		percent := fmt.Sprintf("%d%%", int(f.ContextUsage.Percent))
		rest = append(rest, p.Fg(style.FgSubtle, estimate(percent, live.Streaming.Guessed())))
	}

	branch := ""

	if f.GitBranch != "" {
		branch = p.Fg(style.FgSubtle, f.GitBranch)
		if marks := gitMarks(p, live.Git); marks != "" {
			branch += " " + marks
		}

		branch += " "
	}

	room := width - headerFixed - ansi.StringWidth(branch)
	for _, part := range rest {
		room -= separators + ansi.StringWidth(part)
	}

	where := branch + p.Fg(style.FgMoreSubtle, ShortenPath(f.Cwd, homeDir(), room))

	return append([]string{where}, rest...)
}

// SkillAt is the skill drawn on a row of the sidebar pane, counted from its top, as of the last Render.
func (s *Sidebar) SkillAt(row int) (Skill, bool) {
	if row < s.head || row >= s.head+s.view || len(s.skills) == 0 {
		return Skill{}, false
	}

	index := row - s.head + s.offset - s.skillTop
	if index < 0 || index >= len(s.skills) {
		return Skill{}, false
	}

	return s.skills[index], true
}

// Hit is a clickable run of the sidebar as of the last Render: a section header, or a skill row when Skill is set.
type Hit struct {
	Section, Skill string
	Quota          bool // a plan usage row, which opens the Quota overlay
	Checkpoints    bool // a checkpoint row, which opens the Checkpoints overlay
	Agents         bool // an agents row, which opens the Agents overlay
	MCP            bool // an MCP or LSP row, which opens the MCP & LSP overlay
	Goal           bool // a goal row, which opens the Goal overlay
	Row            int
	From, To       int
}

// Hits are the clickable runs on the visible rows, top to bottom: skill rows, plan usage rows, section headers and the
// SPEED and CACHE headers.
func (s *Sidebar) Hits() []Hit {
	var hits []Hit

	for row := s.head; row < s.head+s.view; row++ {
		hits = append(hits, s.hitsOn(row)...)
	}

	return hits
}

// SkillNamed is the skill with that name, as of the last Render.
func (s *Sidebar) SkillNamed(name string) (Skill, bool) {
	for _, skill := range s.skills {
		if skill.Name == name {
			return skill, true
		}
	}

	return Skill{}, false
}

// reportHit is the hit of a checkpoint, agents, LSP or MCP row, when line is one.
func (s *Sidebar) reportHit(line, row int) (Hit, bool) {
	switch {
	case within(line, s.checkpointTop, s.checkpointRows):
		return Hit{Checkpoints: true, Row: row, To: s.width}, true
	case within(line, s.agentsTop, s.agentsRows):
		return Hit{Agents: true, Row: row, To: s.width}, true
	case within(line, s.lspTop, s.lspRows), within(line, s.mcpTop, s.mcpRows):
		return Hit{MCP: true, Row: row, To: s.width}, true
	case within(line, s.goalTop, s.goalRows):
		return Hit{Goal: true, Row: row, To: s.width}, true
	default:
		return Hit{}, false
	}
}

func within(line, top, rows int) bool {
	return rows > 0 && line >= top && line < top+rows
}

// shownRows is how many rows of a section show: none when it is absent (top 0) or folded.
func (s *Sidebar) shownRows(title string, top, rows int) int {
	if top == 0 || s.collapsed[title] {
		return 0
	}

	return rows
}

// hitsOn are the clickable runs of one pane row.
func (s *Sidebar) hitsOn(row int) []Hit {
	if skill, ok := s.SkillAt(row); ok {
		return []Hit{{Skill: skill.Name, Row: row, To: s.width}}
	}

	line := row - s.head + s.offset

	if s.onPlanRows(line) {
		return []Hit{{Quota: true, Row: row, To: s.width}}
	}

	if hit, ok := s.reportHit(line, row); ok {
		return []Hit{hit}
	}

	var hits []Hit

	for _, sp := range s.spots {
		if sp.line == line {
			hits = append(hits, Hit{Section: sp.name, Row: row, From: sp.from, To: min(sp.to, s.width)})
		}
	}

	for title, at := range s.heads {
		if at == line && len(hits) == 0 {
			hits = append(hits, Hit{Section: title, Row: row, To: s.width})
		}
	}

	return hits
}

// onPlanRows reports whether a content line is one of the plan usage rows.
func (s *Sidebar) onPlanRows(line int) bool {
	return s.planCount > 0 && line >= s.planTop && line < s.planTop+s.planCount
}

// Live is what the sidebar needs beyond PiG's footer.
type Live struct {
	// UpdatedAt is when it was written, Unix nanoseconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Quota is the current provider's quota as published on pig-crush:quota; nil when there is none.
	Quota  *quota.Data `json:"quota,omitempty"`
	MCPs   []MCP       `json:"mcps,omitempty"`
	LSPs   []LSP       `json:"lsps,omitempty"`
	Skills []Skill     `json:"skills,omitempty"`
	// Tasks is the to-do list of the crush extension's todo tool.
	Tasks []Task `json:"todos,omitempty"`
	// Git is the working tree's state; nil outside a repository.
	Git *Git `json:"git,omitempty"`
	// Stats is the session's output speed and cache figures; nil until a message finished.
	Stats *Stats `json:"stats,omitempty"`
	// Streaming is the message being streamed; nil between messages.
	Streaming *Streaming `json:"streaming,omitempty"`
	// Models are the models PiG offers and the current model and thinking level; nil until the extension wrote them.
	Models *modelpicker.List `json:"models,omitempty"`
	// Context is the context window split by category, for the Context overlay; nil until the extension wrote it.
	Context *ctxwindow.Data `json:"context,omitempty"`
	// Tools is the /tools screen's data; nil until the extension wrote it.
	Tools []report.Tool `json:"tools,omitempty"`
	// Cost is the /cost screen's data; nil until the extension wrote it.
	Cost *report.Cost `json:"cost,omitempty"`
	// SystemPrompt is the /prompts screen's text.
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// Prune is the crush-cache-aware-prune report; nil until that extension published one.
	Prune *prune.Data `json:"prune,omitempty"`
	// Checkpoints is the crush-checkpoints report; nil until that extension published one.
	Checkpoints *checkpoints.Data `json:"checkpoints,omitempty"`
	// Agents is the crush-agents report; nil until that extension published one.
	Agents *agents.Data `json:"agents,omitempty"`
	// MCP is the crush-mcp report; nil until that extension published one.
	MCP *mcpview.Data `json:"mcp,omitempty"`
	// Goal is the crush-goal report; nil until that extension published one.
	Goal *goalview.Data `json:"goal,omitempty"`
	// Commands are the slash commands extensions registered; nil until the crush extension wrote them.
	Commands []string `json:"commands,omitempty"`
	// SettingsTabs are the pages extensions add to /settings after the Crush tab.
	SettingsTabs []settings.Page `json:"settingsTabs,omitempty"`
}

// Skill is one skill of the session; Path is its SKILL.md, empty when unknown.
type Skill struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// UnmarshalJSON reads a skill as an object, or as a plain name as older live files wrote it.
func (s *Skill) UnmarshalJSON(data []byte) error {
	var name string
	if json.Unmarshal(data, &name) == nil {
		*s = Skill{Name: name}

		return nil
	}

	type plain Skill

	var skill plain

	err := json.Unmarshal(data, &skill)
	if err != nil {
		return fmt.Errorf("decode skill: %w", err)
	}

	*s = Skill(skill)

	return nil
}

// Git is the repository state shown next to the branch.
type Git struct {
	State     string `json:"state,omitempty"`
	Behind    int    `json:"behind,omitempty"`
	Ahead     int    `json:"ahead,omitempty"`
	Stashes   int    `json:"stashes,omitempty"`
	Conflicts int    `json:"conflicts,omitempty"`
	Staged    int    `json:"staged,omitempty"`
	Unstaged  int    `json:"unstaged,omitempty"`
	Untracked int    `json:"untracked,omitempty"`
}

// Task is one entry of the to-do list; Status is pending, in_progress or completed.
type Task struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// MCP is one MCP server and how many tools it gives the session.
type MCP struct {
	Name  string `json:"name"`
	Tools int    `json:"tools"`
}

// LSP is one language server; State is starting, ready, error or idle.
type LSP struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// OverrideEnv names a file that replaces the per-session path; it lets a fixture stand in for the extension.
const OverrideEnv = "PIG_CRUSH_LIVE_FILE"

// Path is the live file of a session, <agentDir>/pig-crush/live/<hash of the session file>.json; "" when either is
// unknown.
func Path(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "pig-crush", "live", hex.EncodeToString(sum[:8])+".json")
}

// Reader parses a live file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	live    Live
	loaded  bool // a file was read since the path last had none
}

// Read returns the live state at path and whether it differs from the previous call's.
func (r *Reader) Read(path string) (Live, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Live{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.live, false
	}

	var live Live

	data, err := os.ReadFile(path) //nolint:gosec // the session's own live file or the fixture override
	if err == nil {
		_ = json.Unmarshal(data, &live) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), live: live, loaded: true}

	return live, true
}

const letterSpacing = 1

// letterforms are the three rows of each letter of the wordmark.
var letterforms = [][3]string{ //nolint:gochecknoglobals // constant glyph art
	{"█▀▀▀▄", "█▀▀▀ ", "▀    "}, // P
	{"▀█▀", " █ ", "▀▀▀"},       // I
	{"▄▀▀▀▀", "█  ▀█", " ▀▀▀▀"}, // G
}

// isSmall reports whether a sidebar of height rows gets the one-line logo.
func isSmall(height int) bool { return height < layout.CompactHeight }

// logoLines draws the wordmark in width cells: the one-line form for a short sidebar, the stacked form otherwise.
func logoLines(p style.Palette, width, height int, version string) []string {
	if isSmall(height) {
		return smallLogo(p, width)
	}

	return bigLogo(p, width, version)
}

func smallLogo(p style.Palette, width int) []string {
	mark := style.Strong(p.Gradient(style.Primary, style.Secondary, "PIG"))

	return []string{ansi.Truncate(mark, width, ""), ""}
}

func bigLogo(p style.Palette, width int, version string) []string {
	var rows [3][]string

	for _, letter := range letterforms {
		for i, row := range letter {
			rows[i] = append(rows[i], row)
		}
	}

	word := make([]string, len(rows))
	for i, row := range rows {
		word[i] = strings.Join(row, strings.Repeat(" ", letterSpacing))
	}

	wordWidth := ansi.StringWidth(word[0])

	version = ansi.Truncate(version, wordWidth, style.Ellipsis)
	meta := strings.Repeat(" ", wordWidth-ansi.StringWidth(version)) + p.Fg(style.FgMoreSubtle, version)

	lines := make([]string, 0, len(word)+2) //nolint:mnd // meta row, letters, a blank row
	lines = append(lines, meta)

	for _, row := range word {
		lines = append(lines, p.Gradient(style.Primary, style.Secondary, row))
	}

	lines = append(lines, "")

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "")
	}

	return lines
}

// pathLines puts the branch and its git status above the working directory, which is shortened fish-style when it does
// not fit.
func pathLines(p style.Palette, f fe.Footer, git *Git, width int) []string {
	var lines []string

	if f.GitBranch != "" {
		branch := p.Fg(style.FgMoreSubtle, f.GitBranch)
		if marks := gitMarks(p, git); marks != "" {
			branch += " " + marks
		}

		lines = append(lines, ansi.Truncate(branch, width, style.Ellipsis))
	}

	return append(lines, p.Fg(style.FgMoreSubtle, ShortenPath(f.Cwd, homeDir(), width)))
}

// gitMarks is the status after the branch, starship-like: the operation in progress, then the counts that are not zero
// as ⇣ behind, ⇡ ahead, * stashes, ~ conflicts, + staged, ! unstaged and ? untracked.
func gitMarks(p style.Palette, g *Git) string {
	if g == nil {
		return ""
	}

	var parts []string

	if g.State != "" {
		parts = append(parts, p.Fg(style.Warning, g.State))
	}

	counts := []struct {
		glyph string
		n     int
		token style.Token
	}{
		{style.GitBehind, g.Behind, style.Info},
		{style.GitAhead, g.Ahead, style.Info},
		{"*", g.Stashes, style.FgSubtle},
		{"~", g.Conflicts, style.Error},
		{"+", g.Staged, style.Success},
		{"!", g.Unstaged, style.Warning},
		{"?", g.Untracked, style.FgSubtle},
	}

	for _, c := range counts {
		if c.n > 0 {
			parts = append(parts, p.Fg(c.token, c.glyph+strconv.Itoa(c.n)))
		}
	}

	return strings.Join(parts, " ")
}

// homeDir is the user's home directory, "" when unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return home
}

// ShortenPath fits path into width cells the way fish's prompt_pwd does: home becomes "~", then the directories shorten
// to their first letter (a hidden one keeps its dot) from the left, one at a time and only as far as needed.
func ShortenPath(path, home string, width int) string {
	if home != "" && home != "/" && (path == home || strings.HasPrefix(path, home+"/")) {
		path = "~" + strings.TrimPrefix(path, home)
	}

	if ansi.StringWidth(path) <= width {
		return path
	}

	parts := strings.Split(path, "/")

	// parts[0] is "" for an absolute path or "~"; neither shortens. The last part never does.
	for i := 1; i < len(parts)-1; i++ {
		parts[i] = initial(parts[i])

		if joined := strings.Join(parts, "/"); ansi.StringWidth(joined) <= width {
			return joined
		}
	}

	if width < 1 {
		return ""
	}

	joined := strings.Join(parts, "/")
	cut := ansi.StringWidth(joined) - width + 1
	tail := ansi.TruncateLeft(joined, cut, "")

	// A wide rune cut in half leaves its other half behind, so cut on until the ellipsis and the tail fit.
	for ansi.StringWidth(tail) > width-1 {
		cut++
		tail = ansi.TruncateLeft(joined, cut, "")
	}

	return style.Ellipsis + tail
}

// initial is the first letter of a directory name, with its dot when it is hidden; a letter is a whole grapheme, so an
// emoji with modifiers is never cut.
func initial(dir string) string {
	if rest, hidden := strings.CutPrefix(dir, "."); hidden && rest != "" {
		return "." + firstGrapheme(rest)
	}

	return firstGrapheme(dir)
}

func firstGrapheme(text string) string {
	graphemes := uniseg.NewGraphemes(text)
	graphemes.Next()

	return graphemes.Str()
}

// reportSections adds the sections of the extensions that publish a report: goal, checkpoints, then agents.
func (b *built) reportSections(p style.Palette, in Input, width int, add func(string, []string, bool)) {
	if d := in.Live.Goal; d != nil && d.Shown() {
		b.goalTop = len(b.lines) + 2 //nolint:mnd // the header and a blank row
		rows := goalRows(p, d, width, in.HoverGoal)
		b.goalRows = len(rows)

		add(titleGoal, rows, true)
	}

	if in.Live.Checkpoints.Shown() {
		b.cpTop = len(b.lines) + 2 //nolint:mnd // the header and a blank row
		rows := checkpointRows(p, in.Live.Checkpoints, in.Now, width, in.HoverCheckpoints)
		b.cpRows = len(rows)

		add(titleCheckpoints, rows, true)
	}

	if in.Live.Agents.Shown() {
		b.agTop = len(b.lines) + 2 //nolint:mnd // the header and a blank row
		rows := agentRows(p, in.Live.Agents, in.Now, width, in.HoverAgents)
		b.agRows = len(rows)

		add(titleAgents, rows, true)
	}
}

// goalRows is the Goal section: the status dot and objective, then usage and state.
func goalRows(p style.Palette, d *goalview.Data, width int, hot bool) []string {
	token := style.FgMostSubtle

	switch d.Status {
	case "active":
		token = style.Info
	case "paused":
		token = style.Warning
	case "completed":
		token = style.Success
	case "budget-exhausted":
		token = style.Error
	default:
	}

	status := d.Status
	if d.StopReason != "" && d.StopReason != d.Status {
		status += " " + style.DetailSeparator + " " + d.StopReason
	}

	usage := fmt.Sprintf("%d/%d %s %s/%s", d.Turns, d.MaxTurns, style.DetailSeparator,
		style.Compact(d.Tokens), style.Compact(d.MaxTokens))

	return []string{
		row{icon: p.Fg(token, style.StatusDot), title: d.Text, hot: hot}.render(p, width),
		row{title: usage, desc: status, hot: hot}.render(p, width),
	}
}

// latestCheckpoints is how many of the newest checkpoints the sidebar lists under its summary line.
const latestCheckpoints = 3

// checkpointRows is the summary line, then the newest checkpoints as "#id prompt" with their files and age.
func checkpointRows(p style.Palette, d *checkpoints.Data, now time.Time, width int, hot bool) []string {
	latest := d.Checkpoints[:min(len(d.Checkpoints), latestCheckpoints)]
	rows := make([]string, 0, 1+len(latest))
	rows = append(rows, row{title: d.Summary(), hot: hot}.render(p, width))

	for _, cp := range latest {
		desc := checkpoints.Plural(len(cp.Files), "file")
		if tools := checkpointTools(cp); tools != "" {
			desc += " " + style.DetailSeparator + " " + tools
		}

		if age := checkpoints.Age(cp.Time, now); age != "" {
			desc += " " + style.DetailSeparator + " " + age
		}

		icon := p.Fg(style.Success, style.StatusDot)
		title := "#" + strconv.Itoa(cp.ID) + " " + cp.Label
		rows = append(rows, row{icon: icon, title: title, desc: desc, hot: hot}.render(p, width))
	}

	return rows
}

// checkpointTools lists the non-edit tools that changed files in cp, once each.
func checkpointTools(cp checkpoints.Checkpoint) string {
	var tools []string
	for _, f := range cp.Files {
		if f.Tool != "" && !slices.Contains(tools, f.Tool) {
			tools = append(tools, f.Tool)
		}
	}

	return strings.Join(tools, ", ")
}

// latestRuns is how many of the newest runs the sidebar lists under its summary line.
const latestRuns = 3

// agentRows is the summary line, then the newest runs as "id task" with their time and tokens.
func agentRows(p style.Palette, d *agents.Data, now time.Time, width int, hot bool) []string {
	latest := d.Runs[:min(len(d.Runs), latestRuns)]
	rows := make([]string, 0, 1+len(latest))
	rows = append(rows, row{title: d.Summary(), hot: hot}.render(p, width))

	for _, r := range latest {
		token := style.FgMostSubtle

		switch r.Status {
		case agents.Running:
			token = style.Info
		case agents.Done:
			token = style.Success
		case agents.Failed:
			token = style.Error
		case agents.Queued:
			token = style.Warning
		default:
		}

		desc := agents.Duration(r.Elapsed(now))
		if tokens := agents.Tokens(r.Tokens); tokens != "" {
			desc = tokens + " " + style.DetailSeparator + " " + desc
		}

		rows = append(rows, row{
			icon: p.Fg(token, style.StatusDot), title: r.ID + " " + r.Description, desc: desc, hot: hot,
		}.render(p, width))
	}

	return rows
}

const (
	none     = "None"
	minRoom  = 2 // a description or extra shorter than this is dropped
	thousand = 1_000
	million  = 1_000_000
	day      = 24 * time.Hour
)

// section draws a header, `Title ───…` to width, then a blank row and the rows; no rows read None.
func section(p, lit style.Palette, title string, width int, rows []string, state sectionState) []string {
	head := p.Fg(style.FgSubtle, ansi.Truncate(title, width, style.Ellipsis))
	if state.hover {
		head = lit.FgHover(style.FgSubtle, ansi.Truncate(title, width, style.Ellipsis))
	}

	if rest := width - ansi.StringWidth(title) - 1; rest > 0 {
		head += " " + p.Fg(style.Separator, strings.Repeat(style.SectionSeparator, rest))
	}

	if state.collapsed {
		return []string{head}
	}

	if len(rows) == 0 {
		rows = []string{p.Fg(style.FgMostSubtle, none)}
	}

	return append([]string{head, ""}, rows...)
}

// sectionState is how a header is drawn: collapsed sections show their header only, and the one under the pointer
// shifts colour.
type sectionState struct{ collapsed, hover bool }

// row is one resource line: an icon, a title, then a description and extra text that give way before the title does.
type row struct {
	icon, title, desc, extra string
	hot                      bool // the pointer is over a clickable row
}

func (r row) render(p style.Palette, width int) string {
	used := 0
	if r.icon != "" {
		used = ansi.StringWidth(r.icon) + 1
	}

	extra := r.extra
	if extra != "" {
		if width-used-ansi.StringWidth(extra)-1 < minRoom {
			extra = ""
		} else {
			used += ansi.StringWidth(extra) + 1
		}
	}

	title := ansi.Truncate(r.title, max(0, width-used), style.Ellipsis)
	parts := []string{p.Fg(style.FgSubtle, title)}

	if r.hot {
		parts = []string{p.FgHover(style.FgBase, title)}
	}

	if r.desc != "" {
		if room := width - used - ansi.StringWidth(title) - 1; room >= minRoom {
			parts = append(parts, p.Fg(style.FgMoreSubtle, ansi.Truncate(r.desc, room, style.Ellipsis)))
		}
	}

	if extra != "" {
		parts = append(parts, extra)
	}

	if r.icon != "" {
		parts = append([]string{r.icon}, parts...)
	}

	return strings.Join(parts, " ")
}

func lspRows(p style.Palette, lsps []LSP, width int) []string {
	rows := make([]string, 0, len(lsps))

	for _, lsp := range lsps {
		r := row{title: lsp.Name}

		switch lsp.State {
		case "ready":
			r.icon = p.Fg(style.Success, style.StatusDot)
			r.extra = diagnostics(p, lsp)
		case "starting":
			r.icon, r.desc = p.Fg(style.Warning, style.StatusDot), "starting..."
		case "error":
			r.icon, r.desc = p.Fg(style.Error, style.StatusDot), "error"
			if lsp.Error != "" {
				r.desc += ": " + lsp.Error
			}
		default:
			r.icon, r.desc = p.Fg(style.FgMostSubtle, style.StatusDot), "idle"
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}

func diagnostics(p style.Palette, lsp LSP) string {
	var parts []string

	if lsp.Errors > 0 {
		parts = append(parts, p.Fg(style.Error, style.ErrorIcon+" "+strconv.Itoa(lsp.Errors)))
	}

	if lsp.Warnings > 0 {
		parts = append(parts, p.Fg(style.Warning, style.WarningIcon+" "+strconv.Itoa(lsp.Warnings)))
	}

	return strings.Join(parts, " ")
}

func lspErrors(lsps []LSP) int {
	total := 0
	for _, lsp := range lsps {
		total += lsp.Errors
	}

	return total
}

func mcpRows(p style.Palette, mcps []MCP, width int) []string {
	rows := make([]string, 0, len(mcps))

	for _, mcp := range mcps {
		desc := fmt.Sprintf("%d tools", mcp.Tools)
		if mcp.Tools == 1 {
			desc = "1 tool"
		}

		rows = append(rows, row{icon: p.Fg(style.Success, style.StatusDot), title: mcp.Name, desc: desc}.render(p, width))
	}

	return rows
}

func skillRows(p, lit style.Palette, skills []Skill, hover string, width int) []string {
	rows := make([]string, 0, len(skills))

	for _, skill := range skills {
		hot := hover != "" && skill.Name == hover
		pal := p

		if hot {
			pal = lit
		}

		rows = append(rows, row{
			icon: pal.Fg(style.Success, style.SkillIcon), title: skill.Name, hot: hot,
		}.render(pal, width))
	}

	return rows
}

func speedBlock(p style.Palette, s *Stats, width int, st blockState) []string {
	value := dash
	if n := len(s.Speeds); n > 0 {
		value = estimate(fmt.Sprintf("%.1f", s.Speeds[n-1]), st.guess) + " tok/s"
	}

	rows := make([]string, 0, 5) //nolint:mnd // header, value and three details
	rows = append(rows, head(p, titleSpeed, st), p.Bold(style.FgBase, ansi.Truncate(value, width, "")))

	if !st.open {
		return rows
	}

	return append(
		rows,
		pair(p, "avg", fmt.Sprintf("%.1f", s.Avg)),
		pair(p, "peak", fmt.Sprintf("%.0f", s.Peak)),
		pair(p, "out", style.Compact(s.Out)),
	)
}

// Stats is the live file's "stats" object: output speed and cache figures of the session.
type Stats struct {
	Speeds     []float64 `json:"speeds,omitempty"`
	Avg        float64   `json:"avg,omitempty"`
	Peak       float64   `json:"peak,omitempty"`
	Out        int       `json:"out,omitempty"`
	CacheRead  int       `json:"read,omitempty"`
	CacheWrite int       `json:"write,omitempty"`
	NewInput   int       `json:"new,omitempty"`
	EndedAt    int64     `json:"endedAt,omitempty"`
}

const (
	dash       = style.EmDash
	barEmpty   = style.BarTrack
	columnGap  = 2
	columns    = 2                      // SPEED and CACHE
	minColumns = columns*10 + columnGap // narrower than this stacks SPEED above CACHE
)

// Titles of the usage headers that fold open.
const (
	titleSpeed = "SPEED"
	titleCache = "CACHE"
	// TitleContext is the CONTEXT header, which opens the Context overlay when clicked.
	TitleContext = "CONTEXT"
)

// spot is a clickable header inside the content: a line, and the cells it covers on it.
type spot struct {
	name     string
	line     int
	from, to int
}

// usageOptions is how the usage block draws.
type usageOptions struct {
	card  bool            // the card layout: everything open, no toggles
	guess bool            // the figures include a prediction, which shows with a "~"
	open  map[string]bool // SPEED and CACHE titles whose details show
	hover string          // title of the header under the pointer
	prune *prune.Data     // the prune report; its one line shows under the context bar when it has something
}

// usageRows is the usage block under the path: the context bar, then SPEED and CACHE side by side, or stacked when the
// sidebar is narrow.
func usageRows(
	p style.Palette, f fe.Footer, stats *Stats, now time.Time, width int, opt usageOptions,
) ([]string, []spot) {
	if stats == nil {
		stats = &Stats{}
	}

	rows, top := contextBlock(p, f, width, opt)

	rows = append(rows, "")

	// The two columns share the width exactly: the right one takes the odd cell, so both bars end where the context bar
	// ends.
	left, right := width, width

	side := width >= minColumns
	if side {
		left = (width - columnGap) / columns
		right = width - columnGap - left
	}

	speed := speedBlock(p, stats, left, blockState{
		open: opt.card || opt.open[titleSpeed], hover: opt.hover == titleSpeed, card: opt.card, guess: opt.guess,
	})
	cache := cacheBlock(p, stats, now, right, blockState{
		open: opt.card || opt.open[titleCache], hover: opt.hover == titleCache, card: opt.card,
	})

	cost := p.Fg(style.FgMostSubtle, fmt.Sprintf("$%.2f", f.UsageTotals.Cost))

	if side {
		line := len(rows)
		rows = append(rows, sideBySide(speed, cache, left)...)

		spots := slices.Concat(top, []spot{{titleSpeed, line, 0, left}, {titleCache, line, left + columnGap, width}})

		return append(rows, "", cost), spots
	}

	speedLine := len(rows)
	rows = append(rows, speed...)
	rows = append(rows, "")
	cacheLine := len(rows)
	rows = append(rows, cache...)

	spots := slices.Concat(top, []spot{{titleSpeed, speedLine, 0, width}, {titleCache, cacheLine, 0, width}})

	return append(rows, "", cost), spots
}

// Streaming is the assistant message being written, as the extension reports it while it streams: what the provider has
// counted so far, or a prediction when it has counted nothing yet.
type Streaming struct {
	// Out is the output tokens so far, and Speed the tokens per second since the message started.
	Out   int     `json:"out"`
	Speed float64 `json:"speed,omitempty"`
	// Guess marks Out and Speed as predicted from the characters streamed, not counted by the provider.
	Guess bool `json:"guess,omitempty"`
	// CacheRead and NewInput are the provider's input figures for the message, once it has given them.
	CacheRead int `json:"read,omitempty"`
	NewInput  int `json:"new,omitempty"`
}

// Guessed reports whether the figures shown are a prediction, so they carry a "~".
func (g *Streaming) Guessed() bool { return g != nil && g.Guess }

// Apply adds the message in flight to the footer's context use and to the session's stats.
func (g *Streaming) Apply(f fe.Footer, s *Stats) (fe.Footer, *Stats) {
	if g == nil || g.Out <= 0 && g.CacheRead == 0 && g.NewInput == 0 {
		return f, s
	}

	u := f.ContextUsage
	if !u.Unknown && u.ContextWindow > 0 {
		u.Tokens += g.Out
		u.Percent = float64(u.Tokens) * percentOf / float64(u.ContextWindow)
		f.ContextUsage = u
	}

	next := Stats{}
	if s != nil {
		next = *s
	}

	next.Speeds = append(append([]float64(nil), next.Speeds...), g.Speed)
	next.Out += g.Out
	next.CacheRead += g.CacheRead
	next.NewInput += g.NewInput

	if g.Speed <= 0 {
		next.Speeds = next.Speeds[:len(next.Speeds)-1]
	}

	return f, &next
}

// marks is what precedes a figure by whether it is a prediction.
var marks = map[bool]string{true: "~"} //nolint:gochecknoglobals // the two marks

// estimate marks a figure that is a prediction.
func estimate(text string, guessed bool) string { return marks[guessed] + text }

// TodoRows draws the to-do list, for the sidebar section and the To-Do overlay, with Crush's glyphs: a green check, an
// arrow for the item in progress, a bullet otherwise.
func TodoRows(p style.Palette, tasks []Task, width int) []string {
	rows := make([]string, 0, len(tasks))

	for _, task := range tasks {
		r := row{icon: p.Fg(style.FgMoreSubtle, style.TodoPending), title: task.Content}

		switch task.Status {
		case "completed":
			r.icon = p.Fg(style.Success, style.TodoDone)
		case "in_progress":
			r.icon = p.Fg(style.Primary, style.TodoInProgress)

			if task.ActiveForm != "" {
				r.title = task.ActiveForm
			}
		default:
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}
