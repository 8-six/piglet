package piglincore

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// sessionPath is the file of the session with the header id id: one of the workspace's, else one of another folder's.
func sessionPath(ctx sdk.Context, id string) (string, error) {
	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return "", fmt.Errorf("list sessions: %w", err)
	}

	if at := slices.IndexFunc(infos, func(info sdk.SessionInfo) bool { return info.ID == id }); at >= 0 {
		return infos[at].Path, nil
	}

	if path := storedSession(filepath.Dir(currentSessionPath(ctx)), id); path != "" {
		return path, nil
	}

	return "", fmt.Errorf("%w %q", errNoSession, id)
}

// storedSession is the session file named for id in a folder beside dir, "" for none. PiG names a file "<time>_<id>".
func storedSession(dir, id string) string {
	if !inStore(dir) {
		return ""
	}

	folders, err := os.ReadDir(filepath.Dir(dir))
	if err != nil {
		return ""
	}

	for _, folder := range folders {
		if !folder.IsDir() || !inStore(folder.Name()) {
			continue
		}

		path := filepath.Join(filepath.Dir(dir), folder.Name())

		files, err := os.ReadDir(path)
		if err != nil {
			continue
		}

		for _, file := range files {
			if strings.HasSuffix(file.Name(), "_"+id+".jsonl") {
				return filepath.Join(path, file.Name())
			}
		}
	}

	return ""
}

// inStore reports whether dir is named as PiG names a workspace's session folder: "--home-me-project--".
func inStore(dir string) bool {
	name := filepath.Base(dir)

	return strings.HasPrefix(name, "--") && strings.HasSuffix(name, "--")
}

// sameStore reports whether a and b are one session folder, or two of PiG's in one store.
func sameStore(a, b string) bool {
	return a == b || filepath.Dir(a) == filepath.Dir(b) && inStore(a) && inStore(b)
}
