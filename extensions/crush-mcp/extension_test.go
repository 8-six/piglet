package crushmcp

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-mcp/internal/config"
)

const (
	testDocs = "docs"
	testNpx  = "npx"
)

var errTestReload = errors.New("boom")

func TestParseCommands(t *testing.T) {
	cases := []struct {
		raw  string
		want request
	}{
		{"", request{kind: kindOpen}},
		{"reload", request{kind: kindReload}},
		{"add docs npx -y docs-mcp", request{
			kind: kindAddStdio, scope: config.User, name: testDocs, command: testNpx, args: []string{"-y", "docs-mcp"},
		}},
		{"add -l remote --url https://example.com/mcp", request{
			kind: kindAddHTTP, scope: config.Project, name: "remote", url: "https://example.com/mcp",
		}},
		{"remove --project docs", request{kind: kindRemove, scope: config.Project, name: testDocs}},
		{"enable docs", request{kind: kindEnable, scope: config.User, name: testDocs}},
		{"disable docs", request{kind: kindDisable, scope: config.User, name: testDocs}},
		{"exposure docs deferred", request{
			kind: kindExposure, scope: config.User, name: testDocs, exposure: "deferred",
		}},
	}

	for _, tc := range cases {
		got, err := parse(tc.raw)
		if err != nil {
			t.Fatalf("parse(%q) error: %v", tc.raw, err)
		}

		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("parse(%q) = %+v\nwant %+v", tc.raw, got, tc.want)
		}
	}

	for _, bad := range []string{"wat", "add docs", "remove", "exposure docs loud extra", "reload now", "add docs --url"} {
		_, err := parse(bad)
		if err == nil {
			t.Errorf("parse(%q) succeeded; want error", bad)
		}
	}
}

func tempOptions(t *testing.T) config.Options {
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

	return config.Options{AgentDir: agent, Cwd: cwd, Trusted: true}
}

func TestApplyOperations(t *testing.T) {
	opt := tempOptions(t)

	reqs := []request{
		{kind: kindAddStdio, scope: config.User, name: testDocs, command: testNpx, args: []string{"-y", testDocs}},
		{kind: kindAddHTTP, scope: config.User, name: "web", url: "https://example.com/mcp"},
		{kind: kindDisable, scope: config.User, name: testDocs},
		{kind: kindExposure, scope: config.User, name: testDocs, exposure: config.ExposureDeferred},
	}

	for _, req := range reqs {
		err := apply(req, opt)
		if err != nil {
			t.Fatal(err)
		}
	}

	doc, err := config.Read(config.User, opt)
	if err != nil {
		t.Fatal(err)
	}

	docs, ok := doc.Get(testDocs)
	if !ok || docs.Command != testNpx || docs.Enabled == nil || *docs.Enabled || docs.Exposure != "deferred" {
		t.Fatalf("docs = %+v, %v", docs, ok)
	}

	err = apply(request{kind: kindEnable, scope: config.User, name: testDocs}, opt)
	if err != nil {
		t.Fatal(err)
	}

	err = apply(request{kind: kindRemove, scope: config.User, name: testDocs}, opt)
	if err != nil {
		t.Fatal(err)
	}

	err = apply(request{kind: kindRemove, scope: config.User, name: testDocs}, opt)
	if !errors.Is(err, config.ErrNotFound) {
		t.Fatalf("removing twice = %v; want ErrNotFound", err)
	}
}

func TestApplyProjectOverrideAndTrust(t *testing.T) {
	opt := tempOptions(t)

	untrusted := opt
	untrusted.Trusted = false

	err := apply(request{kind: kindAddStdio, scope: config.Project, name: "x", command: "cmd"}, untrusted)
	if !errors.Is(err, config.ErrUntrusted) {
		t.Fatalf("untrusted project write = %v", err)
	}

	err = apply(request{kind: kindAddStdio, scope: config.User, name: testDocs, command: "cmd"}, opt)
	if err != nil {
		t.Fatal(err)
	}

	err = apply(request{kind: kindDisable, scope: config.Project, name: testDocs}, opt)
	if err != nil {
		t.Fatal(err)
	}

	project, err := config.Read(config.Project, opt)
	if err != nil {
		t.Fatal(err)
	}

	s, ok := project.Get(testDocs)
	if !ok || s.Connected() || s.Enabled == nil || *s.Enabled {
		t.Fatalf("project override = %+v, %v", s, ok)
	}
}

