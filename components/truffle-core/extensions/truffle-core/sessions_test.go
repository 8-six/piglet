package trufflecore

import (
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestSessionName_CollapsesControlCharacters(t *testing.T) {
	t.Parallel()

	if got := sessionName(" a\t\n b \n"); got != "a  b" {
		t.Errorf("name = %q", got)
	}
}

func TestSessionChoices_ListsTheNewestFirst(t *testing.T) {
	t.Parallel()

	now := time.Now()
	got := sessionChoices([]sdk.SessionInfo{
		{ID: "old", Path: "/a", FirstMessage: "first\nrest", Modified: now.Add(-time.Hour)},
		{ID: "new", Path: "/b", Modified: now},
	}, "/a", now)

	if len(got) != 2 || !strings.HasSuffix(got[0], "new") || !strings.Contains(got[0], "(empty session)") ||
		!strings.Contains(got[1], "first") || strings.Contains(got[1], "rest") {
		t.Errorf("choices = %q", got)
	}
}
