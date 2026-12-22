package goal

import (
	"errors"
	"testing"
	"time"
)

const (
	testCustom      = "custom"
	testCustomType  = "customType"
	testData        = "data"
	testMessage     = "message"
	testUsage       = "usage"
	testRole        = "role"
	testTotalTokens = "totalTokens"
	testAssistant   = "assistant"
	testInput       = "input"
	testOutput      = "output"
	testAborted     = "aborted"
	testCredentials = "need credentials"
	testGoalDone    = "tests pass"
)

var errSessionClosed = errors.New("session closed")

type sentMessage struct {
	content, deliverAs string
}

// fakeHost is the session PiG side of the goal state machine: entries, sent messages, idle state and the pill's states.
type fakeHost struct {
	clock     time.Time
	entries   []map[string]any
	sent      []sentMessage
	idleOn    bool
	widgets   []State
	notices   []string
	sendErr   error
	appendErr error
	cfg       settings
}

func newFakeHost() *fakeHost {
	return &fakeHost{clock: time.Unix(1000, 0), idleOn: true, cfg: defaultSettings()}
}

func (h *fakeHost) settings() settings { return h.cfg }

func (h *fakeHost) now() time.Time { return h.clock }

func (h *fakeHost) branch() ([]map[string]any, error) { return h.entries, nil }

func (h *fakeHost) appendEntry(state State) error {
	if h.appendErr != nil {
		return h.appendErr
	}

	h.entries = append(h.entries, map[string]any{keyType: testCustom, testCustomType: EntryType, testData: state})

	return nil
}

func (h *fakeHost) sendUser(content, deliverAs string) error {
	if h.sendErr != nil {
		return h.sendErr
	}

	h.sent = append(h.sent, sentMessage{content: content, deliverAs: deliverAs})

	return nil
}

func (h *fakeHost) idle() bool { return h.idleOn }

func (h *fakeHost) widget(state State) { h.widgets = append(h.widgets, state) }

func (h *fakeHost) notify(message string) { h.notices = append(h.notices, message) }

func (h *fakeHost) advance(d time.Duration) { h.clock = h.clock.Add(d) }

func (h *fakeHost) lastReport() State { return h.widgets[len(h.widgets)-1] }

func run(t *testing.T, h *fakeHost, a *app, args string) error {
	t.Helper()

	kind, text, err := parse(args, h.settings().MaxText)
	if err != nil {
		return err
	}

	if kind == commandOpen {
		t.Fatal("open has no apply")

		return nil
	}

	return a.apply(h, kind, text)
}

func mustRun(t *testing.T, h *fakeHost, a *app, args string) {
	t.Helper()

	err := run(t, h, a, args)
	if err != nil {
		t.Fatal(err)
	}
}
