package crushbase24

// Theme is one scheme as a PiG theme.
type Theme struct {
	ID     string
	Name   string
	Author string
	Dark   bool
	Colors map[string]string
	Export map[string]string
	// Swatch is base08 to base0F as "#rrggbb".
	Swatch []string
}

// Entry is what the index file says about a theme: what the frontend shows in the theme picker.
type Entry struct {
	Name   string   `json:"name"`
	Author string   `json:"author"`
	Dark   bool     `json:"dark"`
	Swatch []string `json:"swatch"`
}
