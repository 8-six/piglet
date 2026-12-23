package piglincore

import (
	"os"
	"path/filepath"
	"testing"
)

const oldHash = "0123456789abcdef"

// oldFolder makes an agent directory whose piglin/live holds files, and returns both paths.
func oldFolder(t *testing.T, files ...string) (agent, live string) {
	t.Helper()

	agent = t.TempDir()
	live = filepath.Join(agent, "piglin", "live")

	for _, name := range files {
		path := filepath.Join(live, name)

		err := os.MkdirAll(filepath.Dir(path), 0o750)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, nil, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	return agent, live
}

func exists(path string) bool {
	_, err := os.Lstat(path)

	return err == nil
}

func TestClearOldLiveFolder_RemovesWhatEarlierVersionsWrote(t *testing.T) {
	t.Parallel()

	agent, live := oldFolder(t, oldHash+".json", oldHash+".items/a.txt", oldHash+".items/b.txt")

	settings := filepath.Join(agent, "piglin", "settings.json")

	err := os.WriteFile(settings, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	clearOldLiveFolder(agent)

	if exists(live) || !exists(settings) {
		t.Errorf("live exists: %v, settings exist: %v", exists(live), exists(settings))
	}

	clearOldLiveFolder(agent) // nothing there
	clearOldLiveFolder("")
}

func TestClearOldLiveFolder_KeepsOtherNames(t *testing.T) {
	t.Parallel()

	keep := []string{
		"notes.json", "0123456789ABCDEF.json", oldHash + "0.json", oldHash + ".txt", "x" + oldHash + ".items/a.txt",
		"other/a.txt", oldHash + ".items/sub/a.txt",
	}
	agent, live := oldFolder(t, append([]string{oldHash + ".json", oldHash + ".items/a.txt"}, keep...)...)

	clearOldLiveFolder(agent)

	for _, name := range keep {
		if !exists(filepath.Join(live, name)) {
			t.Errorf("%s was removed", name)
		}
	}

	for _, name := range []string{oldHash + ".json", oldHash + ".items/a.txt"} {
		if exists(filepath.Join(live, name)) {
			t.Errorf("%s is still there", name)
		}
	}
}

func TestClearOldLiveFolder_FollowsNoLink(t *testing.T) {
	t.Parallel()

	_, target := oldFolder(t, oldHash+".json", "a.txt")
	agent, live := oldFolder(t, oldHash+".items/a.txt")

	links := map[string]string{
		filepath.Join(live, "aaaaaaaaaaaaaaaa.items"):    target,
		filepath.Join(live, "bbbbbbbbbbbbbbbb.json"):     filepath.Join(target, "a.txt"),
		filepath.Join(live, oldHash+".items", "link.md"): filepath.Join(target, "a.txt"),
	}
	for link, to := range links {
		err := os.Symlink(to, link)
		if err != nil {
			t.Skip("no links here: ", err)
		}
	}

	clearOldLiveFolder(agent)

	for link := range links {
		if !exists(link) {
			t.Errorf("the link %s was removed", link)
		}
	}

	linked := t.TempDir()

	err := os.Mkdir(filepath.Join(linked, "piglin"), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(target, filepath.Join(linked, "piglin", "live"))
	if err != nil {
		t.Fatal(err)
	}

	clearOldLiveFolder(linked)

	if !exists(filepath.Join(target, "a.txt")) || !exists(filepath.Join(target, oldHash+".json")) {
		t.Error("a file behind a link was removed")
	}
}
