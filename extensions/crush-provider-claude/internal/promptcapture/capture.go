// Package promptcapture keeps what Pi assembled for one agent so the bridge can append only the portable parts after
// Claude Code's own preset.
package promptcapture

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// PiPreamble is Pi's own preamble, the first section of every prompt Pi renders for a session without a custom prompt.
// Machine-generated, so operator text never carries it; forwarding it makes Claude Code's subscription path read the
// request as a third-party app.
const PiPreamble = "You are an expert coding assistant operating inside pi"

// PigHarnessTexts lists PiG's harness sentences that PiPreamble does not already match. PiG's preamble ("... operating
// inside pig, a coding agent harness.", internal/codingagent/prompts/coding.go) starts with PiPreamble, and its docs
// section names the same docs/custom-provider.md and docs/packages.md, so it is empty.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var PigHarnessTexts []string

// anthropicThirdPartyTriggers are both doc paths from Pi's documentation-routing line. Anthropic's subscription gate
// rejects a system prompt carrying both, while either alone passes (issues #883, #88).
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var anthropicThirdPartyTriggers = []string{"docs/custom-provider.md", "docs/packages.md"}

// defaultLimit bounds the lookup keys. It is set well above any plausible working set because the costs are lopsided: a
// capture is tens of KB, while evicting one that is still live fails the turn. The bound exists only to cap an
// extension that rebuilds the prompt every turn.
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

// Capture is one recorded prompt with its components. Record updates a node in place under the registry's mutex, so
// read a resolved capture through
// ProjectPromptCapture or CollectPromptSkills, which take it.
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

// Captures holds captures keyed by the fully assembled prompt Pi sends to a provider. A sub-agent's override embeds its
// parent's assembled prompt verbatim; linking exact prior keys recovers the inheritance graph without recognising Pi
// prose.
type Captures struct {
	mu         sync.Mutex
	byKey      map[string]*Capture
	order      []string // oldest use first
	limit      int
	onDiagnose func(Diagnostic)
}

// NewCaptures returns a registry retaining limit lookup keys (256 when limit <= 0). onDiagnose receives the data of a
// failed resolution; it may be nil.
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

// touch makes the key the most recently used and trims to the limit. Recency is by use, not just by record: a parent
// records once and then only resolves. Trimming here covers revived keys that were not in the map. Callers hold c.mu.
//
//nolint:funcorder // the helper stays next to its caller, as in the reference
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

// ResolveOrDerive returns the capture to project for one query. An exact key is the normal case. A prompt that only
// embeds known prompts resolves to a transient descendant over the whole prompt, so the text around the embedded
// captures is carried through. It returns (nil, nil) for an empty prompt and an error when a prompt can be accounted
// for by neither route: handing Claude Code a turn with none of the user's context would silently discard policy the
// user wrote down.
func (c *Captures) ResolveOrDerive(systemPrompt string) (*Capture, error) {
	if systemPrompt == "" {
		//nolint:nilnil // nil means there is nothing to return, and the callers check for it
		return nil, nil
	}

	capture, diagnostic, err := c.resolveOrDerive(systemPrompt)
	if diagnostic != nil {
		// Outside c.mu: the callback may do slow I/O, or resolve and project itself.
		c.onDiagnose(*diagnostic)
	}

	return capture, err
}

//nolint:funlen,gocognit,revive // port of the reference; its control flow and names stay comparable
func (c *Captures) resolveOrDerive(systemPrompt string) (*Capture, *Diagnostic, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if exact, ok := c.byKey[systemPrompt]; ok {
		c.touch(systemPrompt, exact)

		return exact, nil, nil
	}

	// A capture outlives its lookup key: eviction drops the key while inheritance edges keep the node alive; touching
	// it puts the key back.
	for _, node := range c.reachableCaptures() {
		if node.AssembledPrompt == systemPrompt {
			c.touch(systemPrompt, node)

			return node, nil, nil
		}
	}

	// Inheritance is tried before any adoption route: a child that embeds its parent's prompt verbatim would otherwise
	// be re-keyed onto the parent's capture, dropping the child's wrapper text.
	embedded := c.findInheritedPrompts(systemPrompt, systemPrompt)
	//nolint:nestif // port of the reference; its control flow stays comparable
	if len(embedded) == 0 {
		matches := c.closestKnown(systemPrompt)
		diagnostic := &Diagnostic{SystemPrompt: systemPrompt, Matches: matches}
		// A query that is a recorded key minus its tail is the signature of pi#5581: an extension-triggered idle turn
		// skips before_agent_start.
		for _, m := range matches {
			if strings.HasPrefix(m.Key, systemPrompt) && len(m.Key) > len(systemPrompt) {
				source := m.Source
				if source == "" {
					source = "an unknown boundary"
				}

				//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
				return nil, diagnostic, fmt.Errorf("prompt-capture: this %d-char prompt is the %d-char capture recorded at "+
					"%s with its final %d chars missing. "+
					"That shape matches pi#5581: an extension-triggered idle turn (sendMessage with triggerTurn) skips "+
					"before_agent_start, "+
					"so the prompt lacks that turn's extension additions. The turn fails; the next user-typed turn resolves "+
					"normally. "+
					"Workaround: when idle, send a user message instead of triggerTurn.",
					utf16Len(systemPrompt), utf16Len(m.Key), source, utf16Len(m.Key[len(systemPrompt):]))
			}
		}

		divergent, keyLen, recorded := "?", 0, ""
		if len(matches) > 0 {
			divergent = strconv.Itoa(matches[0].FirstDivergent)

			keyLen = utf16Len(matches[0].Key)
			if matches[0].Source != "" {
				recorded = ", last recorded at " + matches[0].Source
			}
		}

		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return nil, diagnostic, fmt.Errorf("prompt-capture: no capture for this %d-char system "+
			"prompt, and it embeds none of the %d known. "+
			"Closest known match diverges at offset %s (%d-char key%s). "+
			"Claude Code would receive none of this turn's context files, skills or custom instructions. "+
			"When the divergence sits at a section's opening tag, the capture and this prompt disagree about that section — "+
			"pi's mcp_servers since pi 0.99.2, or one an extension added. "+
			"Otherwise an extension loaded after claude-bridge rewrote the system prompt from before_agent_start — "+
			"one that wraps it is fine, one that rebuilds or strips it leaves nothing to match — "+
			"or pi rebuilt the prompt outside before_agent_start (a late-registered tool or fresh resource discovery).",
			utf16Len(systemPrompt), len(c.byKey), divergent, keyLen, recorded)
	}

	// Custom is the prompt itself and the edges keep their original offsets, so projectCustom substitutes the embedded
	// captures in place.
	return &Capture{
		AssembledPrompt: systemPrompt, Input: Input{Custom: systemPrompt}, Inherited: embedded, mu: &c.mu,
	}, nil, nil
}

//nolint:staticcheck // error text kept as the reference words it
var errCyclic = errors.New("Cyclic prompt inheritance")
