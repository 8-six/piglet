package pigdurable

import "testing"

func TestLockSession_IsHeldOnce(t *testing.T) {
	dir := t.TempDir()

	release, held, err := lockSession(dir, "/s/a.jsonl")
	if err != nil || !held {
		t.Fatalf("held = %v, err = %v", held, err)
	}

	_, held, err = lockSession(dir, "/s/a.jsonl")
	if err != nil || held {
		t.Fatalf("the second lock: held = %v, err = %v", held, err)
	}

	release()

	again, held, err := lockSession(dir, "/s/a.jsonl")
	if err != nil || !held {
		t.Fatalf("after release: held = %v, err = %v", held, err)
	}

	again()
}
