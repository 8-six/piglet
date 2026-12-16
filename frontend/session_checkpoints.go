package frontend

import (
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/keybinds"
)

// checkpointsTarget names the hot target of the sidebar's checkpoint rows.
const checkpointsTarget = "checkpoints"

// syncCheckpoints gives the overlay the live file's report and the clock its ages are counted against.
func (s *session) syncCheckpoints() {
	if d := s.live.state.Checkpoints; d != nil {
		s.checkpoints.Data = *d
	} else {
		s.checkpoints.Data = checkpoints.Data{}
	}

	s.checkpoints.Now = time.Now()
}

// openCheckpoints shows the Checkpoints overlay.
func (s *session) openCheckpoints() {
	s.syncCheckpoints()
	s.checkpoints.Open()
	s.viewer = viewerCheckpoints
	s.clearHover()
	s.mouse.clearSelection()
}

// checkpointsInput handles a key while the Checkpoints overlay is open and reports whether it took it. Undo, redo and
// restore close the overlay and send the silent commands of crush-checkpoints, which write the files: the overlay
// cannot, and an extension can be asked only through a command.
func (s *session) checkpointsInput(input string) bool {
	if keybinds.OpensCheckpoints(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.checkpoints.Key(input)
	if !taken {
		return false
	}

	command := ""

	switch act { //nolint:exhaustive // None does nothing
	case checkpoints.Close:
		s.closeViewerAndOverlay()
	case checkpoints.Undo:
		command = "/undo"
	case checkpoints.Redo:
		command = "/redo"
	case checkpoints.Restore:
		command = "/restore " + strconv.Itoa(s.checkpoints.Target())
	case checkpoints.Diff:
		s.openCheckpointDiff()
	default: // None, and a key that acts on nothing
	}

	if command != "" {
		s.closeViewerAndOverlay()
		s.sendCommand(command)
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// checkpointsClick opens the files of the clicked checkpoint, or on the file list the diff of the clicked file.
func (s *session) checkpointsClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.checkpoints.Diffing() {
		return false
	}

	if !s.checkpoints.Detailed() {
		s.checkpoints.Click(index)

		return true
	}

	if s.checkpoints.ClickFile(index) {
		s.openCheckpointDiff()
	}

	return true
}

// openCheckpointDiff reads the focused file's diff and opens its page, or says why it cannot.
func (s *session) openCheckpointDiff() {
	f, ok := s.checkpoints.DiffTarget()
	if !ok {
		return
	}

	lines, err := checkpoints.ReadDiff(f)
	if err != nil {
		s.showLevelToast("Cannot diff "+f.Path+": "+err.Error(), fe.ToastError)

		return
	}

	s.checkpoints.ShowDiff(f.Path, lines)
}
