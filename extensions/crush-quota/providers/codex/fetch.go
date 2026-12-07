package codex

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

const (
	// Endpoint is the URL the usage is read from with a GET; the credential is sent to chatgpt.com and nowhere else.
	Endpoint = "https://chatgpt.com/backend-api/wham/usage"
)

// ErrStatus is returned for a response that is not a success.
var ErrStatus = providers.ErrStatus

// Fetch asks the endpoint for the usage of the login that owns token, with GET only. client may be nil.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)
	header["User-Agent"] = "pig-crush-quota"

	if account := AccountID(token); account != "" {
		header["Chatgpt-Account-Id"] = account
	}

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}
