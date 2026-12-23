package piglincore

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/8-six/piglin/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// decode copies an event payload, which arrives as a struct in-process and as a map over the wire, into out.
func decode(data, out any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out) == nil
}

// Channels the extension listens on.
const (
	todoChannel = "pig:todos" // the todo package publishes its list here
	todoRequest = "pig:todos:request"
	// quotaChannel is where the quota package publishes a provider's quota; docs/ref/quota.md has the payload.
	quotaChannel = "pig:quota"

	// pig-prune and settings pages are requested again once listening.
	pruneChannel    = "pig:prune"
	pruneRequest    = "pig:prune:request"
	settingsChannel = settingspage.Channel
	settingsRequest = settingspage.Request

	// pig-durable publishes its modes and subagent runs on agentsChannel.
	agentsChannel = "pig:agents"
	agentsRequest = "pig:agents:request"

	// pig-durable publishes its background jobs on jobsChannel.
	jobsChannel = "pig:jobs"
	jobsRequest = "pig:jobs:request"
)

// settingsTab is a /settings page an extension announced; only its id and order are read here, the rest is relayed.
type settingsTab struct {
	ID    string `json:"id"`
	Order int    `json:"order"`
	raw   json.RawMessage
}

// listen subscribes to the event bus channels once per extension instance.
func (s *state) listen(ctx sdk.Context) {
	s.subscribe.Do(func() {
		s.on(ctx, quotaChannel, s.storeQuota)
		s.on(ctx, todoChannel, s.storeTodos)
		s.listenRelayed(ctx)
	})
}

// listenRelayed relays pig-prune, pig-durable and settings pages to the live file.
func (s *state) listenRelayed(ctx sdk.Context) {
	s.on(ctx, pruneChannel, func(data any) error { return s.storeRaw(&s.prune, "prune report", data) })
	s.on(ctx, agentsChannel, func(data any) error { return s.storeRaw(&s.agents, "agents report", data) })
	s.on(ctx, jobsChannel, func(data any) error { return s.storeRaw(&s.jobs, "jobs report", data) })
	s.on(ctx, settingsChannel, s.storeSettingsTab)
	// events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(settingsRequest, nil) // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(pruneRequest, nil)    // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(agentsRequest, nil)   // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(jobsRequest, nil)     // events are best effort; without the bus the panel stays empty
	_ = ctx.Events().Emit(todoRequest, nil)     // events are best effort; without the bus the panel stays empty
}

// on listens on channel; store keeps the payload and the live file is republished after it. The sender waits for this,
// so nothing is read from PiG.
func (s *state) on(ctx sdk.Context, channel string, store func(data any) error) {
	_, _ = ctx.Events().On(channel, func(_ sdk.Context, data any) error {
		err := store(data)
		if err != nil {
			return err
		}

		s.mu.Lock()
		_ = s.republish(s.path) // the live file is best effort; the next change rewrites it
		s.mu.Unlock()

		return nil
	})
}

// storeQuota keeps a provider's quota; a payload that cannot be shown is ignored.
func (s *state) storeQuota(data any) error {
	q, ok := parseQuota(data)
	if !ok {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.quotas == nil {
		s.quotas = map[string]quotaEntry{}
	}

	s.quotas[q.Provider] = q

	return nil
}

// storeTodos keeps the to-do list.
func (s *state) storeTodos(data any) error {
	var list struct {
		Todos []todoItem `json:"todos"`
	}
	if !decode(data, &list) {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.todos = list.Todos

	return nil
}

// storeRaw keeps a report as it came, so the live file relays it whole; what names it in the error.
func (s *state) storeRaw(dst *json.RawMessage, what string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode %s: %w", what, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	*dst = raw

	return nil
}

// storeSettingsTab keeps an announced /settings page; a payload without an id is dropped.
func (s *state) storeSettingsTab(data any) error {
	var page settingsTab

	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode settings page: %w", err)
	}

	err = json.Unmarshal(raw, &page)
	if err != nil {
		return fmt.Errorf("decode settings page: %w", err)
	}

	if page.ID == "" {
		return nil
	}

	page.raw = raw

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.tabs == nil {
		s.tabs = map[string]settingsTab{}
	}

	s.tabs[page.ID] = page

	return nil
}

// settingsTabs are the announced pages as they came, sorted by order and then id. The caller holds mu.
func (s *state) settingsTabs() []json.RawMessage {
	pages := slices.Collect(maps.Values(s.tabs))
	slices.SortFunc(pages, func(a, b settingsTab) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})

	raws := make([]json.RawMessage, 0, len(pages))
	for _, page := range pages {
		raws = append(raws, page.raw)
	}

	return raws
}
