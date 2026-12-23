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

	mu        sync.Mutex // guards the fields below
	endpoints map[string]kept[[]Endpoint]
	zdr       kept[ZDR]
	providers kept[[]Provider]
	key       kept[*Key]
	credits   kept[*Credits]
	last      *Generation
	secret    string // the key that key, credits and last belong to
	watch     func()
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

	of := s.endpoints[BaseModel(model)]
	out := View{
		Endpoints: of.value, ZDR: s.zdr.value, Providers: s.providers.value, Key: s.key.value, Credits: s.credits.value,
		Last: s.last, Reading: of.busy && of.at.IsZero(), Err: of.err, CreditsErr: s.credits.err,
		KeyErr: s.key.err, ReadingAccount: s.key.busy && s.key.at.IsZero(),
	}

	if !s.key.at.IsZero() && !s.credits.at.IsZero() {
		out.AccountAt = s.credits.at
	}

	if model == "" {
		out.Reading, out.Err = s.providers.busy && s.providers.at.IsZero(), s.providers.err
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
	client := s.client()

	read(s, endpointsLife, func(use func(*kept[[]Endpoint])) {
		if s.endpoints == nil {
			s.endpoints = map[string]kept[[]Endpoint]{}
		}

		of := s.endpoints[model]
		use(&of)
		s.endpoints[model] = of
	}, func(ctx context.Context) ([]Endpoint, error) { return client.Endpoints(ctx, model) })
}

// ReadZDR reads which endpoints have zero data retention when the list is missing or old.
func (s *Store) ReadZDR() {
	read(s, listsLife, func(use func(*kept[ZDR])) { use(&s.zdr) }, s.client().ZDR)
}

// ReadProviders reads the list of providers when it is missing or old.
func (s *Store) ReadProviders() {
	read(s, listsLife, func(use func(*kept[[]Provider])) { use(&s.providers) }, s.client().Providers)
}

// ReadAccount reads the key and the balance when they are missing or old, and nothing without a key.
func (s *Store) ReadAccount() {
	client := s.client()
	if client.Key == "" {
		return
	}

	read(s, accountLife, func(use func(*kept[*Key])) { use(&s.key) }, client.KeyInfo)
	read(s, accountLife, func(use func(*kept[*Credits])) { use(&s.credits) }, client.Credits)
}

// ReadReply reads the record of the reply called id, which OpenRouter writes a moment after the reply ends.
func (s *Store) ReadReply(id string) {
	client := s.client()
	if client.Key == "" || id == "" {
		return
	}

	go func() {
		for _, wait := range []time.Duration{time.Second, 3 * time.Second, 6 * time.Second} {
			time.Sleep(wait)

			got, err := client.Generation(context.Background(), id)
			if errors.Is(err, ErrNotFound) {
				continue
			}

			if err == nil {
				s.set(func() { s.last = got })
			}

			return
		}
	}()
}

// client is the source's client. Another key forgets what the last one could see.
func (s *Store) client() Client {
	client := s.Source()

	s.mu.Lock()
	defer s.mu.Unlock()

	if client.Key != s.secret {
		s.secret, s.key, s.credits, s.last = client.Key, kept[*Key]{}, kept[*Credits]{}, nil
	}

	return client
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
