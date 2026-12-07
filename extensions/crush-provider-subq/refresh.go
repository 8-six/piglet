package crushprovidersubq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// refresh asks SubQ which models the key can use (GET /v1/models) and replaces the list with them. It runs only when
// PiG allows network; otherwise, or when the answer holds no model it knows, it returns nil and PiG keeps the list it
// has. The key, when PiG passes one, is sent only to SubQ, as the Bearer token every call already carries.
func refresh(rc sdk.RefreshModelsContext) ([]map[string]any, error) {
	if !rc.AllowNetwork {
		return nil, nil
	}

	ctx := rc.Signal
	if ctx == nil {
		ctx = context.Background()
	}

	root := rc.BaseURL
	if root == "" {
		root = baseURL
	}

	list, err := fetchModels(ctx, http.DefaultClient, root, rc.Credential.String("key"))
	if err != nil {
		return nil, err
	}

	models := catalog(list, time.Now())
	if len(models) == 0 {
		return nil, nil
	}

	return models, nil
}

// fetchTimeout bounds the model list request.
const fetchTimeout = 10 * time.Second

// maxListBytes bounds the model list body.
const maxListBytes = 1 << 20

var errStatus = errors.New("unexpected status")

func fetchModels(ctx context.Context, client *http.Client, root, key string) ([]model, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build subq model list request: %w", err)
	}

	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list subq models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list subq models: %w %d", errStatus, resp.StatusCode)
	}

	var body struct {
		Data []model `json:"data"`
	}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxListBytes)).Decode(&body)
	if err != nil {
		return nil, fmt.Errorf("decode subq model list: %w", err)
	}

	return body.Data, nil
}
