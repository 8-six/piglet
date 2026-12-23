package pigopenrouter

import "testing"

func TestExtension_Loads(t *testing.T) {
	if Extension() == nil {
		t.Error("there is no extension")
	}
}
