package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrStatus reports a response that is not a 200.
var ErrStatus = errors.New("usage request failed")

// Get requests url with GET and returns the body, at most 1 MiB of it. A redirect is not followed and counts as a
// failed status, so a token never goes to a host the fetcher did not name. client may be nil; its timeout is capped at
// ten seconds.
func Get(ctx context.Context, client *http.Client, url string, header map[string]string) ([]byte, error) {
	if client == nil {
		client = &http.Client{}
	}

	bounded := *client
	if bounded.Timeout == 0 || bounded.Timeout > timeout {
		bounded.Timeout = timeout
	}

	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build usage request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	for name, value := range header {
		req.Header.Set(name, value)
	}

	resp, err := bounded.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request usage: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrStatus, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read usage response: %w", err)
	}

	return body, nil
}

const (
	maxBody = 1 << 20
	timeout = 10 * time.Second
)

// Bearer is the Authorization header of token.
func Bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}
