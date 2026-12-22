package pigprune

// Channels on the event bus. The truffle-core extension relays the report and the pages into the live file.
const (
	// PruneChannel carries pruning reports to the frontend.
	PruneChannel = "truffle:prune"
	// PruneRequest asks the extension to publish its report again.
	PruneRequest = "truffle:prune:request"
)

// Report is what the extension publishes on pruneChannel and truffle-core writes as the live file's "prune"
// object (frontend/livefile.Live reads it). Tokens are PiG's estimate, characters over four.
type Report struct {
	Enabled bool `json:"enabled"` // pruning on in the settings
	Paused  bool `json:"paused"`  // /prune off

	Profile  Profile        `json:"profile"`
	Cache    Cache          `json:"cache"`
	Applied  Applied        `json:"applied"`
	Pending  Pending        `json:"pending"`
	Decision Decision       `json:"decision"`
	Requests int            `json:"requests"` // requests the extension saw
	Cap      Cap            `json:"cap"`
	Compress Compress       `json:"compress"`
	Nudge    NudgeReport    `json:"nudge"`
	Settings SettingsStatus `json:"settings"`
	Pruned   []Call         `json:"pruned,omitempty"` // the calls the last request carried as placeholders, oldest first
}

// Call is one pruned tool call the restore overlay lists: Tokens is the size of its full result, Turn the user turn it
// was made in, from 1, and Target the file it read or wrote. /prune restore with its ID brings the result back.
type Call struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind"`
	Turn   int    `json:"turn"`
	Tokens int    `json:"tokens"`
}

// Profile says how the active model's cache is priced; Read and Write are multiples of the input price.
type Profile struct {
	Name        string  `json:"name"`
	Read        float64 `json:"read"`
	Write       float64 `json:"write"`
	TTLSeconds  int     `json:"ttlSeconds"`
	TTLObserved bool    `json:"ttlObserved"` // the TTL came from a response, not from the provider's default
	Known       bool    `json:"known"`       // false: the prices are guesses, so no warm prunes
}

// Cache is the cache state when the Report was made: state is "warm", "cold", "invalidated" or "unknown".
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed.
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
	FreeBatches int            `json:"freeBatches"` // applied at a free moment
	WarmBatches int            `json:"warmBatches"` // applied while warm, paying a rebuild
	RebuildCost int            `json:"rebuildCost"` // cache-write token-equivalents paid by warm applies
	NetSavings  int            `json:"netSavings"`  // total saved tokens minus rebuild cost paid
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason and the numbers it was computed from.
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

// Cap is the context cap: Active is true when the model's window is larger than MaxTokens, and Percent is Used over
// MaxTokens (above 100 until the next run end compacts).
type Cap struct {
	Enabled     bool    `json:"enabled"`
	Active      bool    `json:"active"`
	MaxTokens   int     `json:"maxTokens"`
	Window      int     `json:"window,omitempty"`
	Used        int     `json:"used,omitempty"`
	Percent     float64 `json:"percent,omitempty"`
	Compacting  bool    `json:"compacting"`
	Compactions int     `json:"compactions"` // started by the cap in this process
	PreExpiries int     `json:"preExpiries,omitempty"`
}

// Compress is the optional tool: Results counts the outputs it replaced, Queued what waits for a free moment.
type Compress struct {
	Enabled      bool `json:"enabled"`
	Results      int  `json:"results"`
	Queued       int  `json:"queued"`
	QueuedTokens int  `json:"queuedTokens"`
}

// NudgeReport is the compression nudge state: how many were placed and the last one's context tokens and time.
type NudgeReport struct {
	Count      int   `json:"count"`
	LastTokens int   `json:"lastTokens,omitempty"`
	LastAt     int64 `json:"lastAt,omitempty"`
}

// SettingsStatus lists the pruning settings validation errors and unknown keys, empty when the files are clean.
type SettingsStatus struct {
	Errors      []string `json:"errors,omitempty"`
	UnknownKeys []string `json:"unknownKeys,omitempty"`
}
