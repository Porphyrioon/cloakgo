// Package browser launches the configured Chromium binary and drives
// it over CDP with go-rod.
//
// Fingerprint discipline (borrowing report §2): the seed derives the
// whole identity inside the patched binary, so the controller only
// ever passes --fingerprint=<seed> as a whole and never hand-tunes
// single fingerprint values; timezone and locale go through launch
// flags and the process env (TZ), never through CDP Emulation.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"

	"cloakgo/internal/config"
)

// Seed bounds, identical to the CloakBrowser wrappers (config.py).
const (
	seedMin = 10000
	seedMax = 99999
)

// seedFile is the profile-pinned seed file (same name/format as the
// CloakBrowser wrappers, so a profile keeps its identity either way).
const seedFile = ".cloakbrowser-seed"

// ResolveSeed returns the launch seed: an explicit config seed wins;
// otherwise the profile seed file is read, or created on first launch
// (published via hard link so concurrent first launches converge on
// one identity; a corrupt file is removed and regenerated loudly).
func ResolveSeed(cfg *config.Config) (int, error) {
	if cfg.Seed != 0 {
		if cfg.Seed < seedMin || cfg.Seed > seedMax {
			return 0, fmt.Errorf("seed %d out of range [%d, %d]", cfg.Seed, seedMin, seedMax)
		}
		return cfg.Seed, nil
	}
	if err := os.MkdirAll(cfg.ProfileDir, 0o755); err != nil {
		return 0, err
	}
	path := filepath.Join(cfg.ProfileDir, seedFile)
	if seed, ok, err := readSeedFile(path); err != nil {
		return 0, err
	} else if ok {
		return seed, nil
	}
	seed := seedMin + rand.Intn(seedMax-seedMin+1)
	content := []byte(strconv.Itoa(seed) + "\n")
	tmp := filepath.Join(cfg.ProfileDir, fmt.Sprintf("%s.%d.tmp", seedFile, os.Getpid()))
	if err := writeSynced(tmp, content); err != nil {
		return 0, err
	}
	defer os.Remove(tmp)
	if err := os.Link(tmp, path); err != nil {
		// No hard links on this filesystem: exclusive create instead.
		f, ferr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if ferr != nil {
			if os.IsExist(ferr) {
				if s2, ok, rerr := readSeedFile(path); rerr == nil && ok {
					return s2, nil
				}
			}
			return 0, ferr
		}
		if _, werr := f.Write(content); werr != nil {
			f.Close()
			return 0, werr
		}
		if serr := f.Sync(); serr != nil {
			f.Close()
			return 0, serr
		}
		f.Close()
		return seed, nil
	}
	// We published (or a concurrent launch did): read back the winner.
	if s2, ok, err := readSeedFile(path); err != nil {
		return 0, err
	} else if ok {
		return s2, nil
	}
	return seed, nil
}

func readSeedFile(path string) (int, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	// An empty file may be a concurrent exclusive create in flight.
	for i := 0; i < 20 && len(data) == 0; i++ {
		time.Sleep(50 * time.Millisecond)
		data, err = os.ReadFile(path)
		if err != nil {
			return 0, false, err
		}
	}
	text := strings.TrimSpace(string(data))
	if n, cerr := strconv.Atoi(text); cerr == nil && n >= seedMin && n <= seedMax {
		return n, true, nil
	}
	fmt.Fprintf(os.Stderr, "cloakgo: corrupt fingerprint seed file %s (%q); generating a new seed\n", path, text)
	_ = os.Remove(path)
	return 0, false, nil
}

