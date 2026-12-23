package modellist

import "testing"

func TestAsk_ReachesTheExtensionBeforeAndAfterItServes(t *testing.T) {
	if Followed() {
		t.Error("followed without a frontend")
	}

	Follow()

	if !Followed() {
		t.Error("the frontend is not known")
	}

	reads := 0

	Ask()
	Serve(func() { reads++ })

	if reads != 1 {
		t.Errorf("reads = %d; want the early request answered", reads)
	}

	Ask()
	Serve(func() { reads += 10 })

	if reads != 2 {
		t.Errorf("reads = %d; want one read per request", reads)
	}

	Ask()

	if reads != 12 {
		t.Errorf("reads = %d; want the last function used", reads)
	}
}
