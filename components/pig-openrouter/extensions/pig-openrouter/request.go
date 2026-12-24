package pigopenrouter

import (
	"errors"
	"maps"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/advice"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// route puts the user's rules into a request to OpenRouter. They go over what models.json says.
func (a *app) route(ctx sdk.Context, data map[string]any) (any, error) {
	payload, _ := data["payload"].(map[string]any)
	model, _ := payload["model"].(string)

	if !toOpenRouter(ctx, data["provider"], model) {
		return nil, nil //nolint:nilnil // nil leaves the request as it is
	}

	a.load(ctx)

	err := a.blocked()
	if err != nil {
		return block(data["provider"], blockedText(err)), nil
	}

	settings := a.config()
	rule := settings.For(model)

	fields, err := fieldsFor(payload, &rule)
	if err != nil {
		return block(data["provider"], "The request was not sent: "+err.Error()+"."), nil //nolint:nilerr // it is the answer
	}

	if len(fields) == 0 {
		return nil, nil //nolint:nilnil // nil leaves the request as it is
	}

	payload["provider"] = merged(payload["provider"], fields)

	return payload, nil
}

var errNoObject = errors.New("it has no place for the OpenRouter rules")

// fieldsFor are the members of rule that the API of payload knows. Only the Images API takes a prompt.
func fieldsFor(payload map[string]any, rule *routing.Rule) (map[string]any, error) {
	if _, images := payload["prompt"]; images {
		return rule.ImageFields() //nolint:wrapcheck // its text is what the user reads
	}

	fields := rule.Fields()
	if payload == nil && len(fields) > 0 {
		return nil, errNoObject
	}

	return fields, nil
}

// block is the answer that keeps a request from being sent. Plain PiG, which names no provider in the event, does not
// know it and sends the answer itself in place of the prompt: OpenRouter refuses it, so the reason, which can have a
// path of this machine, stays out.
func block(provider any, reason string) map[string]any {
	answer := map[string]any{"block": true}
	if name, _ := provider.(string); name != "" {
		answer["reason"] = reason
	}

	return answer
}

// merged is the provider object a request has, which may be missing, with fields over it.
func merged(set any, fields map[string]any) map[string]any {
	out := map[string]any{}

	if set, ok := set.(map[string]any); ok {
		maps.Copy(out, set)
	}

	maps.Copy(out, fields)

	return out
}

// toOpenRouter reports whether a request for model goes to OpenRouter. Piglin names the provider in the event. Plain
// PiG does not: there a request for another model than the session's is one when only OpenRouter has a model of that
// id.
func toOpenRouter(ctx sdk.Context, provider any, model string) bool {
	if name, _ := provider.(string); name != "" {
		return name == providerID
	}

	if model == "" {
		return false
	}

	if ctx.Model() == model {
		return ctx.ModelProvider() == providerID
	}

	all, err := ctx.ModelRegistry().GetAvailable()

	return err == nil && onlyOpenRouter(all, model)
}

// onlyOpenRouter reports whether OpenRouter, and no other provider of models, has a model of that id.
func onlyOpenRouter(models []map[string]any, model string) bool {
	found := false

	for _, m := range models {
		if m["id"] != model {
			continue
		}

		if m["provider"] != providerID {
			return false
		}

		found = true
	}

	return found
}

// replied keeps the id of a reply from OpenRouter, and explains an error that its rules or its balance caused.
func (a *app) replied(ctx sdk.Context, data map[string]any) (any, error) {
	message, _ := data["message"].(map[string]any)
	if message["role"] != "assistant" || message["provider"] != providerID {
		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	id, _ := message["responseId"].(string)

	a.mu.Lock()
	a.reply = id
	a.mu.Unlock()

	if text, _ := message["errorMessage"].(string); text != "" && ctx.HasUI() {
		if why := advice.Failure(text); why != "" {
			ctx.Notify(why, "warning")
		}
	}

	return nil, nil //nolint:nilnil // PiG's handler signature
}

// ended asks who answered, once per turn.
func (a *app) ended(ctx sdk.Context, _ map[string]any) (any, error) {
	a.mu.Lock()
	id := a.reply
	a.reply = ""
	a.mu.Unlock()

	if cfg := a.config(); ctx.HasUI() && cfg.Reads() {
		a.store.ReadReply(id)
	}

	return nil, nil //nolint:nilnil // PiG's handler signature
}
