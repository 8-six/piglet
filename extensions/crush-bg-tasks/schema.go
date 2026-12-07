package crushbash

// Tab describes a settings page written by the frontend.
type Tab struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Order  int        `json:"order"`
	File   string     `json:"file"`
	Note   string     `json:"note,omitempty"`
	Groups []TabGroup `json:"groups"`
}

// TabGroup groups related fields on a settings page.
type TabGroup struct {
	Title  string     `json:"title"`
	Fields []TabField `json:"fields"`
}

// TabField describes one editable setting.
type TabField struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Help    string `json:"help"`
	Type    string `json:"type"`
	Min     int    `json:"min,omitempty"`
	Max     int    `json:"max,omitempty"`
	Default any    `json:"default"`
}
