// Package config reads and edits PiG's mcp.json files for the crush-mcp extension, preserving every unknown field.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Scope names the file an operation reads or writes.
type Scope string

// The scopes of an MCP server entry.
const (
	User    Scope = "user"
	Project Scope = "project"
)

// The exposure values PiG accepts; codemode is the default.
const (
	ExposureCodemode = "codemode"
	ExposureDeferred = "deferred"
	ExposureDirect   = "direct"
	ExposureHidden   = "hidden"
)

// Errors the extension reports to the user.
var (
	ErrUntrusted = errors.New("project is not trusted")
	ErrBadName   = errors.New("invalid server name (use letters, digits, _ and -)")
	ErrBadMode   = errors.New("unknown exposure (use codemode, deferred, direct or hidden)")
	ErrNotFound  = errors.New("no such server")
	ErrFormat    = errors.New("invalid mcp.json")
	ErrBadScope  = errors.New("unknown scope")
	ErrNotDir    = errors.New("not a directory")
	ErrNotFile   = errors.New("not a regular file")
	ErrNoCommand = errors.New("command is required")
	ErrNoURL     = errors.New("URL is required")
	ErrNoAgent   = errors.New("agent directory is unknown")
	ErrNoCwd     = errors.New("working directory is unknown")
)

const (
	fileMode = 0o600
	dirMode  = 0o700
)

// mutex serializes read-modify-write edits of the mcp.json files.
var mutex sync.Mutex //nolint:gochecknoglobals // one process serves one agent and workspace

// Options locates the files and says whether the workspace is trusted.
type Options struct {
	AgentDir string
	Cwd      string
	Trusted  bool
}

// Server is the part of an entry the extension reads.
type Server struct {
	Command     string   `json:"command,omitempty"`
	Args        []string `json:"args,omitempty"`
	URL         string   `json:"url,omitempty"`
	Type        string   `json:"type,omitempty"`
	Enabled     *bool    `json:"enabled,omitempty"`
	Exposure    string   `json:"exposure,omitempty"`
	Description string   `json:"description,omitempty"`
}

// Connected reports whether the entry defines its own transport, replacing a user entry of the same name.
func (s Server) Connected() bool { return s.Command != "" || s.URL != "" || s.Type != "" }

// Document is one parsed mcp.json: top-level and per-server fields stay raw so every unknown key survives a write.
type Document struct {
	top     map[string]json.RawMessage
	servers map[string]map[string]json.RawMessage
}

// Path is the file of scope.
func Path(scope Scope, opt Options) string {
	if scope == Project {
		return filepath.Join(opt.Cwd, ".pig", "mcp.json")
	}

	return filepath.Join(opt.AgentDir, "mcp.json")
}

// location is the root directory and relative path of scope.
func location(scope Scope, opt Options) (rootDir, rel string, err error) {
	switch scope {
	case User:
		if opt.AgentDir == "" {
			return "", "", ErrNoAgent
		}

		return opt.AgentDir, "mcp.json", nil
	case Project:
		if !opt.Trusted {
			return "", "", ErrUntrusted
		}

		if opt.Cwd == "" {
			return "", "", ErrNoCwd
		}

		return opt.Cwd, filepath.Join(".pig", "mcp.json"), nil
	default:
		return "", "", fmt.Errorf("%w %q", ErrBadScope, scope)
	}
}

// openRoot opens rootDir and checks the parent directories of rel are real directories.
func openRoot(rootDir, rel string) (*os.Root, error) {
	rt, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", rootDir, err)
	}

	for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
		info, statErr := rt.Lstat(dir)
		if errors.Is(statErr, fs.ErrNotExist) {
			break
		}

		if statErr != nil {
			_ = rt.Close()

			return nil, fmt.Errorf("stat %s: %w", dir, statErr)
		}

		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			_ = rt.Close()

			return nil, fmt.Errorf("%w %s", ErrNotDir, dir)
		}
	}

	info, statErr := rt.Lstat(rel)
	if statErr == nil && (info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular()) {
		_ = rt.Close()

		return nil, fmt.Errorf("%w %s", ErrNotFile, rel)
	}

	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		_ = rt.Close()

		return nil, fmt.Errorf("stat %s: %w", rel, statErr)
	}

	return rt, nil
}

