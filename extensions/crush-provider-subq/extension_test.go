package crushprovidersubq

import "testing"

func TestExtensionBuilds(t *testing.T) {
	if Extension() == nil {
		t.Fatal("Extension() = nil")
	}
}
