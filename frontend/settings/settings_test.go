package settings

import (
	"encoding/json"
	"testing"
)

func TestJSONFormat(t *testing.T) {
	off := false
	want := `{"toolLines":20,"thinkingLines":4,"sidebar":"never","gitMarks":false,"helpStatus":false,` +
		`"toastSeconds":2,"gitSeconds":9,"workingAnimation":"waves","workingLabel":"Busy",` +
		`"imageBlocks":false,"toolBlocks":"full","contextGrid":"compact"}`

	data, err := json.Marshal(Settings{
		ToolLines: 20, ThinkingLines: 4, Sidebar: "never", GitMarks: &off, HelpStatus: &off, ToastSeconds: 2, GitSeconds: 9,
		WorkingAnimation: "waves", WorkingLabel: "Busy", ImageBlocks: &off, ToolBlocks: "full", ContextGrid: "compact",
	})
	if err != nil || string(data) != want {
		t.Errorf("json = %s, %v; want %s", data, err, want)
	}

	empty, err := json.Marshal(Settings{})
	if err != nil || string(empty) != "{}" {
		t.Errorf("zero value writes %s, %v, want {}", empty, err)
	}
}
