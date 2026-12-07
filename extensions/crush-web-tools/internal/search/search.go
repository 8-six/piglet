// Package search queries a web search backend with GET and reads its results.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Result is one search hit.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet,omitempty"`
}

// Query is one search: the text, how many results to keep, and the domains to keep or drop.
type Query struct {
	Text    string
	Max     int
	Allowed []string
	Blocked []string
}

// Backend is a search API: its ID, the key it needs (empty for SearXNG without one) and its base URL.
type Backend struct {
	ID      string
	Key     string
	BaseURL string
}

// Backend IDs. Only backends that answer a GET are offered, as pig-crush makes no other request.
const (
	Brave   = "brave"
	Jina    = "jina"
	SearXNG = "searxng"
)

// IDs lists the backends in the order the settings page offers them.
func IDs() []string { return []string{Brave, Jina, SearXNG} }

var (
	// ErrBackend reports an unknown backend.
	ErrBackend = errors.New("unknown search backend")
	// ErrKey reports a backend that needs a key and has none.
	ErrKey = errors.New("no API key")
	// ErrStatus reports a response that is not a 200.
	ErrStatus = errors.New("search request failed")
)

// Run searches q on b and returns at most q.Max results that pass the domain filters.
func Run(ctx context.Context, client *http.Client, b Backend, q Query) ([]Result, error) {
	req, parse, err := request(ctx, b, q)
	if err != nil {
		return nil, err
	}

	body, err := get(client, req)
	if err != nil {
		return nil, err
	}

	results, err := parse(body)
	if err != nil {
		return nil, fmt.Errorf("decode %s response: %w", b.ID, err)
	}

	return filter(results, q), nil
}

// request builds the GET of b for q and the parser of its answer.
func request(ctx context.Context, b Backend, q Query) (*http.Request, func([]byte) ([]Result, error), error) {
	text := url.QueryEscape(q.Text)

	switch b.ID {
	case Brave:
		if b.Key == "" {
			return nil, nil, fmt.Errorf("%s: %w", b.ID, ErrKey)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base(b, "https://api.search.brave.com/res/v1/web/search")+
			"?q="+url.QueryEscape(withSites(q))+"&count="+strconv.Itoa(min(max(q.Max, 1), maxBrave)), nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build search request: %w", err)
		}

		req.Header.Set("X-Subscription-Token", b.Key)

		return req, parseBrave, nil
	case Jina:
		if b.Key == "" {
			return nil, nil, fmt.Errorf("%s: %w", b.ID, ErrKey)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base(b, "https://s.jina.ai")+"/?q="+text, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build search request: %w", err)
		}

		req.Header.Set("Authorization", "Bearer "+b.Key)

		return req, parseJina, nil
	case SearXNG:
		if b.BaseURL == "" {
			return nil, nil, fmt.Errorf("%s: no base URL: %w", b.ID, ErrKey)
		}

		endpoint := strings.TrimSuffix(b.BaseURL, "/") + "/search?format=json&q=" + text

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build search request: %w", err)
		}

		if b.Key != "" {
			req.Header.Set("Authorization", "Bearer "+b.Key)
		}

		return req, parseSearXNG, nil
	default:
		return nil, nil, fmt.Errorf("%w %q", ErrBackend, b.ID)
	}
}

const maxBrave = 20 // the most results Brave returns for one request

// withSites is q's text with its domain filters as Brave's site: operators, so Brave returns results from the allowed
// domains instead of a page that filter then empties. filter still runs on the results.
func withSites(q Query) string {
	terms := []string{q.Text}

	sites := make([]string, 0, len(q.Allowed))
	for _, d := range q.Allowed {
		sites = append(sites, "site:"+d)
	}

	if len(sites) > 0 {
		terms = append(terms, "("+strings.Join(sites, " OR ")+")")
	}

	for _, d := range q.Blocked {
		terms = append(terms, "-site:"+d)
	}

	return strings.Join(terms, " ")
}

func base(b Backend, fallback string) string {
	if b.BaseURL != "" {
		return strings.TrimSuffix(b.BaseURL, "/")
	}

	return fallback
}

// get sends req bounded in time and size, without following a redirect, so a key never reaches a host it was not meant
// for.
func get(client *http.Client, req *http.Request) ([]byte, error) {
	if client == nil {
		client = &http.Client{}
	}

	bounded := *client
	bounded.Timeout = timeout
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req.Header.Set("Accept", "application/json")

	resp, err := bounded.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrStatus, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read search response: %w", err)
	}

	return body, nil
}

const (
	maxBody = 2 << 20
	timeout = 20 * time.Second
)

// hit is one result as the backends write it: Brave and Jina put the snippet in description, SearXNG in content.
type hit struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

type hits struct {
	Results []hit `json:"results"`
}

func parseBrave(body []byte) ([]Result, error) {
	var r struct {
		Web hits `json:"web"`
	}

	err := json.Unmarshal(body, &r)
	if err != nil {
		return nil, err //nolint:wrapcheck // wrapped by Run
	}

	out := make([]Result, 0, len(r.Web.Results))
	for _, it := range r.Web.Results {
		out = append(out, Result{Title: it.Title, URL: it.URL, Snippet: it.Description})
	}

	return out, nil
}

func parseJina(body []byte) ([]Result, error) {
	var r struct {
		Data []hit `json:"data"`
	}

	err := json.Unmarshal(body, &r)
	if err != nil {
		return nil, err //nolint:wrapcheck // wrapped by Run
	}

	out := make([]Result, 0, len(r.Data))
	for _, it := range r.Data {
		out = append(out, Result{Title: it.Title, URL: it.URL, Snippet: it.Description})
	}

	return out, nil
}

func parseSearXNG(body []byte) ([]Result, error) {
	var r hits

	err := json.Unmarshal(body, &r)
	if err != nil {
		return nil, err //nolint:wrapcheck // wrapped by Run
	}

	out := make([]Result, 0, len(r.Results))
	for _, it := range r.Results {
		out = append(out, Result{Title: it.Title, URL: it.URL, Snippet: it.Content})
	}

	return out, nil
}

// filter keeps the results whose host passes q's domain lists, at most q.Max of them.
func filter(results []Result, q Query) []Result {
	out := results[:0]

	for _, r := range results {
		u, err := url.Parse(r.URL)
		if err != nil || r.URL == "" {
			continue
		}

		host := strings.ToLower(u.Hostname())
		if (len(q.Allowed) > 0 && !slices.ContainsFunc(q.Allowed, under(host))) ||
			slices.ContainsFunc(q.Blocked, under(host)) {
			continue
		}

		out = append(out, r)
	}

	if q.Max > 0 && len(out) > q.Max {
		out = out[:q.Max]
	}

	return out
}

// under reports whether a domain is host or one of its parents.
func under(host string) func(string) bool {
	return func(domain string) bool {
		domain = strings.ToLower(strings.TrimPrefix(domain, "."))

		return host == domain || strings.HasSuffix(host, "."+domain)
	}
}