func writeSynced(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Session is one launched browser plus its working page.
type Session struct {
	Cfg      *config.Config
	Seed     int
	Browser  *rod.Browser
	Page     *rod.Page
	launcher *launcher.Launcher
}

const missingBrowserHint = "请在 config 里设置 browser_bin（参考 config.example.json）或传入 -bin <path>，示例路径：/usr/bin/chromium、/usr/bin/google-chrome、~/.cache/ms-playwright/chromium-*/chrome-linux*/chrome，或按架构安装的 CloakBrowser（amd64: ~/.cloakbrowser/chromium-146.0.7680.177.5/chrome；arm64: ~/.cloakbrowser/chromium-146.0.7680.177.4/chrome）"

// Launch starts the configured binary with the fingerprint flag set
// assembled per the report's spec, and connects rod to it.
func Launch(cfg *config.Config) (*Session, error) {
	if cfg.BrowserBin == "" {
		return nil, fmt.Errorf("未找到浏览器，%s", missingBrowserHint)
	}
	if _, err := os.Stat(cfg.BrowserBin); err != nil {
		return nil, fmt.Errorf("未找到浏览器 %q，%s (%w)", cfg.BrowserBin, missingBrowserHint, err)
	}
	seed, err := ResolveSeed(cfg)
	if err != nil {
		return nil, fmt.Errorf("resolve seed: %w", err)
	}
	l := launcher.New().
		Bin(cfg.BrowserBin).
		Headless(cfg.Headless).
		Leakless(false).
		UserDataDir(cfg.ProfileDir).
		// Source-level automation signals stay off (report §2.3.8):
		// rod adds --enable-automation by default, the wrapper strips it.
		Delete("enable-automation").
		Delete("enable-unsafe-swiftshader").
		Set("no-sandbox").
		Set("disable-dev-shm-usage").
		// On headless Linux with DBUS_SESSION_BUS_ADDRESS set and no
		// unlocked keyring, Chromium's os_crypt blocks the first
		// navigation for 25s waiting for D-Bus org.freedesktop.secrets.
		// Counterpart to rod's macOS-only --use-mock-keychain flag.
		Set("password-store", "basic").
		Set("ignore-certificate-errors").
		Set("fingerprint", strconv.Itoa(seed)).
		Set("fingerprint-platform", cfg.Platform)
	if cfg.WindowSize != "" {
		if w, h, ok := parseWindowSize(cfg.WindowSize); ok {
			l.Set("window-size", fmt.Sprintf("%d,%d", w, h))
			if cfg.Headless {
				// Stock headless Chromium defaults its virtual display
				// (HeadlessScreen) to 800x600 even when --window-size is
				// larger, producing an inconsistent screen < window
				// fingerprint (e.g. 800x600 screen vs 1280x800 outer).
				// Align the headless display via --screen-info={WxH} at
				// launch time rather than CDP Emulation so screen ==
				// window outer without conflicting with NoDefaultDevice
				// or seed-derived fingerprint profiles.
				l.Set("screen-info", fmt.Sprintf("{%dx%d}", w, h))
			}
		} else {
			l.Set("window-size", cfg.WindowSize)
		}
	}
	if cfg.Proxy != "" {
		l.Proxy(cfg.Proxy)
	}
	if cfg.Timezone != "" {
		// Flags + process env only; never Emulation.setTimezoneOverride.
		l.Set("fingerprint-timezone", cfg.Timezone)
		l.Env(append(os.Environ(), "TZ="+cfg.Timezone)...)
	}
	if cfg.Locale != "" {
		l.Set("lang", cfg.Locale)
		l.Set("fingerprint-locale", cfg.Locale)
	}
	controlURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launch browser: %w", err)
	}
	// NoDefaultDevice is load-bearing: rod otherwise emulates its
	// "LaptopWithMDPIScreen" on every new page — a CDP UA override
	// (Macintosh/Chrome 114), viewport emulation and touch emulation
	// that fight the binary's seed-derived identity (report §2.3.4/5).
	b := rod.New().ControlURL(controlURL).NoDefaultDevice()
	if err := b.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("connect rod: %w", err)
	}
	return &Session{Cfg: cfg, Seed: seed, Browser: b, launcher: l}, nil
}

// Close shuts the browser down and waits briefly for the Chromium
// process to exit so consecutive runs sharing ProfileDir do not race
// on SingletonLock.
func (s *Session) Close() {
	if s.Browser != nil {
		_ = s.Browser.Close()
	}
	if s.launcher != nil {
		if pid := s.launcher.PID(); pid > 0 {
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if err := syscall.Kill(pid, 0); err != nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			s.launcher.Kill()
		}
	}
}

