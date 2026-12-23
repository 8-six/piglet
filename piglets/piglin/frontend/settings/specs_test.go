package settings

import "testing"

func TestSpecs_EveryOneHasHelpAndAValidDefault(t *testing.T) {
	seen := map[string]bool{}

	for _, sp := range Specs() {
		if seen[sp.ID] || sp.Help == "" {
			t.Errorf("%s: repeated or without help", sp.ID)
		}

		seen[sp.ID] = true

		if !sp.IsDefault(Settings{}) {
			t.Errorf("%s: unset value %q, default %q", sp.ID, sp.Value(Settings{}), sp.Default)
		}

		_, err := sp.Validate(sp.Default)
		if err != nil {
			t.Errorf("%s: %v", sp.ID, err)
		}
	}
}

func TestSpecs_NextThenResetRoundTrips(t *testing.T) {
	for _, sp := range Specs() {
		var cur Settings

		next := sp.Next(cur, 1)

		err := sp.Apply(&cur, next)
		if err != nil || sp.Value(cur) != next {
			t.Errorf("%s: applied %q, got %q, %v", sp.ID, next, sp.Value(cur), err)
		}

		sp.Reset(&cur)

		if !sp.IsDefault(cur) || sp.Shown(cur) == "" {
			t.Errorf("%s: reset left %q", sp.ID, sp.Value(cur))
		}
	}
}

func TestTabFor_DefaultsToGeneral(t *testing.T) {
	if TabFor("theme") != TabDisplay || TabFor("show-images") != TabImages || TabFor("nope") != TabGeneral {
		t.Error("tabs are wrong")
	}
}

func TestUnused_HidesWhatTheFrontendDraws(t *testing.T) {
	if !Unused("editor-padding") || Unused("theme") {
		t.Error("the wrong settings are hidden")
	}
}