// Read loads scope; a missing file is an empty document.
func Read(scope Scope, opt Options) (*Document, error) {
	rootDir, rel, err := location(scope, opt)
	if err != nil {
		return nil, err
	}

	rt, err := openRoot(rootDir, rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rt.Close() }()

	data, err := rt.ReadFile(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return &Document{top: map[string]json.RawMessage{}, servers: map[string]map[string]json.RawMessage{}}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", Path(scope, opt), err)
	}

	doc, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Path(scope, opt), err)
	}

	return doc, nil
}

// parse decodes a mcp.json object, keeping unknown top-level and server fields raw.
func parse(data []byte) (*Document, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(data, &top)
	if err != nil || top == nil {
		return nil, fmt.Errorf("%w: expected an object", ErrFormat)
	}

	doc := &Document{top: top, servers: map[string]map[string]json.RawMessage{}}

	rawServers, ok := top["mcpServers"]
	if !ok {
		return doc, nil
	}

	var servers map[string]json.RawMessage

	err = json.Unmarshal(rawServers, &servers)
	if err != nil || servers == nil {
		return nil, fmt.Errorf("%w: mcpServers must be an object", ErrFormat)
	}

	for name, raw := range servers {
		var fields map[string]json.RawMessage

		err = json.Unmarshal(raw, &fields)
		if err != nil || fields == nil {
			return nil, fmt.Errorf("%w: server %q must be an object", ErrFormat, name)
		}

		doc.servers[name] = fields
	}

	return doc, nil
}

// encode renders d as indented JSON, preserving unknown fields.
func (d *Document) encode() ([]byte, error) {
	servers := make(map[string]json.RawMessage, len(d.servers))

	for name, fields := range d.servers {
		raw, err := json.Marshal(fields)
		if err != nil {
			return nil, fmt.Errorf("encode server %q: %w", name, err)
		}

		servers[name] = raw
	}

	rawServers, err := json.Marshal(servers)
	if err != nil {
		return nil, fmt.Errorf("encode mcpServers: %w", err)
	}

	top := make(map[string]json.RawMessage, len(d.top)+1)
	maps.Copy(top, d.top)
	top["mcpServers"] = rawServers

	data, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode mcp.json: %w", err)
	}

	return append(data, '\n'), nil
}

// Write replaces scope with d atomically and refuses an untrusted project.
func Write(scope Scope, opt Options, d *Document) error {
	rootDir, rel, err := location(scope, opt)
	if err != nil {
		return err
	}

	data, err := d.encode()
	if err != nil {
		return err
	}

	rt, err := openRoot(rootDir, rel)
	if err != nil {
		return err
	}
	defer func() { _ = rt.Close() }()

	parent := filepath.Dir(rel)
	if parent != "." {
		err = ensureDir(rt, parent)
		if err != nil {
			return err
		}
	}

	var suffix [8]byte

	_, err = rand.Read(suffix[:])
	if err != nil {
		return fmt.Errorf("name a temporary file: %w", err)
	}

	tmp := rel + ".tmp-" + hex.EncodeToString(suffix[:])

	f, err := rt.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}

	err = writeSynced(f, data)
	if err == nil {
		err = rt.Rename(tmp, rel)
	}

	if err != nil {
		_ = rt.Remove(tmp) // best-effort cleanup; the temporary file may already be gone

		return fmt.Errorf("write %s: %w", Path(scope, opt), err)
	}

	syncDir(rt, parent)

	return nil
}

