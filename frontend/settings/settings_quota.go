package settings

import (
	"cmp"
	"strconv"
)

// Defaults and bounds of the quota refresh, in minutes.
const (
	DefaultQuotaMinutes = 5
	defaultWarnAt       = 70
	defaultCriticalAt   = 90
	maxPercent          = 100
	MinQuotaMinutes     = 1
	MaxQuotaMinutes     = 60
)

// ChipColour reports whether quota warnings use colour.
func (s Settings) ChipColour() bool { return s.QuotaChipColour == nil || *s.QuotaChipColour }

// ChipResets reports whether the help row chip shows the time left to each window's reset.
func (s Settings) ChipResets() bool { return s.QuotaChipResets == nil || *s.QuotaChipResets }

// WarnAt is the warning threshold in percent.
func (s Settings) WarnAt() int { return min(max(cmp.Or(s.QuotaWarnAt, defaultWarnAt), 1), maxPercent) }

// CriticalAt is the critical threshold in percent.
func (s Settings) CriticalAt() int {
	return min(max(cmp.Or(s.QuotaCriticalAt, defaultCriticalAt), 1), maxPercent)
}

// FetchQuota reports whether a provider may be asked for its quota; off unless the file says so.
func (s Settings) FetchQuota() bool { return s.QuotaFetch != nil && *s.QuotaFetch }

// QuotaEvery is the minutes between two fetches.
func (s Settings) QuotaEvery() int {
	return min(max(cmp.Or(s.QuotaMinutes, DefaultQuotaMinutes), MinQuotaMinutes), MaxQuotaMinutes)
}

// ShowLiveUsage reports whether the sidebar's figures follow a streaming message.
func (s Settings) ShowLiveUsage() bool { return s.LiveUsage == nil || *s.LiveUsage }

// HiddenQuotaSections names the sections of the Quota overlay the settings turn off.
func (s Settings) HiddenQuotaSections() map[string]bool {
	hidden := map[string]bool{}

	for name, shown := range map[string]*bool{
		"credits": s.QuotaCredits, "models": s.QuotaModels, "history": s.QuotaHistory, "analytics": s.QuotaAnalytics,
	} {
		if shown != nil && !*shown {
			hidden[name] = true
		}
	}

	return hidden
}

// quotaSpecs are the settings of the Quota overlay, the quota fetch and the live sidebar figures.
func quotaSpecs() []Spec {
	minutes := numberSpec("quotaMinutes", "Quota refresh", " min", DefaultQuotaMinutes, MaxQuotaMinutes, nil,
		Settings.QuotaEvery, func(s *Settings, n int) { s.QuotaMinutes = number(strconv.Itoa(n), DefaultQuotaMinutes) })
	minutes.Min = MinQuotaMinutes

	return []Spec{
		boolSpec("quotaChipColour", "Quota chip colour", Settings.ChipColour,
			func(s *Settings, v *bool) { s.QuotaChipColour = v }),
		boolSpec("quotaChipResets", "Quota chip reset times", Settings.ChipResets,
			func(s *Settings, v *bool) { s.QuotaChipResets = v }),
		numberSpec("quotaWarnAt", "Quota warning threshold", "%", defaultWarnAt, maxPercent, nil, Settings.WarnAt,
			func(s *Settings, n int) { s.QuotaWarnAt = n }),
		numberSpec("quotaCriticalAt", "Quota critical threshold", "%", defaultCriticalAt, maxPercent, nil,
			Settings.CriticalAt, func(s *Settings, n int) { s.QuotaCriticalAt = n }),
		{
			ID: "quotaFetch", Label: "Fetch quota from Codex", Kind: Bool, Default: valueFalse,
			get: func(s Settings) string { return strconv.FormatBool(s.FetchQuota()) },
			set: func(s *Settings, v string) {
				s.QuotaFetch = nil

				if v == valueTrue {
					on := true
					s.QuotaFetch = &on
				}
			},
		},
		fetchSpec("quotaOpenRouter", "Fetch quota from OpenRouter", func(s *Settings) **bool { return &s.QuotaOpenRouter }),
		fetchSpec("quotaAnthropic", "Fetch quota from Anthropic", func(s *Settings) **bool { return &s.QuotaAnthropic }),
		fetchSpec("quotaKimi", "Fetch quota from Kimi Code", func(s *Settings) **bool { return &s.QuotaKimi }),
		fetchSpec("quotaZai", "Fetch quota from Z.ai", func(s *Settings) **bool { return &s.QuotaZai }),
		fetchSpec("quotaSynthetic", "Fetch quota from Synthetic", func(s *Settings) **bool { return &s.QuotaSynthetic }),
		fetchSpec("quotaGrok", "Fetch quota from Grok", func(s *Settings) **bool { return &s.QuotaGrok }),
		fetchSpec("quotaOllama", "Fetch quota from Ollama Cloud", func(s *Settings) **bool { return &s.QuotaOllama }),
		fetchSpec("quotaOpenCodeGo", "Fetch quota from OpenCode Go",
			func(s *Settings) **bool { return &s.QuotaOpenCodeGo }),
		fetchSpec("quotaCommandCode", "Fetch quota from CommandCode",
			func(s *Settings) **bool { return &s.QuotaCommandCode }),
		minutes,
		boolSpec("quotaCredits", "Quota: credits and spend", shown("credits"),
			func(s *Settings, v *bool) { s.QuotaCredits = v }),
		boolSpec("quotaModels", "Quota: models", shown("models"), func(s *Settings, v *bool) { s.QuotaModels = v }),
		boolSpec("quotaHistory", "Quota: history", shown("history"), func(s *Settings, v *bool) { s.QuotaHistory = v }),
		boolSpec("quotaAnalytics", "Quota: analytics", shown("analytics"),
			func(s *Settings, v *bool) { s.QuotaAnalytics = v }),
		boolSpec("liveUsage", "Live sidebar figures", Settings.ShowLiveUsage,
			func(s *Settings, v *bool) { s.LiveUsage = v }),
	}
}

// shown reads whether a quota section is shown.
func shown(section string) func(Settings) bool {
	return func(s Settings) bool { return !s.HiddenQuotaSections()[section] }
}

// fetchSpec is a provider's quota toggle: off unless the file turns it on. field points at the setting's key.
func fetchSpec(id, label string, field func(*Settings) **bool) Spec {
	return Spec{
		ID: id, Label: label, Kind: Bool, Default: valueFalse,
		get: func(s Settings) string {
			on := *field(&s)

			return strconv.FormatBool(on != nil && *on)
		},
		set: func(s *Settings, v string) {
			target := field(s)
			*target = nil

			if v == valueTrue {
				on := true
				*target = &on
			}
		},
	}
}
