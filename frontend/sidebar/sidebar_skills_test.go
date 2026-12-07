package sidebar

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestSkillRowsLightOnlyTheHoveredSkill(t *testing.T) {
	plainPalette := style.Palette{style.Success: "#00ff00"}
	lit := style.Palette{style.Success: "#ff00ff"}
	skills := []Skill{{Name: "alpha"}, {Name: "beta"}}

	rows := skillRows(plainPalette, lit, skills, "beta", 40)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	if rows[0] == rows[1] || strings.Contains(rows[0], "255;0;255") || !strings.Contains(rows[1], "255;0;255") {
		t.Errorf("only the hovered skill should use the lit palette: %q", rows)
	}

	if plain(rows)[0] == "" || !strings.Contains(plain(rows)[0], "alpha") {
		t.Errorf("row = %q, want the skill name", plain(rows)[0])
	}
}

func TestSkillRowsWithoutHoverStayPlain(t *testing.T) {
	lit := style.Palette{style.Success: "#ff00ff"}

	for _, row := range skillRows(palette(), lit, []Skill{{Name: ""}, {Name: "a"}}, "", 40) {
		if strings.Contains(row, "255;0;255") {
			t.Errorf("a row is lit with no hover: %q", row)
		}
	}
}
