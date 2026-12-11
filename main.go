// cloakgo — the intelligence layer's Go fetch controller (phase 1).
//
// Subcommands:
//
//	cloakgo fetch <url> [--html]   fetch a page, cfetch.py-style output
//	cloakgo probe [url]            print the fingerprint self-check JSON
//	cloakgo humantest              exercise the human engine on a local
//	                               instrumented page and report stats
//
// Red line (same as Scrapling/CloakBrowser): public pages only, never
// import account cookies or credentials.
package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"

	"cloakgo/internal/browser"
	"cloakgo/internal/config"
	"cloakgo/internal/human"
	"cloakgo/internal/relay"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "fetch":
		err = cmdFetch(os.Args[2:])
	case "probe":
		err = cmdProbe(os.Args[2:])
	case "humantest":
		err = cmdHumanTest(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cloakgo:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: cloakgo <fetch|probe|humantest> [flags] [url]")
	fmt.Fprintln(os.Stderr, "  fetch <url> [--html]   fetch a page (status/title/webdriver/ua/text)")
	fmt.Fprintln(os.Stderr, "  probe [url]            fingerprint self-check JSON (default: about:blank)")
	fmt.Fprintln(os.Stderr, "  humantest              human-engine self test on an instrumented page")
	fmt.Fprintln(os.Stderr, "common flags: -config <path> -bin <path> -seed <n> -preset <default|careful>")
}

type commonFlags struct {
	configPath string
	bin        string
	seed       int
	preset     string
	fs         *flag.FlagSet
}

func parseCommon(name string, args []string) (*commonFlags, []string, error) {
	cf := &commonFlags{fs: flag.NewFlagSet(name, flag.ContinueOnError)}
	cf.fs.StringVar(&cf.configPath, "config", "", "JSON config file")
	cf.fs.StringVar(&cf.bin, "bin", "", "browser binary path override")
	cf.fs.IntVar(&cf.seed, "seed", -1, "fingerprint seed override (-1 = profile file)")
	cf.fs.StringVar(&cf.preset, "preset", "", "humanize preset override")
	if err := cf.fs.Parse(args); err != nil {
		return nil, nil, err
	}
	return cf, cf.fs.Args(), nil
}

func (cf *commonFlags) load() (*config.Config, error) {
	cfg, err := config.Load(cf.configPath)
	if err != nil {
		return nil, err
	}
	cfg.Expand()
	if cf.bin != "" {
		cfg.BrowserBin = cf.bin
	}
	if cf.seed >= 0 {
		cfg.Seed = cf.seed
	}
	if cf.preset != "" {
		cfg.HumanPreset = cf.preset
	}
	return cfg, nil
}

func openSession(cfg *config.Config) (*browser.Session, error) {
	if err := relay.Ensure(cfg.Proxy, cfg.RelayScript); err != nil {
		return nil, err
	}
	return browser.Launch(cfg)
}

func cmdFetch(args []string) error {
	cf, rest, err := parseCommon("fetch", args)
	if err != nil {
		return err
	}
	wantHTML := false
	var url string
	for _, a := range rest {
		if a == "--html" {
			wantHTML = true
		} else if url == "" {
			url = a
		}
	}
	if url == "" {
		return fmt.Errorf("fetch: missing url")
	}
	cfg, err := cf.load()
	if err != nil {
		return err
	}
	sess, err := openSession(cfg)
	if err != nil {
		return err
	}
	defer sess.Close()
	r, err := sess.Fetch(url, wantHTML)
	if err != nil {
		return err
	}
	fmt.Println("status:", r.Status)
	fmt.Println("title:", r.Title)
	fmt.Println("partial:", r.Partial)
	if r.Partial && r.PartialReason != "" {
		fmt.Println("partial_reason:", r.PartialReason)
	}
	fmt.Println("webdriver:", r.Webdriver)
	fmt.Println("ua:", r.UA)
	fmt.Println("seed:", sess.Seed)
	if wantHTML {
		fmt.Println(r.HTML)
	} else {
		text := r.Text
		if len(text) > 1500 {
			text = text[:1500]
		}
		fmt.Println(text)
	}
	return nil
}

