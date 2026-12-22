package prune

import (
	"time"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/style"
)

// Data is the report. Tokens are PiG's estimate, characters over four. The zero value is no report.
type Data struct {
	Enabled  bool `json:"enabled"`
	Paused   bool `json:"paused"`
	Requests int  `json:"requests"`

	Profile  Profile        `json:"profile"`
	Cache    Cache          `json:"cache"`
	Applied  Applied        `json:"applied"`
	Pending  Pending        `json:"pending"`
	Decision Decision       `json:"decision"`
	Cap      Cap            `json:"cap"`
	Compress Compress       `json:"compress"`
	Nudge    Nudge          `json:"nudge"`
	Settings SettingsStatus `json:"settings"`
	Pruned   []Call         `json:"pruned,omitempty"` // oldest first
}

// Call is a tool call whose result the last request carried as a placeholder.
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
	Name        string  `json:"name"`
	Read        float64 `json:"read"`
	Write       float64 `json:"write"`
	TTLSeconds  int     `json:"ttlSeconds"`
	TTLObserved bool    `json:"ttlObserved"`
	Known       bool    `json:"known"`
}

// Cache is the state when the report was made: warm, cold, invalidated or unknown. LastResponseAt is Unix milliseconds.
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed. ByKind and Tokens are PiG's token estimates; RebuildCost and NetSavings come from
// real session usage entries (cache-miss tokens and saved token-requests minus rebuild cost).
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
	RebuildCost int            `json:"rebuildCost"`
	NetSavings  int            `json:"netSavings"`
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason in words.
type Decision struct {
	Apply       bool    `json:"apply"`
	Warm        bool    `json:"warm"`
	Reason      string  `json:"reason,omitempty"`
	Horizon     int     `json:"horizon"`
	Removed     int     `json:"removed"`
	Tail        int     `json:"tail"`
	Margin      float64 `json:"margin"`
	Saving      float64 `json:"saving"`
	Rebuild     float64 `json:"rebuild"`
	RebuildCost int     `json:"rebuildCost"`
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
	PreExpiries int     `json:"preExpiries,omitempty"`
}

// Compress is the optional compress tool; Results counts the outputs it replaced.
type Compress struct {
	Enabled      bool `json:"enabled"`
	Results      int  `json:"results"`
	Queued       int  `json:"queued"`
	QueuedTokens int  `json:"queuedTokens"`
}

// Nudge is the compression nudge state.
type Nudge struct {
	Count      int   `json:"count"`
	LastTokens int   `json:"lastTokens,omitempty"`
	LastAt     int64 `json:"lastAt,omitempty"`
}

// SettingsStatus lists pruning settings validation errors and unknown keys.
type SettingsStatus struct {
	Errors      []string `json:"errors,omitempty"`
	UnknownKeys []string `json:"unknownKeys,omitempty"`
}

// Kinds are the kinds of prune in the order they are listed, with the words the overlay uses.
var Kinds = []Kind{ //nolint:gochecknoglobals // fixed labels
	{"duplicate", "Repeated calls"},
	{"superseded", "Superseded reads"},
	{"failed", "Failed calls"},
	{"compress", "Compressed"},
	{"hand", "Pruned by hand"},
}

// Kind is one kind of prune and its label.
type Kind struct{ ID, Label string }

// Shown reports whether there is anything to draw: the extension reported, so the section means something.
func (d Data) Shown() bool {
	return d.Enabled || d.Requests > 0 || d.Applied.Tokens > 0 || d.Compress.Enabled
}

// Saved is the tokens a kind saved, summed over requests.
func (d Data) Saved(kind string) int { return d.Applied.ByKind[kind] }

// Age is the time since the last response, false when none is known.
func (d Data) Age(now time.Time) (time.Duration, bool) {
	if d.Cache.LastResponseAt <= 0 {
		return 0, false
	}

	return max(now.Sub(time.UnixMilli(d.Cache.LastResponseAt)), 0), true
}

// CacheLine is the cache state with its age and what is left of its lifetime: "warm · 2m 10s old · 2m 50s left".
func (d Data) CacheLine(now time.Time) string {
	state := d.Cache.State
	if state == "" {
		state = "unknown"
	}

	age, ok := d.Age(now)
	if !ok {
		return state
	}

	ttl := time.Duration(d.Profile.TTLSeconds) * time.Second
	if ttl <= 0 {
		return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old"
	}

	left := ttl - age
	if left > 0 {
		return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old " +
			style.DetailSeparator + " " + format.Duration(left) + " left"
	}

	if state == "warm" {
		state = "cold"
	}

	return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old"
}
