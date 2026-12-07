package sidebar

import "github.com/8-six/pig-crush/frontend/style"

// TodoRows draws the to-do list, for the sidebar section and the To-Do overlay, with Crush's glyphs: a green check, an
// arrow for the item in progress, a bullet otherwise.
func TodoRows(p style.Palette, tasks []Task, width int) []string {
	rows := make([]string, 0, len(tasks))

	for _, task := range tasks {
		r := row{icon: p.Fg(style.FgMoreSubtle, style.TodoPending), title: task.Content}

		switch task.Status {
		case "completed":
			r.icon = p.Fg(style.Success, style.TodoDone)
		case "in_progress":
			r.icon = p.Fg(style.Primary, style.TodoInProgress)

			if task.ActiveForm != "" {
				r.title = task.ActiveForm
			}
		default:
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}
