package trufflecore

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/reportscreen"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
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

		p := cards.Painter(ctx)

		return reportscreen.Open(ctx, sessionsTitle, p, sessionListRows(ctx, p))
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
