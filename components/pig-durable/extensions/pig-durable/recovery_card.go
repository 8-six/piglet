package pigdurable

import (
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	cardPad    = "  "   // the chat's card column, where tool card headers start
	cardIndent = "    " // a card body's column, two cells in from its header
	shortRunes = 8      // of an ID, enough to tell runs and jobs apart

	detailResumed = "resumed"
	detailAgents  = "agents"
	detailJobs    = "jobs"
	detailTurn    = "turn"
	detailID      = "id"
	detailMode    = "mode"
	detailCommand = "command"
	detailLog     = "log"
)

// messageRenderer draws the resume notice as a compact card: what was resumed in the header, then one row for each
// subagent, job and cut turn. The model reads the message's content instead.
func messageRenderer(ctx sdk.Context, message map[string]any, _ sdk.MessageRenderOptions, width int) ([]string, error) {
	details, _ := message["details"].(map[string]any)

	return noticeRows(cards.Painter(ctx), details, width), nil
}

func noticeRows(p rowtext.Paint, details map[string]any, width int) []string {
	what, _ := details[detailResumed].(string)
	head := cardPad + p.Do(rowtext.TokenSuccess, rowtext.GlyphDone) + " " +
		p.Do(rowtext.TokenAccent, "Resumed") + " " + what
	rows := []string{head}
	room := width - len(cardIndent) - len(cardPad)

	add := func(token, text string) {
		rows = append(rows, cardIndent+p.Do(token, rowtext.Cut(text, max(room, 1))))
	}

	agentRows, _ := details[detailAgents].([]any)
	for _, raw := range agentRows {
		run, _ := raw.(map[string]any)
		mode, _ := run[detailMode].(string)
		id, _ := run[detailID].(string)
		add(rowtext.TokenMuted, "subagent "+mode+" "+shortTail(id)+" · continues in the background")
	}

	jobRows, _ := details[detailJobs].([]any)
	for _, raw := range jobRows {
		job, _ := raw.(map[string]any)
		id, _ := job[detailID].(string)
		command, _ := job[detailCommand].(string)
		logPath, _ := job[detailLog].(string)
		command, _, _ = strings.Cut(command, "\n")
		add(rowtext.TokenMuted, "bash job "+head8(id)+" · not run again · $ "+command)

		// The path wraps: the card is the only place the user reads it.
		for _, part := range rowtext.Wrap(logPath, room) {
			add(rowtext.TokenDim, part)
		}
	}

	if turn, _ := details[detailTurn].(bool); turn {
		add(rowtext.TokenMuted, "the last turn was cut off · the model checks before repeating")
	}

	return rows
}

// head8 is the start of a job's ID.
func head8(id string) string { return id[:min(len(id), shortRunes)] }

// shortTail is the run number that ends a subagent's ID, such as "#1".
func shortTail(id string) string { return "#" + id[strings.LastIndex(id, "-")+1:] }
