package quota

import (
	"strconv"
	"time"

	"github.com/8-six/pig-crush/frontend/style"
)

// detailLines is the detail page of the focused window, model or history: every figure the provider gave for it.
func (v *View) detailLines(palette style.Palette, _ int) []string {
	var lines []string

	add := func(key, value string) {
		if value != "" {
			lines = append(lines, kv(palette, key, value, kvWidth))
		}
	}

	switch v.focus.kind {
	case kindWindow:
		v.windowDetail(add, v.Data.Windows, v.focus.index)
	case kindModel:
		if v.focus.index < len(v.Data.Models) {
			m := v.Data.Models[v.focus.index]
			add("Model", m.Model)
			add("Status", m.Status)

			if m.AvailableAt > 0 {
				add("Available", time.Unix(m.AvailableAt, 0).Format(stampLayout))
			}

			for i := range m.Windows {
				lines = append(lines, "")

				v.windowDetail(add, m.Windows, i)
			}
		}
	case kindSeries:
		lines = v.seriesDetail(palette)
	default:
	}

	if len(lines) == 0 {
		lines = []string{palette.Fg(style.FgMostSubtle, "Nothing more to show.")}
	}

	return lines
}

const stampLayout = "Mon 02 Jan 15:04"

// windowDetail adds the figures of one window.
func (v *View) windowDetail(add func(key, value string), windows []Window, index int) {
	if index >= len(windows) {
		return
	}

	w := windows[index]

	add("Window", w.Label)
	add("Used", strconv.Itoa(w.Percent())+"%")

	if w.Seconds > 0 {
		add("Length", Countdown(time.Duration(w.Seconds)*time.Second))
	}

	if left, ok := w.Left(v.Now); ok {
		add("Resets in", Countdown(left))
		add("Resets at", time.Unix(w.ResetsAt, 0).Format(stampLayout))
	}
}

func (v *View) seriesDetail(palette style.Palette) []string {
	if v.focus.index >= len(v.Data.History) {
		return nil
	}

	s := v.Data.History[v.focus.index]
	lines := []string{kv(palette, "History", s.Label, kvWidth)}

	for _, p := range s.Points {
		when := ""
		if p.At > 0 {
			when = time.Unix(p.At, 0).Format(stampLayout)
		}

		lines = append(lines, kv(palette, when, formatValue(p.Value, s.Unit), len(stampLayout)))
	}

	return lines
}

func kv(palette style.Palette, key, value string, keyWidth int) string {
	return palette.Fg(style.FgMoreSubtle, pad(key, keyWidth)) + " " + palette.Fg(style.FgBase, value)
}

const kvWidth = 10
