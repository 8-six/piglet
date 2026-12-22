// Package pigquestion is the pig-question extension of truffle: the ask tool and its dialog.
package pigquestion

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-question")
	e.RegisterTool(tool())

	return e
}
