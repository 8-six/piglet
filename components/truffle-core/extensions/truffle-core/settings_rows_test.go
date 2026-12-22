package trufflecore

import (
	"testing"
)

func TestSettingRows_StepFromTheDefault(t *testing.T) {
	t.Parallel()

	var s settingsFile

	before := settingLabels(s)
	for _, row := range settingRows {
		row.next(&s)
	}

	for i, label := range settingLabels(s) {
		if label == before[i] {
			t.Errorf("%q did not change", label)
		}
	}
}
