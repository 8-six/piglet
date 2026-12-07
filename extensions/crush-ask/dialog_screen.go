package crushask

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// screen is the overlay component: it draws the model and feeds it keys.
type screen struct {
	paint paint
	model *model
}

// Render draws the dialog rows at width.
func (s *screen) Render(width int) []string { return s.model.view(s.paint, width) }

// HandleInput applies a key; the overlay closes once answered or dismissed.
func (s *screen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	k, typed := keyOf(data)
	s.model.update(k, typed)

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}

// HandleMouse takes the pointer events the frontend forwards over the dialog: a press focuses the row or tab under it
// (as the arrow keys do; tabs wait for the click), a click chooses it (as enter does) and the wheel moves the focus.
func (s *screen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	switch event.Type {
	case sdk.MousePress, sdk.MouseMove:
		s.model.press(event.Y, event.X)
	case sdk.MouseClick:
		if event.Button == sdk.MouseButtonLeft {
			s.model.click(event.Y, event.X)
		}
	case sdk.MouseWheel:
		s.model.wheel(event.WheelDelta)
	default:
	}

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}
