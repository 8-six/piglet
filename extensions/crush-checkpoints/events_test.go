package crushcheckpoints

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestInputLabelsNextTurn(t *testing.T) {
	c := &checkpoints{}

	result, err := input(c)(sdk.Context{}, map[string]any{"text": "fix the bug"})
	if err != nil || result != nil || c.label != "fix the bug" {
		t.Fatalf("input = %v, %v, label %q", result, err, c.label)
	}
}