// NewPage opens a fresh page and makes it the working page.
func (s *Session) NewPage() (*rod.Page, error) {
	page, err := s.Browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, err
	}
	s.Page = page
	s.ensureScreenFitsWindow(page)
	return page, nil
}

// parseWindowSize parses "W,H" or "WxH" into positive dimensions.
func parseWindowSize(spec string) (int, int, bool) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return 0, 0, false
	}
	sep := ","
	if !strings.Contains(s, ",") {
		if strings.Contains(s, "x") {
			sep = "x"
		} else if strings.Contains(s, "X") {
			sep = "X"
		} else {
			return 0, 0, false
		}
	}
	parts := strings.Split(s, sep)
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

// ensureScreenFitsWindow is a defensive fallback for older Chromium
// binaries (< 135) that do not recognize --screen-info. On Chromium >=
// 135, --screen-info already aligns screen with window_size so this is
// a no-op and CDP Emulation is never invoked.
func (s *Session) ensureScreenFitsWindow(page *rod.Page) {
	if s.Cfg == nil || !s.Cfg.Headless {
		return
	}
	targetW, targetH, ok := parseWindowSize(s.Cfg.WindowSize)
	if !ok {
		return
	}
	p := page.Timeout(extractTimeout)
	raw, err := evalStr(p, `() => JSON.stringify({
		sw: screen.width, sh: screen.height,
		ow: window.outerWidth, oh: window.outerHeight,
		iw: window.innerWidth, ih: window.innerHeight,
		dpr: window.devicePixelRatio || 1
	})`)
	if err != nil {
		return
	}
	var m struct {
		SW  int     `json:"sw"`
		SH  int     `json:"sh"`
		OW  int     `json:"ow"`
		OH  int     `json:"oh"`
		IW  int     `json:"iw"`
		IH  int     `json:"ih"`
		DPR float64 `json:"dpr"`
	}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return
	}
	needW := max(m.OW, m.IW)
	needH := max(m.OH, m.IH)
	if m.SW >= needW && m.SH >= needH {
		return
	}
	scrW := max(targetW, needW)
	scrH := max(targetH, needH)
	vpW := m.IW
	if vpW <= 0 {
		vpW = scrW
	}
	vpH := m.IH
	if vpH <= 0 {
		vpH = scrH
	}
	dpr := m.DPR
	if dpr <= 0 {
		dpr = 1
	}
	_ = proto.EmulationSetDeviceMetricsOverride{
		Width:             vpW,
		Height:            vpH,
		DeviceScaleFactor: dpr,
		Mobile:            false,
		ScreenWidth:       &scrW,
		ScreenHeight:      &scrH,
	}.Call(p)
}

const (
	defaultNavigateTimeout = 60 * time.Second
	settleIdleWindow       = 500 * time.Millisecond
	settleMaxDuration      = 2 * time.Second
	extractTimeout         = 5 * time.Second
	stopLoadingTimeout     = 2 * time.Second
)

type navOutcome struct {
	Status        int
	Partial       bool
	PartialReason string
}

func (s *Session) navigateTimeout() time.Duration {
	if s.Cfg != nil && s.Cfg.NavigateTimeoutSec > 0 {
		return time.Duration(s.Cfg.NavigateTimeoutSec) * time.Second
	}
	return defaultNavigateTimeout
}

