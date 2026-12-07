package prune

import (
	"fmt"
	"time"

	"github.com/8-six/pig-crush/frontend/style"
)

// Age is the time since the last response, false when none is known.
func (d Data) Age(now time.Time) (time.Duration, bool) {
	if d.Cache.LastResponseAt <= 0 {
		return 0, false
	}

	return max(now.Sub(time.UnixMilli(d.Cache.LastResponseAt)), 0), true
}

// CacheLine is the cache state with its age and what is left of its lifetime: "warm · 2m 10s old · 2m 50s left". A
// state the report calls warm turns cold here once the lifetime has run out.
func (d Data) CacheLine(now time.Time) string {
	state := d.Cache.State
	if state == "" {
		state = "unknown"
	}

	age, ok := d.Age(now)
	if !ok {
		return state
	}

	ttl := time.Duration(d.Profile.TTLSeconds) * time.Second
	if ttl <= 0 {
		return state + " " + style.DetailSeparator + " " + Duration(age) + " old"
	}

	left := ttl - age
	if left > 0 {
		return state + " " + style.DetailSeparator + " " + Duration(age) + " old " +
			style.DetailSeparator + " " + Duration(left) + " left"
	}

	if state == "warm" {
		state = "cold"
	}

	return state + " " + style.DetailSeparator + " " + Duration(age) + " old"
}

// Duration is d to the second as "1m 05s", "42s" or "1h 02m".
func Duration(d time.Duration) string {
	secs := int(d.Round(time.Second) / time.Second)

	switch {
	case secs >= 3600: //nolint:mnd // seconds in an hour
		return fmt.Sprintf("%dh %02dm", secs/3600, secs%3600/60) //nolint:mnd // as above
	case secs >= 60: //nolint:mnd // seconds in a minute
		return fmt.Sprintf("%dm %02ds", secs/60, secs%60) //nolint:mnd // as above
	default:
		return fmt.Sprintf("%ds", secs)
	}
}
