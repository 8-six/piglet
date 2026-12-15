package promptcapture

// CollectPromptSkills returns the skills visible through inherited prompts, ancestor first and once per file.
func CollectPromptSkills(capture *Capture) []map[string]any {
	//nolint:revive // the shape follows the reference
	defer capture.lock()()

	return collectPromptSkills(capture)
}

//nolint:revive // the shape follows the reference
func collectPromptSkills(capture *Capture) []map[string]any {
	var result []map[string]any

	seenPaths := map[string]bool{}
	visited := map[*Capture]bool{}

	var visit func(*Capture)

	visit = func(node *Capture) {
		if visited[node] {
			return
		}

		visited[node] = true
		for _, edge := range node.Inherited {
			visit(edge.Parent)
		}

		for _, skill := range node.Skills {
			path, _ := skill["filePath"].(string)
			if skillHidden(skill) || seenPaths[path] {
				continue
			}

			seenPaths[path] = true

			result = append(result, skill)
		}
	}
	visit(capture)

	return result
}

func skillHidden(skill map[string]any) bool {
	hidden, _ := skill["disableModelInvocation"].(bool)

	return hidden
}

// promptPart is one piece of the append, named so a refusal can say where it found the text.
type promptPart struct{ label, text string }
