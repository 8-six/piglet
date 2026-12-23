package piglincore

import (
	"unicode/utf8"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

const todoTitle = "To-Do"

// todoRows is the to-do list as rows.
func todoRows(p rowtext.Paint, todos []todoItem) []string {
	if len(todos) == 0 {
		return []string{p.Do(rowtext.TokenMuted, "No to-dos yet.")}
	}

	width := screenWidth - utf8.RuneCountInString(icon.Pending.Lead())

	rows := make([]string, 0, len(todos))
	for _, item := range todos {
		item.Content = rowtext.Cut(item.Content, width)
		item.ActiveForm = rowtext.Cut(item.ActiveForm, width)

		switch item.Status {
		case "completed":
			rows = append(rows, p.Do(rowtext.TokenSuccess, icon.Done.String())+" "+p.Do(rowtext.TokenMuted, item.Content))
		case "in_progress":
			text := item.Content
			if item.ActiveForm != "" {
				text = item.ActiveForm
			}

			rows = append(rows, p.Do(rowtext.TokenAccent, icon.Running.String())+" "+p.Do(rowtext.TokenText, text))
		default:
			rows = append(rows, p.Do(rowtext.TokenMuted, icon.Pending.String())+" "+p.Do(rowtext.TokenText, item.Content))
		}
	}

	return rows
}
