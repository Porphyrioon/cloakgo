// Package config holds cloakgo's runtime configuration.
//
// The browser binary path is a config item, never a constant: phase 1
// drives the CloakBrowser 146 keyless binary, phase 2 may swap in stock
// Chromium without touching controller code (engine-swappable by design,
// see the borrowing report §5.1).
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is the cloakgo controller configuration (JSON file + overrides).
type Config struct {
	// BrowserBin is the Chromium executable to drive.
	BrowserBin string `json:"browser_bin"`
	// ProfileDir is the persistent browser profile directory. The
	// fingerprint seed is pinned inside it as .cloakbrowser-seed
	// (same file format as the CloakBrowser wrappers: decimal + "\n").
	ProfileDir string `json:"profile_dir"`
	// Proxy is the --proxy-server value; empty disables the proxy.
	Proxy string `json:"proxy"`
	// RelayScript, when set and Proxy points at a dead local relay,
	// is started detached to bring the relay up (optional).
	RelayScript string `json:"relay_script"`
	// Headless controls whether Chromium runs in headless mode.
	Headless bool `json:"headless"`
	// Platform is the --fingerprint-platform persona ("windows"/"macos").
	Platform string `json:"platform"`
	// Seed pins --fingerprint=<seed>; 0 = take the profile seed file
	// (creating it on first launch), i.e. one stable identity per profile.
	Seed int `json:"seed"`
	// Timezone (IANA name). When set it is passed ONLY via the
	// --fingerprint-timezone flag and the TZ process env — never via
	// CDP Emulation, which is detectable (borrowing report §2.3.5).
	Timezone string `json:"timezone"`
	// Locale, e.g. "en-US". Passed via --lang + --fingerprint-locale.
	Locale string `json:"locale"`
	// WindowSize is the --window-size value, e.g. "1280,800".
	WindowSize string `json:"window_size"`
	// HumanPreset selects the humanize parameters: "default"/"careful".
	HumanPreset string `json:"human_preset"`
	// NavigateTimeoutSec bounds a single page load.
	NavigateTimeoutSec int `json:"navigate_timeout_sec"`
}

// Default returns a portable default configuration (direct egress,
// no machine-specific relay script). BrowserBin defaults to the
// conventional CloakBrowser probe path; override it in config JSON or
// via -bin when using stock Chromium or another path.
func Default() *Config {
	home, _ := os.UserHomeDir()
	return &Config{
		BrowserBin:         filepath.Join(home, ".cloakbrowser", "chromium-146.0.7680.177.5", "chrome"),
		ProfileDir:         filepath.Join(home, ".cloakgo", "profile"),
		Proxy:              "",
		RelayScript:        "",
		Headless:           true,
		Platform:           "windows",
		Seed:               0,
		WindowSize:         "1280,800",
		HumanPreset:        "default",
		NavigateTimeoutSec: 60,
	}
}

// Load reads a JSON config file over Default(); a missing path is fine.
func Load(path string) (*Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// Expand resolves "~" prefixes in path fields.
func (c *Config) Expand() {
	home, _ := os.UserHomeDir()
	for _, p := range []*string{&c.BrowserBin, &c.ProfileDir, &c.RelayScript} {
		if strings.HasPrefix(*p, "~/") {
			*p = filepath.Join(home, (*p)[2:])
		}
	}
}
