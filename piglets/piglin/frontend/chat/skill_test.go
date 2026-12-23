package chat

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSkillBlock_ReadsTheClosedAndTheOpenForm(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		skill string
		body  []string
		ok    bool
	}{
		{"closed", []string{"", " [skill] deploy (ctrl+o to expand)", ""}, "deploy", nil, true},
		{"open", []string{" [skill]", " deploy", "", " Do it.", ""}, "deploy", []string{" Do it."}, true},
		{"other", []string{"a [skill] deploy"}, "", nil, false},
		{"empty", nil, "", nil, false},
		{"no name", []string{"[skill]", ""}, "", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			name, body, ok := skillBlock(fe.Lines{Lines: tt.lines})
			if name != tt.skill || !slices.Equal(body, tt.body) || ok != tt.ok {
				t.Errorf("skillBlock = %q, %q, %t", name, body, ok)
			}
		})
	}
}

func TestSkillCard_HasTheRailOfACard(t *testing.T) {
	t.Parallel()

	c := Chat{}
	got := plainText(c.skillCard("deploy", []string{" Do it."}, 40))

	if got != "│ skill  deploy\n│ Do it." {
		t.Errorf("card = %q", got)
	}
}
