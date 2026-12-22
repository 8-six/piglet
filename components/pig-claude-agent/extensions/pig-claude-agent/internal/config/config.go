// Package config loads the user-facing claude.json from truffle's folder in the agent directory, with the reference's
// claude-bridge.json as a read-only fallback.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config is claude.json.
type Config struct {
	// StartupNoticeShown is the date (YYYY-MM-DD) the one-time startup notice was shown.
	StartupNoticeShown string `json:"startupNoticeShown,omitempty"`
	// Provider is low-level Claude Agent SDK plumbing. Most users won't need it.
	Provider *ProviderConfig `json:"provider,omitempty"`
	// Problems lists the files Load could not read or parse, worded as the TypeScript's console.error; the extension
	// may not write stderr, so the bridge debug-logs them.
	Problems []string `json:"-"`
}

// ProviderConfig is the "provider" section: how Claude Code is run.
type ProviderConfig struct {
	StrictMcpConfig            *bool   `json:"strictMcpConfig,omitempty"`
	AutoMemoryEnabled          *bool   `json:"autoMemoryEnabled,omitempty"`
	PathToClaudeCodeExecutable *string `json:"pathToClaudeCodeExecutable,omitempty"`
	// Plan is the subscription tier ("pro" | "max" | "ultra" | "team" | "enterprise").
	Plan *string `json:"plan,omitempty"`
	// FastMode starts every session with Claude Code's fast mode on; /claude fast toggles it.
	FastMode *bool `json:"fastMode,omitempty"`
	// PromptCacheTTL is Claude Code's promptCacheTtl setting for the live session: "1h" or "5m".
	PromptCacheTTL *string `json:"promptCacheTtl,omitempty"`
	// LongContextExtraUsage opts into metered 1M context usage.
	LongContextExtraUsage *bool `json:"longContextExtraUsage,omitempty"`
	// ForceTwoHundredK lists model ids whose declared 1M context Claude Code does not actually serve; they are pinned
	// to the bare id at 200K.
	ForceTwoHundredK []string `json:"forceTwoHundredK,omitempty"`
}

// GlobalConfigPath is claude.json in truffle's folder of the agent directory, the file the extension writes and the
// settings page edits.
func GlobalConfigPath(agentDir string) string {
	return filepath.Join(agentDir, "pig-claude-agent", "claude.json")
}

// LegacyConfigPath is the claude-bridge.json the reference extension kept in the agent directory.
func LegacyConfigPath(agentDir string) string {
	return filepath.Join(agentDir, "claude-bridge.json")
}

// ReadPath is the file the settings are read from: [GlobalConfigPath] when it exists, else [LegacyConfigPath] when that
// exists, else [GlobalConfigPath].
func ReadPath(agentDir string) string {
	path := GlobalConfigPath(agentDir)

	_, err := os.Stat(path)
	if err == nil {
		return path
	}

	if legacy := LegacyConfigPath(agentDir); fileExists(legacy) {
		return legacy
	}

	return path
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// ClaudeCodeSettings returns the settings object handed to Claude Code; auto-memory is off unless set.
func ClaudeCodeSettings(p *ProviderConfig) map[string]any {
	enabled := false
	if p != nil && p.AutoMemoryEnabled != nil {
		enabled = *p.AutoMemoryEnabled
	}

	return map[string]any{"autoMemoryEnabled": enabled}
}

// Load reads the global file.
func Load(agentDir string) Config {
	cfg := Config{}
	path := ReadPath(agentDir)

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(path)
	if err == nil {
		err = decodeValidKeys(data, &cfg)
	}

	if err != nil && !os.IsNotExist(err) {
		cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: failed to parse %s: %v", path, err))
	}

	if cfg.Provider == nil {
		cfg.Provider = &ProviderConfig{}
	}

	return cfg
}

// StateDir is where the bridge keeps its own files: the logs and the session mirrors.
func StateDir(agentDir string) string {
	return filepath.Join(agentDir, "pig-claude-agent", "claude")
}

// DebugLogPath resolves per call so the env override can change mid-process.
func DebugLogPath(agentDir string) string {
	if p := os.Getenv("CLAUDE_BRIDGE_DEBUG_PATH"); p != "" {
		return p
	}

	return filepath.Join(StateDir(agentDir), "debug.log")
}

// DiagLogPath is the diagnostics log in the state directory.
func DiagLogPath(agentDir string) string {
	return filepath.Join(StateDir(agentDir), "diag.log")
}

// CLIDebugLogDir holds the per-invocation Claude CLI debug logs, beside the debug log.
func CLIDebugLogDir(agentDir string) string {
	return filepath.Join(filepath.Dir(DebugLogPath(agentDir)), "cc-cli-logs")
}
