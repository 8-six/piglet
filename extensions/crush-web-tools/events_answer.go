package crushwebtools

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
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
// call within claimTimeout, and the extension then runs it.
func (a *answers) claimed(ctx context.Context, sctx sdk.Context, id string) (Answer, bool) {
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

	if sctx.Events().Emit(AskChannel, Ask{ToolCallID: id}) != nil {
		return Answer{}, false
	}

	timer := time.NewTimer(claimTimeout)
	defer timer.Stop()

	for {
		select {
		case ans := <-ch:
			if !ans.Handled {
				return Answer{}, false
			}

			if !ans.Pending {
				return ans, true
			}

			timer.Stop()
		case <-timer.C:
			return Answer{}, false
		case <-ctx.Done():
			return Answer{ToolCallID: id, Handled: true, Text: "web tool cancelled", IsError: true}, true
		}
	}
}

// claimTimeout is how long a call waits for a provider to say whether it ran the call.
const claimTimeout = 2 * time.Second

func decodeAnswer(data any) Answer {
	var ans Answer

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ans)
	}

	return ans
}
