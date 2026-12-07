package crush

import (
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

// contextItem is one of a category's biggest items. text is its whole text, kept out of the file: storeItemTexts saves
// it beside the live file and points Path at it.
type contextItem struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
	Path    string `json:"path,omitempty"`

	text string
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
