package piglincore

import (
	"path/filepath"
	"testing"
)

func TestLivePath_NeedsBothParts(t *testing.T) {
	t.Parallel()

	if livePath("", "/s.jsonl") != "" || livePath("d", "") != "" {
		t.Error("a path was made from nothing")
	}

	if got := livePath("d", "/s.jsonl"); filepath.Dir(got) != filepath.Join("d", "piglin", "live") {
		t.Errorf("path = %q", got)
	}
}
