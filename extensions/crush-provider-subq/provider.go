package crushprovidersubq

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// providerName is the provider ID models show under, as "subq/subq-savant-latest".
const providerName = "subq"

// SubQ's API root: chat at /chat/completions, decisions at /systemone, the model list at /models.
const baseURL = "https://api.subq.ai/v1"

// provider is SubQ's provider: its name, endpoint and key, the models it is known to serve, and a refresh that asks
// SubQ which models the key can use (see [refresh]).
//
// The key is read from the SUBQ_API_KEY environment variable, or from PiG's own store after /login, and sent as a
// Bearer token. No extra headers are needed, so "headers" is left out; "oauth", "streamSimple", "images" and
// "classifiers" are for providers that log in by OAuth or bring their own wire code, and SubQ uses PiG's.
func provider() sdk.ProviderConfig {
	return sdk.ProviderConfig{ //nolint:gosec // apiKey is the name of a variable, not a key
		"name":          "SubQ",
		"api":           "openai-completions",
		"baseUrl":       baseURL,
		"apiKey":        "SUBQ_API_KEY",
		"authHeader":    true,
		"models":        known(),
		"refreshModels": sdk.ProviderRefreshModelsFunc(refresh),
	}
}
