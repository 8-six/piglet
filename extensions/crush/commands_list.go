package crush

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// extensionCommands are the names of the slash commands extensions registered, nil when PiG did not answer.
func extensionCommands(ctx sdk.Context) []string {
	infos, err := ctx.GetCommands()
	if err != nil {
		return nil
	}

	return commandNames(infos)
}

// commandNames keeps the names of the extension commands, leaving out prompt templates and skills.
func commandNames(infos []sdk.CommandInfo) []string {
	names := []string{}

	for _, info := range infos {
		if info.Source == "extension" {
			names = append(names, info.Name)
		}
	}

	return names
}
