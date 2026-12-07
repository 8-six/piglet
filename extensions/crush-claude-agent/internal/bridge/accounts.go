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

// SetPlan replaces the plan the footer and the usage events name, for a session on another account; the usage windows
// shown belonged to the previous account and are dropped until the next request reports new ones. The models' 1M
// context still follows the plan detected at load, since models register once.
func (b *Bridge) SetPlan(host any, plan string) {
	b.mu.Lock()
	changed := b.plan != plan
	b.plan = plan

	if changed {
		b.lastUsage = ""
	}
	b.mu.Unlock()

	if changed {
		b.showStatus(host)
	}
}

// Plan is the plan as configured or detected, "" while unknown.
func (b *Bridge) Plan() string { return b.currentPlan() }

// currentPlan is the plan the footer and usage events name.
func (b *Bridge) currentPlan() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.plan
}
