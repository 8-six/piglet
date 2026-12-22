package pigdurable

import "testing"

// One extension registers the three features and recovery; a name clash between them would panic here.
func TestExtension_BuildsPerSession(t *testing.T) {
	first, second := Extension(), Extension()

	if first == nil || first == second {
		t.Fatal("every session needs its own instance")
	}
}