const probeJS = `() => {
	const gl = (() => {
		try {
			const c = document.createElement('canvas');
			const g = c.getContext('webgl');
			if (!g) return null;
			const ext = g.getExtension('WEBGL_debug_renderer_info');
			return {
				vendor: ext ? g.getParameter(ext.UNMASKED_VENDOR_WEBGL) : g.getParameter(g.VENDOR),
				renderer: ext ? g.getParameter(ext.UNMASKED_RENDERER_WEBGL) : g.getParameter(g.RENDERER)
			};
		} catch (e) { return { error: String(e) }; }
	})();
	return JSON.stringify({
		webdriver: navigator.webdriver === true,
		userAgent: navigator.userAgent,
		platform: navigator.platform,
		language: navigator.language,
		languages: navigator.languages,
		hardwareConcurrency: navigator.hardwareConcurrency,
		deviceMemory: ('deviceMemory' in navigator) ? navigator.deviceMemory : null,
		maxTouchPoints: navigator.maxTouchPoints,
		screen: { width: screen.width, height: screen.height,
			availWidth: screen.availWidth, availHeight: screen.availHeight,
			colorDepth: screen.colorDepth },
		window: { innerWidth: window.innerWidth, innerHeight: window.innerHeight,
			outerWidth: window.outerWidth, outerHeight: window.outerHeight,
			devicePixelRatio: window.devicePixelRatio },
		timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
		webgl: gl
	});
}`

func cmdProbe(args []string) error {
	cf, rest, err := parseCommon("probe", args)
	if err != nil {
		return err
	}
	url := "about:blank"
	if len(rest) > 0 {
		url = rest[0]
	}
	cfg, err := cf.load()
	if err != nil {
		return err
	}
	sess, err := openSession(cfg)
	if err != nil {
		return err
	}
	defer sess.Close()
	if _, err := sess.NewPage(); err != nil {
		return err
	}
	if err := sess.Navigate(url); err != nil {
		return err
	}
	out, err := sess.EvalStr(probeJS)
	if err != nil {
		return err
	}
	var pretty map[string]any
	if err := json.Unmarshal([]byte(out), &pretty); err == nil {
		pretty["seed"] = sess.Seed
		buf, _ := json.MarshalIndent(pretty, "", "  ")
		fmt.Println(string(buf))
	} else {
		fmt.Println(out)
	}
	return nil
}

// --- humantest ---

const humanTestHTML = `<!doctype html><html><head><title>humantest</title></head>
<body style="margin:0">
<button id="btn" style="position:absolute;left:600px;top:300px;width:120px;height:40px">Click me</button>
<textarea id="ta" style="position:absolute;left:100px;top:400px;width:500px;height:80px"></textarea>
<textarea id="ta2" style="position:absolute;left:100px;top:520px;width:500px;height:80px"></textarea>
<script>
window.__moves = []; window.__keys = []; window.__clicks = 0;
document.addEventListener('mousemove', e => { __moves.push([e.clientX, e.clientY, performance.now()]); });
document.addEventListener('keydown', e => { __keys.push(['down', e.key, performance.now()]); });
document.addEventListener('keyup', e => { __keys.push(['up', e.key, performance.now()]); });
document.getElementById('btn').addEventListener('click', () => { __clicks++; });
</script>
</body></html>`

type box struct {
	X, Y, W, H float64
}

func getBox(sess *browser.Session, id string) (box, error) {
	out, err := sess.EvalStr(fmt.Sprintf(`() => {
		const r = document.getElementById(%q).getBoundingClientRect();
		return JSON.stringify({x: r.x, y: r.y, w: r.width, h: r.height});
	}`, id))
	if err != nil {
		return box{}, err
	}
	var m map[string]float64
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		return box{}, err
	}
	return box{m["x"], m["y"], m["w"], m["h"]}, nil
}

