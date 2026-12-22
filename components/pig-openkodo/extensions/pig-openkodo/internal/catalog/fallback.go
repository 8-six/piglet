package catalog

// Fallback is the models listed until the live catalog was read once: the ones every plan includes, with the limits and
// off-peak prices of OpenKodo's own plugin (github.com/OpenKodo/OpenKodo-magpie-plugin, 2026-12-20). The live catalog
// replaces the whole list.
func (c Client) Fallback() []map[string]any {
	const (
		million = 1_000_000
		large   = 131_072
		small   = 65_536
	)

	thinking := []any{"none", levelLow, levelHigh, "max"}
	plain := []any{levelLow, levelMedium, levelHigh}

	var out []map[string]any

	for _, m := range []struct {
		id, name               string
		output                 int
		input, outPrice, cache float64
		efforts                []any
		vision                 bool
	}{
		{"deepseek-v4.1-flash-1017", "DeepSeek V4.1 Flash 1017", small, 0.15, 0.6, 0.003, thinking, true},
		{"deepseek-v4-pro-0813", "DeepSeek V4 Pro 0813", large, 0.66, 1.98, 0.022, thinking, false},
		{"glm-5.3", "GLM-5.3", large, 1.4, 4.4, 0.26, plain, false},
		{"glm-5.3-flash", "GLM-5.3 Flash", large, 0.15, 0.5, 0.03, plain, false},
		{"hy4", "Hunyuan 4", small, 0.8333, 2.5, 0.0417, plain, false},
		{"hy4-flash", "Hunyuan 4 Flash", large, 0.0694, 0.2778, 0.0028, plain, false},
	} {
		capabilities := []any{"reasoning"}
		if m.vision {
			capabilities = append(capabilities, "vision")
		}

		model, ok := c.model(map[string]any{
			"code": m.id, "name": m.name, "context_window": float64(million), "max_output": float64(m.output),
			"input_price_micros_per_mtok": m.input * microsPerUnit, "output_price_micros_per_mtok": m.outPrice * microsPerUnit,
			"cached_input_price_micros_per_mtok": m.cache * microsPerUnit, "reasoning_efforts": m.efforts,
			"capabilities": capabilities,
		})
		if ok {
			out = append(out, model)
		}
	}

	return out
}
