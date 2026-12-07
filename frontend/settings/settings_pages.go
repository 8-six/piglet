package settings

import "slices"

// Page is one tab of /settings. File is the JSON file the fields live in, and Note is a line about where it is saved.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Order int    `json:"order"`
	File  string `json:"file"`
	Note  string `json:"note,omitempty"`
	// Project is a workspace file whose keys win over File's: the page shows its value for them, marked, and still
	// writes File.
	Project string  `json:"project,omitempty"`
	Groups  []Group `json:"groups"`
}

// Group is a titled run of fields.
type Group struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

// Sorted returns the pages by Order, keeping the given order between equal ones, without the pages that have no title
// or no file to write to.
func Sorted(pages []Page) []Page {
	kept := make([]Page, 0, len(pages))

	for _, p := range pages {
		if p.Title != "" && p.File != "" {
			kept = append(kept, p)
		}
	}

	slices.SortStableFunc(kept, func(a, b Page) int { return a.Order - b.Order })

	return kept
}

// Fields are the page's fields in order, without the group titles.
func (p Page) Fields() []Field {
	var out []Field

	for _, g := range p.Groups {
		out = append(out, g.Fields...)
	}

	return out
}
