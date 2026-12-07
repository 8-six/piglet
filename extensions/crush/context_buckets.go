package crush

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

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
		cat.Preview = append(cat.Preview, contextItem{
			Title: it.title, Tokens: scaled(it.tokens), Excerpt: excerpt(it.text), text: it.text,
		})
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

	return text[:cut] + rowtext.GlyphEllipsis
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
		case stats.RoleAssistant:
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
