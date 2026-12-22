package pigquota

// registry is what [apiKey] asks of PiG's model registry.
type registry interface {
	GetApiKeyForProvider(provider string) *string
	GetAll() ([]map[string]any, error)
	GetApiKeyAndHeaders(model map[string]any) (map[string]any, error)
}

// apiKey is the provider's stored or configured key, "" when it has none. PiG answers the provider lookup with nothing
// for a provider an extension registered with an environment variable, so the key is then asked for one of its models.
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
