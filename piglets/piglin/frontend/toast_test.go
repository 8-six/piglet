package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/style"
)

func TestToast_ShowsItsLevel(t *testing.T) {
	s, _ := testSession(t)
	s.showLevelToast("a", fe.ToastInfo)
	s.showLevelToast("b", fe.ToastWarning)

	if lastToast(s).text != "b" || len(s.toasts) != 2 || s.toasts[0].timer == nil {
		t.Errorf("toast = %q", lastToast(s).text)
	}

	for level, want := range map[fe.ToastLevel]string{
		fe.ToastInfo: "info", fe.ToastWarning: "warning", fe.ToastError: "error",
	} {
		if got := toastKind("Saved", level); got != want {
			t.Errorf("kind = %q, want %q", got, want)
		}
	}
}

func TestToast_KeepsTheNewestAndErrorsUntilAKey(t *testing.T) {
	s, _ := testSession(t)
	s.showLevelToast("bad", fe.ToastError)
	s.showLevelToast("one", fe.ToastInfo)
	s.showLevelToast("one", fe.ToastInfo)

	if len(s.toasts) != 2 || s.toasts[0].timer != nil {
		t.Fatalf("%d notices; want the error and one info", len(s.toasts))
	}

	s.readToasts()

	if len(s.toasts) != 1 || s.toasts[0].text != "one" {
		t.Error("a key did not take the error away")
	}

	for _, text := range []string{"two", "three", "four"} {
		s.showLevelToast(text, fe.ToastInfo)
	}

	if len(s.toasts) != maxToasts || s.toasts[0].text != "two" {
		t.Errorf("%d notices from %q; want the newest three", len(s.toasts), s.toasts[0].text)
	}
}

func TestToastRows_FitTheScreen(t *testing.T) {
	s, _ := testSession(t)

	for _, room := range []int{36, 116} {
		rows := s.toastRows(&toast{text: strings.Repeat("a long notice ", 30)}, room)
		if len(rows) != toastRows || !strings.Contains(rows[toastRows-1], style.Ellipsis) {
			t.Errorf("%d rows at %d", len(rows), room)
		}

		for _, row := range rows {
			if w := ansi.StringWidth(row); w > min(room, maxToastWidth) {
				t.Errorf("a row of %d cells in %d", w, room)
			}
		}
	}
}

func TestToastKind_NothingThereIsNeutral(t *testing.T) {
	for _, text := range []string{"No list yet", "Nothing to prune."} {
		if got := toastKind(text, fe.ToastInfo); got != "note" {
			t.Errorf("%q = %q", text, got)
		}
	}
}

func TestSurfaceNotice_ToastsOnceBeforeTheChatStarts(t *testing.T) {
	s, _ := testSession(t)
	op := fe.Op{ID: "w", Node: fe.Toast{Source: "ext", Level: fe.ToastWarning, Lines: []string{" bad ", "thing"}}}
	s.surfaceNotice(op)

	if lastToast(s).text != "bad thing" || s.mouse.seenToasts["w"] == "" {
		t.Errorf("toast = %q", lastToast(s).text)
	}

	s.dropToasts(func(*toast) bool { return true })
	s.surfaceNotice(op)

	if lastToast(s).text != "" {
		t.Error("the toast showed twice")
	}
}

func TestSurfaceNotice_ShowsEachModeChange(t *testing.T) {
	s, _ := testSession(t)

	for _, mode := range []string{"plan", "explore", "plan"} { // PiG reuses the notice's ID
		s.surfaceNotice(fe.Op{ID: "n", Node: fe.Toast{Source: "pig-durable", Level: fe.ToastInfo, Text: "Mode: " + mode}})

		if lastToast(s).text != "Mode: "+mode {
			t.Errorf("toast = %q, want %s", lastToast(s).text, mode)
		}
	}
}

func TestSurfaceNotice_LeavesTheModelToTheBorder(t *testing.T) {
	s, _ := testSession(t)
	s.surfaceNotice(fe.Op{ID: "n", Node: fe.Toast{Source: chat.HostSource, Level: fe.ToastInfo, Text: "Model: m-1"}})

	if lastToast(s).text != "" {
		t.Errorf("toast = %q", lastToast(s).text)
	}
}
