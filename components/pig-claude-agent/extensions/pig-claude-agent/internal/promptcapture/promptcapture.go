// Package promptcapture keeps what Pi assembled for one agent so the bridge can append only the portable parts after
// Claude Code's own preset.
package promptcapture

import (
	"sync"
)

// PiPreamble is Pi's own preamble, the first section of every prompt Pi renders for a session without a custom prompt.
const PiPreamble = "You are an expert coding assistant operating inside pi"

// PigHarnessTexts lists PiG's harness sentences that PiPreamble does not already match.
var PigHarnessTexts []string //nolint:gochecknoglobals // read-only table

// anthropicThirdPartyTriggers are both doc paths from Pi's documentation-routing line.
var anthropicThirdPartyTriggers = []string{"docs/custom-provider.md", "docs/packages.md"} //nolint:gochecknoglobals

// defaultLimit bounds the lookup keys.
const defaultLimit = 256

// ContextFile is one context file Pi loaded.
type ContextFile struct {
	Path    string
	Content string
}

// Section is a custom prompt section from systemPromptOptions.sections; Pi renders it as "<name>\ncontent\n</name>"
// after the built-in sections.
type Section struct {
	Name string
	Text string
}

// Input is what the bridge observed at one hook boundary.
type Input struct {
	Custom       string
	Append       string
	ContextFiles []ContextFile
	// Skills are Pi skill records: name, description, filePath, disableModelInvocation.
	Skills []map[string]any
	// Sections keep the SDK's insertion order.
	Sections []Section
}

// InheritedPrompt is an exact previously assembled prompt embedded in Custom at [Start, End).
type InheritedPrompt struct {
	Start, End int
	Parent     *Capture
}

// Capture is one recorded prompt with its components.
type Capture struct {
	Input

	AssembledPrompt string
	// Source is the bridge boundary that last recorded this key (before_agent_start | agent_start | turn_start).
	Source    string
	Inherited []InheritedPrompt
	// mu is the owning registry's mutex: Record updates a node in place, so projections read under it.
	mu *sync.Mutex
}

// Match is one known key sharing a prefix with an unresolved prompt.
type Match struct {
	Key            string
	FirstDivergent int
	Source         string
}

// Diagnostic is everything an unresolved prompt would otherwise lose: a
// fingerprint plus the closest matches' first divergent offsets.
type Diagnostic struct {
	SystemPrompt string
	Matches      []Match
}

// Captures holds captures keyed by the fully assembled prompt Pi sends to a provider.
type Captures struct {
	mu         sync.Mutex
	byKey      map[string]*Capture
	order      []string // oldest use first
	limit      int
	onDiagnose func(Diagnostic)
}

// NewCaptures returns a registry retaining limit lookup keys (256 when limit <= 0).
func NewCaptures(limit int, onDiagnose func(Diagnostic)) *Captures {
	if limit <= 0 {
		limit = defaultLimit
	}

	if onDiagnose == nil {
		onDiagnose = func(Diagnostic) {}
	}

	return &Captures{byKey: map[string]*Capture{}, limit: limit, onDiagnose: onDiagnose}
}

// Size is the number of retained lookup keys.
func (c *Captures) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.byKey)
}

// Record stores in under systemPrompt, updating an existing node in place so descendants keep a live reference.
func (c *Captures) Record(systemPrompt string, in Input, source string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	existing := c.byKey[systemPrompt]

	capture := existing
	if capture == nil {
		capture = &Capture{AssembledPrompt: systemPrompt, mu: &c.mu}
	}
	// The TypeScript also tells an unset custom from ""; both inherit nothing, so comparing strings changes no result.
	customChanged := existing == nil || existing.Custom != in.Custom

	capture.Custom = in.Custom
	capture.Append = in.Append
	capture.ContextFiles = append([]ContextFile(nil), in.ContextFiles...)
	capture.Skills = append([]map[string]any(nil), in.Skills...)
	// Copied, not referenced: the caller's options are a live object that later handlers mutate.
	capture.Sections = append([]Section(nil), in.Sections...)

	capture.Source = source
	if customChanged {
		capture.Inherited = c.findInheritedPrompts(systemPrompt, in.Custom)
	}

	c.touch(systemPrompt, capture)
}

// Resolve is an exact lookup only. Callers serving a query want ResolveOrDerive.
func (c *Captures) Resolve(systemPrompt string) (*Capture, bool) {
	if systemPrompt == "" {
		return nil, false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	capture, ok := c.byKey[systemPrompt]
	if ok {
		c.touch(systemPrompt, capture)
	}

	return capture, ok
}

// touch makes the key the most recently used and trims to the limit.
func (c *Captures) touch(systemPrompt string, capture *Capture) {
	if _, ok := c.byKey[systemPrompt]; ok {
		for i, k := range c.order {
			if k == systemPrompt {
				c.order = append(c.order[:i], c.order[i+1:]...)

				break
			}
		}
	}

	c.byKey[systemPrompt] = capture

	c.order = append(c.order, systemPrompt)
	for len(c.byKey) > c.limit {
		delete(c.byKey, c.order[0])
		c.order = c.order[1:]
	}
}
