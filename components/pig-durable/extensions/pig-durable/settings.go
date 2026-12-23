package pigdurable

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
	"github.com/8-six/piglin/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	autoResumeKey   = "autoResume"
	recoveryOrder   = 68 // after the Goal page, before Background tasks
	settingsDirMode = 0o700
	settingsMode    = 0o600
)

// settingsPath is the global settings file under agentDir.
func settingsPath(agentDir string) string {
	return filepath.Join(agentDir, "pig-durable", "durable.json")
}

// readSettings is the settings file as a map, empty when there is none.
func readSettings(path string) (map[string]any, error) {
	doc := map[string]any{}

	data, err := os.ReadFile(path) //nolint:gosec // the settings file
	if errors.Is(err, fs.ErrNotExist) {
		return doc, nil
	}

	if err != nil {
		return doc, err
	}

	err = json.Unmarshal(data, &doc)
	if err != nil {
		return map[string]any{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return doc, nil
}

// autoResume reports whether interrupted work is resumed without asking. Anything unreadable means ask.
func autoResume(path string) bool {
	doc, err := readSettings(path)
	if err != nil {
		return false
	}

	on, _ := doc[autoResumeKey].(bool)

	return on
}

// saveAutoResume turns automatic resuming on, keeping the file's other keys. A broken file is left alone.
func saveAutoResume(path string) error {
	doc, err := readSettings(path)
	if err != nil {
		return err
	}

	doc[autoResumeKey] = true

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}

	err = os.MkdirAll(filepath.Dir(path), settingsDirMode)
	if err != nil {
		return err
	}

	return atomicfile.Write(path, append(data, '\n'), settingsMode)
}

// settingsPage is the Resume part of the tasks page, for the global file at path.
func settingsPage(path string) settingspage.Tab {
	return settingspage.Tab{
		ID: "pig-durable", Title: settingspage.TasksTitle, Order: recoveryOrder, File: path,
		Note: "Applies the next time a session is opened.",
		Groups: []settingspage.Group{{Title: "Resume", Fields: []settingspage.Field{{
			Key: autoResumeKey, Label: "Resume without asking", Type: "bool", Default: false,
			Help: "Resume the work a restart interrupted as soon as its session opens. Off asks first.",
		}}}},
	}
}

// announcer publishes the settings page for the frontend, and again whenever the frontend asks for the pages.
func announcer() func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, err := sdk.AgentDir()
		if err != nil || dir == "" {
			return
		}

		pages.Announce(ctx, settingsPage(settingsPath(dir)))
	}
}
