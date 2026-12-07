package crushcheckpoints

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

// labelRunes is the longest turn label kept from a prompt.
const (
	labelRunes = 60
	noSession  = "no-session"
)

// checkpoints is the state shared by the event and command handlers; safe for concurrent use.
type checkpoints struct {
	mu       sync.Mutex // guards the fields below
	store    *store.Store
	settings config
	failure  error // the settings error to show once, until the files change
	session  string
	label    string         // the newest prompt, which labels the next turn
	last     []byte         // the last report published
	calls    map[string]int // turn that started each running tool call, by tool call id
}

// refresh rereads the settings and opens or drops the session's store to match. It runs at the start of a session and
// of every turn, so a change on the /settings page applies from the next prompt.
func (c *checkpoints) refresh(ctx sdk.Context) {
	dir, _ := sdk.AgentDir()
	cfg, failure := loadConfig(dir, ctx.Cwd())

	id, err := ctx.GetSessionID()
	if err != nil || id == "" {
		id = noSession
	}

	c.mu.Lock()
	warn := failure != nil && (c.failure == nil || c.failure.Error() != failure.Error())
	c.failure, c.settings = failure, cfg
	openErr := c.attach(dir, ctx.Cwd(), id)
	c.mu.Unlock()

	if warn && ctx.HasUI() {
		ctx.Notify("checkpoints: "+failure.Error(), "warning")
	}

	if openErr != nil && ctx.HasUI() {
		ctx.Notify("checkpoints: "+openErr.Error(), "warning")
	}
}

// attach makes c.store match the settings and the session id: none when checkpoints are off, the session's store
// otherwise, reopened when the id changed. The caller holds mu.
func (c *checkpoints) attach(agentDir, cwd, id string) error {
	if !c.settings.Enabled {
		c.closeStore()

		return nil
	}

	if c.store != nil && c.session == id {
		return nil
	}

	c.closeStore()

	base := agentDir
	if base == "" {
		base = filepath.Join(cwd, ".pi")
	}

	dir := filepath.Join(base, "pig-crush", "checkpoints", id)

	// pigpen's pig-checkpoints kept the same store per session under the agent directory; its turns carry over once.
	var importErr error
	if agentDir != "" {
		_, importErr = store.Import(dir, filepath.Join(agentDir, "pig-checkpoints", id))
	}

	st, err := store.Open(dir, cwd)
	if err != nil {
		return errors.Join(importErr, err)
	}

	c.store, c.session = st, id
	c.calls = nil

	return importErr
}

// closeStore drops the open store and the tool calls that belonged to it. The caller holds mu.
func (c *checkpoints) closeStore() {
	if c.store != nil {
		_ = c.store.Close()
	}

	c.store, c.session, c.calls = nil, "", nil
}

// setLabel keeps the prompt that will label the next turn.
func (c *checkpoints) setLabel(prompt string) {
	c.mu.Lock()
	c.label = prompt
	c.mu.Unlock()
}

// beginTurn opens a turn labelled with the last prompt, when checkpoints are on.
func (c *checkpoints) beginTurn() {
	c.mu.Lock()
	st, label := c.store, c.label
	c.label = ""
	c.mu.Unlock()

	if st != nil {
		st.Begin(promptLine(label, labelRunes))
	}
}

// startCall remembers the turn that began the tool call, so its result lands there even after a newer turn began.
func (c *checkpoints) startCall(callID string, turn int) {
	if callID == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.calls == nil {
		c.calls = make(map[string]int)
	}

	c.calls[callID] = turn
}

// endCall is the turn that started the call; 0 (the open turn) when the call is unknown.
func (c *checkpoints) endCall(callID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	turn := c.calls[callID]
	delete(c.calls, callID)

	return turn
}

// tracked is the store when tool's changes are kept, else nil.
func (c *checkpoints) tracked(tool string) *store.Store {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !slices.Contains(c.settings.Tools, tool) {
		return nil
	}

	return c.store
}

// current is the session's store; nil when checkpoints are off.
func (c *checkpoints) current() *store.Store {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.store
}

// pathOf is the absolute path a tool call names, from input.path or input.file_path; "" when none.
func pathOf(ctx sdk.Context, data map[string]any) string {
	input, _ := data["input"].(map[string]any) //nolint:revive // no input is no path

	p, _ := input["path"].(string) //nolint:revive // no path is looked up under file_path
	if p == "" {
		p, _ = input["file_path"].(string) //nolint:revive // no path means nothing to keep
	}

	if p == "" {
		return ""
	}

	if !filepath.IsAbs(p) {
		p = filepath.Join(ctx.Cwd(), p)
	}

	return filepath.Clean(p)
}
