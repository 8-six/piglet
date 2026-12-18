// Package trufflecore is the core extension of Truffle: tool card bodies, the live state file the frontend's sidebar
// reads, the todo tool, /sessions and the /context, /tools, /cost and /prompts screens.
package trufflecore

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"

	"github.com/8-six/truffle/extensions/truffle-core/internal/git"
	"github.com/8-six/truffle/extensions/truffle-core/internal/shell"
	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

const skillCommand = "/skill:"

// skillInfo is a skill the `@` list offers.
type skillInfo struct{ Name, Description string }

// atToken is the `@word` the cursor ends: the word before column col (UTF-16 units, as PiG counts them) when it starts
// with `@` at the start of the line or after a space. start is its first unit.
func atToken(line string, col int) (token string, start int, ok bool) {
	units := utf16.Encode([]rune(line))
	col = min(max(col, 0), len(units))
	before := string(utf16.Decode(units[:col]))

	at := strings.LastIndex(before, "@")
	if at < 0 || strings.IndexFunc(before[at:], unicode.IsSpace) >= 0 {
		return "", 0, false
	}

	if at > 0 && !unicode.IsSpace([]rune(before[:at])[len([]rune(before[:at]))-1]) {
		return "", 0, false
	}

	return before[at:], len(utf16.Encode([]rune(before[:at]))), true
}

// skillItems are the skills matching the text after `@`, those that start with it first, then by name.
func skillItems(skills []skillInfo, query string) []sdk.AutocompleteItem {
	query = strings.ToLower(query)

	var starts, contains []skillInfo

	for _, skill := range skills {
		name := strings.ToLower(skill.Name)

		switch {
		case strings.HasPrefix(name, query):
			starts = append(starts, skill)
		case strings.Contains(name, query):
			contains = append(contains, skill)
		default:
		}
	}

	byName := func(a, b skillInfo) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(starts, byName)
	slices.SortFunc(contains, byName)

	items := make([]sdk.AutocompleteItem, 0, len(starts)+len(contains))

	for _, skill := range slices.Concat(starts, contains) {
		items = append(items, sdk.AutocompleteItem{
			Value: "@" + skill.Name, Label: "@" + skill.Name, Description: skill.Description,
		})
	}

	return items
}

// isSkillItem tells a skill of skillItems from a file item, whose label has no `@`.
func isSkillItem(item sdk.AutocompleteItem) bool {
	return item.Label != "" && item.Label == item.Value && strings.HasPrefix(item.Value, "@")
}

// applySkill chooses a skill: PiG runs a skill only from a message that starts with `/skill:name`, so the `@word` goes
// out of the line and the command goes to the start of the buffer.
func applySkill(lines []string, cursorLine, cursorCol int, item sdk.AutocompleteItem) sdk.AutocompleteCompletion {
	out := slices.Clone(lines)
	if len(out) == 0 {
		out = []string{""}
	}

	cursorLine = min(max(cursorLine, 0), len(out)-1)

	units := utf16.Encode([]rune(out[cursorLine]))
	cursorCol = min(max(cursorCol, 0), len(units))

	token, start, ok := atToken(out[cursorLine], cursorCol)
	if !ok {
		return sdk.AutocompleteCompletion{Lines: out, CursorLine: cursorLine, CursorCol: cursorCol}
	}

	tokenUnits := len(utf16.Encode([]rune(token)))
	out[cursorLine] = string(utf16.Decode(slices.Concat(units[:start], units[start+tokenUnits:])))
	col := start

	command := skillCommand + strings.TrimPrefix(item.Value, "@") + " "

	shift := len(utf16.Encode([]rune(command)))

	if rest, found := strings.CutPrefix(out[0], skillCommand); found {
		_, after, _ := strings.Cut(rest, " ")
		stripped := strings.TrimLeft(after, " ")
		shift -= len(utf16.Encode([]rune(out[0]))) - len(utf16.Encode([]rune(stripped)))
		out[0] = stripped
	}

	out[0] = command + out[0]

	if cursorLine == 0 {
		col = start + shift
	}

	return sdk.AutocompleteCompletion{Lines: out, CursorLine: cursorLine, CursorCol: col}
}

// addSkillCompletion puts the skills first in the `@` list, above PiG's file entries.
func addSkillCompletion(ctx sdk.Context) error {
	return ctx.AddAutocompleteProvider(wrapProvider)
}

type (
	suggestFunc func(sdk.Context, []string, int, int, bool) (*sdk.AutocompleteSuggestions, error)
	applyFunc   func(sdk.Context, []string, int, int, sdk.AutocompleteItem, string) (sdk.AutocompleteCompletion, error)
)

func wrapProvider(_ sdk.Context, current *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
	wrapped := *current

	if !slices.Contains(wrapped.TriggerCharacters, "@") {
		wrapped.TriggerCharacters = append(slices.Clone(wrapped.TriggerCharacters), "@")
	}

	wrapped.GetSuggestions = suggestWithSkills(current.GetSuggestions)
	wrapped.ApplyCompletion = applyWithSkills(current.ApplyCompletion)

	return &wrapped, nil
}

func suggestWithSkills(base suggestFunc) suggestFunc {
	return func(ctx sdk.Context, lines []string, line, col int, force bool) (*sdk.AutocompleteSuggestions, error) {
		var files *sdk.AutocompleteSuggestions

		if base != nil {
			var err error

			files, err = base(ctx, lines, line, col, force)
			if err != nil {
				return nil, err
			}
		}

		if line < 0 || line >= len(lines) {
			return files, nil
		}

		token, _, ok := atToken(lines[line], col)
		if !ok {
			return files, nil
		}

		items := skillItems(skillsOf(ctx), strings.TrimPrefix(token, "@"))

		switch {
		case len(items) == 0:
			return files, nil
		case files == nil:
			return &sdk.AutocompleteSuggestions{Items: items, Prefix: token}, nil
		default:
			return &sdk.AutocompleteSuggestions{Items: slices.Concat(items, files.Items), Prefix: files.Prefix}, nil
		}
	}
}

func applyWithSkills(base applyFunc) applyFunc {
	return func(ctx sdk.Context, lines []string, line, col int, item sdk.AutocompleteItem, prefix string,
	) (sdk.AutocompleteCompletion, error) {
		if isSkillItem(item) {
			return applySkill(lines, line, col, item), nil
		}

		return base(ctx, lines, line, col, item, prefix)
	}
}

func skillsOf(ctx sdk.Context) []skillInfo {
	opts, err := ctx.GetSystemPromptOptions()
	if err != nil {
		return nil
	}

	skills := make([]skillInfo, 0, len(opts.Skills))
	for _, skill := range opts.Skills {
		skills = append(skills, skillInfo{Name: skill.Name, Description: skill.Description})
	}

	return skills
}

// bashBody lists the operations a command performs, then its output.
func bashBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	command := value.As[string](args["command"])

	steps := shell.Parse(command)
	if len(steps) == 0 || len(steps) == 1 && steps[0].Kind == shell.KindRun {
		return cards.Output(p, args, r)
	}

	var rows []string

	for _, s := range steps {
		op := "  "
		if s.Op != "" && s.Op != ";" {
			op = fmt.Sprintf("%-2s", s.Op)
		}

		indent := "  " + strings.Repeat("  ", s.Depth)
		head := p.Do(rowtext.TokenDim, op) + " " + p.Do(rowtext.TokenAccent, fmt.Sprintf("%-6s", s.Kind)) + " "
		rows = append(rows, indent+head+p.Do(rowtext.TokenText, s.Detail))

		if s.Content != "" {
			for _, row := range numbered(p, cards.SplitRows(s.Content), 1) {
				rows = append(rows, indent+"     "+row)
			}
		}
	}

	if strings.TrimSpace(r.Text) == "" {
		return rows
	}

	return append(append(rows, ""), cards.SplitRows(r.Text)...)
}

// symbolHead matches the first line of a symbol read: "function Run  pkg/x.go:12-30".
var symbolHead = regexp.MustCompile(`^(.*\S)\s{2}(\S+):(\d+)-\d+$`)

// symbolBody draws each symbol as a dim "kind path" line over its numbered code; text it cannot read is shown as is.
func symbolBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	var rows []string

	for block := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n\n") {
		head, rest, _ := strings.Cut(block, "\n")

		m := symbolHead.FindStringSubmatch(head)
		if m == nil {
			return cards.Output(p, args, r)
		}

		first, _ := strconv.Atoi(m[3]) // a malformed count stays 0

		var code []string

		for line := range strings.SplitSeq(rest, "\n") {
			_, source, found := strings.Cut(line, "\t")
			if !found {
				source = line
			}

			code = append(code, source)
		}

		rows = append(rows, p.Do(rowtext.TokenMuted, m[1])+" "+p.Do(rowtext.TokenDim, m[2]))
		rows = append(rows, numbered(p, code, first)...)
	}

	return rows
}

// diagnosticLine matches a line of pig-lsp's listing: "  12:4 error message" or "  12:4 message".
var diagnosticLine = regexp.MustCompile(`^\s*(\d+):(\d+)\s+(?:(error|warning)\s+)?(.*)$`)

// diagnosticsBody marks each diagnostic with Crush's error or warning icon; other lines (file names) stay as they are.
func diagnosticsBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	if mode := value.As[string](args["mode"]); mode != "" && mode != "full" && mode != "delta" {
		return cards.Output(p, args, r)
	}

	var rows []string

	for line := range strings.SplitSeq(strings.TrimSpace(r.Text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		m := diagnosticLine.FindStringSubmatch(line)
		if m == nil {
			rows = append(rows, p.Do(rowtext.TokenMuted, strings.TrimSpace(line)))

			continue
		}

		icon, token := rowtext.GlyphError, rowtext.TokenError
		if m[3] == "warning" {
			icon, token = "▲", rowtext.TokenWarning
		}

		rows = append(rows, p.Do(token, icon)+" "+p.Do(rowtext.TokenText, m[1]+":"+m[2]+" "+m[4]))
	}

	return rows
}

// numbered puts a dim line number before each line, numbering from first.
func numbered(p rowtext.Paint, lines []string, first int) []string {
	width := len(strconv.Itoa(first + len(lines) - 1))
	rows := make([]string, len(lines))

	for i, line := range lines {
		rows[i] = p.Do(rowtext.TokenDim, fmt.Sprintf("%*d", width, first+i)) + "  " + line
	}

	return rows
}

// readBody is a read as numbered lines, from the call's offset.
func readBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	if strings.TrimSpace(r.Text) == "" {
		return cards.Output(p, args, r)
	}

	first := 1
	if offset, ok := args["offset"].(float64); ok && offset > 1 {
		first = int(offset)
	}

	code, note := splitReadNote(r.Text)
	rows := numbered(p, cards.SplitRows(code), first)

	if note != "" {
		rows = append(rows, p.Do(rowtext.TokenDim, note))
	}

	return rows
}

// splitReadNote separates the note read appends after the code, "" when there is none.
func splitReadNote(text string) (code, note string) {
	i := strings.LastIndex(text, "\n\n[")
	if i < 0 || !strings.HasSuffix(strings.TrimRight(text, "\n"), "]") {
		return text, ""
	}

	return text[:i], strings.TrimSpace(text[i+2:])
}