// ensureDir creates dir under rt with mode 0700, refusing a non-directory or symlink.
func ensureDir(rt *os.Root, dir string) error {
	info, err := rt.Lstat(dir)
	if err == nil {
		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w %s", ErrNotDir, dir)
		}

		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", dir, err)
	}

	err = rt.Mkdir(dir, dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	return nil
}

func writeSynced(f *os.File, data []byte) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(fileMode)
	}

	if err == nil {
		err = f.Sync()
	}

	closeErr := f.Close()

	if err != nil {
		return err
	}

	return closeErr
}

func syncDir(rt *os.Root, dir string) {
	d, err := rt.Open(dir)
	if err != nil {
		return
	}

	_ = d.Sync()  // best effort; the data is already written
	_ = d.Close() // nothing to do if close fails after the data is written
}

// Edit reads scope under the edit lock, applies fn and writes the result atomically.
func Edit(scope Scope, opt Options, fn func(*Document) error) error {
	mutex.Lock()
	defer mutex.Unlock()

	d, err := Read(scope, opt)
	if err != nil {
		return err
	}

	err = fn(d)
	if err != nil {
		return err
	}

	return Write(scope, opt, d)
}

// ValidName reports whether name is a valid server name.
func ValidName(name string) bool {
	if name == "" {
		return false
	}

	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}

	return true
}

// Names lists the servers sorted by name.
func (d *Document) Names() []string {
	names := make([]string, 0, len(d.servers))
	for name := range d.servers {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}

// Get decodes the entry named name.
func (d *Document) Get(name string) (Server, bool) {
	fields, ok := d.servers[name]
	if !ok {
		return Server{}, false
	}

	raw, err := json.Marshal(fields)
	if err != nil {
		return Server{}, true
	}

	var s Server

	_ = json.Unmarshal(raw, &s) // fields were decoded from valid JSON

	return s, true
}

func (d *Document) fields(name string) map[string]json.RawMessage {
	fields := d.servers[name]
	if fields == nil {
		fields = map[string]json.RawMessage{}
		d.servers[name] = fields
	}

	return fields
}

func setField(fields map[string]json.RawMessage, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}

	fields[key] = raw

	return nil
}

// SetStdio adds or replaces the transport of name with a command and its arguments, keeping unrelated fields.
func (d *Document) SetStdio(name, command string, args []string) error {
	if !ValidName(name) {
		return ErrBadName
	}

	if strings.TrimSpace(command) == "" {
		return ErrNoCommand
	}

	fields := d.fields(name)

	delete(fields, "url")

	err := setField(fields, "command", command)
	if err != nil {
		return err
	}

	if args == nil {
		args = []string{}
	}

	return setField(fields, "args", args)
}

// SetHTTP adds or replaces the transport of name with a URL, keeping unrelated fields.
func (d *Document) SetHTTP(name, rawURL string) error {
	if !ValidName(name) {
		return ErrBadName
	}

	if strings.TrimSpace(rawURL) == "" {
		return ErrNoURL
	}

	fields := d.fields(name)

	delete(fields, "command")
	delete(fields, "args")

	return setField(fields, "url", rawURL)
}

// Remove deletes name and reports whether it existed.
func (d *Document) Remove(name string) bool {
	_, ok := d.servers[name]
	delete(d.servers, name)

	return ok
}

// Has reports whether the file itself has an entry named name.
func (d *Document) Has(name string) bool {
	_, ok := d.servers[name]

	return ok
}

// SetEnabled sets enabled, creating an entry with only that field when the file has none (a project override).
func (d *Document) SetEnabled(name string, enabled bool) error {
	return setField(d.fields(name), "enabled", enabled)
}

// SetExposure sets exposure, creating an entry with only that field when the file has none (a project override).
func (d *Document) SetExposure(name, exposure string) error {
	if !slices.Contains([]string{ExposureCodemode, ExposureDeferred, ExposureDirect, ExposureHidden}, exposure) {
		return fmt.Errorf("%w: %q", ErrBadMode, exposure)
	}

	return setField(d.fields(name), "exposure", exposure)
}