func cmdHumanTest(args []string) error {
	cf, _, err := parseCommon("humantest", args)
	if err != nil {
		return err
	}
	cfg, err := cf.load()
	if err != nil {
		return err
	}
	sess, err := openSession(cfg)
	if err != nil {
		return err
	}
	defer sess.Close()
	page, err := sess.NewPage()
	if err != nil {
		return err
	}
	dataURL := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte(humanTestHTML))
	if err := sess.Navigate(dataURL); err != nil {
		return err
	}
	mouse := &browser.Mouse{Page: page}
	keys := browser.Keyboard{Page: page}

	hcfg, ok := human.Preset(cfg.HumanPreset)
	if !ok {
		return fmt.Errorf("unknown human preset %q", cfg.HumanPreset)
	}
	sampler := human.NewSampler(hcfg, 20261209)

	// 1) Mouse: initial cursor -> button target -> click.
	start := sampler.InitialCursor()
	btnBox, err := getBox(sess, "btn")
	if err != nil {
		return err
	}
	target := sampler.ClickTarget(human.Point{X: btnBox.X, Y: btnBox.Y}, btnBox.W, btnBox.H, false)
	if err := sampler.MoveTo(mouse, start.X, start.Y, target.X, target.Y); err != nil {
		return err
	}
	if err := sampler.Click(mouse, false); err != nil {
		return err
	}
	movesJSON, _ := sess.EvalStr(`() => JSON.stringify(__moves)`)
	var moves [][3]float64
	_ = json.Unmarshal([]byte(movesJSON), &moves)
	clicksStr, _ := sess.EvalStr(`() => String(__clicks)`)
	fmt.Printf("mouse: start=(%.0f,%.0f) target=(%.0f,%.0f) events=%d clicks=%s",
		start.X, start.Y, target.X, target.Y, len(moves), clicksStr)
	if len(moves) > 0 {
		last := moves[len(moves)-1]
		fmt.Printf(" last=(%.0f,%.0f) span=%.0fms", last[0], last[1], last[2]-moves[0][2])
	}
	fmt.Println()

	// 2) Typing with mistypes off: the value must match exactly.
	taBox, err := getBox(sess, "ta")
	if err != nil {
		return err
	}
	taTarget := sampler.ClickTarget(human.Point{X: taBox.X, Y: taBox.Y}, taBox.W, taBox.H, true)
	if err := sampler.MoveTo(mouse, target.X, target.Y, taTarget.X, taTarget.Y); err != nil {
		return err
	}
	if err := sampler.Click(mouse, true); err != nil {
		return err
	}
	active, _ := sess.EvalStr(`() => document.activeElement ? document.activeElement.id : ''`)
	const testText = "Hello, World! 123"
	noMistype := hcfg
	noMistype.MistypeChance = 0
	typer := human.NewSampler(noMistype, 7)
	stats, err := typer.Type(keys, testText)
	if err != nil {
		return err
	}
	value, _ := sess.EvalStr(`() => document.getElementById('ta').value`)
	fmt.Printf("type(exact): active=%s events=%d duration=%.0fms value=%q match=%v\n",
		active, stats.Events, stats.Duration, value, value == testText)

	// 3) Typing with the default model: report timing statistics.
	if _, err := sess.EvalStr(`() => { __keys.length = 0; return 'ok'; }`); err != nil {
		return err
	}
	ta2Box, err := getBox(sess, "ta2")
	if err != nil {
		return err
	}
	ta2Target := sampler.ClickTarget(human.Point{X: ta2Box.X, Y: ta2Box.Y}, ta2Box.W, ta2Box.H, true)
	if err := sampler.MoveTo(mouse, taTarget.X, taTarget.Y, ta2Target.X, ta2Target.Y); err != nil {
		return err
	}
	if err := sampler.Click(mouse, true); err != nil {
		return err
	}
	stats2, err := sampler.Type(keys, testText)
	if err != nil {
		return err
	}
	value2, _ := sess.EvalStr(`() => document.getElementById('ta2').value`)
	keysJSON, _ := sess.EvalStr(`() => JSON.stringify(__keys)`)
	var keyEvents [][3]any
	_ = json.Unmarshal([]byte(keysJSON), &keyEvents)
	gaps, rollovers := keyStats(keyEvents)
	fmt.Printf("type(model): events=%d duration=%.0fms value=%q\n", stats2.Events, stats2.Duration, value2)
	if len(gaps) > 0 {
		fmt.Printf("key gaps(ms): n=%d min=%.0f median=%.0f max=%.0f rollovers=%d\n",
			len(gaps), gaps[0], median(gaps), gaps[len(gaps)-1], rollovers)
	}
	return nil
}

// keyStats derives press-to-press gaps and rollover count (a key going
// down while a different key is still held) from a recorded stream of
// [kind, key, timestamp] triples.
func keyStats(events [][3]any) (sortedGaps []float64, rollovers int) {
	held := map[string]bool{}
	var lastDown float64
	haveDown := false
	for _, ev := range events {
		if len(ev) < 3 {
			continue
		}
		kind, _ := ev[0].(string)
		key, _ := ev[1].(string)
		ts, _ := ev[2].(float64)
		switch kind {
		case "down":
			if haveDown {
				sortedGaps = append(sortedGaps, ts-lastDown)
			}
			for k := range held {
				if k != key {
					rollovers++
					break
				}
			}
			held[key] = true
			lastDown = ts
			haveDown = true
		case "up":
			delete(held, key)
		}
	}
	sort.Float64s(sortedGaps)
	return sortedGaps, rollovers
}

func median(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return math.NaN()
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}
