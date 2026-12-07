package crushquota

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// registration is what an extension announces to the host when it connects.
type registration struct {
	Name     string    `json:"name"`
	Handlers []handler `json:"handlers"`
}

type handler struct {
	Event string `json:"event"`
}

// register serves ext over an in-memory pipe and returns the registration frame it sends first.
func registrationOf(t *testing.T, ext *sdk.Extension) registration {
	t.Helper()

	host, client := net.Pipe()

	t.Cleanup(func() { _ = host.Close() })

	go func() { _ = ext.RunWithConn(client) }()

	var size [4]byte

	_, err := io.ReadFull(host, size[:])
	if err != nil {
		t.Fatalf("read frame header: %v", err)
	}

	body := make([]byte, binary.BigEndian.Uint32(size[:]))

	_, err = io.ReadFull(host, body)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}

	var frame struct {
		Type     string       `json:"type"`
		Register registration `json:"register"`
	}

	err = json.Unmarshal(body, &frame)
	if err != nil || frame.Type != "register" {
		t.Fatalf("frame = %s, %v", body, err)
	}

	return frame.Register
}

func TestExtensionRegistersEveryProviderForEveryEvent(t *testing.T) {
	e := Extension()

	reg := registrationOf(t, e)

	got := map[string]int{}
	for _, h := range reg.Handlers {
		got[h.Event]++
	}

	providers := len(sources())
	want := map[string]int{
		sdk.EventSessionStart: 1,
		sdk.EventModelSelect:  providers,
		sdk.EventAgentStart:   providers,
		sdk.EventAgentEnd:     providers,
	}

	if len(got) != len(want) {
		t.Errorf("handlers = %v, want %v", got, want)
	}

	for event, count := range want {
		if got[event] != count {
			t.Errorf("%s handlers = %d, want %d", event, got[event], count)
		}
	}
}
