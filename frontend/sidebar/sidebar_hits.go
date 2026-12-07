package sidebar

// SectionAt is the title of the section, or the SPEED or CACHE block, whose header is drawn on a cell of the sidebar
// pane (col counted from its left), as of the last Render.
func (s *Sidebar) SectionAt(row, col int) (string, bool) {
	if row < s.head || row >= s.head+s.view {
		return "", false
	}

	line := row - s.head + s.offset

	for _, sp := range s.spots {
		if sp.line == line && col >= sp.from && col < sp.to {
			return sp.name, true
		}
	}

	for title, at := range s.heads {
		if at == line {
			return title, true
		}
	}

	return "", false
}

// SkillAt is the skill drawn on a row of the sidebar pane, counted from its top, as of the last Render.
func (s *Sidebar) SkillAt(row int) (Skill, bool) {
	if row < s.head || row >= s.head+s.view || len(s.skills) == 0 {
		return Skill{}, false
	}

	index := row - s.head + s.offset - s.skillTop
	if index < 0 || index >= len(s.skills) {
		return Skill{}, false
	}

	return s.skills[index], true
}

// Hit is a clickable run of the sidebar as of the last Render: a section header, or a skill row when Skill is set. Row
// and the cells [From, To) are counted from the pane's top left.
type Hit struct {
	Section, Skill string
	Quota          bool // a plan usage row, which opens the Quota overlay
	Checkpoints    bool // a checkpoint row, which opens the Checkpoints overlay
	Agents         bool // an agents row, which opens the Agents overlay
	Row            int
	From, To       int
}

// Hits are the clickable runs on the visible rows, top to bottom: skill rows, plan usage rows, section headers and the
// SPEED and CACHE headers.
func (s *Sidebar) Hits() []Hit {
	var hits []Hit

	for row := s.head; row < s.head+s.view; row++ {
		hits = append(hits, s.hitsOn(row)...)
	}

	return hits
}

// SkillNamed is the skill with that name, as of the last Render.
func (s *Sidebar) SkillNamed(name string) (Skill, bool) {
	for _, skill := range s.skills {
		if skill.Name == name {
			return skill, true
		}
	}

	return Skill{}, false
}

// reportHit is the hit of a checkpoint or agents row, when line is one.
func (s *Sidebar) reportHit(line, row int) (Hit, bool) {
	switch {
	case s.checkpointRows > 0 && line >= s.checkpointTop && line < s.checkpointTop+s.checkpointRows:
		return Hit{Checkpoints: true, Row: row, To: s.width}, true
	case s.agentsRows > 0 && line >= s.agentsTop && line < s.agentsTop+s.agentsRows:
		return Hit{Agents: true, Row: row, To: s.width}, true
	default:
		return Hit{}, false
	}
}

// shownRows is how many rows of a section show: none when it is absent (top 0) or folded.
func (s *Sidebar) shownRows(title string, top, rows int) int {
	if top == 0 || s.collapsed[title] {
		return 0
	}

	return rows
}

// hitsOn are the clickable runs of one pane row.
func (s *Sidebar) hitsOn(row int) []Hit {
	if skill, ok := s.SkillAt(row); ok {
		return []Hit{{Skill: skill.Name, Row: row, To: s.width}}
	}

	line := row - s.head + s.offset

	if s.onPlanRows(line) {
		return []Hit{{Quota: true, Row: row, To: s.width}}
	}

	if hit, ok := s.reportHit(line, row); ok {
		return []Hit{hit}
	}

	var hits []Hit

	for _, sp := range s.spots {
		if sp.line == line {
			hits = append(hits, Hit{Section: sp.name, Row: row, From: sp.from, To: min(sp.to, s.width)})
		}
	}

	for title, at := range s.heads {
		if at == line && len(hits) == 0 {
			hits = append(hits, Hit{Section: title, Row: row, To: s.width})
		}
	}

	return hits
}

// onPlanRows reports whether a content line is one of the plan usage rows.
func (s *Sidebar) onPlanRows(line int) bool {
	return s.planCount > 0 && line >= s.planTop && line < s.planTop+s.planCount
}
