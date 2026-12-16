package keybinds

// TogglesSidebar reports whether input is ctrl+shift+s, which focuses the sidebar where the terminal sends it (kitty
// keyboard protocol) and leaves it again.
func TogglesSidebar(input string) bool { return chord(input, "s") }
