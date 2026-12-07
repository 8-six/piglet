package crushbash

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
)

// promote moves the running foreground command to the background. It returns the notice text and the level to show it
// at: a promotion is information, finding nothing to promote is a warning so the frontend also draws it before the
// first message of a session, where it keeps information toasts out.
func promote(r *jobs.Registry) (text, level string) {
	for _, job := range r.List() {
		if job.Promote() {
			return "Background job " + job.ID, "info"
		}
	}

	return "No foreground bash command is running.", "warning"
}

// notifyPromotion promotes and tells the user what happened.
func notifyPromotion(ctx sdk.Context, r *jobs.Registry) {
	text, level := promote(r)
	ctx.Notify(text, level)
}

// promoteShortcut is the key that does what /bg does without arguments.
func promoteShortcut(r *jobs.Registry) sdk.ShortcutFunc {
	return func(ctx sdk.Context) error {
		notifyPromotion(ctx, r)

		return nil
	}
}
