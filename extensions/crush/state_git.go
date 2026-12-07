package crush

import (
	"context"
	"reflect"
	"time"

	"github.com/8-six/pig-crush/extensions/crush/internal/git"
)

// watchGit follows the working tree of dir until remove: it runs git every gitInterval and when refreshGit asks, never
// more than once per git.Debounce, and republishes the live file only when the status changed. It never blocks a
// handler.
func (s *state) watchGit(dir string) {
	ctx, cancel := context.WithCancel(context.Background())
	kick := make(chan struct{}, 1)

	s.mu.Lock()
	if s.stopGit != nil {
		s.mu.Unlock()
		cancel()

		return
	}

	s.kick, s.stopGit = kick, cancel
	s.mu.Unlock()

	go func() {
		for {
			s.refreshGitNow(ctx, dir)

			select {
			case <-ctx.Done():
				return
			case <-time.After(readSettings(settingsPath()).gitInterval()):
			case <-kick:
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(git.Debounce):
			}
		}
	}()
}

// refreshGit asks the watcher for a run soon; it returns at once.
func (s *state) refreshGit() {
	s.mu.Lock()
	kick := s.kick
	s.mu.Unlock()

	select {
	case kick <- struct{}{}:
	default:
	}
}

// refreshGitNow reads the status of dir and, when it changed, republishes the last live file with it.
func (s *state) refreshGitNow(ctx context.Context, dir string) {
	status := git.Read(ctx, dir)

	s.mu.Lock()
	if reflect.DeepEqual(status, s.git) {
		s.mu.Unlock()

		return
	}

	s.git = status
	live, path := s.last, s.path
	live.Git = status
	s.last = live

	if path != "" {
		_ = s.publish(path, live)
	}
	s.mu.Unlock()
}
