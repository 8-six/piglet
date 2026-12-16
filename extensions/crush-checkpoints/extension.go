// Package crushcheckpoints is the crush-checkpoints extension of pig-crush: file checkpoints: it keeps the content of
// every file the agent's edit and write tools change, grouped by prompt, so undo puts the files of the last prompt back
// and redo reapplies them.
package crushcheckpoints

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

const (
	tokenDim   = "dim"
	tokenOK    = "success"
	tokenTitle = "accent"
	maxCardRow = 8 // files listed in a block before "and n more"
	cardIcon   = "✓"
	cardTitle  = "Checkpoints"
	cardPad    = "  "   // the chat's card column, where tool card headers start
	cardIndent = "    " // a card body's column, two cells in from its header
)

// messageRenderer draws the message that tells the model about an undo, a redo or a restore as a compact block: a
// header like a tool's (a check, the title and what happened), then the files, dim.
func messageRenderer(ctx sdk.Context, message map[string]any, _ sdk.MessageRenderOptions, _ int) ([]string, error) {
	details, _ := message["details"].(map[string]any)
	if details == nil {
		content, _ := message["content"].(string)

		return strings.Split(content, "\n"), nil
	}

	verb, _ := details["verb"].(string)

	return cardRows(painter(ctx), verb, stringsOf(details["turns"]), stringsOf(details["files"])), nil
}

// cardRows is the block: "✓ Checkpoints Undid #3 label", then one row per file, indented.
func cardRows(paint func(token, text string) string, verb string, turns, files []string) []string {
	what := strings.TrimSpace(verb + " " + strings.Join(turns, "; "))
	rows := []string{"", cardPad + paint(tokenOK, cardIcon) + " " + paint(tokenTitle, pageTitle) + " " + what}

	for i, file := range files {
		if i == maxCardRow {
			rows = append(rows, cardIndent+paint(tokenDim, fmt.Sprintf("and %d more", len(files)-i)))

			break
		}

		rows = append(rows, cardIndent+paint(tokenDim, file))
	}

	return rows
}

// stringsOf is a JSON array of strings, as it arrives from the host.
func stringsOf(v any) []string {
	items, _ := v.([]any)

	out := make([]string, 0, len(items))

	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}

	return out
}

// painter colours with the active theme; without a UI text stays plain.
func painter(ctx sdk.Context) func(token, text string) string {
	if !ctx.HasUI() {
		return func(_, text string) string { return text }
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		return theme.Fg(token, text)
	}
}

func forceCompletions(prefix string) ([]sdk.AutocompleteItem, error) {
	return completionItems(store.ForceCompletions(prefix)), nil
}

func restoreCompletions(c *checkpoints) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		var turns []store.TurnInfo
		if st := c.current(); st != nil {
			turns = st.Summary().Turns
		}

		return completionItems(store.RestoreCompletions(prefix, turns)), nil
	}
}

func completionItems(options []store.Completion) []sdk.AutocompleteItem {
	items := make([]sdk.AutocompleteItem, 0, len(options))
	for _, option := range options {
		items = append(items, sdk.AutocompleteItem{Value: option.Value, Description: option.Description})
	}

	return items
}

// Help lines of the commands.
const (
	undoDescription    = "Restore the files the last prompt changed (undo force skips the changed-since check)"
	redoDescription    = "Reapply the last undo (redo force skips the changed-since check)"
	restoreDescription = "Restore the files as they were before checkpoint N, undoing every newer prompt too"
	forceWord          = "force"
)

// terminal is what a restore needs from the host: the user, the workspace and the model.
type terminal interface {
	HasUI() bool
	Cwd() string
	Notify(message, level string)
	Confirm(title, message string) (any, error)
	SendMessage(customType, content string, display bool, opts sdk.SendMessageOptions) error
}

// restoration is what an undo, a redo or a restore changed, for the notice and the compact block.
type restoration struct {
	verb    string // Undid, Redid or Restored
	command string // the command the user ran
	turns   []store.Turn
	files   []string // the changed files, relative to the workspace
}

// run is an operation of the store: it returns the turns it restored.
type run func(force bool) ([]store.Turn, []store.Conflict, error)

func undoCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		return c.restoreAndPublish(ctx, "Undid", "/"+UndoCommand, args, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return one(st.Undo(force)) }
		})
	}
}

func redoCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		return c.restoreAndPublish(ctx, "Redid", "/"+RedoCommand, args, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return one(st.Redo(force)) }
		})
	}
}

func restoreCommand(c *checkpoints) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		id, rest, _ := strings.Cut(strings.TrimSpace(args), " ")

		n, err := strconv.Atoi(strings.TrimPrefix(id, "#"))
		if err != nil {
			return fmt.Errorf("restore needs a checkpoint number, got %q", id) //nolint:err113 // shown to the user
		}

		return c.restoreAndPublish(ctx, "Restored", "/"+RestoreCommand+" "+id, rest, func(st *store.Store) run {
			return func(force bool) ([]store.Turn, []store.Conflict, error) { return st.UndoTo(n, force) }
		})
	}
}

// restoreAndPublish runs [checkpoints.restore] and then publishes the report, whatever the outcome.
func (c *checkpoints) restoreAndPublish(
	ctx sdk.Context, verb, command, args string, op func(*store.Store) run,
) error {
	err := c.restore(ctx, verb, command, args, op)

	c.publish(ctx)

	return err
}

// one lifts the single-turn results of Undo and Redo to the shape of a [run].
func one(t store.Turn, conflicts []store.Conflict, err error) ([]store.Turn, []store.Conflict, error) {
	if err != nil {
		return nil, conflicts, err
	}

	return []store.Turn{t}, conflicts, err
}

// restore runs the operation.
func (c *checkpoints) restore(ctx terminal, verb, command, args string, op func(*store.Store) run) error {
	st := c.current()
	if st == nil {
		notice(ctx, "Checkpoints are off (see the Checkpoints page of /settings) or has no store.")

		return nil
	}

	do := op(st)

	turns, conflicts, err := do(strings.TrimSpace(args) == forceWord)
	if errors.Is(err, store.ErrConflict) && ctx.HasUI() {
		answer, _ := ctx.Confirm("Files changed since the agent edited them",
			listPaths(ctx.Cwd(), conflicts)+"\n\nRestore anyway, losing those changes?")

		if confirmed, ok := answer.(bool); !ok || !confirmed {
			c.reportRestored(ctx, verb, command, turns)

			return nil
		}

		var more []store.Turn

		more, _, err = do(true)
		turns = append(turns, more...)
	}

	if errors.Is(err, store.ErrNothingToUndo) || errors.Is(err, store.ErrNothingToRedo) {
		notice(ctx, err.Error()+".")

		return nil
	}

	c.reportRestored(ctx, verb, command, turns)

	if err != nil {
		return fmt.Errorf("%s: %w", strings.ToLower(verb), err)
	}

	return nil
}

func (c *checkpoints) reportRestored(ctx terminal, verb, command string, turns []store.Turn) {
	if len(turns) == 0 {
		return
	}

	res := restoration{verb: verb, command: command, turns: turns}

	for _, t := range turns {
		for _, f := range t.Files {
			res.files = append(res.files, relPath(ctx.Cwd(), f.Path))
		}
	}

	c.tell(ctx, res)
}

// tell shows the result as a toast and as a compact block, and tells the model on its next turn.
func (c *checkpoints) tell(ctx terminal, res restoration) {
	summary := res.summary()

	notice(ctx, summary)

	// A closed session cannot take the message.
	_ = ctx.SendMessage(MessageType, "The user ran "+res.command+": "+summary+
		". Read these files again before relying on their content.", true,
		sdk.SendMessageOptions{
			TriggerTurn: sdk.Bool(false),
			Details:     map[string]any{"verb": res.verb, "turns": res.labels(), "files": res.files},
		})
}

// summary is "Undid #3 “label”: a.go, b.go".
func (r restoration) summary() string {
	ids := make([]string, len(r.turns))
	for i, t := range r.turns {
		ids[i] = "#" + strconv.Itoa(t.ID)
	}

	label := ""
	if len(r.turns) == 1 {
		label = " “" + r.turns[0].Label + "”"
	}

	return r.verb + " " + strings.Join(ids, ", ") + label + ": " + strings.Join(r.files, ", ")
}

