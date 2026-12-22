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

// builtinFiles are the modes that exist without any user file, in `.mode` files (the format of the `.md` modes, named
// so that Markdown tools leave the frontmatter alone). A user file of the same name replaces one.
//
//go:embed builtin/*.mode
var builtinFiles embed.FS

// Dirs returns the mode directories in load order: global, then project. Later ones win.
func Dirs(agentDir, cwd string) []string {
	var dirs []string

	if agentDir != "" {
		dirs = append(dirs, filepath.Join(agentDir, "agents"))
	}

	if cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, ".agents", "agents"), filepath.Join(cwd, ".pi", "agents"))
	}

	return dirs
}

// Catalog is the merged set of modes.
type Catalog struct {
	// byKey are the modes by lower-case name.
	byKey map[string]Mode
	// order are the keys in the order the modes were first added.
	order []string
}

// Load reads the built-ins, then every `*.md` in dirs. Broken files are skipped and reported in the error.
func Load(dirs ...string) (*Catalog, error) {
	c := &Catalog{byKey: map[string]Mode{}}

	for _, m := range Builtins() {
		c.put(m)
	}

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
			err := c.loadEntry(dir, entry)
			if err != nil {
				errs = append(errs, err)
			}
		}
	}

	return c, errors.Join(errs...)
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

func (c *Catalog) loadEntry(dir string, entry fs.DirEntry) error {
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

	c.put(m)

	return nil
}
