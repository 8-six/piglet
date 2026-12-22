package bridge

import (
	"os"
	"strings"
	"testing"
)

func TestSessionState_SaveLoadDelete(t *testing.T) {
	dir := t.TempDir()
	in := SessionState{CCSessionID: "cc", Cwd: "/w", Model: "m", PromptDigest: "d", Recording: rec(true, false)}
	in.UUIDs[1] = ""

	err := SaveSessionState(dir, "pi", in)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(statePath(dir, "pi"))
	if err != nil || info.Mode().Perm() != stateFileMode {
		t.Errorf("mode = %v, %v", info, err)
	}

	got, rejected, err := LoadSessionState(dir, "pi")
	if err != nil || rejected != "" || !got.DirtyTail || got.UUIDs[0] != "ua" || got.UUIDs[1] != "" {
		t.Fatalf("loaded = %+v, %q, %v", got, rejected, err)
	}
}

func TestDeleteSessionState_IsIdempotent(t *testing.T) {
	dir := t.TempDir()

	err := SaveSessionState(dir, "pi", SessionState{
		CCSessionID: "cc", Cwd: "/w", Model: "m", PromptDigest: "d", Recording: emptyRecording(),
	})
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		err = DeleteSessionState(dir, "pi")
		if err != nil {
			t.Fatal(err)
		}
	}

	got, rejected, err := LoadSessionState(dir, "pi")
	if got != nil || rejected != "" || err != nil {
		t.Errorf("after delete = %+v, %q, %v", got, rejected, err)
	}

	err = SaveSessionState(dir, "pi", SessionState{Recording: emptyRecording()})
	if err == nil {
		t.Error("an empty state was saved")
	}
}

func TestDecodeSessionState_SaysWhyItRejects(t *testing.T) {
	full := `"ccSessionId":"c","cwd":"/","model":"m","promptDigest":"d"`

	for body, want := range map[string]string{
		`{`:             "invalid JSON",
		`[]`:            "expected an object",
		`null`:          "expected an object",
		`{}`:            "missing version",
		`{"version":2}`: "unsupported version",
		`{"version":1}`: "missing ccSessionId",
		`{"version":1,` + full + `,"digests":null,"uuids":[],"cuttable":[]}`:        "must be arrays",
		`{"version":1,` + full + `,"digests":["a"],"uuids":[""],"cuttable":[true]}`: "invalid session recording",
		`{"version":1,"ccSessionId":1,"cwd":"/","model":"m","promptDigest":"d",` +
			`"digests":[],"uuids":[],"cuttable":[]}`: "ccSessionId must be a string",
	} {
		state, reason := decodeSessionState([]byte(body))
		if state != nil || !strings.Contains(reason, want) {
			t.Errorf("%s: %q, want %q", body, reason, want)
		}
	}
}