// navigate drives Page.navigate with pre-registered CDP lifecycle and
// main-frame response listeners, bounded wait budgets, and graceful
// partial-result degradation if window.load does not fire before the
// configured timeout.
func (s *Session) navigate(url string) (*navOutcome, error) {
	timeout := s.navigateTimeout()
	deadline := time.Now().Add(timeout)
	navCtx, navCancel := context.WithDeadline(context.Background(), deadline)
	defer navCancel()

	// about:blank is already loaded on a freshly created page and may
	// not emit a fresh load event.
	if url == "" || url == "about:blank" {
		if err := s.Page.Context(navCtx).Navigate("about:blank"); err != nil {
			return nil, err
		}
		return &navOutcome{}, nil
	}

	var (
		mu         sync.Mutex
		mainStatus int
		domReady   = make(chan struct{})
		loadDone   = make(chan struct{})
		domOnce    sync.Once
		loadOnce   sync.Once
	)

	evPage, evCancel := s.Page.Context(navCtx).WithCancel()
	waitEvents := evPage.EachEvent(
		func(e *proto.NetworkResponseReceived) {
			if e.FrameID == s.Page.FrameID && e.Type == proto.NetworkResourceTypeDocument {
				mu.Lock()
				mainStatus = e.Response.Status
				mu.Unlock()
			}
		},
		func(_ *proto.PageDomContentEventFired) {
			domOnce.Do(func() { close(domReady) })
		},
		func(_ *proto.PageLoadEventFired) {
			loadOnce.Do(func() { close(loadDone) })
		},
	)
	evDone := make(chan struct{})
	go func() {
		defer close(evDone)
		waitEvents()
	}()
	stopEvents := func() {
		evCancel()
		<-evDone
	}

	navErr := s.Page.Context(navCtx).Navigate(url)
	if navErr != nil {
		stopEvents()
		if !errors.Is(navErr, context.DeadlineExceeded) {
			return nil, navErr
		}
		_ = s.Page.Timeout(stopLoadingTimeout).StopLoading()
		mu.Lock()
		st := mainStatus
		mu.Unlock()
		return &navOutcome{
			Status:        st,
			Partial:       true,
			PartialReason: "navigate timeout",
		}, nil
	}

	var partial bool
	var partialReason string
	select {
	case <-loadDone:
	case <-navCtx.Done():
		partial = true
		select {
		case <-domReady:
			partialReason = "load timeout (DOMContentLoaded reached)"
		default:
			partialReason = "load timeout (before DOMContentLoaded)"
		}
	}

	stopEvents()

	mu.Lock()
	st := mainStatus
	mu.Unlock()

	if partial {
		// Stop pending subresources so subsequent JS evaluation does
		// not contend with a hung main thread.
		_ = s.Page.Timeout(stopLoadingTimeout).StopLoading()
		return &navOutcome{
			Status:        st,
			Partial:       true,
			PartialReason: partialReason,
		}, nil
	}

	// Short, strictly bounded post-load settle for SPA hydration.
	// Unlike rod's WaitStable (which runs zero-diff DOM snapshots for
	// the entire remaining navigation timeout), this caps settle at
	// settleMaxDuration and excludes WebSocket/EventSource/media/image.
	if rem := time.Until(deadline); rem > 100*time.Millisecond {
		settleBudget := settleMaxDuration
		if rem < settleBudget {
			settleBudget = rem
		}
		settlePage := s.Page.Timeout(settleBudget)
		settlePage.WaitRequestIdle(settleIdleWindow, nil, nil, nil)()
	}

	return &navOutcome{Status: st}, nil
}

// Navigate loads url in the working page and waits for load + a short
// bounded settle so innerText reflects the rendered page.
func (s *Session) Navigate(url string) error {
	out, err := s.navigate(url)
	if err != nil {
		return err
	}
	if out.Partial {
		return fmt.Errorf("%s: %w", out.PartialReason, context.DeadlineExceeded)
	}
	return nil
}

// EvalStr evaluates a JS expression and returns its string value.
func (s *Session) EvalStr(js string) (string, error) {
	return evalStr(s.Page, js)
}

func evalStr(page *rod.Page, js string) (string, error) {
	res, err := page.Eval(js)
	if err != nil {
		return "", err
	}
	return res.Value.Str(), nil
}

// Status returns the main-frame navigation response status
// (PerformanceNavigationTiming.responseStatus), 0 when unavailable.
func (s *Session) Status() int {
	return statusFromPage(s.Page)
}

func statusFromPage(page *rod.Page) int {
	res, err := page.Eval(`() => {
		const e = performance.getEntriesByType('navigation')[0];
		return e ? (e.responseStatus || 0) : 0;
	}`)
	if err != nil {
		return 0
	}
	return res.Value.Int()
}

// FetchResult mirrors cfetch.py's printed output fields, plus Partial /
// PartialReason when navigation hit its timeout before full load.
type FetchResult struct {
	Status        int
	Title         string
	Webdriver     bool
	UA            string
	Text          string
	HTML          string
	Partial       bool
	PartialReason string
}

