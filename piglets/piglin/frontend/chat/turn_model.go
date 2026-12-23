package chat

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// Model is the model a turn ran on.
type Model struct{ Provider, Name string }

// noteModel remembers the model a turn starts on: by node ID, and by message ID once the turn has one, as a reload
// makes the nodes again. PiG does not tell the model of a stored turn.
func (c *Chat) noteModel(id string, node fe.Node) {
	turn, ok := node.(fe.AssistantTurn)
	if !ok {
		return
	}

	model := c.modelOf(id, turn.MessageID)
	if model == (Model{}) {
		if c.footer.Model == "" || stored(turn) {
			return
		}

		model = Model{Provider: c.footer.Provider, Name: c.footer.Model}
	}

	if c.models == nil {
		c.models = map[string]Model{}
	}

	c.models[id] = model
	if turn.MessageID != "" {
		c.models[turn.MessageID] = model
	}
}

// freshTurn is how long after its end a turn may first show and still be the running model's.
const freshTurn = 2 * time.Second

// stored reports a turn of the session file. A quick turn also comes whole, but it has just ended.
func stored(turn fe.AssistantTurn) bool {
	return turn.TurnUsage != nil && time.Since(turn.Timestamp.Add(turn.TurnUsage.Duration)) > freshTurn
}

// modelOf is the model of the turn, empty when it is not known.
func (c *Chat) modelOf(id, message string) Model {
	if model, ok := c.models[id]; ok {
		return model
	}

	return c.models[message]
}
