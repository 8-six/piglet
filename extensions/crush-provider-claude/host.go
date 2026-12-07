package crushproviderclaude

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// host adapts one request's sdk.Context to bridge.Host. It is built fresh in every handler and stream call and never
// stored.
type host struct{ ctx sdk.Context }

// Notify drops the notice if the context is stale: a notice must never fail a turn.
func (h host) Notify(message, level string) {
	defer func() { _ = recover() }()

	h.ctx.Notify(message, level)
}

// SetStatus drops the status if the context is stale, as Notify does.
func (h host) SetStatus(key, text string) {
	defer func() { _ = recover() }()

	h.ctx.SetStatus(key, text)
}

// ClearStatus drops the call if the context is stale, as SetStatus does.
func (h host) ClearStatus(key string) {
	defer func() { _ = recover() }()

	h.ctx.ClearStatus(key)
}

// SessionID is the session's id.
func (h host) SessionID() (string, error) { return h.ctx.SessionManager().GetSessionID() }

// Publish emits data on the event bus channel.
func (h host) Publish(channel string, data any) error { return h.ctx.Events().Emit(channel, data) }

// Cwd is the session's working directory.
func (h host) Cwd() string { return h.ctx.Cwd() }

// AgentDir is "" outside a host, as in [newApp]; a call never fails on it.
func (h host) AgentDir() string {
	d, _ := sdk.AgentDir()

	return d
}

// ConfigDirName is "" outside a host, as AgentDir is.
func (h host) ConfigDirName() string {
	d, _ := sdk.ConfigDirName()

	return d
}

// SystemPrompt is the session's current system prompt.
func (h host) SystemPrompt() (string, error) { return h.ctx.GetSystemPrompt() }

// Mode is "" when the context is stale (the SDK panics), which no caller treats as the TUI.
func (h host) Mode() (mode string) {
	defer func() { _ = recover() }()

	return h.ctx.Mode()
}
