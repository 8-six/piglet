// Package api reads OpenRouter's HTTP API: the providers of a model, the key, the balance and a finished reply.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBase is the API of OpenRouter when the model names no other, such as a regional one.
const DefaultBase = "https://openrouter.ai/api/v1"

// Client reads the API at Base, [DefaultBase] when empty, with Key when there is one. It never follows a redirect, so
// the key goes to Base alone. It is safe for concurrent use.
type Client struct {
	Base string
	Key  string
}

// Generation is what OpenRouter recorded about one reply.
//
//nolint:tagliatelle // OpenRouter's names
type Generation struct {
	Model    string  `json:"model"`
	Provider string  `json:"provider_name"`
	Cost     float64 `json:"total_cost"`
	// Latency is the time to the first token, in milliseconds.
	Latency float64 `json:"latency"`
	BYOK    bool    `json:"is_byok"`
	// Responses are the providers that were asked, the failed ones too.
	Responses []Response `json:"provider_responses"`
}

// Response is how one provider answered a request.
type Response struct {
	Provider string `json:"provider_name"` //nolint:tagliatelle // OpenRouter's name
}

// Generation reads the record of the reply called id. It is [ErrNotFound] for a moment after the reply ends.
func (c Client) Generation(ctx context.Context, id string) (*Generation, error) {
	out := &Generation{}

	err := c.get(ctx, "/generation?id="+url.QueryEscape(id), out)
	if err != nil {
		return nil, err
	}

	return out, nil
}

// Errors of a request.
var (
	// ErrStatus reports a response that is not a 200.
	ErrStatus = errors.New("OpenRouter answered")
	// ErrDenied reports a key that may not read what was asked.
	ErrDenied = errors.New("this key may not read it")
	// ErrNotFound reports something OpenRouter does not have, or not yet.
	ErrNotFound = errors.New("OpenRouter does not have it")
)

const (
	timeout = 15 * time.Second
	maxBody = 16 << 20 // the list of ZDR endpoints is over 1 MiB
)

// get decodes the data member of the response to path into out.
func (c Client) get(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	base := strings.TrimRight(c.Base, "/")
	if base == "" {
		base = DefaultBase
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, http.NoBody)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}

	client := http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reach OpenRouter: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	err = checkStatus(resp.StatusCode)
	if err != nil {
		return err
	}

	body := struct {
		Data any `json:"data"`
	}{Data: out}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body)
	if err != nil {
		return fmt.Errorf("decode the answer: %w", err)
	}

	return nil
}

func checkStatus(status int) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrDenied
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("%w with status %d", ErrStatus, status)
	}
}