// labels are the "#id label" of each turn.
func (r restoration) labels() []string {
	out := make([]string, len(r.turns))
	for i, t := range r.turns {
		out[i] = "#" + strconv.Itoa(t.ID) + " " + t.Label
	}

	return out
}

// listPaths is the conflicting files, one per line, relative to cwd.
func listPaths(cwd string, conflicts []store.Conflict) string {
	paths := make([]string, len(conflicts))
	for i, c := range conflicts {
		paths[i] = relPath(cwd, c.Path)
	}

	return strings.Join(paths, "\n")
}

// notice shows msg as a toast when there is a UI.
func notice(ctx terminal, msg string) {
	if ctx.HasUI() {
		ctx.Notify(msg, "info")
	}
}

// File names: the global one sits in <agent dir>/pig-crush/, the project one in <workspace>/.pi/.
const (
	globalFile  = "checkpoints.json"
	projectFile = "crush-checkpoints.json"
)

// Bash checkpointing constants: tool name, skip reasons and limits in MiB for the settings file.
const (
	bashTool             = "bash"
	backgroundSkipReason = "background job not tracked"
	baselineLimitReason  = "baseline limit exceeded"
	maxBashMaxFiles      = 20000
	maxBashMaxBytes      = 512
	mibShift             = 20
)

// config are the options, with the files merged over [defaultConfig].
type config struct {
	// Enabled turns checkpoints on. A workspace may turn it on or off.
	Enabled bool
	// Tools are the tools whose changes are kept; their calls must name the file in input.path or input.file_path.
	Tools []string
	// Bash checkpoints files a foreground agent bash call changes. A workspace may turn it on or off.
	Bash bool
	// BashMaxFiles bounds the regular files one baseline scans.
	BashMaxFiles int
	// BashMaxBytes bounds the MiB of content one baseline reads and keeps in memory.
	BashMaxBytes int
}

// defaultConfig are the settings without a file.
func defaultConfig() config {
	return config{
		Enabled: true, Tools: []string{"edit", "write"}, Bash: true,
		BashMaxFiles: store.MaxBaselineFiles, BashMaxBytes: maxBaselineMiB,
	}
}

// maxBaselineMiB is the default baseline byte limit in MiB.
const maxBaselineMiB = store.MaxBaselineBytes >> mibShift

// globalPath is the global file under agentDir, the file the /settings page edits.
func globalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", globalFile) }

// projectPath is the workspace's file under cwd.
func projectPath(cwd string) string { return filepath.Join(cwd, ".pi", projectFile) }

// loadConfig reads the global file, then the workspace's. A broken file is reported in the joined error and skipped.
func loadConfig(agentDir, cwd string) (config, error) {
	s := defaultConfig()

	var errs []error

	if agentDir != "" {
		f, err := readConfigFile(globalPath(agentDir))
		errs = append(errs, err)

		if f.Tools != nil {
			s.Tools = f.Tools
		}

		s.Enabled = f.enabled(s.Enabled)
		s.Bash = f.bash(s.Bash)
		s.BashMaxFiles = limitSetting(f.BashMaxFiles, s.BashMaxFiles, maxBashMaxFiles)
		s.BashMaxBytes = limitSetting(f.BashMaxBytes, s.BashMaxBytes, maxBashMaxBytes)
	}

	if cwd != "" {
		f, err := readConfigFile(projectPath(cwd))
		errs = append(errs, err)

		s.Enabled = f.enabled(s.Enabled)
		s.Bash = f.bash(s.Bash)
	}

	return s, errors.Join(errs...)
}

// configFile is a settings file as written: a key the file leaves out is nil and changes nothing.
type configFile struct {
	Enabled      *bool    `json:"enabled"`
	Tools        []string `json:"tools"`
	Bash         *bool    `json:"bash"`
	BashMaxFiles *int     `json:"bashMaxFiles"`
	BashMaxBytes *int     `json:"bashMaxBytes"`
}

// enabled is the file's setting, or def when the file leaves it out.
func (f configFile) enabled(def bool) bool {
	if f.Enabled == nil {
		return def
	}

	return *f.Enabled
}

// bash is the file's bash setting, or def when the file leaves it out.
func (f configFile) bash(def bool) bool {
	if f.Bash == nil {
		return def
	}

	return *f.Bash
}

