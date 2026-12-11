package config

import (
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
