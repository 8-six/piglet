package frontend

import (
	"slices"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

type entry struct {
	id   string
	node fe.Node
}

// nodes is the retained tree of one region, in display order.
type nodes []entry

func (n *nodes) apply(op fe.Op) {
	at := slices.IndexFunc(*n, func(e entry) bool { return e.id == op.ID })

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}
	case fe.Update:
		if at >= 0 {
			(*n)[at].node = op.Node

			return
		}

		fallthrough
	case fe.Insert:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}

		*n = slices.Insert(*n, min(max(op.Index, 0), len(*n)), entry{id: op.ID, node: op.Node})
	default:
	}
}
