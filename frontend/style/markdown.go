package style

import (
	"fmt"
	"maps"
	"sync"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// Markdown renders Markdown in the theme's colours. The zero value is ready; renderers are kept per width and dropped
// when the theme's colours change.
type Markdown struct {
	mu        sync.Mutex // guards colors and renderers; chroma's style registry is shared, so renders are serialised
	colors    map[string]string
	renderers map[int]*glamour.TermRenderer
	plain     map[int]*glamour.TermRenderer // RenderPlain's, which use no colours and survive theme changes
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

	return render(renderer, src)
}

// RenderPlain lays src out as Markdown in plain characters and no colours, wrapped at width, for text that is painted
// in one tone afterwards, such as reasoning.
func (m *Markdown) RenderPlain(width int, src string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.plain == nil {
		m.plain = map[int]*glamour.TermRenderer{}
	}

	renderer, ok := m.plain[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(glamour.WithStyles(plainConfig()), glamour.WithWordWrap(width))
		if err != nil {
			return "", fmt.Errorf("plain markdown renderer at width %d: %w", width, err)
		}

		m.plain[width] = renderer
	}

	return render(renderer, src)
}

// plainConfig is glamour's plain-character style without the marks it writes around emphasis and without the document
// margin, since the caller indents the text itself.
func plainConfig() gansi.StyleConfig {
	c := styles.ASCIIStyleConfig
	zero := uint(0)

	c.Document.Margin = &zero
	c.Strong.BlockPrefix, c.Strong.BlockSuffix = "", ""
	c.Emph.BlockPrefix, c.Emph.BlockSuffix = "", ""

	return c
}

func render(renderer *glamour.TermRenderer, src string) (string, error) {
	out, err := renderer.Render(src)
	if err != nil {
		return "", fmt.Errorf("render markdown: %w", err)
	}

	return trimBlank(out), nil
}
