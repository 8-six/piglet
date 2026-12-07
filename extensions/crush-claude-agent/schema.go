// The types of everything crush-claude-agent publishes: the quota event, the state the sidebar shows and the settings
// page. docs/claude.md describes them, and docs/quota.md is the contract of the quota event.

package crushclaudeagent

// Channels on the event bus. The crush extension relays the settings pages and the quota into the live file.
const (
	// SettingsChannel carries settings pages to the frontend.
	SettingsChannel = "pig-crush:settings"
	// SettingsRequest asks extensions to publish their settings pages again.
	SettingsRequest = "pig-crush:settings:request"
	// QuotaChannel carries one provider's quota. The contract lives in docs/quota.md.
	QuotaChannel = "pig-crush:quota"
	// RateLimitChannel carries each rate-limit event of Claude Code as it arrived, for footers and other extensions.
	RateLimitChannel = "claude-bridge:rate-limit"
	// StateChannel carries the bridge's [State]; the crush extension relays it into the live file as "claude".
	StateChannel = "pig-crush:claude"
	// StateRequest asks the extension to publish its state again.
	StateRequest = "pig-crush:claude:request"
)

// State is what the sidebar's Claude Code section shows: the plan as configured or detected from the Claude Code login
// ("" while unknown), whether fast mode is on, and the account profile of the session ("" for Claude Code's default
// login).
type State struct {
	Plan    string `json:"plan,omitempty"`
	Fast    bool   `json:"fast"`
	Account string `json:"account,omitempty"`
}

// Quota is the payload of [QuotaChannel] as docs/quota.md defines it, cut to the sections Claude Code gives: the plan,
// the windows and the windows of one model. Claude Code returns no credits, spend, history or cache figures, so those
// sections are never published. The type matches the publisher's schema in the crush extension's quota package, which
// this module cannot import.
type Quota struct {
	// Provider is the provider id as PiG names it.
	Provider string `json:"provider"`
	// Plan is the plan name as Claude Code words it, such as "Max".
	Plan string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Windows are the limits of all models, at least one.
	Windows []Window `json:"windows"`
	// Models are the limits of one model each.
	Models []ModelLimit `json:"models,omitempty"`
}

// Window is a rate limit. Used is a percent; ResetsAt is Unix seconds and Seconds its length, or 0 when unknown.
type Window struct {
	// ID identifies the window when supplied.
	ID string `json:"id,omitempty"`
	// Label names the window for display.
	Label string `json:"label"`
	// Used is the percentage of the window used.
	Used float64 `json:"used"`
	// ResetsAt is the reset time in Unix seconds, or zero when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Seconds is the window length in seconds, or zero when unknown.
	Seconds int64 `json:"seconds,omitempty"`
}

// ModelLimit is what Claude Code says about one model.
type ModelLimit struct {
	// Model names the model.
	Model string `json:"model"`
	// Windows holds the limits that apply to this model.
	Windows []Window `json:"windows,omitempty"`
}

// Tab is the settings page's schema. The frontend writes each change into File under the dotted Key (the default clears
// the key) and reads the values from File; this extension reads File when a session starts.
type Tab struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Order  int        `json:"order"`
	File   string     `json:"file"`
	Note   string     `json:"note,omitempty"`
	Groups []TabGroup `json:"groups"`
}

// TabGroup is a titled group of fields.
type TabGroup struct {
	Title  string     `json:"title"`
	Fields []TabField `json:"fields"`
}

// TabField is one setting. Type is "bool", "int", "string" or "list".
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
