package piglincore

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// clearOldLiveFolder removes what earlier versions left in <agentDir>/piglin/live: the live files, the folders of item
// texts, and the folder itself once it is empty. It follows no link, keeps every other name, and is best effort, as an
// earlier version that still runs may write there.
func clearOldLiveFolder(agentDir string) {
	if agentDir == "" {
		return
	}

	live := filepath.Join(agentDir, "piglin", "live")

	info, err := os.Lstat(live)
	if err != nil || !info.IsDir() {
		return
	}

	removeFiles(live, oldLiveFile)

	for _, e := range entriesOf(live) {
		if e.IsDir() && oldItemsFolder.MatchString(e.Name()) {
			items := filepath.Join(live, e.Name())
			removeFiles(items, nil)

			_ = os.Remove(items) // fails while something is left in it
		}
	}

	_ = os.Remove(live) // fails while something is left in it
}

// The names earlier versions gave, from a hash of the session file.
var (
	oldLiveFile    = regexp.MustCompile(`^[0-9a-f]{16}\.json$`)
	oldItemsFolder = regexp.MustCompile(`^[0-9a-f]{16}\.items$`)
)

// removeFiles removes the regular files directly in dir whose name matches; a nil name matches all.
func removeFiles(dir string, name *regexp.Regexp) {
	for _, e := range entriesOf(dir) {
		if e.Type().IsRegular() && (name == nil || name.MatchString(e.Name())) {
			_ = os.Remove(filepath.Join(dir, e.Name())) // the next start tries again
		}
	}
}

// entriesOf lists dir without following links; none when it cannot be read.
func entriesOf(dir string) []fs.DirEntry {
	entries, _ := os.ReadDir(dir) // what was read before an error still counts

	return entries
}
