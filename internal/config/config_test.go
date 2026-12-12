package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsPortable(t *testing.T) {
	cfg := Default()
	if cfg.Proxy != "" {
		t.Errorf("Default().Proxy = %q, want empty string (direct)", cfg.Proxy)
	}
	if cfg.RelayScript != "" {
		t.Errorf("Default().RelayScript = %q, want empty string", cfg.RelayScript)
	}
	for name, val := range map[string]string{
		"BrowserBin":  cfg.BrowserBin,
		"ProfileDir":  cfg.ProfileDir,
		"Proxy":       cfg.Proxy,
		"RelayScript": cfg.RelayScript,
	} {
		if strings.Contains(val, "workspace/tools") {
			t.Errorf("Default().%s = %q contains machine-specific workspace path", name, val)
		}
	}
	if cfg.WindowSize == "" {
		t.Errorf("Default().WindowSize is empty")
	}
	if cfg.NavigateTimeoutSec <= 0 {
		t.Errorf("Default().NavigateTimeoutSec = %d, want > 0", cfg.NavigateTimeoutSec)
	}
}

func TestLoadExampleConfig(t *testing.T) {
	examplePath := filepath.Join("..", "..", "config.example.json")
	cfg, err := Load(examplePath)
	if err != nil {
		t.Fatalf("Load(%q): %v", examplePath, err)
	}
	if cfg.BrowserBin == "" {
		t.Errorf("example browser_bin is empty")
	}
	if cfg.Proxy != "" || cfg.RelayScript != "" {
		t.Errorf("example should default to direct connection, got proxy=%q relay_script=%q", cfg.Proxy, cfg.RelayScript)
	}
	if cfg.WindowSize != "1280,800" {
		t.Errorf("example window_size = %q, want 1280,800", cfg.WindowSize)
	}
}

func TestDefaultBrowserBinByArch(t *testing.T) {
	home := t.TempDir()
	cases := []struct {
		goos, goarch string
		want         string
	}{
		{"linux", "amd64", filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.5", "chrome")},
		{"linux", "arm64", filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.4", "chrome")},
		{"windows", "amd64", filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.5", "chrome.exe")},
	}
	for _, tc := range cases {
		got := defaultBrowserBin(home, tc.goos, tc.goarch)
		if got != tc.want {
			t.Errorf("defaultBrowserBin(%s/%s) = %q, want %q", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

func TestDefaultBrowserBinProbesInstalled(t *testing.T) {
	home := t.TempDir()
	armBin := filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.4", "chrome")
	if err := os.MkdirAll(filepath.Dir(armBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(armBin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	// When only .177.4 is installed, even amd64 probes and finds it.
	if got := defaultBrowserBin(home, "linux", "amd64"); got != armBin {
		t.Errorf("probed amd64 = %q, want %q", got, armBin)
	}
	if got := defaultBrowserBin(home, "linux", "arm64"); got != armBin {
		t.Errorf("probed arm64 = %q, want %q", got, armBin)
	}
	// Numeric version comparison: .177.10 beats .177.4.
	newerBin := filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.10", "chrome")
	if err := os.MkdirAll(filepath.Dir(newerBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newerBin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := defaultBrowserBin(home, "linux", "arm64"); got != newerBin {
		t.Errorf("probed latest = %q, want %q", got, newerBin)
	}
}
