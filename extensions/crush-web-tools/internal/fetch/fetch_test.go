package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckRefusesOtherSchemesAndLocalHosts(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "ftp://x"} {
		_, err := Check(raw)
		if !errors.Is(err, ErrScheme) {
			t.Errorf("Check(%q) = %v, want ErrScheme", raw, err)
		}
	}

	for _, raw := range []string{
		"http://127.0.0.1/", "http://[::1]/", "http://10.1.2.3/", "http://localhost:8080/",
		"http://169.254.169.254/",
	} {
		_, err := Check(raw)
		if !errors.Is(err, ErrPrivate) {
			t.Errorf("Check(%q) = %v, want ErrPrivate", raw, err)
		}
	}

	_, err := Check("https://go.dev/doc")
	if err != nil {
		t.Errorf("public URL refused: %v", err)
	}
}

func TestTextDropsMarkupAndKeepsLines(t *testing.T) {
	got := Text(`<html><head><title>T</title></head><body><script>x()</script>` +
		`<p>One &amp; two</p><p>Three</p></body></html>`)
	if got != "One & two\nThree" {
		t.Errorf("Text = %q", got)
	}
}

func TestCutStopsOnARuneBoundary(t *testing.T) {
	got, cutShort := cut("aé", 2)
	if got != "a" || !cutShort {
		t.Errorf("cut = %q, %v", got, cutShort)
	}
}

// Get refuses local hosts, so its success path is shown on the parts it is made of: a server's HTML through Text.
func TestGetRefusesTheTestServerAsLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>hi</p>"))
	}))
	defer srv.Close()

	_, err := Get(context.Background(), srv.Client(), srv.URL, Options{})
	if !errors.Is(err, ErrPrivate) || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("Get(local) = %v, want ErrPrivate", err)
	}
}
