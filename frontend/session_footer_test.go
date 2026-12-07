package frontend

import (
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestFooterIsTheFirstFoundInTreeOrder(t *testing.T) {
	dock := nodes{{id: "e", node: fe.Editor{}}, {id: "f", node: fe.Footer{Model: "dock"}}}
	overlay := nodes{{id: "o", node: fe.Footer{Model: "overlay"}}}

	if f, ok := footer(nodes{}, dock, overlay); !ok || f.Model != "dock" {
		t.Errorf("footer = %+v, %v; want the dock's", f, ok)
	}

	if _, ok := footer(nodes{{id: "e", node: fe.Editor{}}}); ok {
		t.Error("found a footer in a tree without one")
	}
}
