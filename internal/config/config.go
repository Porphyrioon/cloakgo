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
	"runtime"
	"strconv"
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

const (
	// Upstream CloakBrowser 146.0.7680.177.5 ships linux-x64 and windows-x64 only;
	// the latest official linux-arm64 release in that line is 146.0.7680.177.4.
	defaultCloakVersionAMD64 = "146.0.7680.177.5"
	defaultCloakVersionARM64 = "146.0.7680.177.4"
)

// Default returns a portable default configuration (direct egress,
// no machine-specific relay script). BrowserBin probes installed
// ~/.cloakbrowser/chromium-*/chrome binaries first and otherwise falls
// back to the architecture-appropriate CloakBrowser path; override it
// in config JSON or via -bin when using stock Chromium or another path.
func Default() *Config {
	home, _ := os.UserHomeDir()
	return &Config{
		BrowserBin:         defaultBrowserBin(home, runtime.GOOS, runtime.GOARCH),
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

func defaultBrowserBin(home, goos, goarch string) string {
	exe := "chrome"
	if goos == "windows" {
		exe = "chrome.exe"
	}
	preferredVer := defaultCloakVersionAMD64
	if goarch == "arm64" {
		preferredVer = defaultCloakVersionARM64
	}
	base := filepath.Join(home, ".cloakbrowser")
	if matches, err := filepath.Glob(filepath.Join(base, "chromium-*", exe)); err == nil && len(matches) > 0 {
		if best := pickBestCloakBinary(matches); best != "" {
			return best
		}
	}
	return filepath.Join(base, "chromium-"+preferredVer, exe)
}

func pickBestCloakBinary(candidates []string) string {
	var bestPath string
	var bestVer []int
	for _, p := range candidates {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		ver := parseCloakDirVersion(filepath.Base(filepath.Dir(p)))
		if bestPath == "" || compareIntSlices(ver, bestVer) > 0 || (compareIntSlices(ver, bestVer) == 0 && p > bestPath) {
			bestPath = p
			bestVer = ver
		}
	}
	return bestPath
}

func parseCloakDirVersion(dirName string) []int {
	s := strings.TrimPrefix(dirName, "chromium-")
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func compareIntSlices(a, b []int) int {
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			if av > bv {
				return 1
			}
			return -1
		}
	}
	return 0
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
