package synthetic

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.synthetic.new and nowhere
// else.synthetic.new.
const Endpoint = "https://api.synthetic.new/v2/quotas"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}
