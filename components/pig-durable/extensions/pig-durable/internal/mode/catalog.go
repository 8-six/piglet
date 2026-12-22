package mode

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Builtins parses the embedded modes. They are part of the binary, so a parse error is a bug.
func Builtins() []Mode {
	entries, err := fs.ReadDir(builtinFiles, "builtin")
	if err != nil {
		panic(err)
	}

	modes := make([]Mode, 0, len(entries))

	for _, entry := range entries {
		data, err := builtinFiles.ReadFile("builtin/" + entry.Name())
		if err != nil {
			panic(err)
		}

		m, err := Parse("built-in:"+entry.Name(), data)
		if err != nil {
			panic(fmt.Sprintf("pig-agents: built-in mode %s: %v", entry.Name(), err))
		}

		modes = append(modes, m)
	}

	return modes
}

// builtinFiles are the built-in modes. A user file of the same name replaces one. The .mode extension keeps Markdown
// tools off the frontmatter.
//
//go:embed builtin/*.mode
var builtinFiles embed.FS

// Dirs returns the user's mode directories and the project's, in load order. Later ones win.
func Dirs(agentDir, cwd string) (user, project []string) {
	if agentDir != "" {
		user = []string{filepath.Join(agentDir, "agents")}
	}

	if cwd != "" {
		project = []string{filepath.Join(cwd, ".agents", "agents"), filepath.Join(cwd, ".pi", "agents")}
	}

	return user, project
}

var errReplacesBuiltin = errors.New("a project cannot replace the built-in mode")

// Catalog is the merged set of modes.
type Catalog struct {
	// byKey are the modes by lower-case name.
	byKey map[string]Mode
	// order are the keys in the order the modes were first added.
	order []string
}

// Load reads the built-ins, then every `*.md` in the user's and the project's directories. A project is whatever
// repository is open, so it cannot replace a built-in: its "plan" could otherwise edit files. Broken and refused files
// are skipped and reported in the error.
func Load(user, project []string) (*Catalog, error) {
	c := &Catalog{byKey: map[string]Mode{}}
	builtin := map[string]bool{}

	for _, m := range Builtins() {
		c.put(m)
		builtin[Key(m.Name)] = true
	}

	errs := c.loadDirs(user, nil)

	return c, errors.Join(append(errs, c.loadDirs(project, builtin)...)...)
}

// Get returns an enabled mode by name.
func (c *Catalog) Get(name string) (Mode, bool) {
	m, ok := c.byKey[Key(name)]

	return m, ok && !m.Disabled
}

// All returns enabled modes sorted by name.
func (c *Catalog) All() []Mode {
	var out []Mode

	for _, key := range c.order {
		if m := c.byKey[key]; !m.Disabled {
			out = append(out, m)
		}
	}

	slices.SortFunc(out, func(a, b Mode) int { return cmp.Compare(Key(a.Name), Key(b.Name)) })

	return out
}

// Primaries returns the modes that can drive the main session, sorted by name.
func (c *Catalog) Primaries() []Mode { return c.filter(Mode.Primary) }

// Subagents returns the modes the agent tool can start, sorted by name.
func (c *Catalog) Subagents() []Mode { return c.filter(Mode.Subagent) }

// loadDirs adds the modes in dirs, except those named in protected.
func (c *Catalog) loadDirs(dirs []string, protected map[string]bool) []error {
	var errs []error

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, err)

			continue
		}

		for _, entry := range entries {
			err := c.loadEntry(dir, entry, protected)
			if err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errs
}

// filter is the enabled modes keep accepts, sorted by name.
func (c *Catalog) filter(keep func(Mode) bool) []Mode {
	var out []Mode

	for _, m := range c.All() {
		if keep(m) {
			out = append(out, m)
		}
	}

	return out
}

// put adds m, replacing a mode of the same name in place.
func (c *Catalog) put(m Mode) {
	key := Key(m.Name)
	if _, exists := c.byKey[key]; !exists {
		c.order = append(c.order, key)
	}

	c.byKey[key] = m
}

func (c *Catalog) loadEntry(dir string, entry fs.DirEntry, protected map[string]bool) error {
	if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
		return nil
	}

	path := filepath.Join(dir, entry.Name())

	data, err := os.ReadFile(path) //nolint:gosec // mode files are read from the configured directories
	if err != nil {
		return err
	}

	m, err := Parse(path, data)
	if err != nil {
		return err
	}

	if protected[Key(m.Name)] {
		return fmt.Errorf("%s: %w %q", path, errReplacesBuiltin, m.Name)
	}

	c.put(m)

	return nil
}
