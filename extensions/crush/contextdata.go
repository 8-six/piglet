package crush

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// The live file's "context" object feeds the frontend's Context overlay (frontend/contextview.Data reads it). Tokens
// are estimates scaled to PiG's own total when it has one.
const (
	previewItems = 5   // previews per category
	previewChars = 400 // characters of one excerpt
	childLimit   = 8   // sub-rows per category

	// defaultReserve is PiG's compaction reserve, the room it keeps free before it compacts.
	defaultReserve = 16384

	roleUser       = "user"
	roleToolResult = "toolResult"
)

// The ids of the categories, in the order the overlay lists them.
const (
	catSystem       = "system"
	catInstructions = "instructions"
	catSkills       = "skills"
	catBuiltin      = "builtin"
	catCustom       = "custom"
	catUser         = "user"
	catAssistant    = "assistant"
	catCalls        = "calls"
	catOutput       = "output"
	catCompacted    = "compacted"
)

// contextFile is the context window split by category.
type contextFile struct {
	Model     string `json:"model,omitempty"`
	Window    int    `json:"window"`
	Used      int    `json:"used"`
	Estimated bool   `json:"estimated,omitempty"` // PiG gave no count, so Used is the sum of the estimates
	// Buffer is the room reserved for the next compaction; free space is Window - Used - Buffer.
	Buffer     int               `json:"buffer,omitempty"`
	Categories []contextCategory `json:"categories"`
}

// contextCategory is one slice of the window with its sub-rows and the biggest items for the preview page.
type contextCategory struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	Tokens   int            `json:"tokens"`
	Children []contextChild `json:"children,omitempty"`
	Preview  []contextItem  `json:"preview,omitempty"`
}

type contextChild struct {
	Label  string `json:"label"`
	Tokens int    `json:"tokens"`
}

type contextItem struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
}

// item is a thing of the prompt or the conversation that takes room, before it is capped for the file.
type item struct {
	title, text string
	tokens      int
}

// bucket gathers the items of one category.
type bucket struct {
	label  string
	items  []item
	groups map[string]int // tokens by sub-row label
}

func (b *bucket) add(title, text string, tokens int) {
	b.items = append(b.items, item{title: title, text: text, tokens: tokens})
}

func (b *bucket) group(label string, tokens int) {
	if b.groups == nil {
		b.groups = map[string]int{}
	}

	b.groups[label] += tokens
}

func (b *bucket) tokens() int {
	total := 0
	for _, it := range b.items {
		total += it.tokens
	}

	return total
}

// buildContext splits r's window into categories from the prompt and the branch.
func buildContext(r report, branch []sdk.BranchEntry) *contextFile {
	order := []string{
		catSystem, catInstructions, catSkills, catBuiltin, catCustom,
		catUser, catAssistant, catCalls, catOutput, catCompacted,
	}
	labels := map[string]string{
		catSystem: "System Prompt", catInstructions: "Instruction files", catSkills: "Skills",
		catBuiltin: "Built-in tools", catCustom: "Custom tools", catUser: "User messages",
		catAssistant: "Assistant messages", catCalls: "Tool calls", catOutput: "Tool output",
		catCompacted: "Compacted data",
	}

	buckets := map[string]*bucket{}
	for _, id := range order {
		buckets[id] = &bucket{label: labels[id]}
	}

	promptBuckets(buckets, r.Prompt)
	conversation(buckets, branch)

	fixed := 0
	for _, id := range order[:catFixed] {
		fixed += buckets[id].tokens()
	}

	file := &contextFile{Model: r.Model, Window: r.Window, Used: r.Used}
	scale := 1.0

	messages := 0
	for _, id := range order[catFixed:] {
		messages += buckets[id].tokens()
	}

	switch {
	case !r.Known:
		file.Used, file.Estimated = fixed+messages, true
	case messages > 0:
		scale = float64(max(r.Used-fixed, 0)) / float64(messages)
	default:
	}

	for i, id := range order {
		factor := 1.0
		if i >= catFixed {
			factor = scale
		}

		if cat := buckets[id].category(id, factor); cat.Tokens > 0 {
			file.Categories = append(file.Categories, cat)
		}
	}

	if r.Window > 0 {
		file.Buffer = min(defaultReserve, r.Window/reserveShare)
	}

	return file
}

