package crushquota

import (
	"context"
	"sync"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// quotaFetch requests one provider's usage asynchronously, at most once per interval when enabled for the active model.
type quotaFetch struct {
	ext *sdk.Extension
	src source

	mu       sync.Mutex // guards schedule and pending
	schedule Schedule
	pending  *providers.Quota // a result whose publication failed, tried again at the next event
}

// Refresh is the handler of the events that may call for a fetch.
func (f *quotaFetch) Refresh(ctx sdk.Context, _ map[string]any) (any, error) {
	cfg := readQuotaSettings()

	if !f.src.enabled(cfg) || ctx.ModelProvider() != f.src.id {
		f.mu.Lock()
		f.schedule.Reset()
		f.mu.Unlock()

		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	f.republish()

	f.mu.Lock()
	start := f.schedule.Begin(time.Now(), cfg.Interval())
	f.mu.Unlock()

	if !start {
		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	key := ctx.ModelRegistry().GetApiKeyForProvider(f.src.id)
	if key == nil || *key == "" || (f.src.unusable != nil && f.src.unusable(*key)) {
		f.finish(nil)

		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	go f.run(*key)

	return nil, nil //nolint:nilnil // PiG's handler signature
}

const fetchTimeout = 15 * time.Second

// run fetches with a timeout and finishes with the result; a failed fetch publishes nothing, so the last figures stay.
func (f *quotaFetch) run(token string) {
	reqCtx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()

	q, err := f.src.fetch(reqCtx, nil, token)
	if err != nil {
		q = nil // no data: the last published figures stay
	}

	f.finish(q)
}

// finish frees the schedule for the next interval and publishes q when there is one.
func (f *quotaFetch) finish(q *providers.Quota) {
	f.mu.Lock()
	f.schedule.End()
	f.mu.Unlock()

	f.publish(q)
}

// publish emits q on the quota channel; when the event bus refuses it, q is kept to be tried again at the next event.
func (f *quotaFetch) publish(q *providers.Quota) {
	if q == nil {
		return
	}

	if f.ext.Events().Emit(providers.Channel, q) != nil {
		f.mu.Lock()
		f.pending = q
		f.mu.Unlock()
	}
}

// republish tries again to publish a result whose publication failed. It leaves a running fetch alone.
func (f *quotaFetch) republish() {
	f.mu.Lock()
	q := f.pending
	f.pending = nil
	f.mu.Unlock()

	if q != nil {
		f.publish(q)
	}
}