// limitSetting is v clamped to [1, maxLimit], or def when the file leaves it out.
func limitSetting(v *int, def, maxLimit int) int {
	if v == nil {
		return def
	}

	return min(max(*v, 1), maxLimit)
}

// readConfigFile decodes the file at path; a missing or broken file reads as one that sets nothing.
func readConfigFile(path string) (configFile, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the settings files
	if errors.Is(err, fs.ErrNotExist) {
		return configFile{}, nil
	}

	if err != nil {
		return configFile{}, fmt.Errorf("read %s: %w", path, err)
	}

	var f configFile

	err = json.Unmarshal(data, &f)
	if err != nil {
		return configFile{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return f, nil
}

// sessionStart loads the settings, opens the session's store, announces the settings page and publishes the report.
func sessionStart(c *checkpoints) sdk.EventFunc {
	var once sync.Once

	announce := announcer()

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		c.refresh(ctx)
		announce(ctx)

		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(CheckpointsRequest, func(ctx sdk.Context, _ any) error {
				c.forget()
				c.publish(ctx)

				return nil
			})
		})

		c.publish(ctx)

		return noResult()
	}
}

// input keeps the prompt, to label the turn it starts.
func input(c *checkpoints) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		prompt, _ := data["text"].(string)
		c.setLabel(prompt)

		return noResult()
	}
}

// agentStart opens a turn: the files changed until the next one belong to it.
func agentStart(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		c.refresh(ctx)
		c.beginTurn()

		return noResult()
	}
}

// toolCall keeps a tracked tool's file as it is before the tool runs; a failure warns and lets the tool run.
func toolCall(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		tool, _ := data["toolName"].(string)
		if tool == bashTool {
			c.bashToolCall(ctx, data)

			return noResult()
		}

		st := c.tracked(tool)
		if st == nil {
			return noResult()
		}

		path := pathOf(ctx, data)
		if path == "" {
			return noResult()
		}

		turn, err := st.Before(path)
		c.startCall(callID(ctx, data), turn)

		if err != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("checkpoints: no checkpoint for %s: %v", path, err), "warning")
		}

		c.publish(ctx)

		return noResult()
	}
}

// toolResult records what a tracked tool left in its file, for the conflict check on undo.
func toolResult(c *checkpoints) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		tool, _ := data["toolName"].(string)
		if tool == bashTool {
			err := c.finishBash(callID(ctx, data))
			if err != nil && ctx.HasUI() {
				ctx.Notify(fmt.Sprintf("checkpoints: bash diff: %v", err), "warning")
			}

			c.publish(ctx)

			return noResult()
		}

		st := c.tracked(tool)
		if st == nil {
			return noResult()
		}

		path := pathOf(ctx, data)
		if path == "" {
			return noResult()
		}

		err := st.After(c.endCall(callID(ctx, data)), path)
		if err != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("checkpoints: incomplete checkpoint for %s: %v", path, err), "warning")
		}

		c.publish(ctx)

		return noResult()
	}
}

// bashToolCall starts a baseline for a foreground bash call, skips background calls, and warns when the baseline
// exceeds its limits.
func (c *checkpoints) bashToolCall(ctx sdk.Context, data map[string]any) {
	st, cfg := c.bashSettings()
	if st == nil {
		return
	}

	input, _ := data["input"].(map[string]any)
	if background, _ := input["background"].(bool); background {
		c.backgroundBash(st)
		c.publish(ctx)

		return
	}

	warn := c.beginBash(st, cfg, callID(ctx, data))
	if warn != "" && ctx.HasUI() {
		ctx.Notify(warn, "warning")
	}

	c.publish(ctx)
}

// backgroundBash records once per turn that a background job's changes are not tracked.
func (c *checkpoints) backgroundBash(st *store.Store) {
	_ = st.Skip(st.TurnID(), bashTool, bashTool, backgroundSkipReason) // best effort; the notice is on the report
}

// bashSettings returns the store and settings when bash checkpointing is on, else nil.
func (c *checkpoints) bashSettings() (*store.Store, config) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.store == nil || !c.settings.Bash {
		return nil, config{}
	}

	return c.store, c.settings
}

