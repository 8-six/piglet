package trufflecore

import (
	"os"
	"path/filepath"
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

func TestState_AClosedStatePublishesNothing(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "live.json")
	s := &state{closed: true}

	err := s.publish(path, liveFile{})

	_, statErr := os.Stat(path)
	if err != nil || statErr == nil {
		t.Errorf("a closed state wrote %s: %v", path, err)
	}

	s.open()

	err = s.publish(path, liveFile{})

	_, statErr = os.Stat(path)
	if err != nil || statErr != nil {
		t.Errorf("an open state did not write: %v, %v", err, statErr)
	}
}
