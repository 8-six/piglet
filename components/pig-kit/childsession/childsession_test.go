package childsession

import (
	"slices"
	"testing"
)

func TestMembers_KeepsEachPathOnce(t *testing.T) {
	t.Parallel()

	var m Members

	for _, path := range []any{"builtin:a", "/b", "builtin:a", "", nil, 1} {
		m.add(path)
	}

	if got := m.Paths(); !slices.Equal(got, []string{"builtin:a", "/b"}) {
		t.Errorf("Paths() = %q", got)
	}
}
