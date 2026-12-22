package trufflecore

import (
	"testing"
)

func TestExtension_Builds(t *testing.T) {
	t.Parallel()

	if Extension() == nil {
		t.Fatal("no extension")
	}

	got, err := noResult()
	if got != nil || err != nil {
		t.Errorf("noResult = %v, %v", got, err)
	}
}
