package sidebar

import "github.com/8-six/pig-crush/frontend/style"

func skillRows(p, lit style.Palette, skills []Skill, hover string, width int) []string {
	rows := make([]string, 0, len(skills))

	for _, skill := range skills {
		hot := hover != "" && skill.Name == hover
		pal := p

		if hot {
			pal = lit
		}

		rows = append(rows, row{
			icon: pal.Fg(style.Success, style.SkillIcon), title: skill.Name, hot: hot,
		}.render(pal, width))
	}

	return rows
}
