package browser

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

func TestParseWindowSize(t *testing.T) {
	cases := []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"1280,800", 1280, 800, true},
		{" 1440 , 900 ", 1440, 900, true},
		{"1920x1080", 1920, 1080, true},
		{"1366X768", 1366, 768, true},
		{"", 0, 0, false},
		{"1280", 0, 0, false},
		{"0,800", 0, 0, false},
		{"-100,800", 0, 0, false},
		{"abc,def", 0, 0, false},
	}
	for _, tc := range cases {
		w, h, ok := parseWindowSize(tc.in)
		if w != tc.w || h != tc.h || ok != tc.ok {
			t.Errorf("parseWindowSize(%q) = (%d, %d, %v), want (%d, %d, %v)",
				tc.in, w, h, ok, tc.w, tc.h, tc.ok)
		}
	}
}

type screenMetrics struct {
	Webdriver bool `json:"webdriver"`
	SW        int  `json:"sw"`
	SH        int  `json:"sh"`
	AW        int  `json:"aw"`
	AH        int  `json:"ah"`
	OW        int  `json:"ow"`
	OH        int  `json:"oh"`
	IW        int  `json:"iw"`
	IH        int  `json:"ih"`
}

const screenProbeJS = `() => JSON.stringify({
	webdriver: navigator.webdriver === true,
	sw: screen.width, sh: screen.height,
	aw: screen.availWidth, ah: screen.availHeight,
	ow: window.outerWidth, oh: window.outerHeight,
	iw: window.innerWidth, ih: window.innerHeight
})`

// validateScreenMetrics enforces engine-appropriate screen/window invariants:
//   - On stock Chromium / CDP fallback (navigator.webdriver == true), --screen-info
//     or Emulation.setDeviceMetricsOverride pins screen == avail == outer == target.
//   - On the patched CloakBrowser 146 binary (navigator.webdriver == false),
//     --fingerprint=<seed> derives a realistic desktop screen (e.g. 1920x1080 with
//     taskbar availHeight 1032) that overrides --screen-info; window.outer still
//     matches window_size and screen must stay >= window.outer.
func validateScreenMetrics(got screenMetrics, targetW, targetH int) error {
	if got.OW != targetW || got.OH != targetH {
		return fmt.Errorf("outer = %dx%d, want %dx%d", got.OW, got.OH, targetW, targetH)
	}
	if got.SW < got.OW || got.SH < got.OH {
		return fmt.Errorf("screen %dx%d smaller than window outer %dx%d", got.SW, got.SH, got.OW, got.OH)
	}
	if got.IW <= 0 || got.IH <= 0 || got.IW > got.OW || got.IH > got.OH {
		return fmt.Errorf("inner %dx%d inconsistent with outer %dx%d", got.IW, got.IH, got.OW, got.OH)
	}
	if got.AW <= 0 || got.AH <= 0 || got.AW > got.SW || got.AH > got.SH {
		return fmt.Errorf("avail %dx%d inconsistent with screen %dx%d", got.AW, got.AH, got.SW, got.SH)
	}
	if got.AW < got.IW || got.AH < got.IH {
		return fmt.Errorf("avail %dx%d smaller than inner %dx%d", got.AW, got.AH, got.IW, got.IH)
	}
	if got.Webdriver {
		// Stock / CDP path: strict alignment with configured window_size.
		if got.SW != targetW || got.SH != targetH {
			return fmt.Errorf("screen = %dx%d, want %dx%d", got.SW, got.SH, targetW, targetH)
		}
		if got.AW != targetW || got.AH != targetH {
			return fmt.Errorf("avail = %dx%d, want %dx%d", got.AW, got.AH, targetW, targetH)
		}
	}
	return nil
}

func probeScreenMetrics(t *testing.T, sess *Session) screenMetrics {
	t.Helper()
	raw, err := sess.EvalStr(screenProbeJS)
	if err != nil {
		t.Fatalf("EvalStr: %v", err)
	}
	var got screenMetrics
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", raw, err)
	}
	return got
}

