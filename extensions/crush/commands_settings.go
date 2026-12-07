package crush

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// settingsCommand lists the settings; choosing one steps it to its next value and lists them again, until the picker is
// closed.
func settingsCommand(ctx sdk.Context, _ string) error {
	path := settingsPath()
	if path == "" {
		return fmt.Errorf("settings: %w", os.ErrNotExist)
	}

	if !ctx.HasUI() {
		ctx.Notify(settingsTitle+" ("+path+"):\n"+strings.Join(settingLabels(readSettings(path)), "\n"), "info")

		return nil
	}

	for {
		current := readSettings(path)
		labels := settingLabels(current)

		picked, ok, err := ctx.Select(settingsTitle, labels)
		if err != nil {
			return fmt.Errorf("pick a setting: %w", err)
		}

		at := slices.Index(labels, value.As[string](picked))
		if !ok || at < 0 {
			return nil
		}

		settingRows[at].next(&current)

		err = writeSettings(path, current)
		if err != nil {
			return err
		}
	}
}

const settingsTitle = "Crush settings"
