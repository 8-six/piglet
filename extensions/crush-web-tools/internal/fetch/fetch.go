// Package fetch reads an http(s) page with GET and turns it into text the model can read.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Page is a fetched page: its final URL, content type, title and text, and whether the text was cut.
type Page struct {
	URL         string
	ContentType string
	Title       string
	Text        string
	Truncated   bool
}

var (
	// ErrScheme reports a URL that is not http or https.
	ErrScheme = errors.New("only http and https URLs are fetched")
	// ErrPrivate reports a URL whose host is a loopback, private, link-local or unspecified address.
	ErrPrivate = errors.New("refusing a private or local address")
	// ErrStatus reports a response that is not a 2xx.
	ErrStatus = errors.New("fetch failed")
	// ErrBinary reports a response that is not text.
	ErrBinary = errors.New("not a text response")
)

// Options change what Get returns: HTML keeps a page's markup instead of its text.
type Options struct {
	HTML bool
}

// Get fetches raw with GET. HTML becomes text unless opts.HTML is set, and the text is cut at MaxBytes.
func Get(ctx context.Context, client *http.Client, raw string, opts Options) (Page, error) {
	u, err := Check(raw)
	if err != nil {
		return Page{}, err
	}

	bounded := boundedClient(client)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, fmt.Errorf("build fetch request: %w", err)
	}

	req.Header.Set("Accept", "text/html, text/plain, application/json;q=0.9, */*;q=0.5")

	resp, err := bounded.Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("fetch %s: %w", u, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Page{}, fmt.Errorf("%w: status %d", ErrStatus, resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	if !textual(ct) {
		return Page{}, fmt.Errorf("%w: %s", ErrBinary, ct)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRead))
	if err != nil {
		return Page{}, fmt.Errorf("read %s: %w", u, err)
	}

	page := Page{URL: resp.Request.URL.String(), ContentType: ct, Text: string(body)}

	if strings.Contains(ct, "text/html") && !opts.HTML {
		page.Title = title(page.Text)
		page.Text = Text(page.Text)
	}

	page.Text, page.Truncated = cut(page.Text, MaxBytes)

	return page, nil
}

// boundedClient is client with Get's timeout, redirect limit and checks, and the dial guard unless it brings its own
// transport.
func boundedClient(client *http.Client) *http.Client {
	if client == nil {
		client = &http.Client{}
	}

	bounded := *client
	bounded.Timeout = timeout

	if bounded.Transport == nil {
		bounded.Transport = guardedTransport()
	}

	bounded.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("%w: too many redirects", ErrStatus)
		}

		_, err := Check(next.URL.String())

		return err
	}

	return &bounded
}

// MaxBytes is the most text a fetch returns.
const MaxBytes = 50 << 10

const (
	maxRead      = 5 << 20
	maxRedirects = 5
	timeout      = 30 * time.Second
)

// Check parses raw and refuses what Get must not request: another scheme, or a host written as a local address.
func Check(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", raw, err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w: %q", ErrScheme, raw)
	}

	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil, fmt.Errorf("%w: %s", ErrPrivate, host)
	}

	if ip := net.ParseIP(host); ip != nil && local(ip) {
		return nil, fmt.Errorf("%w: %s", ErrPrivate, host)
	}

	return u, nil
}

// local reports whether ip is an address Get must never reach: loopback, private, link-local, unspecified or CGNAT.
func local(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || cgnat(ip)
}

// cgnat reports an address in 100.64.0.0/10, the shared space of carrier NAT and of VPN meshes such as Tailscale.
func cgnat(ip net.IP) bool {
	v4 := ip.To4()

	return v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64
}

// guardedTransport dials only public addresses. Check sees the host as written; this sees the address a name resolves
// to, so a public name that points at a local address, or one that changes between the check and the dial, is refused.
func guardedTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: timeout, Control: refuseLocal}

	t, _ := http.DefaultTransport.(*http.Transport) //nolint:revive // the standard library's own type
	guarded := t.Clone()
	guarded.Proxy = nil // a proxy would dial the target itself, past the guard
	guarded.DialContext = dialer.DialContext

	return guarded
}

// refuseLocal is the dialer's Control hook: it runs after name resolution, on the address about to be dialled.
func refuseLocal(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrPrivate, address)
	}

	if ip := net.ParseIP(host); ip == nil || local(ip) {
		return fmt.Errorf("%w: %s", ErrPrivate, host)
	}

	return nil
}

func textual(ct string) bool {
	ct = strings.ToLower(ct)

	return ct == "" || strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "xml")
}

var (
	dropBlocks = regexp.MustCompile(`(?is)<(script|style|noscript|svg|head)\b.*?</(script|style|noscript|svg|head)>`)
	breakTags  = regexp.MustCompile(`(?i)<(br|/p|/div|/li|/h[1-6]|/tr|/section|/article)\b[^>]*>`)
	anyTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	blankLines = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)
	spaces     = regexp.MustCompile(`[ \t]+`)
	titleTag   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// Text is page without scripts, styles and tags, entities decoded and blank runs folded.
func Text(page string) string {
	s := dropBlocks.ReplaceAllString(page, "")
	s = breakTags.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = spaces.ReplaceAllString(s, " ")
	s = blankLines.ReplaceAllString(s, "\n\n")

	return strings.TrimSpace(s)
}

func title(page string) string {
	m := titleTag.FindStringSubmatch(page)
	if m == nil {
		return ""
	}

	return strings.TrimSpace(html.UnescapeString(m[1]))
}

// cut shortens s to at most n bytes on a rune boundary.
func cut(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}

	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}

	return s[:n], true
}
