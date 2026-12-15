package crushwebtools

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// answers routes the [Answer]s on the bus to the calls waiting for them.
type answers struct {
	mu      sync.Mutex // guards waiting and once
	waiting map[string]chan Answer
	once    sync.Once
}

// listen subscribes to [AnswerChannel] once.
func (a *answers) listen(ctx sdk.Context) {
	a.once.Do(func() {
		// Events are best effort; without the bus the panel stays empty.
		_, _ = ctx.Events().On(AnswerChannel, func(_ sdk.Context, data any) error {
			a.deliver(decodeAnswer(data))

			return nil
		})
	})
}

func (a *answers) deliver(ans Answer) {
	a.mu.Lock()
	ch := a.waiting[ans.ToolCallID]
	a.mu.Unlock()

	if ch == nil {
		return
	}

	select {
	case ch <- ans:
	default:
	}
}

// claimed asks whether the provider ran the call id itself and waits for its result. ok is false when nobody claims the
// call within claimTimeout, and the extension then runs it. A claimed call whose result does not come within
// resultTimeout, or whose ctx ends, is answered with an error, so a call never waits forever.
func (a *answers) claimed(ctx context.Context, emit func(channel string, data any) error, id string) (Answer, bool) {
	ch := make(chan Answer, 2) //nolint:mnd // the claim and the result

	a.mu.Lock()
	if a.waiting == nil {
		a.waiting = map[string]chan Answer{}
	}

	a.waiting[id] = ch
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		delete(a.waiting, id)
		a.mu.Unlock()
	}()

	if emit(AskChannel, Ask{ToolCallID: id}) != nil {
		return Answer{}, false
	}

	timer := time.NewTimer(claimTimeout)
	defer timer.Stop()

	claimed := false

	for {
		select {
		case ans := <-ch:
			if !ans.Handled {
				return Answer{}, false
			}

			if !ans.Pending {
				return ans, true
			}

			claimed = true

			timer.Reset(resultTimeout)
		case <-timer.C:
			if claimed {
				return Answer{ToolCallID: id, Handled: true, Text: "web tool: no result from the provider", IsError: true}, true
			}

			return Answer{}, false
		case <-ctx.Done():
			return Answer{ToolCallID: id, Handled: true, Text: "web tool cancelled", IsError: true}, true
		}
	}
}

// How long a call waits for a provider to say whether it ran the call, and then for the result of a claimed call.
//
//nolint:gochecknoglobals // tests shorten them
var (
	claimTimeout  = 2 * time.Second
	resultTimeout = 2 * time.Minute
)

func decodeAnswer(data any) Answer {
	var ans Answer

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ans) // malformed input keeps the zero value
	}

	return ans
}
