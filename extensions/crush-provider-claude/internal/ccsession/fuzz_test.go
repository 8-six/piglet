package ccsession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzTranscript (8-six/pigpen addition): a session file of any content must not panic the reader, the cut resolution
// or the tool-result index.
func FuzzTranscript(f *testing.F) {
	for _, l := range []string{recU1, recA1, recR1, recAt, recQ, recA2, recAu} {
		f.Add(l + "\n" + l)
	}

	f.Add(strings.Join([]string{recU1, recA1, recR1, recA2}, "\n"))
	f.Add(`{"type":"user","uuid":"u","parentUuid":7,"message":{"content":[1,{"type":"tool_result"}]}}` + "\n{")

	f.Fuzz(func(t *testing.T, data string) {
		dir := t.TempDir()
		path := SessionPath(dir, "/p", "s")

		err := os.MkdirAll(filepath.Dir(path), 0o750)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, []byte(data), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		records, err := ReadTranscript("s", "/p", dir)
		if err != nil {
			return
		}

		_ = ToolResultBlocks(records)

		for _, r := range records {
			if r.UUID != "" {
				_ = FindBoundary(records, r.UUID)
				_, _ = ResolveCut(records, r.UUID)
			}
		}
	})
}
