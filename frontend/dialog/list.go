package dialog

// PageRows is how many rows a page move steps.
const PageRows = 10

// Step is the index a move command leads to from at in a list of total rows, or -1 for an empty list. Up and down wrap
// at the ends like Crush's lists, page moves stop there, and home and end jump. at -1 means nothing is selected yet.
// This is the one list model: every list overlay moves through it.
func Step(total, at int, cmd Command) int {
	if total <= 0 {
		return -1
	}

	at = min(at, total-1)

	switch cmd { //nolint:exhaustive // only the moving commands lead anywhere
	case CmdTop:
		return 0
	case CmdBottom:
		return total - 1
	case CmdUp:
		if at < 0 {
			return total - 1
		}

		return (at - 1 + total) % total
	case CmdDown:
		return (at + 1) % total
	case CmdPageUp:
		return max(at-PageRows, 0)
	case CmdPageDown:
		return min(max(at, 0)+PageRows, total-1)
	default:
		return max(at, 0)
	}
}
