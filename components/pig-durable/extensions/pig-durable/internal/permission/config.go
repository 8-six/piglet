package permission

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is the base permission file: whether its rules apply, yolo mode and the ordered rules.
type Config struct {
	Enabled bool
	Yolo    bool
	Policy  Policy
}

// BasePolicy is Policy when Enabled, else the empty policy that allows every call.
func (c Config) BasePolicy() Policy {
	if !c.Enabled {
		return Policy{}
	}

	return c.Policy
}

// Evaluate returns the base policy's decision, turning a final ask into allow under yolo mode. A disabled file allows
// everything.
func (c Config) Evaluate(tool string, input map[string]any) Decision {
	d := c.BasePolicy().Evaluate(tool, input)
	if c.Enabled && c.Yolo && d.Action == Ask {
		d.Action = Allow
	}

	return d
}

// Path is the permission file under the agent directory.
func Path(agentDir string) string { return filepath.Join(agentDir, "pig-agents", "permissions.json") }

// Load reads the permission file at path; a missing file is the zero policy. Its format is pigpen's:
//
//	{"enabled": true, "yoloMode": false, "permission": {"*": "ask", "bash": {"*": "ask", "git status": "allow",
//	 "npm *": {"action": "deny", "reason": "Use pnpm instead"}}, "write": "deny"}}
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // truffle's own settings file
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}

	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}

	var raw struct {
		Enabled    bool            `json:"enabled"`
		Yolo       bool            `json:"yoloMode"`
		Permission json.RawMessage `json:"permission"`
	}

	err = json.Unmarshal(data, &raw)
	if err != nil {
		return Config{}, fmt.Errorf("decode %s: %w", path, err)
	}

	rules, err := parseRules(raw.Permission)
	if err != nil {
		return Config{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return Config{Enabled: raw.Enabled, Yolo: raw.Yolo, Policy: Policy{Rules: rules}}, nil
}
