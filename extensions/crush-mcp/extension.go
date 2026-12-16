// Package crushmcp is the crush-mcp extension of pig-crush: it manages PiG's mcp.json servers through /mcp-lsp and
// publishes the server and LSP status the frontend's MCP & LSP overlay and sidebar read.
package crushmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"

	"github.com/8-six/pig-crush/extensions/crush-mcp/internal/config"
)

// Channels and names on the event bus and in PiG.
const (
	// Channel carries the [Report] to the crush extension, which relays it into the live file.
	Channel = "pig-crush:mcp"
	// Request asks the extension to publish a fresh report.
	Request = "pig-crush:mcp:request"
	// LSPChannel carries pig-lsp's server status.
	LSPChannel = "pig-lsp:status"
	// CommandName is the slash command; PiG's own /mcp is left alone.
	CommandName = "mcp-lsp"
	// ReportTitle is the title of the overlay marker the frontend replaces with its viewer.
	ReportTitle = "MCP & LSP"
	// lspNote explains the read-only LSP status.
	lspNote = "PiG 0.9.5 has no LSP configuration API; LSP status comes from pig-lsp:status."

	overlayWidth = 68
	exposureArgs = 2
	addMinArgs   = 2
	urlAddArgs   = 3
)

// Errors returned to the user.
var (
	ErrUsage = errors.New("usage: /mcp-lsp [add [-l] <name> <command> [args...] | " +
		"add [-l] <name> --url <url> | remove|enable|disable [-l] <name> | " +
		"exposure [-l] <name> codemode|deferred|direct|hidden | reload]")
	ErrArgs = errors.New("unexpected arguments")
)

// Report is what the extension publishes on [Channel] and the crush extension writes as the live file's "mcp".
type Report struct {
	UserFile       string   `json:"userFile"`
	ProjectFile    string   `json:"projectFile"`
	ProjectTrusted bool     `json:"projectTrusted"`
	Error          string   `json:"error,omitempty"`
	Servers        []Server `json:"servers"`
	LSPs           []LSP    `json:"lsps"`
	LSPNote        string   `json:"lspNote"`
}

