package browser

import (
	"encoding/json"
	"testing"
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
			raw, err := sess.EvalStr(`() => JSON.stringify({
				sw: screen.width, sh: screen.height,
				aw: screen.availWidth, ah: screen.availHeight,
				ow: window.outerWidth, oh: window.outerHeight,
				iw: window.innerWidth, ih: window.innerHeight
			})`)
			if err != nil {
				t.Fatalf("EvalStr: %v", err)
			}
			var got struct {
				SW, SH, AW, AH, OW, OH, IW, IH int
			}
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("unmarshal %q: %v", raw, err)
			}
			if got.SW != tc.w || got.SH != tc.h {
				t.Errorf("screen = %dx%d, want %dx%d", got.SW, got.SH, tc.w, tc.h)
			}
			if got.AW != tc.w || got.AH != tc.h {
				t.Errorf("avail = %dx%d, want %dx%d", got.AW, got.AH, tc.w, tc.h)
			}
			if got.OW != tc.w || got.OH != tc.h {
				t.Errorf("outer = %dx%d, want %dx%d", got.OW, got.OH, tc.w, tc.h)
			}
			if got.SW < got.OW || got.SH < got.OH {
				t.Errorf("screen %dx%d smaller than window outer %dx%d", got.SW, got.SH, got.OW, got.OH)
			}
			if got.IW <= 0 || got.IH <= 0 || got.IW > got.SW || got.IH > got.SH {
				t.Errorf("inner %dx%d inconsistent with screen %dx%d", got.IW, got.IH, got.SW, got.SH)
			}
		})
	}
}
