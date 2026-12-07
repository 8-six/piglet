package crush

import (
	"fmt"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// sessionStart starts the live state and puts the skills in the `@` list.
func sessionStart(live *state) func(sdk.Context, map[string]any) (any, error) {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		err := addSkillCompletion(ctx)
		if err != nil {
			ctx.Notify(fmt.Sprintf("pig-crush: skill completion: %v", err), "warning")
		}

		live.listen(ctx)
		live.watchGit(ctx.Cwd())
		live.write(ctx)

		return noResult()
	}
}
