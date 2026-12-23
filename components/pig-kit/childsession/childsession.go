// Package childsession brings extensions into the sessions of subagents. In a Binary such a session loads only the
// members it is told to, so pig-durable adds the ones that ask.
package childsession

import (
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// The bus channels between the extensions that ask and pig-durable.
const (
	channel = "pig:child-extension"         // carries the path of an extension that asks
	request = "pig:child-extension:request" // asks them to ask again, as pig-durable may subscribe after they started
)

// Path is what names the extension of ctx to a child session: its source path, or in a Binary its member name.
func Path(ctx sdk.Context, member string) string {
	if info, ok := ctx.ExtensionSourceInfo(); ok {
		if strings.HasPrefix(info.Path, "builtin:") || strings.ContainsAny(info.Path, `/\`) {
			return info.Path
		}
	}

	return "builtin:" + member
}

// Joiner asks for an extension to be in every child session; the zero value is ready.
type Joiner struct {
	once sync.Once // subscribes to request once
}

// Join asks for the extension of ctx, called member in a Binary.
func (j *Joiner) Join(ctx sdk.Context, member string) {
	path := Path(ctx, member)

	j.once.Do(func() {
		// Events are best effort; without the bus there are no subagents.
		_, _ = ctx.Events().On(request, func(ctx sdk.Context, _ any) error {
			return ctx.Events().Emit(channel, path)
		})
	})

	_ = ctx.Events().Emit(channel, path) // events are best effort; without the bus there are no subagents
}

// Members are the extensions that asked. The zero value is ready; safe for concurrent use.
type Members struct {
	once  sync.Once  // subscribes to channel once
	mu    sync.Mutex // guards paths
	paths []string
}

// Listen collects the extensions that ask from now on, and those that asked before.
func (m *Members) Listen(ctx sdk.Context) {
	m.once.Do(func() {
		// Events are best effort; without the bus nobody asks.
		_, _ = ctx.Events().On(channel, func(_ sdk.Context, path any) error {
			m.add(path)

			return nil
		})
	})

	_ = ctx.Events().Emit(request, nil) // events are best effort; without the bus nobody asks
}

// Paths are the paths of the extensions that asked, each once.
func (m *Members) Paths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.paths)
}

func (m *Members) add(data any) {
	path, _ := data.(string)

	m.mu.Lock()
	defer m.mu.Unlock()

	if path != "" && !slices.Contains(m.paths, path) {
		m.paths = append(m.paths, path)
	}
}
