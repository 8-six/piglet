package livestate

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
)

// The package holds one state per process, so its tests do not run in parallel.

func TestPublish_ReachesAFrontendThatFollowsLate(t *testing.T) {
	Publish("early", []byte("a"), nil)

	if Followed() {
		t.Error("followed without a frontend")
	}

	wakes := 0

	Follow(func() { wakes++ })
	defer Follow(nil)

	if body, version := Read("early"); string(body) != "a" || version == 0 || !Followed() {
		t.Errorf("the state from before Follow = %q, %d", body, version)
	}

	_, before := Read("early")

	Publish("early", []byte("b"), nil)

	if body, version := Read("early"); string(body) != "b" || version <= before || wakes != 1 {
		t.Errorf("state = %q, version %d after %d, %d wakes", body, version, before, wakes)
	}
}

func TestRead_KeepsSessionsApart(t *testing.T) {
	Publish("one", []byte("1"), nil)
	Publish("two", []byte("2"), nil)
	Drop("one")

	if body, version := Read("one"); body != nil || version != 0 {
		t.Errorf("a dropped state = %q, %d", body, version)
	}

	if body, _ := Read("two"); string(body) != "2" {
		t.Errorf("the other session = %q", body)
	}
}

func TestText_BelongsToTheLastState(t *testing.T) {
	Publish("s", []byte("1"), map[string]string{"a": "old"})
	Publish("s", []byte("2"), map[string]string{"b": "new"})

	defer Drop("s")

	if text, ok := Text("s", "b"); text != "new" || !ok {
		t.Errorf("text = %q, %v", text, ok)
	}

	if _, ok := Text("s", "a"); ok {
		t.Error("a text of an earlier state is still there")
	}

	if _, ok := Text("other", "b"); ok {
		t.Error("a session has the text of another")
	}
}

func TestPublish_WakeMayRead(t *testing.T) {
	var got []byte

	Follow(func() { got, _ = Read("s") })
	defer Follow(nil)

	Publish("s", []byte("x"), nil)

	if string(got) != "x" {
		t.Errorf("wake read %q", got)
	}
}

func TestPublish_FromManyGoroutines(t *testing.T) {
	const writers, writes = 8, 200

	var wakes atomic.Int64

	Follow(func() { wakes.Add(1) })
	defer Follow(nil)

	var wg sync.WaitGroup

	for w := range writers {
		wg.Go(func() {
			for i := range writes {
				Publish("busy", []byte(strconv.Itoa(w*writes+i)), nil)
				Read("busy")
			}
		})
	}

	wg.Wait()

	if wakes.Load() != writers*writes {
		t.Errorf("%d wakes for %d writes", wakes.Load(), writers*writes)
	}
}
