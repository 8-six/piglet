// Package accounts chooses the Claude Code account (a Claude config directory) each PiG session runs on, from the
// "accounts" object of the global claude.json.
package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// EntryType is the custom session entry that records the profile a session started on.
const EntryType = "claude-bridge:account"

// Config is claude.json's "accounts" object.
type Config struct {
	// Default is the profile used when the workspace names none.
	Default string `json:"default,omitempty"`
	// Profiles maps a profile name to its Claude config directory ("~/" is the home directory).
	Profiles map[string]string `json:"profiles,omitempty"`
	// Workspaces maps an absolute workspace path to a profile name; the longest path containing the cwd wins. It lives
	// in the global file, never a repo's, so a cloned repo cannot pick the account.
	Workspaces map[string]string `json:"workspaces,omitempty"`
}

// Load reads the "accounts" object of the file at path; a missing file or key is an empty Config.
func Load(path string) (Config, error) {
	doc, err := readObject(path)
	if err != nil {
		return Config{}, err
	}

	var c Config

	raw, ok := doc["accounts"]
	if !ok {
		return c, nil
	}

	err = json.Unmarshal(raw, &c)
	if err != nil {
		return Config{}, fmt.Errorf("%s: accounts: %w", path, err)
	}

	return c, nil
}

// Names are the profile names, sorted.
func (c Config) Names() []string {
	names := make([]string, 0, len(c.Profiles))
	for n := range c.Profiles {
		names = append(names, n)
	}

	slices.Sort(names)

	return names
}

// Choose is the profile for a session in cwd that recorded the profile recorded ("" for a new session). A recorded
// profile wins, since its Claude Code session file lives only in that profile's directory; one since removed falls
// back, with a notice. "" means no profiles: Claude Code's own default directory.
func (c Config) Choose(cwd, recorded string) (name, notice string) {
	if recorded != "" {
		if _, ok := c.Profiles[recorded]; ok {
			return recorded, ""
		}

		notice = fmt.Sprintf("claude-bridge: this session ran on account %q, which is no longer configured", recorded)
	}

	best := ""
	for ws, n := range c.Workspaces {
		if _, ok := c.Profiles[n]; ok && within(cwd, ws) && len(ws) > len(best) {
			best, name = ws, n
		}
	}

	if best != "" {
		return name, notice
	}

	if _, ok := c.Profiles[c.Default]; ok {
		return c.Default, notice
	}

	return "", notice
}

// Dir is the profile's config directory with "~/" expanded, or "" for no profile.
func (c Config) Dir(name string) string {
	dir := c.Profiles[name]
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, rest)
		}
	}

	return dir
}

// Recorded is the profile the last EntryType entry of a session branch names, or "".
func Recorded(entries []map[string]any) string {
	for _, e := range slices.Backward(entries) {
		if e["type"] != "custom" || e["customType"] != EntryType {
			continue
		}

		if d, ok := e["data"].(map[string]any); ok {
			name, _ := d["profile"].(string)

			return name
		}
	}

	return ""
}

// SetWorkspace records name as cwd's profile in the file at to, keeping every other key of the file at from. The two
// differ only while the settings still come from the reference's older file. An empty name removes the workspace's
// choice.
func SetWorkspace(from, to, cwd, name string) error {
	doc, err := readObject(from)
	if err != nil {
		return err
	}

	c, err := Load(from)
	if err != nil {
		return err
	}

	if name != "" {
		if _, ok := c.Profiles[name]; !ok {
			return fmt.Errorf("no account %q; add it under accounts.profiles in %s", name, from)
		}
	}

	if c.Workspaces == nil {
		c.Workspaces = map[string]string{}
	}

	if name == "" {
		delete(c.Workspaces, cwd)
	} else {
		c.Workspaces[cwd] = name
	}

	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}

	doc["accounts"] = raw

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}

	tmp := to + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, to)
}

func readObject(path string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}

	if err != nil {
		return nil, err
	}

	doc := map[string]json.RawMessage{}
	if len(strings.TrimSpace(string(data))) == 0 {
		return doc, nil
	}

	err = json.Unmarshal(data, &doc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return doc, nil
}

func within(cwd, ws string) bool {
	rel, err := filepath.Rel(ws, cwd)

	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}