// writeBody is the content the call wrote, numbered.
func writeBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	content := value.As[string](args["content"])
	if content == "" {
		return cards.Output(p, args, r)
	}

	return numbered(p, cards.SplitRows(content), 1)
}

// editBody is PiG's display diff from the result details, added lines green and removed lines red; without one, the
// result text.
func editBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	details, _ := r.Details.(map[string]any)

	diff := value.As[string](details["diff"])
	if diff == "" {
		return cards.Output(p, args, r)
	}

	rows := cards.SplitRows(diff)

	for i, row := range rows {
		switch {
		case strings.HasPrefix(row, "+"):
			rows[i] = p.Do("toolDiffAdded", row)
		case strings.HasPrefix(row, "-"):
			rows[i] = p.Do("toolDiffRemoved", row)
		default:
			rows[i] = p.Do("toolDiffContext", row)
		}
	}

	return rows
}

// extensionCommands are the names of the slash commands extensions registered, nil when PiG did not answer.
func extensionCommands(ctx sdk.Context) []string {
	infos, err := ctx.GetCommands()
	if err != nil {
		return nil
	}

	return commandNames(infos)
}

// commandNames keeps the names of the extension commands, leaving out prompt templates and skills.
func commandNames(infos []sdk.CommandInfo) []string {
	names := []string{}

	for _, info := range infos {
		if info.Source == "extension" {
			names = append(names, info.Name)
		}
	}

	return names
}

// overlayCommand opens the frontend's overlay for title by showing it the marker overlay that reportTitle reads, or
// says where the overlay lives when there is no frontend to draw it.
func overlayCommand(live *state, title string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			ctx.Notify(title+": this overlay needs the interactive frontend.", "info")

			return nil
		}

		live.write(ctx)

		p := cards.Painter(ctx)

		live.mu.Lock()
		todos := slices.Clone(live.todos)
		live.mu.Unlock()

		return openReport(ctx, title, p, overlayRows(p, gather(ctx, live), title, todos))
	}
}

const sessionsTitle = "Sessions"

// The errors /sessions returns for a bad subcommand, id, name or delete path.
var (
	errUnknownSubcommand  = errors.New("unknown /sessions subcommand")
	errMissingSessionID   = errors.New("missing session id")
	errNoSession          = errors.New("no session with id")
	errEmptySessionName   = errors.New("missing session name")
	errUnknownCurrentFile = errors.New("current session file is unknown")
	errCurrentSession     = errors.New("cannot delete the current session")
	errUnsafeSessionPath  = errors.New("session path is not a .jsonl file directly in the session directory")
	errNonRegularSession  = errors.New("session path is not a regular file")
)

// sessionsCommand lists the workspace's sessions, switches to one by header id, or opens the frontend's own list.
func sessionsCommand(ctx sdk.Context, args string) error {
	trimmed := strings.TrimSpace(args)
	if trimmed == "" {
		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			return sessionsNotice(ctx)
		}

		p := cards.Painter(ctx)

		return openReport(ctx, sessionsTitle, p, sessionListRows(ctx, p))
	}

	return sessionsSubcommand(ctx, trimmed)
}

// sessionsSubcommand runs the subcommand in args.
func sessionsSubcommand(ctx sdk.Context, args string) error {
	sub, rest, _ := strings.Cut(args, " ")

	switch sub {
	case "switch":
		return sessionsSwitch(ctx, strings.TrimSpace(rest))
	case "rename":
		return sessionsRename(ctx, rest)
	case "delete":
		return sessionsDelete(ctx, strings.TrimSpace(rest))
	default:
		return fmt.Errorf("%w %q", errUnknownSubcommand, sub)
	}
}

// sessionsSwitch switches to the session whose header id is id, doing nothing when that is the current session.
func sessionsSwitch(ctx sdk.Context, id string) error {
	if id == "" {
		return errMissingSessionID
	}

	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	at := slices.IndexFunc(infos, func(info sdk.SessionInfo) bool { return info.ID == id })
	if at < 0 {
		return fmt.Errorf("%w %q", errNoSession, id)
	}

	if path := currentSessionPath(ctx); infos[at].Path == path {
		return nil
	}

	_, err = ctx.SwitchSession(infos[at].Path, nil)
	if err != nil {
		return fmt.Errorf("switch to %s: %w", infos[at].Path, err)
	}

	return nil
}

// sessionsRename names the session with the header id id, or the current session when id is empty.
func sessionsRename(ctx sdk.Context, rest string) error {
	id, raw, _ := strings.Cut(rest, " ")
	name := sessionName(raw)

	if name == "" {
		return errEmptySessionName
	}

	if id == "" {
		return setSessionName(ctx, name)
	}

	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	at := slices.IndexFunc(infos, func(info sdk.SessionInfo) bool { return info.ID == id })
	if at < 0 {
		return fmt.Errorf("%w %q", errNoSession, id)
	}

	if infos[at].Path == currentSessionPath(ctx) {
		return setSessionName(ctx, name)
	}

	manager, err := sdk.SessionManagerOpen(ctx, infos[at].Path, nil, nil)
	if err != nil {
		return fmt.Errorf("open session %s: %w", infos[at].Path, err)
	}

	_, err = manager.AppendSessionInfo(name)
	if err != nil {
		return fmt.Errorf("rename session %s: %w", infos[at].Path, err)
	}

	return nil
}

// setSessionName names the running session through PiG, which writes its file and updates the footer.
func setSessionName(ctx sdk.Context, name string) error {
	err := ctx.SetSessionName(name)
	if err != nil {
		return fmt.Errorf("rename session: %w", err)
	}

	return nil
}

// sessionName is raw with each run of control characters (tabs, newlines included) turned into one space, trimmed.
func sessionName(raw string) string {
	var b strings.Builder

	control := false

	for _, r := range raw {
		if unicode.IsControl(r) {
			if !control {
				_ = b.WriteByte(' ')

				control = true
			}

			continue
		}

		_, _ = b.WriteRune(r)

		control = false
	}

	return strings.TrimSpace(b.String())
}

// deleteNote documents how the command removes a session file.
const deleteNote = "truffle deletes session files by direct unlink; there is no undo"

// sessionsDelete removes one non-current session file and its truffle sidecars.
func sessionsDelete(ctx sdk.Context, id string) error {
	if id == "" {
		return errMissingSessionID
	}

	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	at := slices.IndexFunc(infos, func(info sdk.SessionInfo) bool { return info.ID == id })
	if at < 0 {
		return fmt.Errorf("%w %q", errNoSession, id)
	}

	path := filepath.Clean(infos[at].Path)

	err = sessionDeletable(id, path, currentSessionPath(ctx))
	if err != nil {
		return err
	}

	agentDir, err := sdk.AgentDir()
	if err != nil {
		return fmt.Errorf("delete session %q: find agent directory for sidecars: %w", id, err)
	}

	err = os.Remove(path)
	if err != nil {
		return fmt.Errorf("delete session %q: %w (%s)", id, err, deleteNote)
	}

	err = removeSessionSidecars(agentDir, path)
	if err != nil {
		return fmt.Errorf("session %q removed; clean its sidecars: %w (%s)", id, err, deleteNote)
	}

	return nil
}

// sessionDeletable refuses the current session and any path that is not a regular .jsonl file directly in the
// workspace session directory, filepath.Dir(current).
func sessionDeletable(id, path, current string) error {
	if current == "" {
		return fmt.Errorf("delete session %q: %w (%s)", id, errUnknownCurrentFile, deleteNote)
	}

	dir := filepath.Dir(current)
	clean := filepath.Clean(path)

	if clean == filepath.Clean(current) {
		return fmt.Errorf("%w %q", errCurrentSession, id)
	}

	if filepath.Dir(clean) != dir || !strings.HasSuffix(filepath.Base(clean), ".jsonl") {
		return fmt.Errorf("%w: session %q at %s, directory %s (%s)",
			errUnsafeSessionPath, id, clean, dir, deleteNote)
	}

	info, err := os.Lstat(clean)
	if err != nil {
		return fmt.Errorf("delete session %q: %w (%s)", id, err, deleteNote)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: session %q at %s (%s)", errNonRegularSession, id, clean, deleteNote)
	}

	return nil
}

// removeSessionSidecars removes the session's live file and its .items directory.
func removeSessionSidecars(agentDir, sessionPath string) error {
	live := livePath(agentDir, sessionPath)

	var errs []error

	if live != "" {
		err := os.Remove(live)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove live file %s: %w", live, err))
		}

		dir := itemsDir(live)

		err = os.RemoveAll(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("remove live items %s: %w", dir, err))
		}
	}

	return errors.Join(errs...)
}

// sessionsNotice prints the workspace's sessions as an info notice, for hosts without the frontend.
func sessionsNotice(ctx sdk.Context) error {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	labels := sessionChoices(infos, currentSessionPath(ctx), time.Now())
	ctx.Notify("Sessions:\n"+strings.Join(labels, "\n"), "info")

	return nil
}

// sessionListRows lists the workspace's sessions for the report screen, with how to switch; one row with the error when
// PiG cannot list them.
func sessionListRows(ctx sdk.Context, p rowtext.Paint) []string {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return []string{p.Do(rowtext.TokenMuted, "Cannot list sessions: "+err.Error())}
	}

	labels := sessionChoices(infos, currentSessionPath(ctx), time.Now())

	hint := "/sessions switch <id> switches, /sessions rename <id> <name> renames."

	return append(labels, "", p.Do(rowtext.TokenDim, hint))
}

// currentSessionPath is the current session file, "" when unknown.
func currentSessionPath(ctx sdk.Context) string {
	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return ""
	}

	return *file
}

// sessionChoices are the sessions' labels, newest session first: a mark on the current one, the title, the age and
// the id /sessions switch takes.
func sessionChoices(infos []sdk.SessionInfo, current string, now time.Time) []string {
	sorted := slices.Clone(infos)
	slices.SortStableFunc(sorted, func(a, b sdk.SessionInfo) int { return b.Modified.Compare(a.Modified) })

	labels := make([]string, 0, len(sorted))

	for _, info := range sorted {
		name := ""
		if info.Name != nil {
			name = *info.Name
		}

		mark := "  "
		if info.Path == current {
			mark = rowtext.GlyphOn + " "
		}

		labels = append(labels, mark+sessionTitle(name, info.FirstMessage)+"  "+rowtext.Age(now, info.Modified)+"  "+info.ID)
	}

	return labels
}

// sessionTitle is the session's name, else the first line of its first message.
func sessionTitle(name, first string) string {
	title := strings.TrimSpace(name)
	if title == "" {
		title, _, _ = strings.Cut(strings.TrimSpace(first), "\n")
	}

	return cmp.Or(title, "(empty session)")
}

// settingsCommand lists the settings; choosing one steps it to its next value and lists them again, until the picker is
// closed.
func settingsCommand(ctx sdk.Context, _ string) error {
	path := settingsPath()
	if path == "" {
		return fmt.Errorf("settings: %w", os.ErrNotExist)
	}

	if !ctx.HasUI() {
		ctx.Notify(settingsTitle+" ("+path+"):\n"+strings.Join(settingLabels(readSettings(path)), "\n"), "info")

		return nil
	}

	for {
		current := readSettings(path)
		labels := settingLabels(current)

		picked, ok, err := ctx.Select(settingsTitle, labels)
		if err != nil {
			return fmt.Errorf("pick a setting: %w", err)
		}

		at := slices.Index(labels, value.As[string](picked))
		if !ok || at < 0 {
			return nil
		}

		settingRows[at].next(&current)

		err = writeSettings(path, current)
		if err != nil {
			return err
		}
	}
}

