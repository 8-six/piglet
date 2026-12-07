// The types of everything crush-cache-aware-prune publishes: the report event, the live-file "prune" object and the
// settings page. docs/prune.md describes them.

package crushcacheawareprune

// Channels on the event bus. The crush extension relays the report and the pages into the live file.
const (
	// PruneChannel carries pruning reports to the frontend.
	PruneChannel = "pig-crush:prune"
	// PruneRequest asks the extension to publish its report again.
	PruneRequest = "pig-crush:prune:request"
	// SettingsChannel carries the extension’s settings page.
	SettingsChannel = "pig-crush:settings"
	// SettingsRequest asks the extension to publish its settings page again.
	SettingsRequest = "pig-crush:settings:request"
)

// Report is what the extension publishes on pruneChannel and the crush extension writes as the live file's "prune"
// object (frontend/sidebar.Live reads it). Tokens are PiG's estimate, characters over four.
type Report struct {
	Enabled bool `json:"enabled"` // pruning on in the settings
	Paused  bool `json:"paused"`  // /prune off

	Profile  Profile  `json:"profile"`
	Cache    Cache    `json:"cache"`
	Applied  Applied  `json:"applied"`
	Pending  Pending  `json:"pending"`
	Decision Decision `json:"decision"`
	Requests int      `json:"requests"` // requests the extension saw
	Cap      Cap      `json:"cap"`
	Compress Compress `json:"compress"`
	Pruned   []Call   `json:"pruned,omitempty"` // the calls the last request carried as placeholders, oldest first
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
// LastResponseAt is Unix milliseconds, so a viewer can age the state itself.
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed. Tokens are summed over every request (token-requests); LastRequest is what the last
// request did not carry. ByKind is token-requests by "duplicate", "superseded", "failed" or "compress", and Results the
// count of applied prunes by kind.
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
	FreeBatches int            `json:"freeBatches"` // applied at a free moment
	WarmBatches int            `json:"warmBatches"` // applied while warm, paying a rebuild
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
}

// Compress is the optional tool: Results counts the outputs it replaced.
type Compress struct {
	Enabled bool `json:"enabled"`
	Results int  `json:"results"`
}

// Tab is the page's schema. The frontend writes each change into File under the dotted Key (the default clears the key)
// and reads the values from File; this extension reads File on the next request.
type Tab struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Order int    `json:"order"`
	File  string `json:"file"`
	Note  string `json:"note,omitempty"`
	// Project is a workspace file whose keys win over File's; the page shows those values, marked, and still writes
	// File.
	Project string     `json:"project,omitempty"`
	Groups  []TabGroup `json:"groups"`
}

// TabGroup is a titled group of fields.
type TabGroup struct {
	Title  string     `json:"title"`
	Fields []TabField `json:"fields"`
}

// TabField is one setting. Type is "bool", "int" or "list" (a JSON array of strings, typed as comma separated text).
type TabField struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Help    string `json:"help"`
	Type    string `json:"type"`
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
	Step    int    `json:"step,omitempty"`
	Default any    `json:"default"`
}
