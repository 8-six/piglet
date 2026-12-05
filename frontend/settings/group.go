package settings

// Tab names of the settings dialog; PiG's own settings fall into the first three, pig-crush's own go in the last.
const (
	TabGeneral = "General"
	TabDisplay = "Display"
	TabImages  = "Images"
	TabCrush   = "pig-crush"
)

//nolint:gochecknoglobals // PiG 0.9.5's setting ids by tab; an id that is not listed is General
var tabOf = map[string]string{
	"show-images": TabImages, "image-width-cells": TabImages, "auto-resize-images": TabImages, "block-images": TabImages,

	"theme": TabDisplay, "hide-thinking": TabDisplay, "mermaid-rendering": TabDisplay,
	"show-hardware-cursor": TabDisplay, "editor-padding": TabDisplay, "output-padding": TabDisplay,
	"autocomplete-max-visible": TabDisplay, "clear-on-shrink": TabDisplay, "terminal-progress": TabDisplay,
	"light-theme": TabDisplay, "dark-theme": TabDisplay,
}

// TabFor is the tab of a PiG setting id.
func TabFor(id string) string {
	if tab, ok := tabOf[id]; ok {
		return tab
	}

	return TabGeneral
}