// Server is one merged MCP server entry.
type Server struct {
	Name        string   `json:"name"`
	Scope       string   `json:"scope"`
	Source      string   `json:"source"`
	Enabled     bool     `json:"enabled"`
	Exposure    string   `json:"exposure"`
	Tools       int      `json:"tools"`
	ToolNames   []string `json:"toolNames"`
	State       string   `json:"state"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	URL         string   `json:"url"`
	Override    bool     `json:"override"`
}

// LSP is one language server as pig-lsp reports it.
type LSP struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// app is the extension's state.
type app struct {
	mu   sync.Mutex // guards lsps
	lsps []LSP
	once sync.Once
}

func (a *app) lspList() []LSP {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]LSP{}, a.lsps...)
}

func (a *app) setLSPs(lsps []LSP) {
	a.mu.Lock()
	a.lsps = lsps
	a.mu.Unlock()
}

// options reads the agent directory and trust for ctx.
func options(ctx sdk.Context) config.Options {
	dir, _ := sdk.AgentDir()
	trusted, err := ctx.IsProjectTrusted()

	return config.Options{AgentDir: dir, Cwd: ctx.Cwd(), Trusted: err == nil && trusted}
}

// publish emits a fresh report on the event bus.
func (a *app) publish(ctx sdk.Context) {
	_ = ctx.Events().Emit(Channel, buildReport(options(ctx), mcpTools(ctx), a.lspList()))
}

// mcpTools lists every registered tool, since codemode and deferred MCP tools are registered but not active.
func mcpTools(ctx sdk.Context) []string {
	names, _ := ctx.GetActiveTools() // nil reports no tools when the session has none yet
	all, _ := ctx.GetAllTools()

	for _, t := range all {
		if strings.HasPrefix(t.Name, "mcp__") && !slices.Contains(names, t.Name) {
			names = append(names, t.Name)
		}
	}

	return names
}

// buildReport merges the user file and, when trusted, the project file with PiG's active tools and LSP status.
func buildReport(opt config.Options, active []string, lsps []LSP) Report {
	report := Report{
		UserFile: config.Path(config.User, opt), ProjectFile: config.Path(config.Project, opt),
		ProjectTrusted: opt.Trusted, Servers: []Server{}, LSPs: append([]LSP{}, lsps...), LSPNote: lspNote,
	}

	var errs []string

	user, err := config.Read(config.User, opt)
	if err != nil {
		errs = append(errs, err.Error())
	}

	var project *config.Document
	if opt.Trusted {
		project, err = config.Read(config.Project, opt)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}

	if len(errs) > 0 {
		report.Error = strings.Join(errs, "; ")
	}

	names := serverNames(user, project)

	for _, name := range names {
		report.Servers = append(report.Servers, mergeServer(name, user, project, report, active))
	}

	return report
}

func serverNames(user, project *config.Document) []string {
	seen := map[string]bool{}

	var names []string

	for _, doc := range []*config.Document{user, project} {
		if doc == nil {
			continue
		}

		for _, name := range doc.Names() {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	slices.Sort(names)

	return names
}

func mergeServer(name string, user, project *config.Document, report Report, active []string) Server {
	us, hasUser := getServer(user, name)
	ps, hasProject := getServer(project, name)

	base, scope, source, override := us, config.User, report.UserFile, false
	enabled, exposure, description := settingsOf(base)

	switch {
	case hasProject && ps.Connected():
		base, scope, source = ps, config.Project, report.ProjectFile
		enabled, exposure, description = settingsOf(base)
	case hasProject:
		override, scope, source = true, config.Project, report.ProjectFile
		enabled, exposure, description = mergedSettings(ps, enabled, exposure, description)
	case !hasUser:
		return Server{}
	default:
	}

	prefix := "mcp__" + name + "__"
	tools := []string{}

	for _, tool := range active {
		if strings.HasPrefix(tool, prefix) {
			tools = append(tools, tool[len(prefix):])
		}
	}

	slices.Sort(tools)

	state := "configured"
	if !enabled {
		state = "disabled"
	} else if len(tools) > 0 {
		state = "connected"
	}

	args := append([]string{}, base.Args...)

	return Server{
		Name: name, Scope: string(scope), Source: source, Enabled: enabled, Exposure: exposure,
		Tools: len(tools), ToolNames: tools, State: state, Description: description,
		Command: base.Command, Args: args, URL: base.URL, Override: override,
	}
}

func getServer(doc *config.Document, name string) (config.Server, bool) {
	if doc == nil {
		return config.Server{}, false
	}

	return doc.Get(name)
}

func settingsOf(s config.Server) (enabled bool, exposure, description string) {
	enabled, exposure, description = true, config.ExposureCodemode, s.Description

	if s.Enabled != nil {
		enabled = *s.Enabled
	}

	if s.Exposure != "" {
		exposure = s.Exposure
	}

	return enabled, exposure, description
}

// mergedSettings applies a project entry that only overrides enabled, exposure and description over the user ones.
func mergedSettings(ps config.Server, enabled bool, exposure, description string) (on bool, mode, desc string) {
	on, mode, desc = enabled, exposure, description

	if ps.Enabled != nil {
		on = *ps.Enabled
	}

	if ps.Exposure != "" {
		mode = ps.Exposure
	}

	if ps.Description != "" {
		desc = ps.Description
	}

	return on, mode, desc
}

// kinds of parsed /mcp-lsp requests.
type kind int

const (
	kindOpen kind = iota
	kindReload
	kindAddStdio
	kindAddHTTP
	kindRemove
	kindEnable
	kindDisable
	kindExposure
)

type request struct {
	kind     kind
	scope    config.Scope
	name     string
	command  string
	args     []string
	url      string
	exposure string
}

// parse reads the command arguments.
//
//nolint:cyclop // one switch per subcommand
func parse(raw string) (request, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return request{kind: kindOpen}, nil
	}

	sub, rest := fields[0], fields[1:]
	if sub == "reload" {
		if len(rest) > 0 {
			return request{}, fmt.Errorf("%w: reload", ErrArgs)
		}

		return request{kind: kindReload}, nil
	}

	scope := config.User
	if len(rest) > 0 && (rest[0] == "-l" || rest[0] == "--project") {
		scope, rest = config.Project, rest[1:]
	}

	switch sub {
	case "add":
		return parseAdd(scope, rest)
	case "remove":
		return parseOne(kindRemove, scope, rest)
	case "enable":
		return parseOne(kindEnable, scope, rest)
	case "disable":
		return parseOne(kindDisable, scope, rest)
	case "exposure":
		if len(rest) != exposureArgs {
			return request{}, ErrUsage
		}

		return request{kind: kindExposure, scope: scope, name: rest[0], exposure: rest[1]}, nil
	default:
		return request{}, ErrUsage
	}
}

func parseOne(k kind, scope config.Scope, rest []string) (request, error) {
	if len(rest) != 1 {
		return request{}, ErrUsage
	}

	return request{kind: k, scope: scope, name: rest[0]}, nil
}

func parseAdd(scope config.Scope, rest []string) (request, error) {
	if len(rest) < addMinArgs {
		return request{}, ErrUsage
	}

	name := rest[0]
	if rest[1] == "--url" {
		if len(rest) != urlAddArgs {
			return request{}, ErrUsage
		}

		return request{kind: kindAddHTTP, scope: scope, name: name, url: rest[2]}, nil
	}

	return request{
		kind: kindAddStdio, scope: scope, name: name, command: rest[1], args: append([]string{}, rest[2:]...),
	}, nil
}

// apply carries out a mutating request on the files.
func apply(req request, opt config.Options) error {
	return config.Edit(req.scope, opt, func(doc *config.Document) error {
		switch req.kind {
		case kindAddStdio:
			return doc.SetStdio(req.name, req.command, req.args)
		case kindAddHTTP:
			return doc.SetHTTP(req.name, req.url)
		case kindRemove:
			if !doc.Remove(req.name) {
				return fmt.Errorf("%w %q", config.ErrNotFound, req.name)
			}

			return nil
		case kindEnable, kindDisable:
			return setEnabled(doc, req, opt)
		case kindExposure:
			return setExposure(doc, req, opt)
		case kindOpen, kindReload:
			return ErrUsage
		}

		return ErrUsage
	})
}

// setEnabled flips a user entry or creates/overwrites a project override for an existing server.
func setEnabled(doc *config.Document, req request, opt config.Options) error {
	err := checkServer(doc, req, opt)
	if err != nil {
		return err
	}

	return doc.SetEnabled(req.name, req.kind == kindEnable)
}

// setExposure sets a user entry's exposure or creates/overwrites a project override.
func setExposure(doc *config.Document, req request, opt config.Options) error {
	err := checkServer(doc, req, opt)
	if err != nil {
		return err
	}

	return doc.SetExposure(req.name, req.exposure)
}

// checkServer refuses a user-scope edit of a missing server and a project override of a server no file defines.
func checkServer(doc *config.Document, req request, opt config.Options) error {
	if doc.Has(req.name) {
		return nil
	}

	if req.scope == config.Project {
		user, err := config.Read(config.User, opt)
		if err == nil && user.Has(req.name) {
			return nil
		}
	}

	return fmt.Errorf("%w %q", config.ErrNotFound, req.name)
}

// commandEnv is what /mcp-lsp needs from the host, so the command can be tested without PiG.
type commandEnv struct {
	opts    func() config.Options
	open    func() error
	notify  func(message, level string)
	reload  func() error
	publish func()
}

// runCommand handles one /mcp-lsp invocation.
func runCommand(env commandEnv, args string) error {
	req, err := parse(args)
	if err != nil {
		return err
	}

	switch req.kind {
	case kindOpen:
		if env.open != nil {
			return env.open()
		}

		if env.notify != nil {
			env.notify(ReportTitle+": run /mcp-lsp add, remove, enable, disable, exposure or reload.", "info")
		}

		return nil
	case kindReload:
		err = env.reload()
		if err != nil {
			return fmt.Errorf("reload: %w", err)
		}

		// The reload invalidates this context; the reloaded extension publishes on its session start.
		return nil
	case kindAddStdio, kindAddHTTP, kindRemove, kindEnable, kindDisable, kindExposure:
		err = apply(req, env.opts())
		if err != nil {
			return err
		}
	default:
		return ErrUsage
	}

	if env.publish != nil {
		env.publish()
	}

	return nil
}

// marker is the overlay the frontend replaces with its MCP & LSP viewer.
type marker struct{ title string }

// Render draws the title row and the close marker the frontend looks for.
func (m *marker) Render(int) []string {
	return []string{m.title, "", "esc close"}
}

// HandleInput closes on escape, enter or q.
func (m *marker) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	if tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q" {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// HandleMouse closes on a left click.
func (m *marker) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	if event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// openMarker shows the overlay marker for the frontend to adopt.
func openMarker(ctx sdk.Context) error {
	_, err := ctx.Custom(&marker{title: ReportTitle}, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(overlayWidth), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", ReportTitle, err)
	}

	return nil
}

// command serves /mcp-lsp with the host bindings.
func (a *app) command(ctx sdk.Context, args string) error {
	env := commandEnv{
		opts: func() config.Options { return options(ctx) },
		notify: func(message, level string) {
			ctx.Notify(message, level)
		},
		reload:  ctx.Reload,
		publish: func() { a.publish(ctx) },
	}
	if ctx.HasUI() && ctx.Mode() != "rpc" {
		env.open = func() error { return openMarker(ctx) }
	}

	err := runCommand(env, args)
	if err != nil {
		ctx.Notify(err.Error(), "error")
	}

	return err
}

// subscribe listens to LSP status and report requests once.
func (a *app) subscribe(ctx sdk.Context) {
	a.once.Do(func() {
		_, _ = ctx.Events().On(LSPChannel, func(ctx sdk.Context, data any) error {
			var status struct {
				Servers []LSP `json:"servers"`
			}

			raw, err := json.Marshal(data)
			if err == nil && json.Unmarshal(raw, &status) == nil {
				a.setLSPs(status.Servers)
				a.publish(ctx)
			}

			return nil
		})
		_, _ = ctx.Events().On(Request, func(ctx sdk.Context, _ any) error {
			a.publish(ctx)

			return nil
		})
	})
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-mcp")
	a := &app{}

	e.Command(CommandName, "Manage MCP servers and show LSP status", a.command)

	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.subscribe(ctx)
		a.publish(ctx)

		return nil, nil //nolint:nilnil // PiG handler
	})

	e.OnEvent(sdk.EventAgentStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.publish(ctx)

		return nil, nil //nolint:nilnil // PiG handler
	})

	for _, event := range []string{sdk.EventTurnEnd, sdk.EventAgentEnd} {
		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			a.publish(ctx)

			return nil, nil //nolint:nilnil // PiG handler
		})
	}

	return e
}
