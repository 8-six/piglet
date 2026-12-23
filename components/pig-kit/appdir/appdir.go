// Package appdir says where an extension keeps the files that are not settings.
//
// piglin divides its files over the XDG base directories, and its agent directory is the one for configuration. In
// plain PiG, or with PIG_HOME or PIG_CODING_AGENT_DIR set, everything stays in the agent directory.
package appdir

import (
	"os"
	"path/filepath"
)

// Data is the directory name for files worth a backup, such as transcripts.
func Data(agentDir, name string) string {
	return in(agentDir, name, "XDG_DATA_HOME", ".local/share")
}

// State is the directory name for files that outlive a run but not a machine: logs, locks, what to resume.
func State(agentDir, name string) string {
	return in(agentDir, name, "XDG_STATE_HOME", ".local/state")
}

// Cache is the directory name for files that can be made again.
func Cache(agentDir, name string) string {
	return in(agentDir, name, "XDG_CACHE_HOME", ".cache")
}

func in(agentDir, name, variable, fallback string) string {
	config := base("XDG_CONFIG_HOME", ".config")
	other := base(variable, fallback)

	if agentDir == "" || config == "" || other == "" || filepath.Clean(agentDir) != config {
		return filepath.Join(agentDir, name)
	}

	return filepath.Join(other, name)
}

// base is piglin's directory in an XDG base directory, "" without a home directory. PiG's patch
// patches/paths/xdg-directories.patch has the same rule, and both ignore a relative value, as the specification says.
func base(variable, fallback string) string {
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return filepath.Join(dir, "piglin")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return filepath.Join(home, fallback, "piglin")
}
