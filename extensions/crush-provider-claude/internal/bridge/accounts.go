package bridge

// pigpen addition (docs/local-changes.md): each pi session may run on its own Claude config directory (an account
// profile). The same directory is where the bridge reads and writes Claude Code's session files and the
// CLAUDE_CONFIG_DIR of the child, so the two always agree.

// SetAccountDir sets the Claude config directory of a pi session; "" uses the process's own (CLAUDE_CONFIG_DIR or
// ~/.claude).
func (b *Bridge) SetAccountDir(piSessionID, dir string) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.accountDirs == nil {
		b.accountDirs = map[string]string{}
	}

	if dir == "" {
		delete(b.accountDirs, piSessionID)

		return
	}

	b.accountDirs[piSessionID] = dir
}

// accountDir is the pi session's Claude config directory, or "" for the process's own.
func (b *Bridge) accountDir(piSessionID string) string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.accountDirs[piSessionID]
}

// accountEnv adds the session's CLAUDE_CONFIG_DIR to a child's environment.
func (b *Bridge) accountEnv(piSessionID string, env []string) []string {
	if dir := b.accountDir(piSessionID); dir != "" {
		return append(env, "CLAUDE_CONFIG_DIR="+dir)
	}

	return env
}

// SetPlan replaces the plan the usage events name, for a session on another account. The models' 1M context still
// follows the plan detected at load, since models register once.
func (b *Bridge) SetPlan(plan string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.plan = plan
}

// Plan is the plan as configured or detected, "" while unknown.
func (b *Bridge) Plan() string { return b.currentPlan() }

// currentPlan is the plan the usage events name.
func (b *Bridge) currentPlan() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.plan
}

// SwitchAccount moves a pi session to another Claude config directory at once: the session's live Claude Code is
// closed, and the next turn starts Claude Code on the new directory, where the missing transcript makes the sync import
// the session's history. "" is the process's own directory.
func (b *Bridge) SwitchAccount(piSessionID, dir string) {
	b.SetAccountDir(piSessionID, dir)
	b.closeSessionQueries(piSessionID)
}
