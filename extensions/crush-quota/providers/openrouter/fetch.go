package openrouter

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to openrouter.ai and nowhere else.
const Endpoint = "https://openrouter.ai/api/v1/key"

// ErrStatus reports a non-success response.
var ErrStatus = providers.ErrStatus

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}