// beginBash pins the open turn, captures a baseline for a foreground bash call and keys it by callID. It records a
// skipped entry on a baseline limit, and returns a warning to show for a limit or another error.
func (c *checkpoints) beginBash(st *store.Store, cfg config, callID string) string {
	turn := st.TurnID()
	st.Pin(turn)

	base, err := st.Baseline(cfg.BashMaxFiles, int64(cfg.BashMaxBytes)<<mibShift)
	if errors.Is(err, store.ErrBaselineLimit) {
		st.Unpin(turn)
		_ = st.Skip(turn, bashTool, bashTool, baselineLimitReason) // best effort; the notice is on the report

		return "checkpoints: bash changes not tracked: " + err.Error()
	}

	if err != nil {
		st.Unpin(turn)

		return "checkpoints: bash baseline: " + err.Error()
	}

	if callID == "" {
		st.Unpin(turn)

		return ""
	}

	c.mu.Lock()
	if c.bashCalls == nil {
		c.bashCalls = make(map[string]bashCall)
	}

	c.bashCalls[callID] = bashCall{store: st, turn: turn, base: base}
	c.mu.Unlock()

	return ""
}

// finishBash commits the pending baseline of callID to its turn and releases it.
func (c *checkpoints) finishBash(callID string) error {
	c.mu.Lock()

	call, ok := c.bashCalls[callID]
	if ok {
		delete(c.bashCalls, callID)
	}
	c.mu.Unlock()

	if !ok {
		return nil
	}

	err := call.store.Diff(call.turn, call.base, bashTool)
	call.store.Unpin(call.turn)

	return err
}

// dropBash discards every pending bash baseline, unpins its turn and collects any unreferenced blobs.
func (c *checkpoints) dropBash() {
	c.mu.Lock()
	calls := c.bashCalls
	c.bashCalls = nil
	c.mu.Unlock()

	for _, call := range calls {
		call.store.Unpin(call.turn)
		_ = call.store.Collect() // best effort; there are no unreferenced blobs in normal use
	}
}

