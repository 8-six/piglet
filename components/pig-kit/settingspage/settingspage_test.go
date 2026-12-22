package settingspage

import (
	"testing"
)

func TestAnnouncer_CurrentIsTheLastPage(t *testing.T) {
	t.Parallel()

	a := &Announcer{page: Tab{ID: "x"}}
	if a.current().ID != "x" || Channel == Request {
		t.Errorf("page = %+v", a.current())
	}
}
