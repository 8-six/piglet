package dialog

// Block is a drawn dialog and where it goes.
type Block struct {
	Lines []string
	X, Y  int
	// List is the clickable list of a selector or settings dialog; nil for every other block.
	List *ListHit
	// Tabs are the clickable tab labels of a tabbed dialog: the row of the block and the cell range of each label,
	// relative to the block.
	TabRow int
	Tabs   [][2]int
	// Node is the id of the extension overlay this block draws, whose component takes clicks and the wheel through
	// Env.Click and Env.Wheel; "" for every other block.
	Node string
}

// ListHit tells where a dialog's rows are and which item each one is.
type ListHit struct {
	Node     string   // id of the node to Act on; "" for a list the frontend owns, whose items are row numbers
	Top      int      // line of the block holding the first drawn row
	Rows     []string // item id of each drawn row
	Items    []string // item id of every row, drawn or not
	Selected int      // index into Items, -1 for none
}
