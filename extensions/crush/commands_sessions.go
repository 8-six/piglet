package crush

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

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

		return openReport(ctx, sessionsTitle, cards.Painter(ctx))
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

// sessionsRename names the session with the header id id, or the current session when id is empty. The name is the
// rest of rest after the id, with runs of control characters collapsed to spaces and trimmed; an empty name is an
// error. Another session is opened through its manager, while the current one goes through PiG's SetSessionName.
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
const deleteNote = "pig-crush deletes session files by direct unlink; there is no undo"

// sessionsDelete removes one non-current session file and its pig-crush sidecars. It refuses the current session
// and any path that is not a regular .jsonl file directly in the workspace session directory.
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

	err = removeSessionSidecars(agentDir, id, path)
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

// removeSessionSidecars removes the session's live file, its .items directory and its checkpoints store.
func removeSessionSidecars(agentDir, id, sessionPath string) error {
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

	dir := filepath.Join(agentDir, "pig-crush", "checkpoints", id)

	err := os.RemoveAll(dir)
	if err != nil {
		errs = append(errs, fmt.Errorf("remove checkpoints %s: %w", dir, err))
	}

	return errors.Join(errs...)
}

// sessionsNotice prints the workspace's sessions as an info notice, for hosts without the frontend.
func sessionsNotice(ctx sdk.Context) error {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	labels, _ := sessionChoices(infos, currentSessionPath(ctx), time.Now())
	ctx.Notify("Sessions:\n"+strings.Join(labels, "\n"), "info")

	return nil
}

// currentSessionPath is the current session file, "" when unknown.
func currentSessionPath(ctx sdk.Context) string {
	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return ""
	}

	return *file
}

// sessionChoices are the picker's labels, newest session first, and the session file of each label. A label is the
// title and the age; two sessions that would read alike get a number.
func sessionChoices(infos []sdk.SessionInfo, current string, now time.Time) (labels []string, paths map[string]string) {
	sorted := slices.Clone(infos)
	slices.SortStableFunc(sorted, func(a, b sdk.SessionInfo) int { return b.Modified.Compare(a.Modified) })

	paths = map[string]string{}

	for _, info := range sorted {
		name := ""
		if info.Name != nil {
			name = *info.Name
		}

		mark := "  "
		if info.Path == current {
			mark = rowtext.GlyphOn + " "
		}

		label := mark + sessionTitle(name, info.FirstMessage) + "  " + rowtext.Age(now, info.Modified)
		for n := 2; paths[label] != ""; n++ {
			label = fmt.Sprintf("%s (%d)", label, n)
		}

		labels = append(labels, label)
		paths[label] = info.Path
	}

	return labels, paths
}

// sessionTitle is the session's name, else the first line of its first message.
func sessionTitle(name, first string) string {
	title := strings.TrimSpace(name)
	if title == "" {
		title, _, _ = strings.Cut(strings.TrimSpace(first), "\n")
	}

	return cmp.Or(title, "(empty session)")
}
