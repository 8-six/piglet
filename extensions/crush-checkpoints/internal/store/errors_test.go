package store

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorsRemainDistinctWhenWrapped(t *testing.T) {
	all := []error{
		ErrTooLarge, ErrUnsupportedFile, ErrOutsideWorkspace, ErrChanged, ErrCorrupt, ErrIndexInvalid,
		ErrIncomplete, ErrConflict, ErrNothingToUndo, ErrNothingToRedo, ErrUnknownTurn, ErrRollback, ErrIndexNotSaved,
	}
	for i, target := range all {
		wrapped := fmt.Errorf("operation: %w", target)
		for j, other := range all {
			if errors.Is(wrapped, other) != (i == j) {
				t.Errorf("error %d matches %d", i, j)
			}
		}
	}
}
