package frontend

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func footer(trees ...nodes) (fe.Footer, bool) {
	for _, tree := range trees {
		for _, e := range tree {
			if f, ok := e.node.(fe.Footer); ok {
				return f, true
			}
		}
	}

	return fe.Footer{}, false
}
