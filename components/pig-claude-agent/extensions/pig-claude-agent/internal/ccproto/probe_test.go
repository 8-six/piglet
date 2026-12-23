//go:build unix

package ccproto

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProbe_EndsWhatTheCLIStarted(t *testing.T) {
	left := filepath.Join(t.TempDir(), "left")
	exe := script(t, "(sleep 1; : > '"+left+"') & wait")

	limit := VersionTimeout
	VersionTimeout = 300 * time.Millisecond

	t.Cleanup(func() { VersionTimeout = limit })

	_, err := Version(t.Context(), exe)
	if err == nil || !strings.Contains(err.Error(), "no answer within 300ms") {
		t.Fatalf("err = %v", err)
	}

	time.Sleep(1500 * time.Millisecond) // past the second the program waits before it writes

	_, err = os.Stat(left)
	if err == nil {
		t.Error("the program claude started went on after the probe")
	}
}

func TestEndProbes_CancelsARunningProbe(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	exe := script(t, ": > '"+started+"'; sleep 60 & wait")
	failed := make(chan error, 1)

	go func() {
		_, err := SubscriptionTypeIn(t.Context(), exe, "")
		failed <- err
	}()

	for range 200 {
		_, err := os.Stat(started)
		if err == nil {
			break
		}

		time.Sleep(10 * time.Millisecond)
	}

	EndProbes()

	err := <-failed
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
