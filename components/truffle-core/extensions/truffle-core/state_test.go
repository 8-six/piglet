package trufflecore

import (
	"os"
	"testing"
)

func TestState_PublishSkipsAnUnchangedFile(t *testing.T) {
	t.Parallel()

	s := &state{}
	path := t.TempDir() + "/live.json"

	err := s.publish(path, liveFile{SystemPrompt: "a"})
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	err = s.publish(path, liveFile{SystemPrompt: "a"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(path)
	if err == nil {
		t.Error("the same content was written twice")
	}

	s.remove()

	if s.path != "" {
		t.Errorf("path = %q", s.path)
	}
}
