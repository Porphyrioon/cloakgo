package browser

import (
	"strings"
	"testing"

	"cloakgo/internal/config"
)

func TestLaunchMissingBrowserErrorIsActionable(t *testing.T) {
	cfg := config.Default()
	cfg.BrowserBin = "/nonexistent/path/to/chrome"
	_, err := Launch(cfg)
	if err == nil {
		t.Fatal("expected error for missing browser binary, got nil")
	}
	msg := err.Error()
	for _, want := range []string{"未找到浏览器", "browser_bin", "config.example.json", "/usr/bin/chromium"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing expected hint %q", msg, want)
		}
	}
}
