package frontend

import "testing"

func TestFrontendIsTheCrushLayout(t *testing.T) {
	if _, ok := Frontend().(crush); !ok {
		t.Fatalf("Frontend() = %T, want the Crush layout", Frontend())
	}
}
