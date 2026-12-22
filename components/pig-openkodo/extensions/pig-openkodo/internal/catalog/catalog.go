// Package catalog reads OpenKodo's model catalog and turns it into PiG's model definitions.
//
// The public catalog names each model's vendor, limits and prices; the account catalog at /v1/models says which models
// the key and its plan may call. A model speaks its vendor's own protocol: Anthropic's models the Messages API,
// OpenAI's the Responses API and every other one Chat Completions.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

// Client reads the catalogs of one OpenKodo host. The zero value of HTTP is the default client.
type Client struct {
	// Root is the host's URL without a path, such as "https://api.openkodo.ai".
	Root string
	// HTTP makes the requests.
	HTTP *http.Client
}

// ErrNoModels reports catalogs without one chat model.
var ErrNoModels = errors.New("openkodo: no chat model in the catalog")

// ErrStatus reports a catalog answered with another status than 200.
var ErrStatus = errors.New("status")

// Models returns the models the key may call, or with no key or no account catalog every public one. It fails when
// neither catalog gives a chat model.
func (c Client) Models(ctx context.Context, key string) ([]map[string]any, error) {
	public, publicErr := c.list(ctx, "/api/public/models", "")

	var (
		account    []map[string]any
		accountErr error
	)

	if key != "" {
		account, accountErr = c.list(ctx, "/v1/models", key)
	}

	source := public
	if len(account) > 0 {
		source = merge(public, account)
	}

	var models []map[string]any

	for _, entry := range source {
		if model, ok := c.model(entry); ok {
			models = append(models, model)
		}
	}

	if len(models) == 0 {
		return nil, errors.Join(ErrNoModels, publicErr, accountErr)
	}

	return models, nil
}

// merge is the account's models, each over its public entry: an empty account value never hides a public one.
func merge(public, account []map[string]any) []map[string]any {
	byID := map[string]map[string]any{}
	for _, entry := range public {
		byID[id(entry)] = entry
	}

	out := make([]map[string]any, 0, len(account))

	for _, entry := range account {
		merged := map[string]any{}
		maps.Copy(merged, byID[id(entry)])

		for key, value := range entry {
			// The account catalog's "provider" or "owned_by" names OpenKodo, not the vendor.
			if value == nil || value == "" || key == "provider" && merged[key] != nil {
				continue
			}

			merged[key] = value
		}

		out = append(out, merged)
	}

	return out
}

const (
	maxBody = 4 << 20
	timeout = 15 * time.Second
)

// list reads one catalog; the key goes to this host only, as redirects are not followed.
func (c Client) list(ctx context.Context, path, key string) ([]map[string]any, error) {
	client := http.Client{}
	if c.HTTP != nil {
		client = *c.HTTP
	}

	client.Timeout = timeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Root, "/")+path, nil)
	if err != nil {
		return nil, fmt.Errorf("openkodo: build catalog request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openkodo: request %s: %w", path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openkodo: request %s: %w %d", path, ErrStatus, resp.StatusCode)
	}

	var body struct {
		Data   []map[string]any `json:"data"`
		Models []map[string]any `json:"models"`
	}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body)
	if err != nil {
		return nil, fmt.Errorf("openkodo: decode %s: %w", path, err)
	}

	if body.Data != nil {
		return body.Data, nil
	}

	return body.Models, nil
}
