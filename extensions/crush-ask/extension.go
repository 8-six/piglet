// Package crushask is the crush-ask extension of pig-crush: the ask tool and its dialog. The dialog stays drawn here,
// not by the frontend: the tool waits for the answers mid-turn, and a frontend can answer only through Env.Send, which
// a running turn refuses.
package crushask

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// Extension is the factory PiG calls. It registers the ask tool, which shows the model's multiple-choice questions to
// the user and returns the answers.
func Extension() *sdk.Extension {
	e := sdk.New("crush-ask")
	e.RegisterTool(tool())

	return e
}
