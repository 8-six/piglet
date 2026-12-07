package fetch

import (
	"context"
	"errors"
	"net"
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

func TestCheckRefusesCGNAT(t *testing.T) {
	_, err := Check("http://100.64.0.1/")
	if !errors.Is(err, ErrPrivate) {
		t.Errorf("Check(100.64.0.1) = %v, want ErrPrivate", err)
	}
}

func TestRefuseLocalChecksTheDialledAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1:80", "[::1]:443", "169.254.169.254:80", "10.0.0.5:80", "100.100.1.1:80"} {
		err := refuseLocal("tcp", address, nil)
		if !errors.Is(err, ErrPrivate) {
			t.Errorf("refuseLocal(%s) = %v, want ErrPrivate", address, err)
		}
	}

	err := refuseLocal("tcp", "93.184.215.14:443", nil)
	if err != nil {
		t.Errorf("refuseLocal(public) = %v, want nil", err)
	}
}

func TestGetRefusesANameThatResolvesToALocalAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()

	// localhost.test is not a local name to Check, so only the dial guard can stop it; the resolver is the test's.
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	transport := guardedTransport()
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dial(ctx, network, net.JoinHostPort("127.0.0.1", port))
	}

	_, err := Get(context.Background(), &http.Client{Transport: transport}, "http://localhost.test:"+port+"/", Options{})
	if !errors.Is(err, ErrPrivate) {
		t.Errorf("Get = %v, want ErrPrivate from the dial guard", err)
	}
}
