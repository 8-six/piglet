package trufflecore

import (
	"testing"
)

func TestState_RefreshGitNowLeavesNoRepositoryAlone(t *testing.T) {
	t.Parallel()

	s := &state{}
	s.refreshGitNow(t.Context(), t.TempDir())
	s.refreshGit()

	if s.git != nil {
		t.Errorf("git = %+v", s.git)
	}
}
