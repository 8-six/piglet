package crushproviderclaude

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/modelpolicy"
)

func TestRegisteredModelsComeFromTheCatalog(t *testing.T) {
	plan := "max"
	list := providerModels(&config.ProviderConfig{Plan: &plan})

	if len(list) == 0 {
		t.Fatal("no models")
	}

	dated := regexp.MustCompile(`-\d{8}$`)

	for _, m := range list {
		if m["provider"] != ProviderID {
			t.Errorf("%v: provider = %v", m["id"], m["provider"])
		}

		if id, _ := m["id"].(string); dated.MatchString(id) {
			t.Errorf("dated alias %v", id)
		}
	}

	want := modelpolicy.ApplyLongContext(modelpolicy.BuildModels(modelpolicy.Catalog()),
		modelpolicy.LongContextSettings{Plan: "max"})
	if !reflect.DeepEqual(list, want) {
		t.Error("models do not reflect ApplyLongContext for plan max")
	}
}

func TestProviderIsRegisteredUnderItsWireNames(t *testing.T) {
	cfg := newApp().provider()

	for key, want := range map[string]any{"name": "Claude", "baseUrl": "claude", "api": "claude", "apiKey": "not-used"} {
		if cfg[key] != want {
			t.Errorf("%s = %v, want %v", key, cfg[key], want)
		}
	}

	if _, ok := cfg["streamSimple"]; !ok {
		t.Error("no streamSimple")
	}

	if list, _ := cfg["models"].([]map[string]any); len(list) == 0 {
		t.Error("no models")
	}
}

// A panic inside the bridge must reach PiG as a failed stream, not take the extension down.
func TestStreamSimpleTurnsAPanicIntoAFailedStream(t *testing.T) {
	a := &app{} // no bridge, so the call panics

	stream, err := a.streamSimple(sdk.Context{}, nil, nil, nil)
	if stream != nil {
		t.Errorf("stream = %v", stream)
	}

	var panicked panicError
	if !errors.As(err, &panicked) || !strings.HasPrefix(err.Error(), "claude-bridge: panic: ") {
		t.Errorf("err = %v", err)
	}
}

func TestPanicErrorNamesTheValue(t *testing.T) {
	if got := (panicError{"boom"}).Error(); got != "claude-bridge: panic: boom" {
		t.Errorf("Error = %q", got)
	}
}

func TestTheProviderIDIsTheBridgesOwn(t *testing.T) {
	if ProviderID != "claude" || bridge.RateLimitChannel != RateLimitChannel {
		t.Errorf("provider %q, rate-limit channel %q vs %q", ProviderID, RateLimitChannel, bridge.RateLimitChannel)
	}
}

func TestDoneContextEndsWhenItsChannelCloses(t *testing.T) {
	done := make(chan struct{})
	ctx := doneContext{Context: context.Background(), done: done}

	if ctx.Err() != nil {
		t.Fatalf("Err() = %v before close, want nil", ctx.Err())
	}

	close(done)

	<-ctx.Done()

	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("Err() = %v after close, want context.Canceled", ctx.Err())
	}
}
