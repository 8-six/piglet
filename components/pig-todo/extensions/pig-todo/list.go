package pigtodo

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/value"
)

// item is one entry of the list.
type item struct {
	Content string `json:"content"`
	Status  string `json:"status"`
	// ActiveForm is the text shown while the item is in progress, such as "Writing tests".
	ActiveForm string `json:"activeForm,omitempty"`
}

// list is the whole list, as the tool writes it, the event carries it and the session keeps it.
type list struct {
	Items []item `json:"todos"`
}

// errArguments marks a bad todo call; the message after it names the problem for the model.
var errArguments = errors.New("invalid arguments")

// parse reads the tool's arguments, {"todos": [{content, status, activeForm}]}, and names the first problem.
func parse(args map[string]any) (list, error) {
	raw, ok := args["todos"].([]any)
	if !ok {
		return list{}, fmt.Errorf("%w: todos must be a list of {content, status, activeForm}", errArguments)
	}

	l := list{Items: make([]item, 0, len(raw))}
	current := 0

	for i, r := range raw {
		it := itemOf(r)

		if strings.TrimSpace(it.Content) == "" {
			return list{}, fmt.Errorf("%w: todos[%d].content is empty", errArguments, i)
		}

		switch it.Status {
		case inProgress:
			current++
		case pending, completed:
		default:
			return list{}, fmt.Errorf("%w: todos[%d].status is %q; use pending, in_progress or completed",
				errArguments, i, it.Status)
		}

		l.Items = append(l.Items, it)
	}

	if current > 1 {
		return list{}, fmt.Errorf("%w: %d items are in_progress; keep exactly one in progress at a time",
			errArguments, current)
	}

	return l, nil
}

func itemOf(v any) item {
	fields := value.As[map[string]any](v)

	return item{
		Content: value.As[string](fields["content"]), Status: value.As[string](fields["status"]),
		ActiveForm: value.As[string](fields["activeForm"]),
	}
}

// fromEntries is the list the last todo on a session branch left, so it survives a reload, a tree move and a
// compaction.
func fromEntries(entries []map[string]any) list {
	for _, entry := range slices.Backward(entries) {
		msg := value.As[map[string]any](entry["message"])
		if msg["role"] != "toolResult" || msg["toolName"] != toolName || value.As[bool](msg["isError"]) {
			continue
		}

		raw, ok := value.As[map[string]any](msg["details"])["todos"]
		if !ok {
			continue
		}

		l := list{}
		for _, r := range value.As[[]any](raw) { // an emptied list is null
			l.Items = append(l.Items, itemOf(r))
		}

		return l
	}

	return list{}
}

// counts are how many items are done and how many there are.
func (l list) counts() (done, total int) {
	for _, it := range l.Items {
		if it.Status == completed {
			done++
		}
	}

	return done, len(l.Items)
}

// open reports whether an item is not completed.
func (l list) open() bool {
	done, total := l.counts()

	return done < total
}

// current is the item in progress.
func (l list) current() (item, bool) {
	for _, it := range l.Items {
		if it.Status == inProgress {
			return it, true
		}
	}

	return item{}, false
}

// label is what an item reads as: the active form while it is in progress.
func (it item) label() string {
	if it.Status == inProgress && it.ActiveForm != "" {
		return it.ActiveForm
	}

	return it.Content
}

// summary is the text the model reads back after a call.
func (l list) summary() string {
	if len(l.Items) == 0 {
		return "To-do list cleared."
	}

	done, total := l.counts()
	lines := []string{fmt.Sprintf("To-do list updated (%d/%d done):", done, total)}

	for _, it := range l.Items {
		lines = append(lines, glyph(it.Status)+" "+it.Content)
	}

	return strings.Join(lines, "\n")
}
