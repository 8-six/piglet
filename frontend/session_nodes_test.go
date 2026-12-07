package frontend

import (
	"slices"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestNodesInsertClampsToTheEnds(t *testing.T) {
	var tree nodes

	tree.apply(fe.Op{Kind: fe.Insert, ID: "a", Index: 0, Node: fe.Footer{}})
	tree.apply(fe.Op{Kind: fe.Insert, ID: "b", Index: 9, Node: fe.Footer{}})
	tree.apply(fe.Op{Kind: fe.Insert, ID: "c", Index: -3, Node: fe.Footer{}})

	if got := idsOf(tree); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Fatalf("inserts = %v, want [c a b]", got)
	}
}

func TestNodesUpdateKeepsThePlace(t *testing.T) {
	tree := nodes{{id: "a", node: fe.Footer{}}, {id: "b", node: fe.Footer{}}}

	tree.apply(fe.Op{Kind: fe.Update, ID: "b", Node: fe.Footer{Model: "m"}})

	if f, ok := tree[1].node.(fe.Footer); !ok || f.Model != "m" || tree[1].id != "b" {
		t.Errorf("update moved or missed the node: %v", idsOf(tree))
	}

	tree.apply(fe.Op{Kind: fe.Update, ID: "new", Index: 0, Node: fe.Footer{}})

	if got := idsOf(tree); !slices.Equal(got, []string{"new", "a", "b"}) {
		t.Errorf("an update of an unknown id inserts it: %v", got)
	}
}

func TestNodesRemove(t *testing.T) {
	tree := nodes{{id: "a"}, {id: "b"}}

	tree.apply(fe.Op{Kind: fe.Remove, ID: "a"})
	tree.apply(fe.Op{Kind: fe.Remove, ID: "missing"})

	if got := idsOf(tree); !slices.Equal(got, []string{"b"}) {
		t.Errorf("after removes = %v", got)
	}
}

func idsOf(tree nodes) []string {
	ids := make([]string, 0, len(tree))
	for _, e := range tree {
		ids = append(ids, e.id)
	}

	return ids
}
