package ccsession

import (
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"unicode/utf16"

	"golang.org/x/text/unicode/norm"
)

const maxSanitizedLength = 200

// ClaudeDir returns override, else CLAUDE_CONFIG_DIR, else ~/.claude.
func ClaudeDir(override string) string {
	if override != "" {
		return override
	}

	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}

	home, err := os.UserHomeDir()
	if err != nil {
		// HOME is unset: Node's os.homedir() then reads the passwd entry.
		u, uerr := user.Current()
		if uerr == nil {
			home = u.HomeDir
		}
	}

	return filepath.Join(home, ".claude")
}

// NormalizeProjectPath resolves symlinks and applies NFC.
func NormalizeProjectPath(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		abs, err := filepath.Abs(resolved)
		if err == nil {
			return norm.NFC.String(abs)
		}
	}

	return norm.NFC.String(p)
}

// ProjectPathToHash is Claude Code's directory name for a project path.
func ProjectPathToHash(p string) string {
	units := utf16.Encode([]rune(p))

	sanitized := make([]byte, len(units))
	for i, u := range units {
		if u < 128 && (u >= '0' && u <= '9' || u >= 'a' && u <= 'z' || u >= 'A' && u <= 'Z') {
			sanitized[i] = byte(u)
		} else {
			sanitized[i] = '-'
		}
	}

	if len(sanitized) <= maxSanitizedLength {
		return string(sanitized)
	}

	var h int32
	for _, u := range units {
		h = h<<5 - h + int32(u)
	}

	abs := int64(h)
	if abs < 0 {
		abs = -abs
	}

	return string(sanitized[:maxSanitizedLength]) + "-" + strconv.FormatInt(abs, 36)
}

// ProjectDir is <claudeDir>/projects/<hash of the normalised project path>.
func ProjectDir(claudeDir, projectPath string) string {
	return filepath.Join(ClaudeDir(claudeDir), "projects", ProjectPathToHash(NormalizeProjectPath(projectPath)))
}

// SessionPath is the session's JSONL file inside ProjectDir.
func SessionPath(claudeDir, projectPath, sessionID string) string {
	return filepath.Join(ProjectDir(claudeDir, projectPath), sessionID+".jsonl")
}
