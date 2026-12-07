package cast

import "testing"

func TestAs(t *testing.T) {
	if got := As[string]("agent"); got != "agent" {
		t.Errorf("As string = %q, want agent", got)
	}

	if got := As[int]("agent"); got != 0 {
		t.Errorf("As int = %d, want zero", got)
	}
}
