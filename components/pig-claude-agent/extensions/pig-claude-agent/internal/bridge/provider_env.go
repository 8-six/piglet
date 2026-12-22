package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
)

func orDefault(effort string) string {
	if effort == "" {
		return "default"
	}

	return effort
}

func orNone(s string) string {
	if s == "" {
		return valueNone
	}

	return s
}

// sessionStorageVars are read by the bridge through PiG's own values to find Claude Code's session files; a child
// pointed elsewhere would resume a session the bridge never wrote.
var sessionStorageVars = []string{"CLAUDE_CONFIG_DIR", "HOME", "USERPROFILE"} //nolint:gochecknoglobals

// providerEnv is pi's per-request provider env (a stored credential's `env`, or the caller's), as NAME=value entries
// for ccproto.Options.Env; an empty value unsets.
func providerEnv(options map[string]any) ([]string, error) {
	raw := obj(options["env"])
	if len(raw) == 0 {
		return nil, nil
	}

	var storage, env []string

	for _, name := range sortedKeys(raw) {
		if slices.Contains(sessionStorageVars, strings.ToUpper(name)) {
			storage = append(storage, name)
		}

		env = append(env, name+"="+str(raw[name]))
	}

	if len(storage) > 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, fmt.Errorf(
			"claude-bridge: provider env can't set %s; the bridge reads Claude Code's session files through PiG's own values",
			strings.Join(storage, ", "),
		)
	}

	return env, nil
}

// resolveExecutable finds the Claude Code binary once per process and, on that first resolution, warns about a binary
// older than the supported minimum.
func (b *Bridge) resolveExecutable(ctx context.Context, host Host) (string, error) {
	// Single flight: concurrent first calls share one version probe.
	b.resolveMu.Lock()
	defer b.resolveMu.Unlock()

	b.mu.Lock()
	exe := b.executable
	b.mu.Unlock()

	if exe != "" {
		return exe, nil
	}

	configured := ""
	if p := b.deps.Config.Provider; p != nil && p.PathToClaudeCodeExecutable != nil {
		configured = *p.PathToClaudeCodeExecutable
	}

	exe, err := ccproto.ResolveExecutable(configured)
	if err == nil {
		var version string

		version, err = ccproto.Version(ctx, exe)

		switch {
		case err == nil:
			if ccproto.OlderThan(version, ccproto.MinVersion) {
				host.Notify(
					fmt.Sprintf(
						"Claude Code %s is older than the supported %s; update it. The bridge continues, but some behaviour may be "+
							"missing.",
						version,
						ccproto.MinVersion,
					),
					"warning",
				)
			}
		case ctx.Err() != nil:
			return "", ctx.Err()
		case !errors.Is(err, exec.ErrNotFound) && !errors.Is(err, fs.ErrNotExist):
			// A version the bridge cannot read does not stop the query; spawning reports a real failure.
			b.debugf("provider: cannot check the Claude Code version: %v", err)
			err = nil
		default:
		}
	}

	if err != nil {
		host.Notify(err.Error(), kindError)

		return "", err
	}

	b.mu.Lock()
	b.executable = exe
	b.mu.Unlock()

	return exe, nil
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}

	return fallback
}

func safeRealpath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "<failed: " + err.Error() + ">"
	}

	return r
}