const (
	catFixed     = 5 // the categories before the conversation's
	reserveShare = 8 // a window under eight reserves keeps an eighth free instead
)

// category is the bucket as the file carries it, tokens scaled by factor.
func (b *bucket) category(id string, factor float64) contextCategory {
	scaled := func(n int) int { return int(math.Round(float64(n) * factor)) }
	cat := contextCategory{ID: id, Label: b.label, Tokens: scaled(b.tokens())}

	for label, tokens := range b.groups {
		cat.Children = append(cat.Children, contextChild{Label: label, Tokens: scaled(tokens)})
	}

	slices.SortFunc(cat.Children, func(a, c contextChild) int {
		return cmp.Or(cmp.Compare(c.Tokens, a.Tokens), strings.Compare(a.Label, c.Label))
	})

	cat.Children = cat.Children[:min(len(cat.Children), childLimit)]

	items := slices.Clone(b.items)
	slices.SortStableFunc(items, func(a, c item) int { return cmp.Compare(c.tokens, a.tokens) })

	for _, it := range items[:min(len(items), previewItems)] {
		cat.Preview = append(cat.Preview, contextItem{Title: it.title, Tokens: scaled(it.tokens), Excerpt: excerpt(it.text)})
	}

	return cat
}

// excerpt is the start of text, cut on a character boundary.
func excerpt(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= previewChars {
		return text
	}

	cut := previewChars
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut] + "…"
}

// promptBuckets fills the categories that make up the request before the conversation.
func promptBuckets(buckets map[string]*bucket, p prompt) {
	system := max(estimate(p.text)-p.skillTokens-p.memory, 0)
	buckets[catSystem].add("System prompt", p.text, system)

	for _, f := range p.files {
		buckets[catInstructions].add(f.title, f.text, f.tokens)
	}

	for _, s := range p.skillItems {
		buckets[catSkills].add(s.title, s.text, s.tokens)
	}

	for _, t := range p.tools {
		if !t.Active {
			continue
		}

		id := catBuiltin
		if t.MCP || cmp.Or(t.Source, "builtin") != "builtin" {
			id = catCustom
		}

		buckets[id].add(t.Name, t.Summary, t.Tokens)
		buckets[id].group(t.Name, t.Tokens)
	}
}

// kept is the entries the next request carries and the summary of the last compaction, "" when there was none: the
// entries the compaction kept, and everything after it.
func kept(branch []sdk.BranchEntry) (live []sdk.BranchEntry, summary string) {
	for i, e := range slices.Backward(branch) {
		if e.Type != "compaction" {
			continue
		}

		start := i + 1

		for j := range i {
			if branch[j].ID != "" && branch[j].ID == e.FirstKeptEntryID {
				start = j

				break
			}
		}

		return slices.Concat(branch[start:i], branch[i+1:]), e.Content
	}

	return branch, ""
}

// conversation fills the message categories from what the next request carries.
func conversation(buckets map[string]*bucket, branch []sdk.BranchEntry) {
	live, summary := kept(branch)
	if len(live) != len(branch) || summary != "" {
		buckets[catCompacted].add("Summary", summary, estimate(summary))
	}

	for _, e := range live {
		switch e.Role {
		case roleUser:
			buckets[catUser].add("User message", e.Content, estimate(e.Content))
		case roleAssistant:
			buckets[catAssistant].add("Assistant message", e.Content, estimate(e.Content+e.Thinking))

			for _, call := range e.ToolCalls {
				buckets[catCalls].add(call.Name, call.Args, estimate(call.Name+call.Args))
			}
		case roleToolResult:
			tokens := estimate(e.Content)
			buckets[catOutput].add(e.ToolName, e.Content, tokens)
			buckets[catOutput].group(e.ToolName, tokens)
		default:
			if e.Type == "custom_message" || e.Type == "branch_summary" {
				buckets[catUser].add("Injected message", e.Content, estimate(e.Content))
			}
		}
	}
}
