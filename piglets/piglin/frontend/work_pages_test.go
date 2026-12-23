package frontend

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPickRows_ScrollsAndCountsTheRest(t *testing.T) {
	rows := make([]string, workListRows+3)
	for i := range rows {
		rows[i] = "r"
	}

	got := ansi.Strip(strings.Join((&session{}).pickRows(rows, rows, len(rows)-1, 20), "\n"))
	if !strings.Contains(got, "↑ 3 more") || strings.Contains(got, "↓") {
		t.Errorf("rows =\n%s", got)
	}
}