// sessionShutdown drops pending bash baselines when the session ends.
func sessionShutdown(c *checkpoints) sdk.EventFunc {
	return func(_ sdk.Context, _ map[string]any) (any, error) {
		c.dropBash()

		return noResult()
	}
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// callID is the id of the tool call an event is about.
func callID(ctx sdk.Context, data map[string]any) string {
	id, _ := data["toolCallId"].(string)
	if id == "" {
		id = ctx.ToolCallID()
	}

	return id
}

// MaxListed is the most checkpoints the report lists; the live file stays small however long the session is.
const MaxListed = 50

// publish emits the report on the event bus when it changed since the last one.
func (c *checkpoints) publish(ctx sdk.Context) {
	c.mu.Lock()
	st, cfg := c.store, c.settings
	c.mu.Unlock()

	var sum store.Summary
	if st != nil {
		sum = st.Summary()
	}

	body, err := json.Marshal(reportOf(sum, cfg.Enabled && st != nil, cfg.Tools, ctx.Cwd()))
	if err != nil {
		return
	}

	c.mu.Lock()
	same := bytes.Equal(c.last, body)
	c.last = body
	c.mu.Unlock()

	if same {
		return
	}

	_ = ctx.Events().Emit(CheckpointsChannel, json.RawMessage(body))
}

// forget drops the last report, so the next publish goes out even when nothing changed.
func (c *checkpoints) forget() {
	c.mu.Lock()
	c.last = nil
	c.mu.Unlock()
}

// reportOf is the published shape of a summary, newest checkpoint first.
func reportOf(sum store.Summary, enabled bool, tools []string, cwd string) Report {
	r := Report{Enabled: enabled, Tools: tools, Checkpoints: []Checkpoint{}, Undone: []Checkpoint{}}

	if r.Tools == nil {
		r.Tools = []string{}
	}

	for _, t := range slices.Backward(sum.Turns) {
		r.Size += t.Size

		if len(r.Checkpoints) < MaxListed {
			r.Checkpoints = append(r.Checkpoints, checkpointOf(t, cwd))
		} else {
			r.Older++
		}
	}

	for _, t := range sum.Undone {
		if len(r.Undone) < MaxListed {
			r.Undone = append(r.Undone, checkpointOf(t, cwd))
		} else {
			r.UndoneOlder++
		}
	}

	return r
}

func checkpointOf(t store.TurnInfo, cwd string) Checkpoint {
	cp := Checkpoint{
		ID: t.ID, Label: t.Label, Time: t.Time.UnixMilli(), Size: t.Size, Files: make([]CheckpointFile, 0, len(t.Files)),
	}

	for _, f := range t.Files {
		cp.Files = append(cp.Files, CheckpointFile{
			Path: relPath(cwd, f.Path), Change: string(f.Change), Size: f.Size, Incomplete: f.Incomplete,
			Tool: f.Tool, Before: f.Before, After: f.After,
		})
	}

	for _, k := range t.Skipped {
		cp.Skipped = append(cp.Skipped, SkippedFile{Path: relPath(cwd, k.Path), Reason: k.Reason, Tool: k.Tool})
	}

	return cp
}

// labelRunes is the longest turn label kept from a prompt.
const (
	labelRunes = 60
	noSession  = "no-session"
)

// bashCall is one foreground bash call's pending baseline and the turn it belongs to.
type bashCall struct {
	store *store.Store
	turn  int
	base  *store.Baseline
}

// checkpoints is the state shared by the event and command handlers; safe for concurrent use.
type checkpoints struct {
	mu        sync.Mutex // guards the fields below
	store     *store.Store
	settings  config
	failure   error // the settings error to show once, until the files change
	session   string
	label     string              // the newest prompt, which labels the next turn
	last      []byte              // the last report published
	calls     map[string]int      // turn that started each running tool call, by tool call id
	bashCalls map[string]bashCall // pending bash baselines, by tool call id
}

// refresh rereads the settings and opens or drops the session's store to match.
func (c *checkpoints) refresh(ctx sdk.Context) {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
	cfg, failure := loadConfig(dir, ctx.Cwd())

	id, err := ctx.GetSessionID()
	if err != nil || id == "" {
		id = noSession
	}

	c.mu.Lock()
	warn := failure != nil && (c.failure == nil || c.failure.Error() != failure.Error())
	c.failure, c.settings = failure, cfg
	openErr := c.attach(dir, ctx.Cwd(), id)
	c.mu.Unlock()

	if warn && ctx.HasUI() {
		ctx.Notify("checkpoints: "+failure.Error(), "warning")
	}

	if openErr != nil && ctx.HasUI() {
		ctx.Notify("checkpoints: "+openErr.Error(), "warning")
	}
}

// attach makes c.store match the settings and the session id: none when checkpoints are off, the session's store
// otherwise, reopened when the id changed. The caller holds mu.
func (c *checkpoints) attach(agentDir, cwd, id string) error {
	if !c.settings.Enabled {
		c.closeStore()

		return nil
	}

	if c.store != nil && c.session == id {
		return nil
	}

	c.closeStore()

	base := agentDir
	if base == "" {
		base = filepath.Join(cwd, ".pi")
	}

	dir := filepath.Join(base, "pig-crush", "checkpoints", id)

	// pigpen's pig-checkpoints kept the same store per session under the agent directory; its turns carry over once.
	var importErr error
	if agentDir != "" {
		_, importErr = store.Import(dir, filepath.Join(agentDir, "pig-checkpoints", id))
	}

	st, err := store.Open(dir, cwd)
	if err != nil {
		return errors.Join(importErr, err)
	}

	c.store, c.session = st, id
	c.calls = nil

	return importErr
}

// closeStore drops the open store and the tool calls that belonged to it. The caller holds mu.
func (c *checkpoints) closeStore() {
	if c.store != nil {
		_ = c.store.Close() // nothing to do if close fails after the data is written
	}

	c.store, c.session, c.calls, c.bashCalls = nil, "", nil, nil
}

// setLabel keeps the prompt that will label the next turn.
func (c *checkpoints) setLabel(prompt string) {
	c.mu.Lock()
	c.label = prompt
	c.mu.Unlock()
}

// beginTurn opens a turn labelled with the last prompt, when checkpoints are on.
func (c *checkpoints) beginTurn() {
	c.mu.Lock()
	st, label := c.store, c.label
	c.label = ""
	c.mu.Unlock()

	if st != nil {
		st.Begin(promptLine(label, labelRunes))
	}
}

// startCall remembers the turn that began the tool call, so its result lands there even after a newer turn began.
func (c *checkpoints) startCall(callID string, turn int) {
	if callID == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.calls == nil {
		c.calls = make(map[string]int)
	}

	c.calls[callID] = turn
}

// endCall is the turn that started the call; 0 (the open turn) when the call is unknown.
func (c *checkpoints) endCall(callID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	turn := c.calls[callID]
	delete(c.calls, callID)

	return turn
}

// tracked is the store when tool's changes are kept, else nil.
func (c *checkpoints) tracked(tool string) *store.Store {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !slices.Contains(c.settings.Tools, tool) {
		return nil
	}

	return c.store
}

// current is the session's store; nil when checkpoints are off.
func (c *checkpoints) current() *store.Store {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.store
}

// pathOf is the absolute path a tool call names, from input.path or input.file_path; "" when none.
func pathOf(ctx sdk.Context, data map[string]any) string {
	input, _ := data["input"].(map[string]any)

	p, _ := input["path"].(string)
	if p == "" {
		p, _ = input["file_path"].(string)
	}

	if p == "" {
		return ""
	}

	if !filepath.IsAbs(p) {
		p = filepath.Join(ctx.Cwd(), p)
	}

	return filepath.Clean(p)
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-checkpoints")

	c := &checkpoints{}

	e.OnEvent(sdk.EventSessionStart, sessionStart(c))
	e.OnEvent(sdk.EventInput, input(c))
	e.OnEvent(sdk.EventAgentStart, agentStart(c))
	e.OnEvent(sdk.EventToolCall, toolCall(c))
	e.OnEvent(sdk.EventToolResult, toolResult(c))
	e.OnEvent(sdk.EventSessionShutdown, sessionShutdown(c))
	e.RegisterCommand(UndoCommand, sdk.CommandOptions{
		Description: undoDescription, Handler: undoCommand(c), GetArgumentCompletions: forceCompletions,
	})
	e.RegisterCommand(RedoCommand, sdk.CommandOptions{
		Description: redoDescription, Handler: redoCommand(c), GetArgumentCompletions: forceCompletions,
	})
	e.RegisterCommand(RestoreCommand, sdk.CommandOptions{
		Description: restoreDescription, Handler: restoreCommand(c), GetArgumentCompletions: restoreCompletions(c),
	})
	e.MessageRenderer(MessageType, messageRenderer)

	return e
}

// relPath is p relative to cwd when it lies inside it, else p.
func relPath(cwd, p string) string {
	r, err := filepath.Rel(cwd, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return p
	}

	return r
}

// promptLine is s on one line, at most n runes with an ellipsis marking a cut, and [store.NoPrompt] when it is empty.
func promptLine(s string, n int) string {
	line := strings.Join(strings.Fields(s), " ")
	if line == "" {
		return store.NoPrompt
	}

	return rowtext.Cut(line, n)
}

// Channels on the event bus. The crush extension relays the report and the pages into the live file.
const (
	// CheckpointsChannel carries checkpoint reports to the live file.
	CheckpointsChannel = "pig-crush:checkpoints"
	// CheckpointsRequest requests a fresh checkpoint report.
	CheckpointsRequest = "pig-crush:checkpoints:request" // asks for the report again
)

// Names of what checkpoints puts into PiG: the custom message that tells the model, and the commands.
const (
	// MessageType identifies restoration messages.
	MessageType = "crush-checkpoints"
	// UndoCommand names the command that undoes a turn.
	UndoCommand = "undo"
	// RedoCommand names the command that reapplies a turn.
	RedoCommand = "redo"
	// RestoreCommand names the command that restores a checkpoint.
	RestoreCommand = "restore"
)

// Report is what the extension publishes on [CheckpointsChannel] and the crush extension writes as the live file's
// "checkpoints" object (frontend/internal/checkpoints reads it). Times are Unix milliseconds, sizes are bytes.
type Report struct {
	// Enabled reports whether checkpoints are enabled.
	Enabled bool `json:"enabled"` // checkpoints on in the settings
	// Tools names the tracked tools.
	Tools []string `json:"tools"` // the tools whose changes are kept
	// Checkpoints are the turns an undo can restore, newest first, at most [MaxListed]; Older counts the rest.
	Checkpoints []Checkpoint `json:"checkpoints"`
	// Older counts checkpoints omitted from the report.
	Older int `json:"older,omitempty"`
	// Undone are the turns a redo can reapply, in the order redo takes them.
	Undone []Checkpoint `json:"undone"`
	// UndoneOlder counts undone turns omitted from the report.
	UndoneOlder int `json:"undoneOlder,omitempty"`
	// Size is the bytes of the files in Checkpoints, counted once per file per checkpoint.
	Size int64 `json:"size"`
}

// Checkpoint is the files one prompt changed.
type Checkpoint struct {
	// ID identifies the item.
	ID int `json:"id"`
	// Label describes the item to the user.
	Label string `json:"label"`
	// Time records the turn time in Unix milliseconds.
	Time int64 `json:"time"`
	// Size counts bytes.
	Size int64 `json:"size"`
	// Files lists the files in the checkpoint.
	Files []CheckpointFile `json:"files"`
	// Skipped are the files the prompt changed that were not kept, each with the reason.
	Skipped []SkippedFile `json:"skipped,omitempty"`
}

// SkippedFile is a file a tool changed that the store refused to keep: outside the workspace, too large, or not a
// regular file. Path is as the tool named it, relative to the workspace when inside it.
type SkippedFile struct {
	// Path names the file.
	Path string `json:"path"`
	// Reason explains why the file was skipped.
	Reason string `json:"reason"`
	// Tool names the tool that changed it when it is not an edit or write, such as "bash".
	Tool string `json:"tool,omitempty"`
}

// CheckpointFile is one file of a checkpoint.
type CheckpointFile struct {
	Path string `json:"path"`
	// Change describes how the file changed.
	Change string `json:"change"`
	Size   int64  `json:"size"`
	// Incomplete means the content the agent left could not be recorded, so the checkpoint cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// Tool names the tool that changed it when it is not an edit or write, such as "bash".
	Tool string `json:"tool,omitempty"`
	// Before and After are the paths of the kept contents before the prompt and as the agent left the file, which the
	// overlay diffs; absent for a file that did not exist or content that was not recorded.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

const (
	typeBool, typeList, typeInt = "bool", "list", "int"
	pageTitle                   = "Checkpoints"
	tabOrder                    = 50 // after pig-crush's own tabs and the Pruning page
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer() func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		if dir == "" {
			return
		}

		page := settingsPage(globalPath(dir))

		pages.Announce(ctx, page)
	}
}

// settingsPage is the page for the global file at file; a workspace file still wins for enabled.
func settingsPage(file string) Tab {
	d := defaultConfig()

	return Tab{
		ID: "crush-checkpoints", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies from the next prompt. A workspace .pi/crush-checkpoints.json may turn " +
			"checkpoints or bash tracking on or off.",
		Groups: []TabGroup{{Title: pageTitle, Fields: []TabField{
			{
				Key: "enabled", Label: "Checkpoints", Type: typeBool, Default: d.Enabled,
				Help: "Keep each file the agent edits or writes as it was before, per prompt, for undo and redo.",
			},
			{
				Key: "tools", Label: "Tracked tools", Type: typeList, Default: d.Tools,
				Help: "Tools whose calls are checkpointed; each must name the file in its path argument.",
			},
			{
				Key: "bash", Label: "Bash changes", Type: typeBool, Default: d.Bash,
				Help: "Checkpoint files a foreground bash tool call creates, changes or deletes.",
			},
			{
				Key: "bashMaxFiles", Label: "Bash file limit", Type: typeInt, Min: 1, Max: maxBashMaxFiles,
				Default: d.BashMaxFiles,
				Help:    "Skip a bash call's checkpoint with a notice when the workspace has more files than this.",
			},
			{
				Key: "bashMaxBytes", Label: "Bash size limit", Type: typeInt, Min: 1, Max: maxBashMaxBytes,
				Default: d.BashMaxBytes,
				Help:    "Skip a bash call's checkpoint with a notice when the workspace content exceeds this many MiB.",
			},
		}}},
	}
}