func TestRunCommandReloadOpenAndPublish(t *testing.T) {
	opt := tempOptions(t)
	opened, published := 0, 0

	env := commandEnv{
		opts: func() config.Options { return opt },
		open: func() error {
			opened++

			return nil
		},
		reload: func() error {
			return nil
		},
		publish: func() { published++ },
	}

	err := runCommand(env, "")
	if err != nil || opened != 1 || published != 0 {
		t.Fatalf("open: err=%v opened=%d published=%d", err, opened, published)
	}

	err = runCommand(env, "reload")
	if err != nil || published != 0 {
		t.Fatalf("reload: err=%v published=%d", err, published)
	}

	env.reload = func() error { return errTestReload }

	err = runCommand(env, "reload")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("reload error = %v", err)
	}

	err = runCommand(commandEnv{opts: func() config.Options { return opt }}, "wat")
	if !errors.Is(err, ErrUsage) {
		t.Fatalf("bad command = %v", err)
	}
}

func writeDoc(t *testing.T, opt config.Options, scope config.Scope, fn func(*config.Document) error) {
	t.Helper()

	err := config.Edit(scope, opt, fn)
	if err != nil {
		t.Fatal(err)
	}
}

func TestBuildReportMergeToolsAndLSPs(t *testing.T) {
	opt := tempOptions(t)
	seedReportFiles(t, opt)

	active := []string{"mcp__other__x", "mcp__shared__search", "mcp__shared__fetch", "bash"}
	lsps := []LSP{{Name: "gopls", State: "ready", Errors: 1}}

	report := buildReport(opt, active, lsps)
	if !report.ProjectTrusted || report.Error != "" || len(report.Servers) != 2 {
		t.Fatalf("report = %+v", report)
	}

	checkReportServers(t, report)

	if report.LSPNote == "" || len(report.LSPs) != 1 || report.LSPs[0].Name != "gopls" {
		t.Fatalf("lsps = %+v note = %q", report.LSPs, report.LSPNote)
	}
}

func seedReportFiles(t *testing.T, opt config.Options) {
	t.Helper()

	writeDoc(t, opt, config.User, func(d *config.Document) error {
		err := d.SetStdio(testDocs, testNpx, []string{"-y", testDocs})
		if err != nil {
			return err
		}

		return d.SetStdio("shared", "user-cmd", nil)
	})
	writeDoc(t, opt, config.Project, func(d *config.Document) error {
		err := d.SetEnabled(testDocs, false)
		if err != nil {
			return err
		}

		err = d.SetExposure(testDocs, config.ExposureHidden)
		if err != nil {
			return err
		}

		return d.SetStdio("shared", "project-cmd", []string{"arg"})
	})
}

//nolint:cyclop // checks both merged servers field by field
func checkReportServers(t *testing.T, report Report) {
	t.Helper()

	if report.Servers[0].Name != testDocs || !report.Servers[0].Override ||
		report.Servers[0].Scope != "project" || report.Servers[0].Enabled ||
		report.Servers[0].Exposure != "hidden" || report.Servers[0].Command != testNpx {
		t.Fatalf("docs = %+v", report.Servers[0])
	}

	shared := report.Servers[1]
	if shared.Name != "shared" || shared.Scope != "project" || shared.Override ||
		!shared.Enabled || shared.Exposure != "codemode" || shared.Command != "project-cmd" ||
		shared.Tools != 2 || shared.State != "connected" || strings.Join(shared.ToolNames, ",") != "fetch,search" {
		t.Fatalf("shared = %+v", shared)
	}
}

func TestBuildReportUntrustedAndMalformed(t *testing.T) {
	opt := tempOptions(t)
	seedReportFiles(t, opt)

	active := []string{"mcp__shared__search", "mcp__shared__fetch"}
	untrusted := opt
	untrusted.Trusted = false

	report := buildReport(untrusted, active, nil)
	if report.ProjectTrusted || len(report.Servers) != 2 || report.Servers[1].Command != "user-cmd" {
		t.Fatalf("untrusted report = %+v", report)
	}

	err := os.WriteFile(config.Path(config.User, opt), []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	report = buildReport(opt, nil, nil)
	if !strings.Contains(report.Error, "mcp.json") || len(report.Servers) != 2 {
		t.Fatalf("malformed report = %+v", report)
	}
}

func TestMarkerShape(t *testing.T) {
	m := &marker{title: ReportTitle}

	lines := m.Render(80)
	if len(lines) != 3 || lines[0] != ReportTitle || !strings.Contains(lines[len(lines)-1], "esc close") {
		t.Fatalf("marker lines = %#v", lines)
	}

	res, err := m.HandleInput("\x1b")
	if err != nil || !res.Done {
		t.Fatalf("HandleInput(esc) = %+v, %v", res, err)
	}
}
