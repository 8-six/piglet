package pigopenkodo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-openkodo/internal/catalog"
)

const (
	// ProviderID is the provider's name: models are selected as openkodo/<model>.
	ProviderID = "openkodo"
	// keyVariable names the environment variable read when no key is stored.
	keyVariable = "OPENKODO_API_KEY"
	// baseVariable points the provider at another host.
	baseVariable = "OPENKODO_BASE_URL"
	defaultRoot  = "https://api.openkodo.ai"
)

// root is the host's URL without a path: OPENKODO_BASE_URL when set, with any trailing /v1 cut off.
func root() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(baseVariable)), "/")
	if base == "" {
		return defaultRoot
	}

	return strings.TrimSuffix(base, "/v1")
}

// providerConfig is the provider registered with PiG, which streams the three APIs itself.
func providerConfig(client catalog.Client) sdk.ProviderConfig {
	return sdk.ProviderConfig{
		"name":          "OpenKodo",
		"baseUrl":       client.Root + "/v1",
		"apiKey":        "$" + keyVariable,
		"api":           "openai-completions",
		"models":        client.Fallback(),
		"refreshModels": sdk.ProviderRefreshModelsFunc(refresh(client)),
	}
}

// refresh reads the live catalog and stores it for the next start. Without the network it restores the stored one, or
// else the fallback list.
func refresh(client catalog.Client) func(sdk.RefreshModelsContext) ([]map[string]any, error) {
	return func(in sdk.RefreshModelsContext) ([]map[string]any, error) {
		if !in.AllowNetwork {
			if stored := restore(in.Stored); len(stored) > 0 {
				return stored, nil
			}

			return client.Fallback(), nil
		}

		ctx := in.Signal
		if ctx == nil {
			ctx = context.Background()
		}

		models, err := client.Models(ctx, key(in.Credential))
		if err != nil {
			return nil, fmt.Errorf("refresh models: %w", err)
		}

		return models, persist(in, models)
	}
}

// persist stores models for the next start.
func persist(in sdk.RefreshModelsContext, models []map[string]any) error {
	if in.Publish == nil {
		return nil
	}

	data, err := json.Marshal(map[string]any{"models": models, "checkedAt": time.Now().UnixMilli()})
	if err != nil {
		return fmt.Errorf("encode models: %w", err)
	}

	_, err = in.Publish(sdk.ModelsPublication{Persist: data})
	if err != nil {
		return fmt.Errorf("store models: %w", err)
	}

	return nil
}

// restore reads back the stored catalog; an entry without an id is dropped.
func restore(stored map[string]any) []map[string]any {
	items, _ := stored["models"].([]any)

	var out []map[string]any

	for _, item := range items {
		model, _ := item.(map[string]any)
		if name, _ := model["id"].(string); name != "" {
			out = append(out, model)
		}
	}

	return out
}

// key is the stored key, or else the environment's.
func key(credential *sdk.Credential) string {
	if stored := credential.String("key"); stored != "" && !strings.HasPrefix(stored, "$") {
		return stored
	}

	return os.Getenv(keyVariable)
}
