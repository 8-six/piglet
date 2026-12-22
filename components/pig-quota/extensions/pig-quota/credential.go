package pigquota

// registry is what [apiKey] asks of PiG's model registry.
type registry interface {
	GetApiKeyForProvider(provider string) *string
	GetAll() ([]map[string]any, error)
	GetApiKeyAndHeaders(model map[string]any) (map[string]any, error)
}

// apiKey returns the provider's key, "" if none. PiG returns nothing for a provider an extension registered with an env
// var, so ask through one of its models.
func apiKey(models registry, provider string) string {
	if key := models.GetApiKeyForProvider(provider); key != nil && *key != "" {
		return *key
	}

	all, err := models.GetAll()
	if err != nil {
		return ""
	}

	for _, model := range all {
		if model["provider"] != provider {
			continue
		}

		auth, err := models.GetApiKeyAndHeaders(model)
		if err != nil {
			return ""
		}

		key, _ := auth["apiKey"].(string)

		return key
	}

	return ""
}