const settingsTitle = "Truffle settings"

// item is a thing of the prompt or the conversation that takes room, before it is capped for the file.
type item struct {
	title, text string
	tokens      int
}

// bucket gathers the items of one category.
type bucket struct {
	label  string
	items  []item
	groups map[string]int // tokens by sub-row label
}

func (b *bucket) add(title, text string, tokens int) {
	b.items = append(b.items, item{title: title, text: text, tokens: tokens})
}

func (b *bucket) group(label string, tokens int) {
	if b.groups == nil {
		b.groups = map[string]int{}
	}

	b.groups[label] += tokens
}

func (b *bucket) tokens() int {
	total := 0
	for _, it := range b.items {
		total += it.tokens
	}

	return total
}

// category is the bucket as the file carries it, tokens scaled by factor.
func (b *bucket) category(id string, factor float64) contextCategory {
	scaled := func(n int) int { return int(math.Round(float64(n) * factor)) }
	cat := contextCategory{ID: id, Label: b.label, Tokens: scaled(b.tokens())}

	for label, tokens := range b.groups {
		cat.Children = append(cat.Children, contextChild{Label: label, Tokens: scaled(tokens)})
	}

	slices.SortFunc(cat.Children, func(a, c contextChild) int {
		return cmp.Or(cmp.Compare(c.Tokens, a.Tokens), strings.Compare(a.Label, c.Label))
	})

	cat.Children = cat.Children[:min(len(cat.Children), childLimit)]

	items := slices.Clone(b.items)
	slices.SortStableFunc(items, func(a, c item) int { return cmp.Compare(c.tokens, a.tokens) })

	for _, it := range items[:min(len(items), previewItems)] {
		cat.Preview = append(cat.Preview, contextItem{
			Title: it.title, Tokens: scaled(it.tokens), Excerpt: excerpt(it.text), text: it.text,
		})
	}

	return cat
}

// excerpt is the start of text, cut on a character boundary.
func excerpt(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= previewChars {
		return text
	}

	cut := previewChars
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut] + rowtext.GlyphEllipsis
}

// promptBuckets fills the categories that make up the request before the conversation.
func promptBuckets(buckets map[string]*bucket, p prompt) {
	system := max(estimate(p.text)-p.skillTokens-p.memory, 0)
	buckets[catSystem].add("System prompt", p.text, system)

	for _, f := range p.files {
		buckets[catInstructions].add(f.title, f.text, f.tokens)
	}

	for _, s := range p.skillItems {
		buckets[catSkills].add(s.title, s.text, s.tokens)
	}

	for _, t := range p.tools {
		if !t.Active {
			continue
		}

		id := catBuiltin
		if t.MCP || cmp.Or(t.Source, "builtin") != "builtin" {
			id = catCustom
		}

		buckets[id].add(t.Name, t.Summary, t.Tokens)
		buckets[id].group(t.Name, t.Tokens)
	}
}

// kept is the entries the next request carries and the summary of the last compaction, "" when there was none: the
// entries the compaction kept, and everything after it.
func kept(branch []sdk.BranchEntry) (live []sdk.BranchEntry, summary string) {
	for i, e := range slices.Backward(branch) {
		if e.Type != "compaction" {
			continue
		}

		start := i + 1

		for j := range i {
			if branch[j].ID != "" && branch[j].ID == e.FirstKeptEntryID {
				start = j

				break
			}
		}

		return slices.Concat(branch[start:i], branch[i+1:]), e.Content
	}

	return branch, ""
}

// conversation fills the message categories from what the next request carries.
func conversation(buckets map[string]*bucket, branch []sdk.BranchEntry) {
	live, summary := kept(branch)
	if len(live) != len(branch) || summary != "" {
		buckets[catCompacted].add("Summary", summary, estimate(summary))
	}

	for _, e := range live {
		switch e.Role {
		case roleUser:
			buckets[catUser].add("User message", e.Content, estimate(e.Content))
		case stats.RoleAssistant:
			buckets[catAssistant].add("Assistant message", e.Content, estimate(e.Content+e.Thinking))

			for _, call := range e.ToolCalls {
				buckets[catCalls].add(call.Name, call.Args, estimate(call.Name+call.Args))
			}
		case roleToolResult:
			tokens := estimate(e.Content)
			buckets[catOutput].add(e.ToolName, e.Content, tokens)
			buckets[catOutput].group(e.ToolName, tokens)
		default:
			if e.Type == "custom_message" || e.Type == "branch_summary" {
				buckets[catUser].add("Injected message", e.Content, estimate(e.Content))
			}
		}
	}
}

// The live file's "context" object feeds the frontend's Context overlay (frontend/contextview.Data reads it).
const (
	previewItems = 5   // previews per category
	previewChars = 400 // characters of one excerpt
	childLimit   = 8   // sub-rows per category

	// defaultReserve is PiG's compaction reserve, the room it keeps free before it compacts.
	defaultReserve = 16384

	roleUser       = "user"
	roleToolResult = "toolResult"
)

// The ids of the categories, in the order the overlay lists them.
const (
	catSystem       = "system"
	catInstructions = "instructions"
	catSkills       = "skills"
	catBuiltin      = "builtin"
	catCustom       = "custom"
	catUser         = "user"
	catAssistant    = "assistant"
	catCalls        = "calls"
	catOutput       = "output"
	catCompacted    = "compacted"
)

// contextFile is the context window split by category.
type contextFile struct {
	Model     string `json:"model,omitempty"`
	Window    int    `json:"window"`
	Used      int    `json:"used"`
	Estimated bool   `json:"estimated,omitempty"` // PiG gave no count, so Used is the sum of the estimates
	// Buffer is the room reserved for the next compaction; free space is Window - Used - Buffer.
	Buffer     int               `json:"buffer,omitempty"`
	Categories []contextCategory `json:"categories"`
}

// contextCategory is one slice of the window with its sub-rows and the biggest items for the preview page.
type contextCategory struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	Tokens   int            `json:"tokens"`
	Children []contextChild `json:"children,omitempty"`
	Preview  []contextItem  `json:"preview,omitempty"`
}

type contextChild struct {
	Label  string `json:"label"`
	Tokens int    `json:"tokens"`
}

// contextItem is one of a category's biggest items. text is its whole text, kept out of the file: storeItemTexts saves
// it beside the live file and points Path at it.
type contextItem struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
	Path    string `json:"path,omitempty"`

	text string
}

// buildContext splits r's window into categories from the prompt and the branch.
func buildContext(r report, branch []sdk.BranchEntry) *contextFile {
	order := []string{
		catSystem, catInstructions, catSkills, catBuiltin, catCustom,
		catUser, catAssistant, catCalls, catOutput, catCompacted,
	}
	labels := map[string]string{
		catSystem: "System Prompt", catInstructions: "Instruction files", catSkills: "Skills",
		catBuiltin: "Built-in tools", catCustom: "Custom tools", catUser: "User messages",
		catAssistant: "Assistant messages", catCalls: "Tool calls", catOutput: "Tool output",
		catCompacted: "Compacted data",
	}

	buckets := map[string]*bucket{}
	for _, id := range order {
		buckets[id] = &bucket{label: labels[id]}
	}

	promptBuckets(buckets, r.Prompt)
	conversation(buckets, branch)

	fixed := 0
	for _, id := range order[:catFixed] {
		fixed += buckets[id].tokens()
	}

	file := &contextFile{Model: r.Model, Window: r.Window, Used: r.Used}
	scale := 1.0

	messages := 0
	for _, id := range order[catFixed:] {
		messages += buckets[id].tokens()
	}

	switch {
	case !r.Known:
		file.Used, file.Estimated = fixed+messages, true
	case messages > 0:
		scale = float64(max(r.Used-fixed, 0)) / float64(messages)
	default:
	}

	for i, id := range order {
		factor := 1.0
		if i >= catFixed {
			factor = scale
		}

		if cat := buckets[id].category(id, factor); cat.Tokens > 0 {
			file.Categories = append(file.Categories, cat)
		}
	}

	if r.Window > 0 {
		file.Buffer = min(defaultReserve, r.Window/reserveShare)
	}

	return file
}

const (
	catFixed     = 5 // the categories before the conversation's
	reserveShare = 8 // a window under eight reserves keeps an eighth free instead
)

// Modes of the item texts: private to the user, like the session files they come from.
const (
	itemsDirMode  = 0o700
	itemsFileMode = 0o600
)

// itemsDir is the folder of a live file's item texts: the live file's path with ".items" for ".json".
func itemsDir(livePath string) string {
	return strings.TrimSuffix(livePath, filepath.Ext(livePath)) + ".items"
}

// storeItemTexts saves the whole text of every preview item of c in dir, once, in a file named by a hash of the text,
// and points the item's Path at it, so the Context overlay can show an item in full without the live file carrying it.
func storeItemTexts(dir string, c *contextFile) error {
	if c == nil || dir == "" {
		return nil
	}

	err := os.MkdirAll(dir, itemsDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	keep := map[string]bool{}

	for ci := range c.Categories {
		for ii := range c.Categories[ci].Preview {
			item := &c.Categories[ci].Preview[ii]
			if item.text == "" {
				continue
			}

			name := itemFileName(item.text)
			keep[name] = true
			item.Path = filepath.Join(dir, name)

			err = writeItem(item.Path, item.text)
			if err != nil {
				return err
			}
		}
	}

	return pruneItems(dir, keep)
}

// itemFileName names a text by the first 16 bytes of its SHA-256.
func itemFileName(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:16]) + ".txt"
}

// writeItem writes text to path unless a file is already there: the name is the text's hash, so it holds the same.
func writeItem(path, text string) error {
	_, err := os.Stat(path)
	if err == nil {
		return nil
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, []byte(text), itemsFileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("place %s: %w", filepath.Base(path), err)
	}

	return nil
}

// pruneItems removes the files of dir that keep does not name.
func pruneItems(dir string, keep map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("list %s: %w", dir, err)
	}

	for _, e := range entries {
		if e.IsDir() || keep[e.Name()] {
			continue
		}

		err = os.Remove(filepath.Join(dir, e.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", e.Name(), err)
		}
	}

	return nil
}

// decode copies an event payload, which arrives as a struct in-process and as a map over the wire, into out.
func decode(data, out any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out) == nil
}

// Channels the extension listens on.
const (
	lspChannel  = "pig-lsp:status"
	todoChannel = "truffle:todos" // the todo package publishes its list here
	todoRequest = "truffle:todos:request"
	// quotaChannel is where the quota package publishes a provider's quota; docs/ref/quota.md has the payload.
	quotaChannel = "truffle:quota"

	// pig-prune publishes its figures on pruneChannel; any extension announces a /settings page on
	// settingsChannel. The extension asks for both again (on the request channels) once it listens.
	pruneChannel    = "truffle:prune"
	pruneRequest    = "truffle:prune:request"
	settingsChannel = settingspage.Channel
	settingsRequest = settingspage.Request

	// pig-agents publishes its modes and subagent runs on agentsChannel.
	agentsChannel = "truffle:agents"
	agentsRequest = "truffle:agents:request"

	// pig-goal publishes its goal state on goalChannel.
	goalChannel = "truffle:goal"
	goalRequest = "truffle:goal:request"
)

