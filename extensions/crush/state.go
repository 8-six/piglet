package crush

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Channels the extension listens on. pig-claude-bridge publishes plan usage and pig-lsp the language servers; with
// neither installed the live file simply has no usage and no LSPs. crush-todo is part of pig-crush.
const (
	usageChannel = "pig-claude-bridge:usage"
	lspChannel   = "pig-lsp:status"
	todoChannel  = "pig-crush:todos" // crush-todo publishes its list here
)

// liveDirMode is the mode of the live directory.
const liveDirMode = 0o750

// liveFile is what the frontend's sidebar reads (frontend/sidebar.Live); a field is added there before it is added
// here. UpdatedAt is Unix nanoseconds.
type liveFile struct {
	UpdatedAt int64      `json:"updatedAt"`
	Usage     *planUsage `json:"usage,omitempty"`
	MCPs      []mcpState `json:"mcps,omitempty"`
	LSPs      []lspState `json:"lsps,omitempty"`
	Skills    []skillRef `json:"skills,omitempty"`
	Todos     []todoItem `json:"todos,omitempty"`
	Git       *gitStatus `json:"git,omitempty"`
	Stats     *statsFile `json:"stats,omitempty"`
	Models    *modelFile `json:"models,omitempty"`
	// Context is the window's split by category for the Context overlay.
	Context *contextFile `json:"context,omitempty"`
}

// skillRef is a skill the frontend lists: its name and the SKILL.md it reads for the viewer.
type skillRef struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// todoItem is one entry of crush-todo's list; Status is pending, in_progress or completed.
type todoItem struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// planUsage is a provider's plan limits in the shape pig-claude-bridge:usage publishes.
type planUsage struct {
	Provider  string      `json:"provider"`
	Plan      string      `json:"plan,omitempty"`
	UpdatedAt int64       `json:"updatedAt"` // Unix seconds
	Limits    []planLimit `json:"limits"`
}

type planLimit struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Group       string  `json:"group"`
	Utilization float64 `json:"utilization"` // 0 to 100
	ResetsAt    int64   `json:"resetsAt,omitempty"`
}

type mcpState struct {
	Name  string `json:"name"`
	Tools int    `json:"tools"`
}

// lspState is one language server as pig-lsp reports it; State is starting, ready, error or idle.
type lspState struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// state is what the live file carries that PiG does not hold itself.
type state struct {
	mu        sync.Mutex // guards every field
	usage     *planUsage
	lsps      []lspState
	todos     []todoItem
	git       *gitStatus
	speed     speedLog
	models    []modelEntry // the registry's models, asked for again after modelsLife
	modelsAt  time.Time
	last      liveFile      // the last file built from PiG's data, which a git change republishes
	kick      chan struct{} // asks the git watcher for a run now
	stopGit   func()
	lastBytes []byte // the last file body written, without its time
	path      string
	subscribe sync.Once
}

// livePath is the live file of a session: <agentDir>/pig-crush/live/<hex of sha256(session file)[:8]>.json, the same
// path frontend/sidebar.Path reads. It is "" when either input is unknown.
func livePath(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "pig-crush", "live", hex.EncodeToString(sum[:8])+".json")
}

// listen subscribes to the event bus channels once per extension instance.
func (s *state) listen(ctx sdk.Context) {
	s.subscribe.Do(func() {
		_, _ = ctx.Events().On(usageChannel, func(ctx sdk.Context, data any) error {
			var usage planUsage
			if !decode(data, &usage) || len(usage.Limits) == 0 {
				return nil
			}

			s.mu.Lock()
			s.usage = &usage
			s.mu.Unlock()

			s.write(ctx)

			return nil
		})

		_, _ = ctx.Events().On(todoChannel, func(ctx sdk.Context, data any) error {
			var list struct {
				Todos []todoItem `json:"todos"`
			}
			if !decode(data, &list) {
				return nil
			}

			s.mu.Lock()
			s.todos = list.Todos
			s.mu.Unlock()

			s.write(ctx)

			return nil
		})

		_, _ = ctx.Events().On(lspChannel, func(ctx sdk.Context, data any) error {
			var status struct {
				Servers []lspState `json:"servers"`
			}
			if !decode(data, &status) {
				return nil
			}

			s.mu.Lock()
			s.lsps = status.Servers
			s.mu.Unlock()

			s.write(ctx)

			return nil
		})
	})
}

// decode copies an event payload, which arrives as a struct in-process and as a map over the wire, into out.
func decode(data, out any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out) == nil
}

// write publishes the live file when its content changed since the last write.
func (s *state) write(ctx sdk.Context) {
	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return
	}

	agentDir, _ := sdk.AgentDir()

	path := livePath(agentDir, *file)
	if path == "" {
		return
	}

	prompt := readPrompt(ctx)
	models := s.modelFile(ctx)

	var branchSum totals

	branch, err := ctx.GetBranch()
	if err == nil {
		branchSum, _ = branchTotals(branch)
	}

	r := report{Model: ctx.Model(), Prompt: prompt}
	r.Window, r.Used, r.Known = contextUsage(ctx)

	s.mu.Lock()
	live := liveFile{
		Usage: s.usage, LSPs: s.lsps, MCPs: prompt.mcps(), Skills: prompt.skills, Todos: s.todos, Git: s.git,
		Stats: s.speed.file(branchSum), Models: models, Context: buildContext(r, branch),
	}
	s.last = live
	s.mu.Unlock()

	err = s.publish(path, live)
	if err != nil {
		ctx.Notify(fmt.Sprintf("pig-crush: live state: %v", err), "warning")
	}
}

