package config

import (
	"os"
	"path/filepath"
)

// StateDir is where the bridge keeps its own files: the logs and the session mirrors. It lives under pig-crush's folder
// in the agent directory.
func StateDir(agentDir string) string {
	return filepath.Join(agentDir, "pig-crush", "claude")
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
