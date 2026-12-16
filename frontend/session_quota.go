package frontend

import (
	"strconv"
	"time"

	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/quota"
)

// quotaTarget names the hot target of the sidebar's plan usage rows and the help row's quota chip.
const quotaTarget = "plan"

// syncQuota gives the overlay the live file's quota, the clock and the sections the settings hide.
func (s *session) syncQuota() {
	if s.live.state.Quota != nil {
		s.quota.Data = *s.live.state.Quota
	} else {
		s.quota.Data = quota.Data{}
	}

	s.quota.Now, s.quota.Hide = time.Now(), s.live.cfg.HiddenQuotaSections()
}

// openQuota shows the Quota overlay.
func (s *session) openQuota() {
	s.syncQuota()
	s.quota.Open()
	s.viewer = viewerQuota
	s.clearHover()
	s.mouse.clearSelection()
}

// quotaInput handles a key while the Quota overlay is open and reports whether it took it.
func (s *session) quotaInput(input string) bool {
	if keybinds.OpensQuota(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.quota.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // QuotaNone does nothing
	case quota.Close:
		s.closeViewerAndOverlay()
	case quota.Copy:
		copyText(s.env.Out, s.quota.Text())
		s.showToast("Copied quota to clipboard")
	default:
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// quotaClick folds the clicked section or opens the detail page of the clicked row.
func (s *session) quotaClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.quota.Detailed() {
		return false
	}

	s.quota.Click(index)

	return true
}
