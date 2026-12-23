package chat

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// Model is the model a turn ran on.
type Model struct{ Provider, Name string }

// noteModel remembers the model a turn starts on. The turns of a reopened session come without figures, so without a
// footer to name it in.
func (c *Chat) noteModel(id string, node fe.Node) {
	if _, ok := node.(fe.AssistantTurn); !ok || c.footer.Model == "" {
		return
	}

	if _, known := c.models[id]; known {
		return
	}

	if c.models == nil {
		c.models = map[string]Model{}
	}

	c.models[id] = Model{Provider: c.footer.Provider, Name: c.footer.Model}
}

// modelOf is the model of the turn id, the current one for a turn that came before any footer.
func (c *Chat) modelOf(id string) Model {
	if model, ok := c.models[id]; ok {
		return model
	}

	return Model{Provider: c.footer.Provider, Name: c.footer.Model}
}