// settingsTab is a /settings page an extension announced; only its id and order are read here, the rest is relayed.
type settingsTab struct {
	ID    string `json:"id"`
	Order int    `json:"order"`
	raw   json.RawMessage
}

// listen subscribes to the event bus channels once per extension instance.
func (s *state) listen(ctx sdk.Context) {
	s.subscribe.Do(func() {
		s.on(ctx, quotaChannel, s.storeQuota)
		s.on(ctx, todoChannel, s.storeTodos)
		s.listenRelayed(ctx)
		s.on(ctx, lspChannel, s.storeLSPs)
	})
}

// listenRelayed follows what other extensions publish for the live file: the reports of pig-prune,
// pig-agents and pig-goal, and the pages for /settings.
func (s *state) listenRelayed(ctx sdk.Context) {
	s.on(ctx, pruneChannel, func(data any) error { return s.storeRaw(&s.prune, "prune report", data) })
	s.on(ctx, agentsChannel, func(data any) error { return s.storeRaw(&s.agents, "agents report", data) })
	s.on(ctx, goalChannel, func(data any) error { return s.storeRaw(&s.goal, "goal report", data) })
	s.on(ctx, settingsChannel, s.storeSettingsTab)
	// events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(settingsRequest, nil) // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(pruneRequest, nil)    // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(agentsRequest, nil)   // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(goalRequest, nil)     // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(todoRequest, nil)     // events are best effort; without the bus the panel stays empty
}

// on listens on channel; store keeps the payload and the live file is republished after it.
func (s *state) on(ctx sdk.Context, channel string, store func(data any) error) {
	_, _ = ctx.Events().On(channel, func(ctx sdk.Context, data any) error {
		err := store(data)
		if err != nil {
			return err
		}

		s.write(ctx)

		return nil
	})
}

// storeQuota keeps a provider's quota; a payload that cannot be shown is ignored.
func (s *state) storeQuota(data any) error {
	q, ok := parseQuota(data)
	if !ok {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.quotas == nil {
		s.quotas = map[string]quotaEntry{}
	}

	s.quotas[q.Provider] = q

	return nil
}

// storeTodos keeps the to-do list.
func (s *state) storeTodos(data any) error {
	var list struct {
		Todos []todoItem `json:"todos"`
	}
	if !decode(data, &list) {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.todos = list.Todos

	return nil
}

// storeLSPs keeps pig-lsp's server list.
func (s *state) storeLSPs(data any) error {
	var status struct {
		Servers []lspState `json:"servers"`
	}
	if !decode(data, &status) {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.lsps = status.Servers

	return nil
}

// storeRaw keeps a report as it came, so the live file relays it whole; what names it in the error.
func (s *state) storeRaw(dst *json.RawMessage, what string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode %s: %w", what, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	*dst = raw

	return nil
}

// storeSettingsTab keeps an announced /settings page; a payload without an id is dropped.
func (s *state) storeSettingsTab(data any) error {
	var page settingsTab

	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode settings page: %w", err)
	}

	err = json.Unmarshal(raw, &page)
	if err != nil {
		return fmt.Errorf("decode settings page: %w", err)
	}

	if page.ID == "" {
		return nil
	}

	page.raw = raw

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.tabs == nil {
		s.tabs = map[string]settingsTab{}
	}

	s.tabs[page.ID] = page

	return nil
}

// settingsTabs are the announced pages as they came, sorted by order and then id. The caller holds mu.
func (s *state) settingsTabs() []json.RawMessage {
	pages := slices.Collect(maps.Values(s.tabs))
	slices.SortFunc(pages, func(a, b settingsTab) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})

	raws := make([]json.RawMessage, 0, len(pages))
	for _, page := range pages {
		raws = append(raws, page.raw)
	}

	return raws
}

// liveCheck is how long the liveUsage setting is trusted before the file is read again.
const liveCheck = 2 * time.Second

// eventMessage is the part of a message_start or message_end event the speed log reads.
type eventMessage struct {
	Role  string      `json:"role"`
	Usage usageTokens `json:"usage"`
}

type usageTokens struct {
	Output int `json:"output"`
}

// messageUsage reads the role and output tokens of a message_start or message_end event.
func messageUsage(data map[string]any) (role string, output int) {
	var event struct {
		Message eventMessage `json:"message"`
	}

	if !decode(data, &event) {
		return "", 0
	}

	return event.Message.Role, event.Message.Usage.Output
}

// messageStarted starts the speed and stream logs for an assistant message.
func (s *state) messageStarted(data map[string]any) {
	role, _ := messageUsage(data)
	if role != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	now := time.Now()
	s.speed.Start(now)
	s.stream.Begin(now)
	s.mu.Unlock()
}

// messageEnded records the speed of a finished assistant message and stops the stream prediction.
func (s *state) messageEnded(data map[string]any) {
	role, output := messageUsage(data)
	if role != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	s.speed.End(time.Now(), output)
	s.stream.End()
	s.mu.Unlock()
}

// messageUpdated adds a streamed delta and, at most every stats.StreamEvery, rewrites the live file with the figures so
// far.
func (s *state) messageUpdated(data map[string]any, settings string) {
	chars, counted, ok := stats.Update(data)
	if !ok {
		return
	}

	now := time.Now()

	s.mu.Lock()
	if !s.liveUsageOn(now, settings) {
		s.mu.Unlock()

		return
	}

	due := s.stream.Add(now, chars, counted)
	live, path := s.last, s.path
	live.Streaming = s.stream.File(now)

	if due && path != "" {
		_ = s.publish(path, live) // the live file is best effort; the next change rewrites it
	}
	s.mu.Unlock()
}

// liveUsageOn reports whether the liveUsage setting is on, reading the file at most every liveCheck.
func (s *state) liveUsageOn(now time.Time, settings string) bool {
	if now.Sub(s.liveChecked) >= liveCheck {
		s.liveChecked = now
		off := readSettings(settings).LiveUsage
		s.liveOff = off != nil && !*off
	}

	return !s.liveOff
}

// sessionStart starts the live state and puts the skills in the `@` list.
func sessionStart(live *state) func(sdk.Context, map[string]any) (any, error) {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		err := addSkillCompletion(ctx)
		if err != nil {
			ctx.Notify(fmt.Sprintf("truffle: skill completion: %v", err), "warning")
		}

		live.listen(ctx)
		live.watchGit(ctx.Cwd())
		live.write(ctx)

		return noResult()
	}
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("truffle-core")
	live := &state{}

	e.ToolRenderer(cards.Renderer(bodies))

	e.Command("sessions", "List and switch to another session of this workspace", sessionsCommand)
	e.Command("context", "What fills the context window: breakdown, plan usage, session tokens and cost",
		screenCommand(live, "Context", contextRows))
	e.Command("tools", "Every tool by source, with declaration size and calls", screenCommand(live, "Tools", toolRows))
	e.Command("cost", "Session tokens and cost by kind", screenCommand(live, "Cost", costRows))
	e.Command("quota", "The provider's plan usage and quota", overlayCommand(live, "Quota"))
	e.Command("agents", "Primary modes and subagent runs", overlayCommand(live, "Agents"))
	e.Command("todo", "The to-do list", overlayCommand(live, todoTitle))
	e.Command("pruned", "Pruned tool output available to restore", overlayCommand(live, "Pruned Results"))

	for key, shortcut := range overlayShortcuts {
		e.ShortcutWithOptions(key, sdk.ShortcutOptions{Description: shortcut.description, Global: true},
			func(ctx sdk.Context) error { return shortcut.run(ctx, "") })
	}

	e.Command("prompts", "The system prompt", promptsCommand(live))
	e.OnSessionStart(sessionStart(live))

	onLiveEvents(e, live)

	// Last, so its session start publishes the list after the start handler above subscribed to it.

	return e
}

