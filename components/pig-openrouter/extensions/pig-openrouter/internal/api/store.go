package api

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// Store reads the API in the background and keeps what it read, so a screen and a notice never wait for the network.
// It is safe for concurrent use. The values it hands out are shared and must not be changed.
type Store struct {
	// Source is the client for the next request.
	Source func() Client

	mu    sync.Mutex // guards the fields below and what answers holds
	now   *answers
	watch func()
}

// answers is what one client was told. Another key or address starts new ones, so an answer on its way is kept with the
// client that asked for it.
type answers struct {
	client    Client
	endpoints map[string]kept[[]Endpoint]
	zdr       kept[ZDR]
	providers kept[[]Provider]
	key       kept[*Key]
	credits   kept[*Credits]
	last      *Generation
}

// kept is a value, when it was read, and how the last read went.
type kept[T any] struct {
	value T
	at    time.Time
	err   error
	busy  bool
}

// View is what the store has at one moment.
type View struct {
	Endpoints []Endpoint
	ZDR       ZDR
	Providers []Provider
	Key       *Key
	Credits   *Credits
	Last      *Generation
	// AccountAt is when the key and the balance were read, zero until both answered.
	AccountAt time.Time
	// Reading reports that the endpoints, or the providers without a model, are on their way for the first time.
	Reading bool
	// ReadingAccount reports the same of the key.
	ReadingAccount bool
	// Err is why there are none, KeyErr why nothing is known of the key, and CreditsErr why there is no balance.
	Err, KeyErr, CreditsErr error
}

// How long a value stays fresh.
const (
	endpointsLife = 5 * time.Minute
	accountLife   = 5 * time.Minute
	listsLife     = time.Hour
	retryAfter    = 30 * time.Second
)

// View is what the store has about model, or without one about every provider.
func (s *Store) View(model string) View {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now
	if now == nil {
		return View{}
	}

	of := now.endpoints[BaseModel(model)]
	out := View{
		Endpoints: of.value, ZDR: now.zdr.value, Providers: now.providers.value, Key: now.key.value,
		Credits: now.credits.value, Last: now.last, Reading: of.busy && of.at.IsZero(), Err: of.err,
		CreditsErr: now.credits.err, KeyErr: now.key.err, ReadingAccount: now.key.busy && now.key.at.IsZero(),
	}

	if !now.key.at.IsZero() && !now.credits.at.IsZero() {
		out.AccountAt = now.credits.at
	}

	if model == "" {
		out.Reading, out.Err = now.providers.busy && now.providers.at.IsZero(), now.providers.err
	}

	return out
}

// Watch calls changed, from any goroutine, after each value read; nil stops it.
func (s *Store) Watch(changed func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.watch = changed
}

// ReadModel reads the endpoints of model when they are missing or old.
func (s *Store) ReadModel(model string) {
	model = BaseModel(model)
	now := s.answers()

	read(s, endpointsLife, func(use func(*kept[[]Endpoint])) {
		of := now.endpoints[model]
		use(&of)
		now.endpoints[model] = of
	}, func(ctx context.Context) ([]Endpoint, error) { return now.client.Endpoints(ctx, model) })
}

// ReadZDR reads which endpoints have zero data retention when the list is missing or old.
func (s *Store) ReadZDR() {
	now := s.answers()
	read(s, listsLife, func(use func(*kept[ZDR])) { use(&now.zdr) }, now.client.ZDR)
}

// ReadProviders reads the list of providers when it is missing or old.
func (s *Store) ReadProviders() {
	now := s.answers()
	read(s, listsLife, func(use func(*kept[[]Provider])) { use(&now.providers) }, now.client.Providers)
}

// ReadAccount reads the key and the balance when they are missing or old, and nothing without a key.
func (s *Store) ReadAccount() {
	now := s.answers()
	if now.client.Key == "" {
		return
	}

	read(s, accountLife, func(use func(*kept[*Key])) { use(&now.key) }, now.client.KeyInfo)
	read(s, accountLife, func(use func(*kept[*Credits])) { use(&now.credits) }, now.client.Credits)
}

// ReadReply reads the record of the reply called id, which OpenRouter writes a moment after the reply ends.
func (s *Store) ReadReply(id string) {
	now := s.answers()
	if now.client.Key == "" || id == "" {
		return
	}

	go func() {
		for _, wait := range []time.Duration{time.Second, 3 * time.Second, 6 * time.Second} {
			time.Sleep(wait)

			got, err := now.client.Generation(context.Background(), id)
			if errors.Is(err, ErrNotFound) {
				continue
			}

			if err == nil {
				s.set(func() { now.last = got })
			}

			return
		}
	}()
}

// answers is what the source's client was told so far.
func (s *Store) answers() *answers {
	client := s.Source()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.now == nil || s.now.client != client {
		s.now = &answers{client: client, endpoints: map[string]kept[[]Endpoint]{}}
	}

	return s.now
}

// read starts fetch when the value is no longer fresh and no fetch of it runs. at gives access to the value and is
// called under the lock.
func read[T any](
	s *Store, life time.Duration, at func(use func(*kept[T])), fetch func(context.Context) (T, error),
) {
	start := false

	s.mu.Lock()
	at(func(k *kept[T]) {
		if k.err != nil {
			life = retryAfter
		}

		start = !k.busy && (k.at.IsZero() || time.Since(k.at) >= life)
		k.busy = k.busy || start
	})
	s.mu.Unlock()

	if !start {
		return
	}

	go func() {
		value, err := fetch(context.Background())

		s.set(func() {
			at(func(k *kept[T]) {
				if k.at, k.err, k.busy = time.Now(), err, false; err == nil { // after a failure the last figures stay
					k.value = value
				}
			})
		})
	}()
}

// set changes the store and tells the watcher.
func (s *Store) set(change func()) {
	s.mu.Lock()
	watch := s.watch

	change()
	s.mu.Unlock()

	if watch != nil {
		watch()
	}
}

// Country is where the provider with slug has its datacenters, or else its headquarters; "" when unknown.
func (v *View) Country(slug string) string {
	at := slices.IndexFunc(v.Providers, func(p Provider) bool { return p.Slug == slug })
	if at < 0 {
		return ""
	}

	if places := v.Providers[at].Datacenters; len(places) > 0 {
		return places[0]
	}

	return v.Providers[at].Headquarters
}