func TestValidateScreenMetrics(t *testing.T) {
	// Stock / CDP aligned passes.
	if err := validateScreenMetrics(screenMetrics{
		Webdriver: true, SW: 1280, SH: 800, AW: 1280, AH: 800, OW: 1280, OH: 800, IW: 1280, IH: 713,
	}, 1280, 800); err != nil {
		t.Fatalf("aligned stock metrics rejected: %v", err)
	}
	// Stock with unaligned screen must fail (no regression).
	if err := validateScreenMetrics(screenMetrics{
		Webdriver: true, SW: 1920, SH: 1080, AW: 1920, AH: 1032, OW: 1280, OH: 800, IW: 1280, IH: 713,
	}, 1280, 800); err == nil {
		t.Fatalf("stock metrics with screen != window unexpectedly passed")
	}
	// Patched 146 with seed-derived 1920x1080 (avail 1920x1032) and 1280x800 window passes.
	if err := validateScreenMetrics(screenMetrics{
		Webdriver: false, SW: 1920, SH: 1080, AW: 1920, AH: 1032, OW: 1280, OH: 800, IW: 1280, IH: 713,
	}, 1280, 800); err != nil {
		t.Fatalf("patched 146 seed-derived metrics rejected: %v", err)
	}
	// Patched 146 with screen < window must still fail.
	if err := validateScreenMetrics(screenMetrics{
		Webdriver: false, SW: 800, SH: 600, AW: 800, AH: 600, OW: 1280, OH: 800, IW: 1280, IH: 713,
	}, 1280, 800); err == nil {
		t.Fatalf("patched metrics with screen < window unexpectedly passed")
	}
}

func TestScreenAlignsWithWindowSize(t *testing.T) {
	for _, tc := range []struct {
		spec string
		w, h int
	}{
		{"1280,800", 1280, 800},
		{"1440,900", 1440, 900},
	} {
		t.Run(tc.spec, func(t *testing.T) {
			cfg := testConfig(t, 15)
			cfg.WindowSize = tc.spec
			sess, err := Launch(cfg)
			if err != nil {
				t.Fatalf("Launch: %v", err)
			}
			defer sess.Close()
			if _, err := sess.NewPage(); err != nil {
				t.Fatalf("NewPage: %v", err)
			}
			got := probeScreenMetrics(t, sess)
			if err := validateScreenMetrics(got, tc.w, tc.h); err != nil {
				t.Fatalf("metrics mismatch: %v (got=%+v)", err, got)
			}
			// On patched 146 (webdriver=false), verify screen dimensions are
			// deterministically derived from the session seed across launches.
			if !got.Webdriver && tc.spec == "1280,800" {
				cfg2 := testConfig(t, 15)
				cfg2.WindowSize = tc.spec
				cfg2.Seed = sess.Seed
				sess2, err := Launch(cfg2)
				if err != nil {
					t.Fatalf("Launch(seed=%d): %v", sess.Seed, err)
				}
				defer sess2.Close()
				if _, err := sess2.NewPage(); err != nil {
					t.Fatalf("NewPage(2): %v", err)
				}
				got2 := probeScreenMetrics(t, sess2)
				if got2.SW != got.SW || got2.SH != got.SH || got2.AW != got.AW || got2.AH != got.AH {
					t.Errorf("seed %d screen not deterministic: first=%dx%d avail=%dx%d, second=%dx%d avail=%dx%d",
						sess.Seed, got.SW, got.SH, got.AW, got.AH, got2.SW, got2.SH, got2.AW, got2.AH)
				}
			}
		})
	}
}

func TestScreenCDPFallback(t *testing.T) {
	cfg := testConfig(t, 15)
	cfg.WindowSize = "1280,800"
	// Launch without --screen-info to simulate Chromium < 135 whose virtual
	// headless screen defaults to 800x600 while window-size is 1280x800.
	l := launcher.New().
		Bin(cfg.BrowserBin).
		Headless(true).
		Leakless(false).
		UserDataDir(cfg.ProfileDir).
		Delete("enable-automation").
		Set("no-sandbox").
		Set("disable-dev-shm-usage").
		Set("password-store", "basic").
		Set("window-size", "1280,800")
	controlURL, err := l.Launch()
	if err != nil {
		t.Fatalf("launcher.Launch: %v", err)
	}
	b := rod.New().ControlURL(controlURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		l.Kill()
		t.Fatalf("rod.Connect: %v", err)
	}
	sess := &Session{Cfg: cfg, Seed: 12345, Browser: b, launcher: l}
	defer sess.Close()

	if _, err := sess.NewPage(); err != nil {
		t.Fatalf("NewPage: %v", err)
	}
	got := probeScreenMetrics(t, sess)
	if err := validateScreenMetrics(got, 1280, 800); err != nil {
		t.Fatalf("CDP fallback failed to align screen with window: %v (got=%+v)", err, got)
	}
}
