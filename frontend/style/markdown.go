package style

import (
	"fmt"
	"maps"
	"sync"

	"charm.land/glamour/v2"
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// Markdown renders Markdown in the theme's colours. The zero value is ready; renderers are kept per width and dropped
// when the theme's colours change.
type Markdown struct {
	mu        sync.Mutex // guards colors and renderers; chroma's style registry is shared, so renders are serialised
	colors    map[string]string
	renderers map[int]*glamour.TermRenderer
}

// Render returns src as styled lines wrapped at width, with surrounding blank lines trimmed.
func (m *Markdown) Render(theme *fe.Theme, width int, src string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var colors map[string]string
	if theme != nil {
		colors = theme.Colors
	}

	if m.renderers == nil || !maps.Equal(m.colors, colors) {
		m.colors = maps.Clone(colors)
		m.renderers = map[int]*glamour.TermRenderer{}
	}

	renderer, ok := m.renderers[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(
			glamour.WithStyles(config(theme)),
			glamour.WithWordWrap(width),
			glamour.WithChromaFormatter("terminal16m"),
		)
		if err != nil {
			return "", fmt.Errorf("markdown renderer at width %d: %w", width, err)
		}

		m.renderers[width] = renderer
	}

	out, err := renderer.Render(src)
	if err != nil {
		return "", fmt.Errorf("render markdown: %w", err)
	}

	return trimBlank(out), nil
}
