package pigdurable

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	shortRunes = 8 // of an ID, enough to tell runs and jobs apart

	detailResumed = "resumed"
	detailAgents  = "agents"
	detailJobs    = "jobs"
	detailTurn    = "turn"
	detailID      = "id"
	detailMode    = "mode"
	detailCommand = "command"
	detailLog     = "log"
)

// messageRenderer draws the resume notice as a card. The model reads the message content instead.
func messageRenderer(
	ctx sdk.Context, message map[string]any, opts sdk.MessageRenderOptions, width int,
) ([]string, error) {
	details, _ := message["details"].(map[string]any)

	return noticeRows(cards.Painter(ctx), details, width, opts.Expanded), nil
}

func noticeRows(p rowtext.Paint, details map[string]any, width int, open bool) []string {
	what, _ := details[detailResumed].(string)
	card := cards.Message{Token: rowtext.TokenSuccess, Name: "resumed", Target: what}
	room := cards.MessageWidth(width)

	add := func(token, text string) {
		card.Body = append(card.Body, p.Do(token, rowtext.Cut(text, room)))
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

		for _, part := range cards.PathRows(logPath, width, open) {
			add(rowtext.TokenDim, part)
		}
	}

	if turn, _ := details[detailTurn].(bool); turn {
		add(rowtext.TokenMuted, "the last turn was cut off · the model checks before repeating")
	}

	return card.Rows(p, width)
}

// head8 is the start of a job's ID.
func head8(id string) string { return id[:min(len(id), shortRunes)] }

// shortTail is the run number that ends a subagent's ID, such as "#1".
func shortTail(id string) string { return "#" + id[strings.LastIndex(id, "-")+1:] }
