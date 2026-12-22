package trufflequota

import (
	"testing"
)

func TestExtension_Builds(t *testing.T) {
	t.Parallel()

	if Extension() == nil {
		t.Fatal("no extension")
	}
}
