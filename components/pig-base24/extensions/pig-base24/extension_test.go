package pigbase24

import "testing"

// What the factory registers only shows inside a host; the end-to-end theme tests cover it.
func TestExtension_Builds(t *testing.T) {
	t.Parallel()

	if Extension() == nil {
		t.Fatal("no extension")
	}
}
