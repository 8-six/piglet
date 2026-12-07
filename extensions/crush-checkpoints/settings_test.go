package crushcheckpoints

import (
	"strings"
	"testing"
)

func TestSettingsPageCoversEveryOption(t *testing.T) {
	want := []string{"enabled", "tools"}

	var got []string

	for _, g := range settingsPage("/x/checkpoints.json").Groups {
		for _, f := range g.Fields {
			got = append(got, f.Key)

			if f.Help == "" || f.Default == nil {
				t.Errorf("%s needs a description and a default", f.Key)
			}
		}
	}

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("keys = %v, want %v", got, want)
	}
}
