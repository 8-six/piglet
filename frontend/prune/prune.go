// Package prune is the crush-cache-aware-prune report as the crush extension writes it in the live file's "prune"
// object (see docs/ref/prune.md), and what the Context overlay and the sidebar draw from it: tokens saved by kind, the
// cache's age and what is left of its lifetime, the gate's verdict, the sidebar's one line and the Pruning section of
// the Context overlay.
package prune

// Data is the report. Tokens are PiG's estimate, characters over four. The zero value is no report.
type Data struct {
	Enabled  bool `json:"enabled"`
	Paused   bool `json:"paused"`
	Requests int  `json:"requests"`

	Profile  Profile  `json:"profile"`
	Cache    Cache    `json:"cache"`
	Applied  Applied  `json:"applied"`
	Pending  Pending  `json:"pending"`
	Decision Decision `json:"decision"`
	Cap      Cap      `json:"cap"`
	Compress Compress `json:"compress"`
	Pruned   []Call   `json:"pruned,omitempty"` // oldest first
}

// Call is a tool call whose result the last request carried as a placeholder. Tokens is the size of the full result,
// Turn the user turn of the call, from 1, and Target the file it read or wrote.
type Call struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind"`
	Turn   int    `json:"turn"`
	Tokens int    `json:"tokens"`
}

// Profile is how the active model's cache is priced. TTLSeconds is the cache's lifetime, 0 when unknown.
type Profile struct {
	Name       string `json:"name"`
	TTLSeconds int    `json:"ttlSeconds"`
}

// Cache is the state when the report was made: warm, cold, invalidated or unknown. LastResponseAt is Unix milliseconds.
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed. ByKind is token-requests by kind; Tokens is their sum.
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason in words.
type Decision struct {
	Apply  bool   `json:"apply"`
	Warm   bool   `json:"warm"`
	Reason string `json:"reason,omitempty"`
}

// Cap is the context cap; Percent is used over MaxTokens and may pass 100 until the next compaction.
type Cap struct {
	Enabled     bool    `json:"enabled"`
	Active      bool    `json:"active"`
	MaxTokens   int     `json:"maxTokens"`
	Used        int     `json:"used,omitempty"`
	Percent     float64 `json:"percent,omitempty"`
	Compacting  bool    `json:"compacting"`
	Compactions int     `json:"compactions"`
}

// Compress is the optional compress tool; Results counts the outputs it replaced.
type Compress struct {
	Enabled bool `json:"enabled"`
	Results int  `json:"results"`
}

// Kinds are the kinds of prune in the order they are listed, with the words the overlay uses.
//
//nolint:gochecknoglobals // fixed order and labels
var Kinds = []Kind{
	{"duplicate", "Repeated calls"},
	{"superseded", "Superseded reads"},
	{"failed", "Failed calls"},
	{"compress", "Compressed"},
}

// Kind is one kind of prune and its label.
type Kind struct{ ID, Label string }

// Shown reports whether there is anything to draw: the extension reported, so the section means something.
func (d Data) Shown() bool {
	return d.Enabled || d.Requests > 0 || d.Applied.Tokens > 0 || d.Compress.Enabled
}

// Saved is the tokens a kind saved, summed over requests.
func (d Data) Saved(kind string) int { return d.Applied.ByKind[kind] }
