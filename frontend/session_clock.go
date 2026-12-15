package frontend

import "time"

// clockInterval is how often the clock repaints; the quota chip shows reset times to the minute, so half a minute keeps
// them at most that late.
const clockInterval = 30 * time.Second

// runClock repaints on a slow beat while something on screen counts time on its own, such as the reset times of the
// quota chip, which would otherwise move only when something else repaints. It ends when the session closes.
func (s *session) runClock(beat <-chan time.Time) {
	for {
		select {
		case <-s.animDone:
			return
		case <-beat:
			s.mu.Lock()

			if s.countsTime() {
				_ = s.paint() // a failed repaint is retried by the next one
			}

			s.mu.Unlock()
		}
	}
}

// countsTime reports whether the screen shows a figure that changes with the clock alone. The caller holds the lock.
func (s *session) countsTime() bool {
	return !s.closed && s.live.cfg.ChipResets() && s.live.view().Quota.Usable()
}
