package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloakgo/internal/config"
)

func testBrowserBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("CLOAKGO_TEST_BIN"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("CLOAKGO_TEST_BIN not set; skipping live browser test")
	return ""
}

func testConfig(t *testing.T, timeoutSec int) *config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.BrowserBin = testBrowserBin(t)
	cfg.ProfileDir = t.TempDir()
	cfg.Proxy = ""
	cfg.RelayScript = ""
	cfg.Headless = true
	cfg.NavigateTimeoutSec = timeoutSec
	return cfg
}

func TestFetchCompleteAndRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/target", http.StatusFound)
		case "/target":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><title>Target Page</title></head><body><h1>Hello CloakGo</h1><p>Complete body text.</p></body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sess, err := Launch(testConfig(t, 15))
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	defer sess.Close()

	r, err := sess.Fetch(srv.URL+"/redirect", false)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if r.Status != 200 {
		t.Errorf("Status = %d, want 200", r.Status)
	}
	if r.Partial {
		t.Errorf("Partial = true (%q), want false", r.PartialReason)
	}
	if r.Title != "Target Page" {
		t.Errorf("Title = %q, want %q", r.Title, "Target Page")
	}
	if !strings.Contains(r.Text, "Hello CloakGo") || !strings.Contains(r.Text, "Complete body text.") {
		t.Errorf("Text = %q, missing expected content", r.Text)
	}
}

func TestFetchPartialResultOnHangingSubresource(t *testing.T) {
	unblock := make(chan struct{})
	defer close(unblock)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><title>Hanging Asset Test</title></head><body><main>Rendered partial content visible before load.</main><img src="/hang" alt="slow"></body></html>`)
		case "/hang":
			// Hold the subresource open so window.onload never fires.
			select {
			case <-unblock:
			case <-r.Context().Done():
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sess, err := Launch(testConfig(t, 3))
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	defer sess.Close()

	start := time.Now()
	r, err := sess.Fetch(srv.URL+"/", true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Fetch returned error on load timeout (want partial result): %v", err)
	}
	if !r.Partial {
		t.Errorf("Partial = false, want true")
	}
	if r.PartialReason == "" {
		t.Errorf("PartialReason is empty, want descriptive reason")
	}
	if r.Status != 200 {
		t.Errorf("Status = %d, want 200", r.Status)
	}
	if r.Title != "Hanging Asset Test" {
		t.Errorf("Title = %q, want %q", r.Title, "Hanging Asset Test")
	}
	if !strings.Contains(r.Text, "Rendered partial content visible before load.") {
		t.Errorf("Text = %q, missing rendered body", r.Text)
	}
	if !strings.Contains(r.HTML, "Hanging Asset Test") {
		t.Errorf("HTML missing expected title")
	}
	if elapsed > 12*time.Second {
		t.Errorf("elapsed = %v, exceeded expected timeout budget", elapsed)
	}
}
