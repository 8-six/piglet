package pigclaudeagent

import (
	"context"
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/modelpolicy"
)

// ProviderID is the id of the provider the extension registers; it is also the provider of its models and the name of
// its API.
const ProviderID = "claude"

// providerName is the name PiG shows for the provider, in the model list and the help row.
const providerName = "Claude"

// providerModels is the model list registered with PiG.
func providerModels(p *config.ProviderConfig) []map[string]any {
	return modelpolicy.ApplyLongContext(modelpolicy.BuildModels(modelpolicy.Catalog()), bridge.LongContextSettings(p))
}

// streamSimple runs one model request through the bridge; a panic becomes a failed stream.
func (a *app) streamSimple(
	ctx sdk.Context, model, piContext, options map[string]any,
) (stream *sdk.ModelEventStream, err error) {
	defer func() {
		if r := recover(); r != nil {
			stream, err = nil, panicError{r}
		}
	}()

	return a.bridge.StreamSimple(requestContext(ctx), host{ctx}, model, piContext, options)
}

// requestContext is the Go context for one stream.
func requestContext(ctx sdk.Context) context.Context {
	if sig := ctx.Signal(); sig != nil {
		return sig
	}

	// Done() returns a different channel once the request completes and may be nil, so read it once up front.
	done := ctx.Done()
	if done == nil {
		return context.Background()
	}

	return doneContext{Context: context.Background(), done: done}
}

// doneContext is a context that ends when its done channel closes.
type doneContext struct {
	//nolint:containedctx // the context ends when the channel closes
	context.Context

	done <-chan struct{}
}

// Done returns the channel the context was built on.
func (c doneContext) Done() <-chan struct{} { return c.done }

// Err is [context.Canceled] once the done channel has closed, nil before.
func (c doneContext) Err() error {
	select {
	case <-c.done:
		return context.Canceled
	default:
		return nil
	}
}

// panicError turns a recovered panic at the provider boundary into a failed stream.
type panicError struct{ value any }

// Error is the panic value, prefixed.
func (p panicError) Error() string { return "claude-bridge: panic: " + fmt.Sprint(p.value) }