// publish writes live to path unless it equals the file last written there.
func (s *state) publish(path string, live liveFile) error {
	body, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	s.mu.Lock()
	if bytes.Equal(body, s.lastBytes) && s.path == path {
		s.mu.Unlock()

		return nil
	}

	s.lastBytes, s.path = body, path
	s.mu.Unlock()

	live.UpdatedAt = time.Now().UnixNano()

	return writeLive(path, live)
}

// remove deletes the live file when the session ends.
func (s *state) remove() {
	s.mu.Lock()
	stop := s.stopGit
	s.stopGit = nil
	s.mu.Unlock()

	if stop != nil {
		stop()
	}

	s.mu.Lock()
	path := s.path
	s.path, s.lastBytes = "", nil
	s.mu.Unlock()

	if path != "" {
		_ = os.Remove(path)
	}
}

// writeLive stores live at path atomically, so the reader never sees half a file.
func writeLive(path string, live liveFile) error {
	data, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	dir := filepath.Dir(path)

	err = os.MkdirAll(dir, liveDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".live-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}

	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write %s: %w", tmp.Name(), err)
	}

	err = os.Rename(tmp.Name(), path)
	if err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// tool is one tool the session knows, with what its declaration costs in the prompt.
type tool struct {
	Name, Source string
	Tokens       int
	Active, MCP  bool
	Summary      string // the start of its description
}

// prompt is what the session's prompt is made of, read from PiG.
type prompt struct {
	text        string
	tools       []tool
	skills      []skillRef
	skillTokens int
	memory      int // tokens of the context files

	files      []item // the context files, by path
	skillItems []item
}

// mcps counts the active tools of each MCP server, by name.
func (p prompt) mcps() []mcpState {
	counts := map[string]int{}

	for _, t := range p.tools {
		if t.Active && t.MCP {
			counts[mcpServer(t.Name, t.Source)]++
		}
	}

	out := make([]mcpState, 0, len(counts))
	for name, n := range counts {
		out = append(out, mcpState{Name: name, Tools: n})
	}

	slices.SortFunc(out, func(a, b mcpState) int { return strings.Compare(a.Name, b.Name) })

	return out
}

// readPrompt gathers the prompt parts from PiG; whatever PiG cannot give stays empty.
func readPrompt(ctx sdk.Context) prompt {
	var p prompt

	p.text, _ = ctx.GetSystemPrompt()

	opts, err := ctx.GetSystemPromptOptions()
	if err == nil {
		for _, skill := range opts.Skills {
			p.skills = append(p.skills, skillRef{Name: skill.Name, Path: skill.FilePath})
			tokens := estimate(skill.Name + skill.Description + skill.FilePath)
			p.skillTokens += tokens
			p.skillItems = append(p.skillItems, item{title: skill.Name, text: skill.Description, tokens: tokens})
		}

		for _, file := range opts.ContextFiles {
			tokens := estimate(file.Content)
			p.memory += tokens
			p.files = append(p.files, item{title: file.Path, text: file.Content, tokens: tokens})
		}
	}

	active, _ := ctx.GetActiveTools()
	all, _ := ctx.GetAllTools()

	for _, t := range all {
		source := t.SourceInfo.Source

		p.tools = append(p.tools, tool{
			Name: t.Name, Source: source, Active: slices.Contains(active, t.Name), MCP: isMCP(t.Name, source),
			Tokens: estimate(t.Name + t.Description + string(t.Parameters)), Summary: t.Description,
		})
	}

	return p
}

// charsPerToken is the rough size of a token.
const charsPerToken = 4

// estimate is a token count for text.
func estimate(text string) int { return (len(text) + charsPerToken - 1) / charsPerToken }

func isMCP(name, source string) bool {
	return strings.HasPrefix(name, "mcp__") || strings.Contains(strings.ToLower(source), "mcp")
}

// mcpServer is the server of a tool named "mcp__server__tool", else the tool's source.
func mcpServer(name, source string) string {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return source
	}

	server, _, _ := strings.Cut(rest, "__")

	return server
}

// watchGit follows the working tree of dir until remove: it runs git every gitInterval and when refreshGit asks, never
// more than once per gitDebounce, and republishes the live file only when the status changed. It never blocks a
// handler.
func (s *state) watchGit(dir string) {
	ctx, cancel := context.WithCancel(context.Background())
	kick := make(chan struct{}, 1)

	s.mu.Lock()
	if s.stopGit != nil {
		s.mu.Unlock()
		cancel()

		return
	}

	s.kick, s.stopGit = kick, cancel
	s.mu.Unlock()

	go func() {
		for {
			s.refreshGitNow(ctx, dir)

			select {
			case <-ctx.Done():
				return
			case <-time.After(readSettings(settingsPath()).gitInterval()):
			case <-kick:
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(gitDebounce):
			}
		}
	}()
}

// refreshGit asks the watcher for a run soon; it returns at once.
func (s *state) refreshGit() {
	s.mu.Lock()
	kick := s.kick
	s.mu.Unlock()

	select {
	case kick <- struct{}{}:
	default:
	}
}

func (s *state) refreshGitNow(ctx context.Context, dir string) {
	git := readGit(ctx, dir)

	s.mu.Lock()
	if reflect.DeepEqual(git, s.git) {
		s.mu.Unlock()

		return
	}

	s.git = git
	live, path := s.last, s.path
	live.Git = git
	s.last = live
	s.mu.Unlock()

	if path != "" {
		_ = s.publish(path, live)
	}
}
