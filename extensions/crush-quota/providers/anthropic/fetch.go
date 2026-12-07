package anthropic

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.anthropic.com and nowhere else.
const Endpoint = "https://api.anthropic.com/api/oauth/usage"

// ErrStatus reports a non-success response.
var ErrStatus = providers.ErrStatus

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)
	header["Anthropic-Beta"] = "oauth-2025-04-20"

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}