// onLiveEvents registers the listeners that keep the live file in step with the session.
func onLiveEvents(e *sdk.Extension, live *state) {
	e.OnEvent(sdk.EventMessageStart, func(_ sdk.Context, data map[string]any) (any, error) {
		live.messageStarted(data)

		return noResult()
	})

	e.OnEvent(sdk.EventMessageUpdate, func(_ sdk.Context, data map[string]any) (any, error) {
		live.messageUpdated(data, settingsPath())

		return noResult()
	})

	for _, event := range []string{
		sdk.EventModelSelect, sdk.EventThinkingLevelSelect, sdk.EventTurnEnd, sdk.EventMessageEnd, sdk.EventAgentEnd,
		sdk.EventToolResult, sdk.EventSessionCompact,
	} {
		e.OnEvent(event, func(ctx sdk.Context, data map[string]any) (any, error) {
			if event == sdk.EventMessageEnd {
				live.messageEnded(data)
			}

			if event == sdk.EventTurnEnd || event == sdk.EventToolResult {
				live.refreshGit()
			}

			if event != sdk.EventToolResult {
				live.write(ctx)
			}

			return noResult()
		})
	}

	e.OnSessionShutdown(func(sdk.Context, map[string]any) (any, error) {
		live.remove()

		return noResult()
	})
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// liveFile is what the frontend's sidebar reads (frontend/sidebar.Live); a field is added there before it is added
// here. UpdatedAt is Unix nanoseconds.
type liveFile struct {
	UpdatedAt int64           `json:"updatedAt"`
	Quota     json.RawMessage `json:"quota,omitempty"`
	// Streaming is the message being streamed, written between updates by messageUpdated.
	Streaming *stats.StreamingFile `json:"streaming,omitempty"`
	MCPs      []mcpState           `json:"mcps,omitempty"`
	LSPs      []lspState           `json:"lsps,omitempty"`
	Skills    []skillRef           `json:"skills,omitempty"`
	Todos     []todoItem           `json:"todos,omitempty"`
	Git       *git.Status          `json:"git,omitempty"`
	Stats     *stats.File          `json:"stats,omitempty"`
	Models    *modelFile           `json:"models,omitempty"`
	// Context is the window's split by category for the Context overlay.
	Context *contextFile `json:"context,omitempty"`
	// Tools is the /tools screen: every tool by source with its declaration size and calls.
	Tools []toolEntry `json:"tools,omitempty"`
	// Cost is the /cost screen: branch token totals and the model's prices.
	Cost *costFile `json:"cost,omitempty"`
	// SystemPrompt is the /prompts screen's text.
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// Prune is pig-prune's report, relayed as it came (see its report type for the keys).
	Prune json.RawMessage `json:"prune,omitempty"`
	// SettingsTabs are the /settings pages other extensions announced, relayed as they came, sorted by order.
	SettingsTabs []json.RawMessage `json:"settingsTabs,omitempty"`
	// Agents is pig-agents' report, relayed as it came (see its report type for the keys).
	Agents json.RawMessage `json:"agents,omitempty"`
	// Goal is pig-goal's state, relayed as it came (see its report type for the keys).
	Goal json.RawMessage `json:"goal,omitempty"`
	// Commands are the names of the slash commands extensions registered, so ctrl+p can hide an entry whose extension
	// is not installed; nil when PiG did not answer.
	Commands []string `json:"commands,omitempty"`
}

// skillRef is a skill the frontend lists: its name and the SKILL.md it reads for the viewer.
type skillRef struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// todoItem is one entry of the to-do list; Status is pending, in_progress or completed.
type todoItem struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// mcpState is an MCP server and how many of its tools are active.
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

// toolEntry is one tool as the /tools screen lists it: its name, source, whether it is active, its declaration's
// token estimate and the calls on the branch.
type toolEntry struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Active bool   `json:"active,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Calls  int    `json:"calls,omitempty"`
}

// costFile is the /cost screen: the branch's token totals and the model's prices per million tokens.
type costFile struct {
	Input          int           `json:"input,omitempty"`
	Output         int           `json:"output,omitempty"`
	CacheRead      int           `json:"cacheRead,omitempty"`
	CacheWrite     int           `json:"cacheWrite,omitempty"`
	Messages       int           `json:"messages,omitempty"`
	InputRate      float64       `json:"inputRate,omitempty"`
	OutputRate     float64       `json:"outputRate,omitempty"`
	CacheReadRate  float64       `json:"cacheReadRate,omitempty"`
	CacheWriteRate float64       `json:"cacheWriteRate,omitempty"`
	Extra          []stats.Extra `json:"extra,omitempty"`
}

// liveDirMode is the mode of the live directory.
const liveDirMode = 0o750

// livePath is the live file of a session: <agentDir>/truffle/live/<hex of sha256(session file)[:8]>.json, the same
// path frontend/sidebar.Path reads. It is "" when either input is unknown.
func livePath(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "truffle", "live", hex.EncodeToString(sum[:8])+".json")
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
		_ = os.Remove(tmp.Name()) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("write %s: %w", tmp.Name(), err)
	}

	err = os.Rename(tmp.Name(), path)
	if err != nil {
		_ = os.Remove(tmp.Name()) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// modelsLife is how long the list of available models is reused before the registry is asked again.
const modelsLife = time.Minute

// modelsCache keeps the registry's available models for one agent directory.
type modelsCache struct {
	mu     sync.Mutex
	dir    string
	models []modelEntry
	at     time.Time
}

// modelsListCache is this process's models cache; one process serves one agent directory.
var modelsListCache modelsCache //nolint:gochecknoglobals // shared cache

// list returns the available models for dir, asking the registry again when there is no list for it yet or it is
// older than modelsLife. It returns nil when the registry cannot be read. The caller must not modify the slice.
func (c *modelsCache) list(ctx sdk.Context, dir string) []modelEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir != dir || c.models == nil || time.Since(c.at) > modelsLife {
		c.dir, c.models, c.at = dir, modelList(ctx), time.Now()
	}

	return c.models
}

// thinkingLevels are PiG's levels from the lowest; the frontend sends the pick to PiG's own /thinking.
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"} //nolint:gochecknoglobals

// modelFile is the `models` object of the live file, read by frontend/modelpicker.List.
type modelFile struct {
	Current   string       `json:"current,omitempty"`
	Default   string       `json:"default,omitempty"`
	Thinking  string       `json:"thinking,omitempty"`
	Levels    []string     `json:"levels,omitempty"`
	Available []modelEntry `json:"available,omitempty"`
	Pinned    []string     `json:"pinned,omitempty"`
}

type modelEntry struct {
	Provider      string `json:"provider"`
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ProviderName  string `json:"providerName,omitempty"`
	ContextWindow int    `json:"contextWindow,omitempty"`
	Reasoning     bool   `json:"reasoning,omitempty"`
}

// entryOf reads a model object of PiG's registry; ok is false for one without a provider or an id.
func entryOf(model map[string]any) (entry modelEntry, ok bool) {
	entry = modelEntry{
		Provider: value.As[string](model["provider"]), ID: value.As[string](model["id"]),
		Name: value.As[string](model["name"]),
	}
	switch n := model["contextWindow"].(type) {
	case float64:
		entry.ContextWindow = int(n)
	case int:
		entry.ContextWindow = n
	default:
	}

	reasoning, _ := model["reasoning"].(bool)
	entry.Reasoning = reasoning

	return entry, entry.Provider != "" && entry.ID != ""
}

// modelList is the models the registry offers, sorted by provider and name; nil when it cannot be read.
func modelList(ctx sdk.Context) []modelEntry {
	available, err := ctx.ModelRegistry().GetAvailable()
	if err != nil {
		return nil
	}

	entries := make([]modelEntry, 0, len(available))

	names := map[string]string{}

	for _, model := range available {
		if entry, ok := entryOf(model); ok {
			name, seen := names[entry.Provider]
			if !seen {
				name, _ = ctx.ModelRegistry().GetProviderDisplayName(entry.Provider)
				names[entry.Provider] = name
			}

			entry.ProviderName = name
			entries = append(entries, entry)
		}
	}

	slices.SortFunc(entries, func(a, b modelEntry) int {
		return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(strings.ToLower(cmp.Or(a.Name, a.ID)),
			strings.ToLower(cmp.Or(b.Name, b.ID))))
	})

	return entries
}

// modelFile is the current model and thinking level with the available models, which are asked for again after
// modelsLife. The caller does not hold s.mu.
func (s *state) modelFile(ctx sdk.Context) *modelFile {
	dir, _ := sdk.AgentDir()
	available := modelsListCache.list(ctx, dir)

	file := &modelFile{Current: ctx.ModelQualified(), Available: available}

	settings, err := ctx.GetSettings()
	if err == nil {
		file.Default = defaultModel(settings)
	}

	level, err := ctx.GetThinkingLevel()
	if err == nil {
		file.Thinking = level
	}

	current := slices.IndexFunc(available, func(m modelEntry) bool { return m.Provider+"/"+m.ID == file.Current })
	if current >= 0 && available[current].Reasoning {
		file.Levels = thinkingLevels
	}

	return file
}

// defaultModel is the saved provider-qualified default, when both settings are present.
func defaultModel(settings sdk.Settings) string {
	provider, model := value.As[string](settings["defaultProvider"]), value.As[string](settings["defaultModel"])
	if provider == "" || model == "" {
		return ""
	}

	return provider + "/" + model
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

// tool is one tool the session knows, with what its declaration costs in the prompt.
type tool struct {
	Name, Source string
	Tokens       int
	Active, MCP  bool
	Summary      string // the start of its description
}

// mcps counts the active tools of each MCP server, by name.
func (p prompt) mcps() []mcpState {
	counts := map[string]int{}

	for _, t := range p.tools {
		if t.MCP {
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

// estimate is a token count for text.
func estimate(text string) int {
	return (len(text) + stats.CharsPerToken - 1) / stats.CharsPerToken
}

// isMCP reports whether a tool comes from an MCP server, by its name or its source.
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

// quotaEntry, parseQuota and pickQuota read the plan quota a provider's extension publishes on the event bus and pick
// the one that belongs to the model in use. docs/ref/quota.md describes the payload.

// quotaEntry is a published quota: the payload as JSON, and the few fields the extension itself reads.
type quotaEntry struct {
	Provider  string        `json:"provider"`
	UpdatedAt int64         `json:"updatedAt"`
	Windows   []quotaWindow `json:"windows"`

	raw json.RawMessage
}

// Raw is the payload as it came, which the live file relays to the frontend untouched.
func (e quotaEntry) Raw() json.RawMessage { return e.raw }

// parseQuota reads an event payload, which arrives as a struct in-process and as a map over the wire; ok is false for
// one that names no provider or has no window, which cannot be shown.
func parseQuota(data any) (quotaEntry, bool) {
	raw, err := json.Marshal(data)
	if err != nil {
		return quotaEntry{}, false
	}

	var q quotaEntry

	err = json.Unmarshal(raw, &q)
	if err != nil || q.Provider == "" || len(q.Windows) == 0 {
		return quotaEntry{}, false
	}

	q.raw = raw

	return q, true
}

// pickQuota is the quota to show for provider: its own, never another provider's.
func pickQuota(all map[string]quotaEntry, provider string) *quotaEntry {
	if q, ok := all[provider]; ok {
		return &q
	}

	if provider != "" {
		return nil
	}

	var best *quotaEntry

	for _, q := range all {
		if best == nil || q.UpdatedAt > best.UpdatedAt {
			best = &q
		}
	}

	return best
}

// quotaWindow is the part of a published window the context report shows.
type quotaWindow struct {
	Label    string  `json:"label"`
	Used     float64 `json:"used"`
	ResetsAt int64   `json:"resetsAt,omitempty"`
}

const (
	perMillion = 1e6 // prices are per million tokens
	percentOf  = 100
)

// report is everything the /context, /tools and /cost screens show.
type report struct {
	Model, Provider, Thinking string
	// Used is PiG's token count in context, Window the model's window; Known is false while PiG lacks the count.
	Used, Window int
	Known        bool

	Prompt prompt
	Quota  *quotaEntry
	Totals stats.Totals
	Rates  rates
	Calls  map[string]int // tool calls on the branch, by tool name
	Extra  []stats.Extra  // model usage extensions recorded on the branch, such as subagents
	Now    time.Time
}

// rates are the model's prices in dollars per million tokens; all zero for a model billed by plan.
type rates struct {
	Input, Output, CacheRead, CacheWrite float64
}

// priced reports whether the session has a per-token price: the model has one, or an extension recorded a cost.
func (r report) priced() bool { return r.Rates != rates{} || r.extraCost() > 0 }

// cost is the spend in dollars, extensions' recorded usage included.
func (r report) cost() float64 {
	t, k := r.Totals, r.Rates

	return (float64(t.Input)*k.Input+float64(t.Output)*k.Output+
		float64(t.CacheRead)*k.CacheRead+float64(t.CacheWrite)*k.CacheWrite)/perMillion + r.extraCost()
}

// extraCost is the dollars of the model usage extensions recorded.
func (r report) extraCost() float64 {
	var sum float64

	for _, e := range r.Extra {
		sum += e.Cost
	}

	return sum
}

// part is one category of the context window.
type part struct {
	Label  string
	Tokens int
	Token  string // theme token of its dot
}

// breakdown splits the window into categories.
func (r report) breakdown() []part {
	var system, mcp int

	for _, t := range r.Prompt.tools {
		switch {
		case !t.Active:
		case t.MCP:
			mcp += t.Tokens
		default:
			system += t.Tokens
		}
	}

	prompt := max(estimate(r.Prompt.text)-r.Prompt.skillTokens-r.Prompt.memory, 0)
	fixed := prompt + system + mcp + r.Prompt.skillTokens + r.Prompt.memory

	used := fixed
	if r.Known {
		used = r.Used
	}

	parts := []part{
		{"Messages", max(used-fixed, 0), rowtext.TokenAccent},
		{"System tools", system, rowtext.TokenText},
		{"System prompt", prompt, rowtext.TokenSuccess},
		{"Skills", r.Prompt.skillTokens, rowtext.TokenAccent},
		{"MCP server tools", mcp, rowtext.TokenMuted},
		{"Memory files", r.Prompt.memory, rowtext.TokenMuted},
	}

	if r.Window > 0 {
		parts = append(parts, part{"Free space", max(r.Window-max(used, fixed), 0), rowtext.TokenDim})
	}

	return slices.DeleteFunc(parts, func(s part) bool { return s.Tokens == 0 })
}

// contextRows is the /context screen: the model, the window split by category, plan usage, the session's tokens and the
// prompt's parts.
func contextRows(p rowtext.Paint, r report, width int) []string {
	model := r.Model
	if r.Provider != "" {
		model = r.Provider + "/" + model
	}

	head := p.Do(rowtext.TokenAccent, rowtext.GlyphModel+" ") + p.Do(rowtext.TokenText, model)
	if r.Thinking != "" && r.Thinking != "off" {
		head += p.Do(rowtext.TokenDim, " "+rowtext.GlyphSeparator+" thinking ") + p.Do(rowtext.TokenMuted, r.Thinking)
	}

	rows := []string{head, "", rowtext.Heading(p, "Context", width)}

	if r.Window > 0 {
		pct := float64(r.Used) * percentOf / float64(r.Window)
		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, "Window"), p.Do(rowtext.TokenText,
			fmt.Sprintf("%s of %s (%.0f%%)", rowtext.Count(r.Used), rowtext.Count(r.Window), pct)), width))
	}

	for _, s := range r.breakdown() {
		rows = append(rows, rowtext.Pair(p.Do(s.Token, rowtext.GlyphOn+" ")+p.Do(rowtext.TokenText, s.Label),
			p.Do(rowtext.TokenMuted, rowtext.Count(s.Tokens)), width))
	}

	rows = append(rows, quotaRows(p, r, width)...)
	rows = append(rows, "", rowtext.Heading(p, "Session", width))
	rows = append(rows, sessionRows(p, r, width)...)
	rows = append(rows, "", rowtext.Heading(p, "Prompt", width))
	rows = append(rows, promptSummaryRows(p, r, width)...)

	return append(rows, "", p.Do(rowtext.TokenDim, "Parts other than the total are estimates (4 characters per token)."))
}

// sessionRows are the session's token totals and its cost.
func sessionRows(p rowtext.Paint, r report, width int) []string {
	count := func(label string, n int) string {
		return rowtext.Pair(p.Do(rowtext.TokenMuted, label), p.Do(rowtext.TokenText, rowtext.Count(n)), width)
	}

	return []string{
		count("Input", r.Totals.Input), count("Output", r.Totals.Output), count("Cache read", r.Totals.CacheRead),
		count("Cache write", r.Totals.CacheWrite),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Cost"), costText(p, r), width),
	}
}

// promptSummaryRows count the active tools, the MCP servers and the skills of the prompt.
func promptSummaryRows(p rowtext.Paint, r report, width int) []string {
	active, tokens, mcpTools := 0, 0, 0

	for _, t := range r.Prompt.tools {
		if !t.Active {
			continue
		}

		active++
		tokens += t.Tokens

		if t.MCP {
			mcpTools++
		}
	}

	servers := rowtext.Plural(len(r.Prompt.mcps()), "server") + ", " + rowtext.Plural(mcpTools, "tool")

	return []string{
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Tools"),
			p.Do(rowtext.TokenText, fmt.Sprintf("%d active, %s tokens", active, rowtext.Count(tokens))), width),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "MCP"), p.Do(rowtext.TokenText, servers), width),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Skills"), p.Do(rowtext.TokenText, strconv.Itoa(len(r.Prompt.skills))), width),
	}
}

// quotaRows lists the plan windows; nothing when no provider published any.
func quotaRows(p rowtext.Paint, r report, width int) []string {
	if r.Quota == nil {
		return nil
	}

	rows := []string{"", rowtext.Heading(p, "Plan usage", width)}

	for _, w := range r.Quota.Windows {
		right := fmt.Sprintf("%.0f%%", w.Used)

		if w.ResetsAt > 0 {
			right += " " + rowtext.GlyphSeparator + " " + rowtext.Until(r.Now, w.ResetsAt)
		}

		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, w.Label), p.Do(rowtext.TokenText, right), width))
	}

	return rows
}

// costFileOf is the /cost screen's data from the report's totals and rates.
func costFileOf(r report) *costFile {
	return &costFile{
		Input: r.Totals.Input, Output: r.Totals.Output, CacheRead: r.Totals.CacheRead, CacheWrite: r.Totals.CacheWrite,
		Messages: r.Totals.Messages, InputRate: r.Rates.Input, OutputRate: r.Rates.Output,
		CacheReadRate: r.Rates.CacheRead, CacheWriteRate: r.Rates.CacheWrite, Extra: r.Extra,
	}
}

// costRows is the /cost screen: tokens, price and cost by kind.
func costRows(p rowtext.Paint, r report, width int) []string {
	rows := []string{rowtext.Heading(p, "Tokens and cost", width)}

	kinds := []struct {
		label  string
		tokens int
		rate   float64
	}{
		{"Input", r.Totals.Input, r.Rates.Input},
		{"Output", r.Totals.Output, r.Rates.Output},
		{"Cache read", r.Totals.CacheRead, r.Rates.CacheRead},
		{"Cache write", r.Totals.CacheWrite, r.Rates.CacheWrite},
	}

	for _, k := range kinds {
		right := rowtext.Count(k.tokens)
		if r.Rates != (rates{}) {
			right = fmt.Sprintf("%s %s $%.2f/M = $%.2f", right, rowtext.GlyphTimes, k.rate, float64(k.tokens)*k.rate/perMillion)
		}

		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, k.label), p.Do(rowtext.TokenText, right), width))
	}

	for _, e := range r.Extra {
		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, extraLabel(e.Kind)),
			p.Do(rowtext.TokenText, extraText(e)), width))
	}

	rows = append(rows, "", rowtext.Pair(p.Do(rowtext.TokenText, "Total"), costText(p, r), width), "",
		p.Do(rowtext.TokenDim, fmt.Sprintf("%d assistant messages on this branch.", r.Totals.Messages)))

	if r.Rates == (rates{}) {
		rows = append(rows, p.Do(rowtext.TokenDim, "The model has no per-token price (billed by plan)."))
	}

	return rows
}

// extraLabel names a usage kind on the /cost screen: "subagent" reads "Subagents".
func extraLabel(kind string) string {
	if kind == "" {
		return kind
	}

	return strings.ToUpper(kind[:1]) + kind[1:] + "s"
}

// extraText is a usage kind's calls, tokens and, when priced, cost.
func extraText(e stats.Extra) string {
	text := rowtext.Plural(e.Calls, "call") + " " + rowtext.GlyphSeparator + " " + rowtext.Count(e.Tokens) + " tokens"
	if e.Cost > 0 {
		text += fmt.Sprintf(" = $%.2f", e.Cost)
	}

	return text
}

// costText is the session's cost in dollars, or "by plan" for a model without a per-token price.
func costText(p rowtext.Paint, r report) string {
	if !r.priced() {
		return p.Do(rowtext.TokenMuted, "by plan")
	}

	return p.Do(rowtext.TokenAccent, fmt.Sprintf("$%.2f", r.cost()))
}

// gather reads the report's data from PiG.
func gather(ctx sdk.Context, live *state) report {
	r := report{
		Model: ctx.Model(), Provider: ctx.ModelProvider(), Prompt: readPrompt(ctx),
		Calls: map[string]int{}, Now: time.Now(),
	}

	r.Thinking, _ = ctx.GetThinkingLevel()

	r.Window, r.Used, r.Known = contextUsage(ctx)

	r.Rates = modelRates(ctx)

	branch, err := ctx.GetBranch()
	if err == nil {
		r.Totals, r.Calls = branchTotals(branch)
	}

	r.Extra = branchExtra(ctx)

	live.mu.Lock()
	r.Quota = pickQuota(live.quotas, ctx.ModelProvider())
	live.mu.Unlock()

	return r
}

// modelRates reads the current model's prices per million tokens; all zero when PiG has none.
func modelRates(ctx sdk.Context) rates {
	info, err := ctx.GetModelInfo()
	if err != nil || info == nil {
		return rates{}
	}

	return rates{info.InputCostPer1M, info.OutputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M}
}

// contextUsage is the model's window and PiG's token count in it; known is false while PiG lacks the count.
func contextUsage(ctx sdk.Context) (window, used int, known bool) {
	usage, err := ctx.GetContextUsage()
	if err != nil {
		return 0, 0, false
	}

	return usageOf(usage)
}

// usageOf reads PiG's context usage; known is false for no usage at all or while PiG lacks the token count.
func usageOf(usage *sdk.ContextUsage) (window, used int, known bool) {
	if usage == nil {
		return 0, 0, false
	}

	if usage.Tokens == nil {
		return usage.ContextWindow, 0, false
	}

	return usage.ContextWindow, *usage.Tokens, true
}

// branchExtra is the model usage extensions recorded on the branch with appendUsage; nil when PiG can't say.
func branchExtra(ctx sdk.Context) []stats.Extra {
	entries, err := ctx.SessionManager().GetBranch(nil)
	if err != nil {
		return nil
	}

	return stats.ExtraUsage(entries)
}

// branchTotals sums the assistant messages' tokens and counts the tool calls by tool.
func branchTotals(branch []sdk.BranchEntry) (stats.Totals, map[string]int) {
	var t stats.Totals

	calls := map[string]int{}

	for _, entry := range branch {
		for _, call := range entry.ToolCalls {
			calls[call.Name]++
		}

		if entry.Role != stats.RoleAssistant || entry.Usage == nil {
			continue
		}

		t.Input += entry.Usage.Input
		t.Output += entry.Usage.Output
		t.CacheRead += entry.Usage.CacheRead
		t.CacheWrite += entry.Usage.CacheWrite
		t.Messages++
	}

	return t, calls
}

// promptRows is the /prompts screen: the system prompt, wrapped.
func promptRows(p rowtext.Paint, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for _, wrapped := range rowtext.Wrap(line, width) {
			rows = append(rows, p.Do(rowtext.TokenText, wrapped))
		}
	}

	return rows
}

const (
	screenWidth = 66  // a report screen's width, border excluded
	notifyWidth = 100 // the width reports are drawn at when there is no dialog
	borderCells = 2
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// reportScreen is the extension's report overlay. The frontend replaces it with its own viewer and reads only its
// title row and the "esc close" marker of its last row to know which screen opened; plain PiG draws it as it is, so
// the rows scroll here.
type reportScreen struct {
	title  string
	p      rowtext.Paint
	rows   []string // the report, drawn at screenWidth; a hint for the screens only the frontend has
	offset int      // first row shown
}

// screenRows is how many report rows the overlay shows at once.
const screenRows = 24

// Render draws the title row, a page of rows and the hint row that ends with the close marker.
func (r *reportScreen) Render(int) []string {
	out := []string{r.p.Do(rowtext.TokenAccent, r.title), ""}

	end := min(r.offset+screenRows, len(r.rows))
	out = append(out, r.rows[r.offset:end]...)

	hint := "esc close"
	if len(r.rows) > screenRows {
		hint = fmt.Sprintf("%d-%d of %d %s ↑/↓ scroll %s esc close", r.offset+1, end, len(r.rows),
			rowtext.GlyphSeparator, rowtext.GlyphSeparator)
	}

	if len(r.rows) > 0 {
		out = append(out, "")
	}

	return append(out, r.p.Do(rowtext.TokenDim, hint))
}

// HandleInput scrolls the rows, and closes the overlay on escape, enter or q.
func (r *reportScreen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	last := max(len(r.rows)-screenRows, 0)

	switch {
	case tui.MatchesKey(data, tui.Key.Escape) || tui.MatchesKey(data, tui.Key.Enter) || data == "q":
		return sdk.RemoteComponentResult{Done: true}, nil
	case tui.MatchesKey(data, tui.Key.Up) || data == "k":
		r.offset = max(r.offset-1, 0)
	case tui.MatchesKey(data, tui.Key.Down) || data == "j":
		r.offset = min(r.offset+1, last)
	case tui.MatchesKey(data, tui.Key.PageUp):
		r.offset = max(r.offset-screenRows, 0)
	case tui.MatchesKey(data, tui.Key.PageDown) || data == " ":
		r.offset = min(r.offset+screenRows, last)
	default: // any other key does nothing
	}

	return sdk.RemoteComponentResult{}, nil
}

// HandleMouse closes the overlay on a left click, so a frontend that owns the mouse can click it away.
func (r *reportScreen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	if event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft {
		return sdk.RemoteComponentResult{Done: true}, nil
	}

	return sdk.RemoteComponentResult{}, nil
}

// overlayRows are the rows plain PiG shows for a screen the frontend draws as a list: the plan usage for Quota, else a
// hint, since the list itself lives in the frontend.
func overlayRows(p rowtext.Paint, r report, title string, todos []todoItem) []string {
	if title == todoTitle {
		return todoRows(p, todos)
	}

	if title == "Quota" {
		if rows := quotaRows(p, r, screenWidth); len(rows) > 0 {
			return rows[1:] // drop the blank row quotaRows puts before its heading
		}

		return []string{p.Do(rowtext.TokenMuted, "No plan usage from this provider yet.")}
	}

	return []string{p.Do(rowtext.TokenMuted, "This list opens in the Truffle frontend.")}
}

const todoTitle = "To-Do"

// todoRows is the to-do list as plain rows: a glyph for the status, then the item, the one in progress by its active
// form.
func todoRows(p rowtext.Paint, todos []todoItem) []string {
	if len(todos) == 0 {
		return []string{p.Do(rowtext.TokenMuted, "No to-dos yet.")}
	}

	width := screenWidth - utf8.RuneCountInString(rowtext.GlyphPending+" ")

	rows := make([]string, 0, len(todos))
	for _, item := range todos {
		item.Content = rowtext.Cut(item.Content, width)
		item.ActiveForm = rowtext.Cut(item.ActiveForm, width)

		switch item.Status {
		case "completed":
			rows = append(rows, p.Do(rowtext.TokenSuccess, rowtext.GlyphDone)+" "+p.Do(rowtext.TokenMuted, item.Content))
		case "in_progress":
			text := item.Content
			if item.ActiveForm != "" {
				text = item.ActiveForm
			}

			rows = append(rows, p.Do(rowtext.TokenAccent, rowtext.GlyphRunning)+" "+p.Do(rowtext.TokenText, text))
		default:
			rows = append(rows, p.Do(rowtext.TokenMuted, rowtext.GlyphPending)+" "+p.Do(rowtext.TokenText, item.Content))
		}
	}

	return rows
}

// openReport opens the report overlay for title with its rows; the frontend takes it over and draws its own screen.
func openReport(ctx sdk.Context, title string, p rowtext.Paint, rows []string) error {
	_, err := ctx.Custom(&reportScreen{title: title, p: p, rows: rows}, sdk.RemoteOverlayOptions{
		Overlay:        true,
		OverlayOptions: &sdk.OverlayOptions{Width: sdk.OverlayCells(screenWidth + borderCells), Anchor: "center"},
	})
	if err != nil {
		return fmt.Errorf("show %s: %w", title, err)
	}

	return nil
}

// notice prints a report screen as a notice, for sessions without a UI.
func notice(ctx sdk.Context, title string, rows []string) {
	ctx.Notify(title+"\n"+strings.Join(rows, "\n"), "info")
}

// screenCommand opens one screen of the report, or prints it as notices without a UI.
func screenCommand(live *state, title string, rows func(rowtext.Paint, report, int) []string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			r := gather(ctx, live)
			notice(ctx, title, rows(p, r, notifyWidth))

			return nil
		}

		live.write(ctx)

		return openReport(ctx, title, p, rows(p, gather(ctx, live), screenWidth))
	}
}

// promptsCommand opens the system prompt screen, or prints it as a notice without a UI.
func promptsCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			text := gather(ctx, live).Prompt.text
			notice(ctx, "Prompts", promptRows(p, text, notifyWidth))

			return nil
		}

		live.write(ctx)

		return openReport(ctx, "Prompts", p, promptRows(p, gather(ctx, live).Prompt.text, screenWidth))
	}
}

// toolEntries are the /tools screen's data: each tool with the calls the branch made to it.
func toolEntries(p prompt, calls map[string]int) []toolEntry {
	entries := make([]toolEntry, 0, len(p.tools))

	for _, t := range p.tools {
		entries = append(entries, toolEntry{
			Name: t.Name, Source: t.Source, Active: t.Active, Tokens: t.Tokens, Calls: calls[t.Name],
		})
	}

	return entries
}

// toolRows is the /tools screen: a legend of the active and inactive marks, then every tool by source with its
// declaration size and call count.
func toolRows(p rowtext.Paint, r report, width int) []string {
	bySource := map[string][]tool{}

	for _, t := range r.Prompt.tools {
		source := cmp.Or(t.Source, "builtin")
		bySource[source] = append(bySource[source], t)
	}

	if len(bySource) == 0 {
		return []string{p.Do(rowtext.TokenMuted, "No tools.")}
	}

	legend := p.Do(rowtext.TokenSuccess, rowtext.GlyphOn) + " " + p.Do(rowtext.TokenDim, "active") +
		"  " + p.Do(rowtext.TokenDim, rowtext.GlyphOff) + " " + p.Do(rowtext.TokenDim, "inactive")
	rows := []string{legend, ""}

	for i, source := range slices.Sorted(maps.Keys(bySource)) {
		if i > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, rowtext.Heading(p, source, width))

		tools := bySource[source]
		slices.SortFunc(tools, func(a, b tool) int { return cmp.Compare(a.Name, b.Name) })

		for _, t := range tools {
			mark, name := p.Do(rowtext.TokenSuccess, rowtext.GlyphOn), p.Do(rowtext.TokenText, t.Name)
			if !t.Active {
				mark, name = p.Do(rowtext.TokenDim, rowtext.GlyphOff), p.Do(rowtext.TokenDim, t.Name)
			}

			right := rowtext.Count(t.Tokens)
			if n := r.Calls[t.Name]; n > 0 {
				right = fmt.Sprintf("%d calls  %s", n, right)
			}

			rows = append(rows, rowtext.Pair(mark+" "+name, p.Do(rowtext.TokenMuted, right), width))
		}
	}

	return rows
}

// settingsFile is truffle's settings file, <agentDir>/truffle/settings.json; the frontend reads it as
// frontend/settings.Settings and applies a change within half a second. A missing key or a zero value is the default.
type settingsFile struct {
	ToolLines     int    `json:"toolLines,omitempty"`
	ThinkingLines int    `json:"thinkingLines,omitempty"`
	Sidebar       string `json:"sidebar,omitempty"`
	SidebarWidth  int    `json:"sidebarWidth,omitempty"`
	GitMarks      *bool  `json:"gitMarks,omitempty"`
	HelpStatus    *bool  `json:"helpStatus,omitempty"`
	ToastSeconds  int    `json:"toastSeconds,omitempty"`
	GitSeconds    int    `json:"gitSeconds,omitempty"`

	WorkingAnimation string `json:"workingAnimation,omitempty"`
	WorkingLabel     string `json:"workingLabel,omitempty"`

	SidebarContrast string `json:"sidebarContrast,omitempty"`
	UsageStyle      string `json:"usageStyle,omitempty"`

	ThemeSwatches *bool  `json:"themeSwatches,omitempty"`
	ImageBlocks   *bool  `json:"imageBlocks,omitempty"`
	ToolBlocks    string `json:"toolBlocks,omitempty"`
	ContextGrid   string `json:"contextGrid,omitempty"`

	// The quota settings of the frontend's Truffle tab; the quota package reads QuotaFetch and QuotaMinutes, crush
	// LiveUsage.
	QuotaOpenRouter *bool `json:"quotaOpenRouter,omitempty"`
	QuotaAnthropic  *bool `json:"quotaAnthropic,omitempty"`

	QuotaKimi        *bool `json:"quotaKimi,omitempty"`
	QuotaZai         *bool `json:"quotaZai,omitempty"`
	QuotaSynthetic   *bool `json:"quotaSynthetic,omitempty"`
	QuotaGrok        *bool `json:"quotaGrok,omitempty"`
	QuotaOllama      *bool `json:"quotaOllama,omitempty"`
	QuotaOpenCodeGo  *bool `json:"quotaOpenCodeGo,omitempty"`
	QuotaCommandCode *bool `json:"quotaCommandCode,omitempty"`

	QuotaFetch     *bool `json:"quotaFetch,omitempty"`
	QuotaMinutes   int   `json:"quotaMinutes,omitempty"`
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	LiveUsage      *bool `json:"liveUsage,omitempty"`

	// PinnedModels is written by the frontend's model overlay; it is kept here so a rewrite of the file does not drop
	// it.
	PinnedModels []string `json:"pinnedModels,omitempty"`
}

const settingsMode = 0o600

// settingsPath is truffle's settings file, or "" when PiG's agent directory is unknown.
func settingsPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "truffle", "settings.json")
}

// readSettings returns the file's settings; a missing or broken file is the defaults.
func readSettings(path string) settingsFile {
	var s settingsFile

	data, err := os.ReadFile(path) //nolint:gosec // truffle's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}

// writeSettings replaces the file whole, through a temporary file, so the frontend never reads half of it.
func writeSettings(path string, s settingsFile) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), liveDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), settingsMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// gitInterval is how often the working tree is looked at.
func (s settingsFile) gitInterval() time.Duration {
	if s.GitSeconds <= 0 {
		return defaultGit * time.Second
	}

	return time.Duration(s.GitSeconds) * time.Second
}

const (
	defaultLines        = 10
	defaultSidebarWidth = 40
	defaultToast        = 5
	defaultGit          = 3
	sidebarAuto         = "auto"
	sidebarNever        = "never"
	boolOn              = "on"
	boolOff             = "off"
	styleCompact        = "compact"
)

//nolint:gochecknoglobals // the values a setting cycles through
var (
	lineChoices  = []int{5, 10, 15, 20, 30}
	toastChoices = []int{2, 5, 10, 30}
	gitChoices   = []int{1, 3, 5, 10, 30}
	widthChoices = []int{24, 28, 32, 36, 40, 44, 50, 60}

	// animationChoices are frontend/working's presets, shimmer (the default) first.
	animationChoices = []string{"shimmer", "waves", "dna", "cylon", "snake", "dots", "pulse", "none"}
)

// setting is one row of the settings picker: how it reads and how it steps to its next value.
type setting struct {
	label string
	show  func(settingsFile) string
	next  func(*settingsFile)
}

func onOff(v *bool) string {
	if v == nil || *v {
		return boolOn
	}

	return boolOff
}

func toggle(v **bool) {
	flipped := onOff(*v) == boolOff
	*v = &flipped
}

// step is the choice after current in choices; a value that is not a choice goes to the first one.
func step(current, fallback int, choices []int) int {
	if current <= 0 {
		current = fallback
	}

	i := slices.Index(choices, current)

	return choices[(i+1)%len(choices)]
}

// nextChoice is the choice after current; an unknown value, which reads as the first choice, goes to the second.
func nextChoice(current string, choices []string) string {
	i := max(slices.Index(choices, current), 0)

	return choices[(i+1)%len(choices)]
}

func orDefault(v, fallback int) string {
	if v <= 0 {
		v = fallback
	}

	return strconv.Itoa(v)
}

//nolint:gochecknoglobals // the settings table
var settingRows = []setting{
	{
		"Tool card lines", func(s settingsFile) string { return orDefault(s.ToolLines, defaultLines) },
		func(s *settingsFile) { s.ToolLines = step(s.ToolLines, defaultLines, lineChoices) },
	},
	{
		"Thinking box lines", func(s settingsFile) string { return orDefault(s.ThinkingLines, defaultLines) },
		func(s *settingsFile) { s.ThinkingLines = step(s.ThinkingLines, defaultLines, lineChoices) },
	},
	{
		"Sidebar", func(s settingsFile) string {
			if s.Sidebar == sidebarNever {
				return sidebarNever
			}

			return sidebarAuto
		},
		func(s *settingsFile) {
			if s.Sidebar == sidebarNever {
				s.Sidebar = sidebarAuto
			} else {
				s.Sidebar = sidebarNever
			}
		},
	},
	{
		"Sidebar width", func(s settingsFile) string { return orDefault(s.SidebarWidth, defaultSidebarWidth) },
		func(s *settingsFile) { s.SidebarWidth = step(s.SidebarWidth, defaultSidebarWidth, widthChoices) },
	},
	{
		"Git status marks", func(s settingsFile) string { return onOff(s.GitMarks) },
		func(s *settingsFile) { toggle(&s.GitMarks) },
	},
	{
		"Statuses in the help row", func(s settingsFile) string { return onOff(s.HelpStatus) },
		func(s *settingsFile) { toggle(&s.HelpStatus) },
	},
	{
		"Notice seconds", func(s settingsFile) string { return orDefault(s.ToastSeconds, defaultToast) },
		func(s *settingsFile) { s.ToastSeconds = step(s.ToastSeconds, defaultToast, toastChoices) },
	},
	{
		"Working animation", func(s settingsFile) string { return cmp.Or(s.WorkingAnimation, animationChoices[0]) },
		func(s *settingsFile) { s.WorkingAnimation = nextChoice(s.WorkingAnimation, animationChoices) },
	},
	{
		"Git refresh seconds", func(s settingsFile) string { return orDefault(s.GitSeconds, defaultGit) },
		func(s *settingsFile) { s.GitSeconds = step(s.GitSeconds, defaultGit, gitChoices) },
	},
	{
		"Sidebar contrast", func(s settingsFile) string { return cmp.Or(s.SidebarContrast, "dim") },
		func(s *settingsFile) {
			s.SidebarContrast = nextChoice(cmp.Or(s.SidebarContrast, "dim"), []string{"dim", "normal"})
		},
	},
	{
		"Usage style", func(s settingsFile) string { return cmp.Or(s.UsageStyle, styleCompact) },
		func(s *settingsFile) {
			s.UsageStyle = nextChoice(cmp.Or(s.UsageStyle, styleCompact), []string{styleCompact, "card"})
		},
	},
	{
		"Image blocks", func(s settingsFile) string { return onOff(s.ImageBlocks) },
		func(s *settingsFile) { toggle(&s.ImageBlocks) },
	},
	{
		"Tool blocks", func(s settingsFile) string { return cmp.Or(s.ToolBlocks, styleCompact) },
		func(s *settingsFile) {
			s.ToolBlocks = nextChoice(cmp.Or(s.ToolBlocks, styleCompact), []string{styleCompact, "full"})
		},
	},
	{
		"Theme swatches", func(s settingsFile) string { return onOff(s.ThemeSwatches) },
		func(s *settingsFile) { toggle(&s.ThemeSwatches) },
	},
	{
		"Context grid", func(s settingsFile) string { return cmp.Or(s.ContextGrid, "blocks") },
		func(s *settingsFile) {
			s.ContextGrid = nextChoice(cmp.Or(s.ContextGrid, "blocks"), []string{"blocks", styleCompact, boolOff})
		},
	},
}

// settingLabels are the picker's rows: the name and the value now.
func settingLabels(s settingsFile) []string {
	labels := make([]string, 0, len(settingRows))
	for _, row := range settingRows {
		labels = append(labels, row.label+": "+row.show(s))
	}

	return labels
}

// overlayShortcuts are the extra keys that open an overlay.
var overlayShortcuts = map[string]struct { //nolint:gochecknoglobals // shortcut table
	description string
	run         sdk.CommandFunc
}{
	"ctrl+,": {"Open the Truffle settings", settingsCommand},
}

// state is what the live file carries that PiG does not hold itself.
type state struct {
	writeMu     sync.Mutex            // serializes host snapshots
	mu          sync.Mutex            // guards every other field
	quotas      map[string]quotaEntry // by provider, as published
	lsps        []lspState
	todos       []todoItem
	prune       json.RawMessage
	agents      json.RawMessage
	goal        json.RawMessage
	tabs        map[string]settingsTab // by id
	git         *git.Status
	speed       stats.SpeedLog
	stream      stats.StreamLog
	liveChecked time.Time     // when the liveUsage setting was last read
	liveOff     bool          // the liveUsage setting was off at liveChecked
	last        liveFile      // the last file built from PiG's data, which a git change republishes
	kick        chan struct{} // asks the git watcher for a run now
	stopGit     func()
	gitDone     chan struct{} // closed when the git watcher goroutine has returned
	lastBytes   []byte        // the last file body written, without its time
	path        string
	subscribe   sync.Once
}

// write publishes the live file when its content changed since the last write.
func (s *state) write(ctx sdk.Context) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return
	}
	// without an agent directory the settings keep their defaults
	agentDir, _ := sdk.AgentDir()

	path := livePath(agentDir, *file)
	if path == "" {
		return
	}

	prompt := readPrompt(ctx)
	models := s.modelFile(ctx)

	var branchSum stats.Totals

	calls := map[string]int{}

	branch, err := ctx.GetBranch()
	if err == nil {
		branchSum, calls = branchTotals(branch)
	}

	r := report{Model: ctx.Model(), Prompt: prompt, Totals: branchSum, Rates: modelRates(ctx), Extra: branchExtra(ctx)}
	r.Window, r.Used, r.Known = contextUsage(ctx)

	contextReport := buildContext(r, branch)

	err = storeItemTexts(itemsDir(path), contextReport)
	if err != nil {
		ctx.Notify(fmt.Sprintf("truffle: context item texts: %v", err), "warning")
	}

	provider := ctx.ModelProvider()

	s.mu.Lock()
	live := liveFile{
		Prune: s.prune, Agents: s.agents, Goal: s.goal,
		SettingsTabs: s.settingsTabs(),
		Quota:        s.quotaRaw(provider), LSPs: s.lsps, MCPs: prompt.mcps(), Skills: prompt.skills,
		Todos: s.todos, Git: s.git,
		Stats: s.speed.File(branchSum), Models: models, Context: contextReport, Tools: toolEntries(prompt, calls),
		Cost: costFileOf(r), SystemPrompt: prompt.text, Commands: extensionCommands(ctx),
	}
	live.Streaming = s.stream.File(time.Now())
	s.last = live
	err = s.publish(path, live)
	s.mu.Unlock()

	if err != nil {
		ctx.Notify(fmt.Sprintf("truffle: live state: %v", err), "warning")
	}
}

// publish writes live to path unless it equals the file last written there. The caller holds mu.
func (s *state) publish(path string, live liveFile) error {
	body, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	if bytes.Equal(body, s.lastBytes) && s.path == path {
		return nil
	}

	live.UpdatedAt = time.Now().UnixNano()

	err = writeLive(path, live)
	if err != nil {
		return err
	}

	s.lastBytes, s.path = body, path

	return nil
}

// quotaRaw is the live file's quota: the current provider's payload, nil when it has none. The caller holds mu.
func (s *state) quotaRaw(provider string) json.RawMessage {
	if q := pickQuota(s.quotas, provider); q != nil {
		return q.Raw()
	}

	return nil
}

// remove deletes the live file when the session ends.
func (s *state) remove() {
	s.mu.Lock()
	stop, done := s.stopGit, s.gitDone
	s.stopGit = nil
	s.mu.Unlock()

	if stop != nil {
		stop()

		if done != nil {
			<-done // the watcher must not rewrite the live file after it is removed
		}
	}

	s.mu.Lock()
	path := s.path                // best-effort cleanup; the file may already be gone
	s.path, s.lastBytes = "", nil // best-effort cleanup; the file may already be gone
	s.mu.Unlock()

	if path != "" {
		_ = os.Remove(path)              // best-effort cleanup; the file may already be gone
		_ = os.RemoveAll(itemsDir(path)) // best-effort cleanup; the directory may already be gone
	}
}

// watchGit follows the working tree of dir until remove: it runs git every gitInterval and when refreshGit asks, never
// more than once per git.Debounce, and republishes the live file only when the status changed.
func (s *state) watchGit(dir string) {
	ctx, cancel := context.WithCancel(context.Background())
	kick := make(chan struct{}, 1)

	s.mu.Lock()
	if s.stopGit != nil {
		s.mu.Unlock()
		cancel()

		return
	}

	done := make(chan struct{})
	s.kick, s.stopGit, s.gitDone = kick, cancel, done
	s.mu.Unlock()

	go func() {
		defer close(done)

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
			case <-time.After(git.Debounce):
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

// refreshGitNow reads the status of dir and, when it changed, republishes the last live file with it.
func (s *state) refreshGitNow(ctx context.Context, dir string) {
	status := git.Read(ctx, dir)

	s.mu.Lock()
	if reflect.DeepEqual(status, s.git) {
		s.mu.Unlock()

		return
	}

	s.git = status
	live, path := s.last, s.path
	live.Git = status
	s.last = live // the live file is best effort; the next change rewrites it

	if path != "" {
		_ = s.publish(path, live) // the live file is best effort; the next change rewrites it
	}
	s.mu.Unlock()
}

// bodies are the tools with a body of their own.
var bodies = map[string]cards.Body{ //nolint:gochecknoglobals // read-only table
	"bash": bashBody, "read": readBody, "write": writeBody, "edit": editBody, "grep": cards.Output,
	"find": cards.Output, "ls": cards.Output, "lsp_navigate": cards.Output, "lsp_outline": cards.Output,
	"lsp_symbols": cards.Output, "ast_grep": cards.Output, "lsp_read_symbol": symbolBody,
	"lsp_read_enclosing": symbolBody, "lsp_diagnostics": diagnosticsBody,
}
