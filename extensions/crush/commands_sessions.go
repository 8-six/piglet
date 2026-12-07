package crush

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// sessionsCommand lists the workspace's sessions, newest first, and switches to the one picked.
func sessionsCommand(ctx sdk.Context, _ string) error {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	current := ""

	file, err := ctx.GetSessionFile()
	if err == nil && file != nil {
		current = *file
	}

	labels, paths := sessionChoices(infos, current, time.Now())

	if !ctx.HasUI() {
		ctx.Notify("Sessions:\n"+strings.Join(labels, "\n"), "info")

		return nil
	}

	picked, ok, err := ctx.Select("Sessions", labels)
	if err != nil {
		return fmt.Errorf("pick a session: %w", err)
	}

	path := paths[value.As[string](picked)]
	if !ok || path == "" || path == current {
		return nil
	}

	_, err = ctx.SwitchSession(path, nil)
	if err != nil {
		return fmt.Errorf("switch to %s: %w", path, err)
	}

	return nil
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
