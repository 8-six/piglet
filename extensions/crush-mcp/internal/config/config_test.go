package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func tempOptions(t *testing.T) Options {
	t.Helper()

	dir := t.TempDir()
	agent := filepath.Join(dir, "agent")
	cwd := filepath.Join(dir, "work")

	err := os.MkdirAll(agent, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.MkdirAll(cwd, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return Options{AgentDir: agent, Cwd: cwd, Trusted: true}
}

func readDoc(t *testing.T, scope Scope, opt Options) *Document {
	t.Helper()

	doc, err := Read(scope, opt)
	if err != nil {
		t.Fatal(err)
	}

	return doc
}

func editOK(t *testing.T, scope Scope, opt Options, fn func(*Document) error) {
	t.Helper()

	err := Edit(scope, opt, fn)
	if err != nil {
		t.Fatal(err)
	}
}

func TestEditPreservesUnknownFields(t *testing.T) {
	opt := tempOptions(t)
	path := Path(User, opt)
	initial := `{"autoEnableCodemode":true,"mcpServers":{"keep":{"command":"old","args":["a"],"x-extra":{"k":1}}}}`

	err := os.WriteFile(path, []byte(initial), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	editOK(t, User, opt, seedServers)

	doc := readDoc(t, User, opt)
	if got := doc.Names(); strings.Join(got, ",") != "docs,keep,remote" {
		t.Fatalf("names = %v", got)
	}

	keep, ok := doc.Get("keep")
	if !ok || keep.Command != "old" || len(keep.Args) != 1 {
		t.Fatalf("keep = %+v, %v", keep, ok)
	}

	docs, _ := doc.Get("docs")
	if docs.Enabled == nil || *docs.Enabled || docs.Exposure != ExposureDeferred {
		t.Fatalf("docs = %+v", docs)
	}

	raw, err := os.ReadFile(path) //nolint:gosec // the test's own temp file
	if err != nil {
		t.Fatal(err)
	}

	checkPreserved(t, raw)

	editOK(t, User, opt, func(d *Document) error {
		if !d.Remove("docs") {
			t.Error("Remove() = false")
		}

		return nil
	})

	if _, ok := readDoc(t, User, opt).Get("docs"); ok {
		t.Fatal("docs still present after Remove")
	}
}

func seedServers(d *Document) error {
	err := d.SetStdio("docs", "npx", []string{"-y", "docs-mcp"})
	if err != nil {
		return err
	}

	err = d.SetHTTP("remote", "https://example.com/mcp")
	if err != nil {
		return err
	}

	err = d.SetEnabled("docs", false)
	if err != nil {
		return err
	}

	return d.SetExposure("docs", ExposureDeferred)
}

func checkPreserved(t *testing.T, raw []byte) {
	t.Helper()

	var top map[string]any

	err := json.Unmarshal(raw, &top)
	if err != nil {
		t.Fatal(err)
	}

	if top["autoEnableCodemode"] != true { //nolint:revive // map lookup is any
		t.Fatalf("top-level field lost: %s", raw)
	}

	servers, ok := top["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers = %T", top["mcpServers"])
	}

	keep, ok := servers["keep"].(map[string]any)
	if !ok || keep["x-extra"] == nil {
		t.Fatalf("server field lost: %s", raw)
	}
}

func TestMalformedJSONAndBadInputs(t *testing.T) {
	opt := tempOptions(t)

	err := os.WriteFile(Path(User, opt), []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Read(User, opt)
	if !errors.Is(err, ErrFormat) {
		t.Fatalf("Read(malformed) = %v; want ErrFormat", err)
	}

	doc := &Document{top: map[string]json.RawMessage{}, servers: map[string]map[string]json.RawMessage{}}

	err = doc.SetStdio("bad name", "cmd", nil)
	if !errors.Is(err, ErrBadName) {
		t.Fatalf("SetStdio(bad name) = %v", err)
	}

	err = doc.SetHTTP("ok", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}

	err = doc.SetExposure("ok", "loud")
	if !errors.Is(err, ErrBadMode) {
		t.Fatalf("SetExposure(bad) = %v", err)
	}

	err = doc.SetEnabled("override", true)
	if err != nil || !doc.Has("override") {
		t.Fatalf("SetEnabled(override) = %v, has %v", err, doc.Has("override"))
	}
}

func TestProjectScopeNeedsTrustAndAtomicWrite(t *testing.T) {
	opt := tempOptions(t)
	opt.Trusted = false

	_, err := Read(Project, opt)
	if !errors.Is(err, ErrUntrusted) {
		t.Fatalf("Read(untrusted) = %v", err)
	}

	err = Edit(Project, opt, func(d *Document) error { return d.SetStdio("x", "cmd", nil) })
	if !errors.Is(err, ErrUntrusted) {
		t.Fatalf("Edit(untrusted) = %v", err)
	}

	opt.Trusted = true

	err = Edit(Project, opt, func(d *Document) error { return d.SetStdio("x", "cmd", nil) })
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(Path(Project, opt))
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v; want 0600", info.Mode().Perm())
	}

	dirInfo, err := os.Stat(filepath.Join(opt.Cwd, ".pig"))
	if err != nil {
		t.Fatal(err)
	}

	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v; want 0700", dirInfo.Mode().Perm())
	}
}

func TestSymlinkedProjectDirIsRefused(t *testing.T) {
	opt := tempOptions(t)
	outside := t.TempDir()

	err := os.Symlink(outside, filepath.Join(opt.Cwd, ".pig"))
	if err != nil {
		t.Fatal(err)
	}

	err = Edit(Project, opt, func(d *Document) error { return d.SetStdio("x", "cmd", nil) })
	if err == nil {
		t.Fatal("Edit through a symlinked .pig succeeded")
	}

	_, statErr := os.Stat(filepath.Join(outside, "mcp.json"))
	if !os.IsNotExist(statErr) {
		t.Fatalf("outside file created: %v", statErr)
	}
}

func TestConcurrentEditsKeepEveryServer(t *testing.T) {
	opt := tempOptions(t)

	var wg sync.WaitGroup

	for _, name := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight"} {
		wg.Go(func() {
			err := Edit(User, opt, func(d *Document) error { return d.SetStdio(name, "cmd", nil) })
			if err != nil {
				t.Errorf("Edit(%s): %v", name, err)
			}
		})
	}

	wg.Wait()

	if got := readDoc(t, User, opt).Names(); len(got) != 8 {
		t.Fatalf("names = %v; want 8 servers", got)
	}
}
