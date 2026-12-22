package piglincore

// toolEntries are the /tools screen's data: each tool with the calls the branch made to it.
func toolEntries(p prompt, calls map[string]int) []toolEntry {
	entries := make([]toolEntry, 0, len(p.tools))

	for _, t := range p.tools {
		entries = append(entries, toolEntry{
			Name: t.Name, Source: t.Source, Active: t.Active, Tokens: t.Tokens, Calls: calls[t.Name],
		})
	}

	return entries
}