// Fetch navigates and reads back the page the way cfetch.py does.
// When full load does not finish within NavigateTimeoutSec, it stops
// loading and extracts whatever status/title/DOM content is already
// available, marking Partial=true instead of failing with zero output.
func (s *Session) Fetch(url string, wantHTML bool) (*FetchResult, error) {
	if _, err := s.NewPage(); err != nil {
		return nil, err
	}
	out, err := s.navigate(url)
	if err != nil {
		return nil, err
	}
	readPage := s.Page.Timeout(extractTimeout)
	status := out.Status
	if status == 0 {
		status = statusFromPage(readPage)
	}
	r := &FetchResult{
		Status:        status,
		Partial:       out.Partial,
		PartialReason: out.PartialReason,
	}
	r.Title, _ = evalStr(readPage, `() => document.title`)
	if v, err := readPage.Eval(`() => navigator.webdriver === true`); err == nil {
		r.Webdriver = v.Value.Bool()
	}
	r.UA, _ = evalStr(readPage, `() => navigator.userAgent`)
	text, _ := evalStr(readPage, `() => document.body ? document.body.innerText : ''`)
	r.Text = strings.Join(strings.Fields(text), " ")
	if wantHTML {
		r.HTML, _ = evalStr(readPage, `() => document.documentElement ? document.documentElement.outerHTML : ''`)
	}
	return r, nil
}

// --- human engine sinks (CDP Input.dispatch* via rod proto) ---

// Mouse adapts a rod page to human.MouseSink. It tracks the current
// cursor position because rod's proto marshals X/Y unconditionally —
// a press sent without coordinates would land on (0, 0).
type Mouse struct {
	Page *rod.Page
	X, Y float64
}

// Move dispatches a mouseMoved event.
func (m *Mouse) Move(x, y float64) error {
	m.X, m.Y = x, y
	return proto.InputDispatchMouseEvent{
		Type: proto.InputDispatchMouseEventTypeMouseMoved, X: x, Y: y,
	}.Call(m.Page)
}

// Down dispatches a left-button mousePressed event at the current spot.
func (m *Mouse) Down() error {
	return proto.InputDispatchMouseEvent{
		Type: proto.InputDispatchMouseEventTypeMousePressed, X: m.X, Y: m.Y,
		Button: proto.InputMouseButtonLeft, ClickCount: 1,
	}.Call(m.Page)
}

// Up dispatches a left-button mouseReleased event.
func (m *Mouse) Up() error {
	return proto.InputDispatchMouseEvent{
		Type: proto.InputDispatchMouseEventTypeMouseReleased, X: m.X, Y: m.Y,
		Button: proto.InputMouseButtonLeft, ClickCount: 1,
	}.Call(m.Page)
}

// Wheel dispatches a mouseWheel event (phase 2 physics; the raw event
// exists so the interface is complete).
func (m *Mouse) Wheel(deltaX, deltaY float64) error {
	return proto.InputDispatchMouseEvent{
		Type: proto.InputDispatchMouseEventTypeMouseWheel, X: m.X, Y: m.Y,
		DeltaX: deltaX, DeltaY: deltaY,
	}.Call(m.Page)
}

// Keyboard adapts a rod page to human.KeySink.
type Keyboard struct{ Page *rod.Page }

// DispatchKey sends one Input.dispatchKeyEvent. text is attached on
// keyDown only, mirroring the Python engine's CDP path.
func (k Keyboard) DispatchKey(down bool, key, code string, vk int, text string, modifiers int) error {
	t := proto.InputDispatchKeyEventTypeKeyUp
	e := &proto.InputDispatchKeyEvent{
		Key: key, Code: code,
		WindowsVirtualKeyCode: vk, NativeVirtualKeyCode: vk,
		Modifiers: modifiers,
	}
	if down {
		e.Type = proto.InputDispatchKeyEventTypeKeyDown
		e.Text = text
		e.UnmodifiedText = text
	} else {
		e.Type = t
	}
	return e.Call(k.Page)
}

// InsertText sends Input.insertText (non-ASCII path).
func (k Keyboard) InsertText(text string) error {
	return proto.InputInsertText{Text: text}.Call(k.Page)
}
