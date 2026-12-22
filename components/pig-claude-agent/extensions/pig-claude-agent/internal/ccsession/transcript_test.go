package ccsession

import (
	"os"
	"path/filepath"
	"testing"
)

const transcript = `{"type":"user","uuid":"u1","parentUuid":null,"message":{"content":"q"}}
{"type":"api-request","uuid":"audit"}

{"type":"assistant","uuid":"a1","parentUuid":"u1","message":{"content":[{"type":"text"}]}}
{"type":"attachment","uuid":"x1","parentUuid":"a1","attachment":{"type":"queued_command","source_uuid":"q1"}}
`

func loadBody(t *testing.T, body string) ([]Record, error) {
	t.Helper()

	claudeDir, project := t.TempDir(), t.TempDir()
	path := SessionPath(claudeDir, project, "s")

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return ReadTranscript("s", project, claudeDir)
}

func TestReadTranscript_SkipsAuditAndToleratesATornTail(t *testing.T) {
	records, err := loadBody(t, transcript+`{"type":"us`)
	if err != nil || len(records) != 3 {
		t.Fatalf("records = %d, %v", len(records), err)
	}

	if !records[0].parentNull || records[1].ParentUUID != "u1" || len(records[1].Content) != 1 {
		t.Errorf("decoded = %+v", records[:2])
	}

	_, err = loadBody(t, "{broken\n")
	if err == nil {
		t.Error("a broken whole line was accepted")
	}
}

func TestFindBoundary_MatchesAQueuedCommandSource(t *testing.T) {
	records, err := loadBody(t, transcript)
	if err != nil {
		t.Fatal(err)
	}

	for uuid, want := range map[string]int{"u1": 0, "x1": 2, "q1": 2, "none": -1} {
		if got := FindBoundary(records, uuid); got != want {
			t.Errorf("FindBoundary(%q) = %d, want %d", uuid, got, want)
		}
	}

	for _, uuid := range []string{"", "none"} {
		_, err = boundaryIndex(records, uuid)
		if err == nil {
			t.Errorf("boundary %q was resolved", uuid)
		}
	}
}
