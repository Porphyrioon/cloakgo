package human

import (
	"math"
	"sort"
	"strings"
)

// KeySink is the raw keyboard event outlet (keyboard.py: RawKeyboard).
// The Go implementation dispatches CDP Input.dispatchKeyEvent, which
// produces isTrusted=true events — the same stealth path the Python
// engine takes for shift symbols, used here for every character.
type KeySink interface {
	// DispatchKey sends one keyDown/keyUp. text is set on keyDown for
	// printable characters so the character actually lands in inputs.
	DispatchKey(down bool, key, code string, vk int, text string, modifiers int) error
	InsertText(text string) error
}

// ModifierShift is the CDP modifiers bit for Shift.
const ModifierShift = 8

// keyInfo describes one character's physical key.
type keyInfo struct {
	key        string // DOM key value (the character as typed)
	code       string // DOM physical code, e.g. "KeyA", "Digit1"
	vk         int    // Windows virtual key code
	needsShift bool
	physical   string // physical-key identity (same-key clamp)
}

var shiftSymbolCodes = map[rune]keyInfo{
	'!': {"!", "Digit1", 49, true, "Digit1"},
	'@': {"@", "Digit2", 50, true, "Digit2"},
	'#': {"#", "Digit3", 51, true, "Digit3"},
	'$': {"$", "Digit4", 52, true, "Digit4"},
	'%': {"%", "Digit5", 53, true, "Digit5"},
	'^': {"^", "Digit6", 54, true, "Digit6"},
	'&': {"&", "Digit7", 55, true, "Digit7"},
	'*': {"*", "Digit8", 56, true, "Digit8"},
	'(': {"(", "Digit9", 57, true, "Digit9"},
	')': {")", "Digit0", 48, true, "Digit0"},
	'_': {"_", "Minus", 189, true, "Minus"},
	'+': {"+", "Equal", 187, true, "Equal"},
	'{': {"{", "BracketLeft", 219, true, "BracketLeft"},
	'}': {"}", "BracketRight", 221, true, "BracketRight"},
	'|': {"|", "Backslash", 220, true, "Backslash"},
	':': {":", "Semicolon", 186, true, "Semicolon"},
	'"': {`"`, "Quote", 222, true, "Quote"},
	'<': {"<", "Comma", 188, true, "Comma"},
	'>': {">", "Period", 190, true, "Period"},
	'?': {"?", "Slash", 191, true, "Slash"},
	'~': {"~", "Backquote", 192, true, "Backquote"},
}

var baseKeyCodes = map[rune]keyInfo{
	'-':  {"-", "Minus", 189, false, "Minus"},
	'=':  {"=", "Equal", 187, false, "Equal"},
	'[':  {"[", "BracketLeft", 219, false, "BracketLeft"},
	']':  {"]", "BracketRight", 221, false, "BracketRight"},
	'\\': {`\`, "Backslash", 220, false, "Backslash"},
	';':  {";", "Semicolon", 186, false, "Semicolon"},
	'\'': {"'", "Quote", 222, false, "Quote"},
	',':  {",", "Comma", 188, false, "Comma"},
	'.':  {".", "Period", 190, false, "Period"},
	'/':  {"/", "Slash", 191, false, "Slash"},
	'`':  {"`", "Backquote", 192, false, "Backquote"},
}

// KeyInfoFor returns the physical key description for a character
// (keyboard.py: physical_key + the code/keycode tables).
func KeyInfoFor(ch rune) (keyInfo, bool) {
	if info, ok := shiftSymbolCodes[ch]; ok {
		return info, true
	}
	if info, ok := baseKeyCodes[ch]; ok {
		return info, true
	}
	switch {
	case ch >= 'a' && ch <= 'z':
		code := "Key" + strings.ToUpper(string(ch))
		return keyInfo{string(ch), code, int(ch - 'a' + 65), false, code}, true
	case ch >= 'A' && ch <= 'Z':
		code := "Key" + string(ch)
		return keyInfo{string(ch), code, int(ch - 'A' + 65), true, code}, true
	case ch >= '0' && ch <= '9':
		code := "Digit" + string(ch)
		return keyInfo{string(ch), code, int(ch - '0' + 48), false, code}, true
	case ch == ' ':
		return keyInfo{" ", "Space", 32, false, "Space"}, true
	}
	return keyInfo{}, false
}

// nearbyKeys maps a character to its QWERTY neighbours for mistype
// simulation (keyboard.py: NEARBY_KEYS, transcribed in full).
var nearbyKeys = map[rune]string{
	'a': "sqwz", 'b': "vghn", 'c': "xdfv", 'd': "sfecx", 'e': "wrsdf",
	'f': "dgrtcv", 'g': "fhtyb", 'h': "gjybn", 'i': "ujko", 'j': "hkunm",
	'k': "jloi", 'l': "kop", 'm': "njk", 'n': "bhjm", 'o': "iklp",
	'p': "ol", 'q': "wa", 'r': "edft", 's': "awedxz", 't': "rfgy",
	'u': "yhji", 'v': "cfgb", 'w': "qase", 'x': "zsdc", 'y': "tghu",
	'z': "asx",
	'1': "2", '2': "13", '3': "24", '4': "35", '5': "46",
	'6': "57", '7': "68", '8': "79", '9': "80", '0': "9",
}

var leftHand = map[rune]bool{}

func init() {
	for _, ch := range "qwertasdfgzxcvb`12345~!@#$%" {
		leftHand[ch] = true
	}
}

func handOf(ch rune) (byte, bool) {
	if ch > 127 || ch == ' ' {
		return 0, false
	}
	lower := ch
	if lower >= 'A' && lower <= 'Z' {
		lower += 'a' - 'A'
	}
	if leftHand[lower] {
		return 'L', true
	}
	return 'R', true
}

// GapFactor is how much slower/faster the press of ch follows prev
// (keyboard.py: gap_factor). Word starts are slowest, hand alternation
// is fastest, a repeated letter (same finger) is slower.
func GapFactor(prev, ch rune) float64 {
	if prev == 0 {
		return 1.0
	}
	if prev == ' ' {
		return 1.3
	}
	if ch == ' ' {
		return 0.9
	}
	if lowerRune(prev) == lowerRune(ch) {
		return 1.05
	}
	hp, okp := handOf(prev)
	hc, okc := handOf(ch)
	if okp && okc {
		if hp != hc {
			return 0.85
		}
		return 1.1
	}
	return 1.0
}

func lowerRune(ch rune) rune {
	if ch >= 'A' && ch <= 'Z' {
		return ch + 'a' - 'A'
	}
	return ch
}

func isAlnum(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
}

// KeyGap is the press-to-press interval (ms) from prev to ch:
// log-normal around typing_delay*gap_factor, with occasional thinking
// pauses before words (keyboard.py: key_gap).
func (s *Sampler) KeyGap(prev, ch rune) float64 {
	cfg := s.Cfg
	median := cfg.TypingDelay * GapFactor(prev, ch)
	if median < 1 {
		median = 1
	}
	sigma := 0.0
	if cfg.TypingDelay > 0 {
		sigma = math.Log1p(cfg.TypingDelaySpread / cfg.TypingDelay)
	}
	gap := s.RandLognormal(median, sigma)
	wordStart := prev == ' ' || prev == 0
	chance := cfg.TypingPauseChance
	if !wordStart {
		chance *= 0.1
	}
	if chance > 0 && s.Rng.Float64() < chance {
		gap += s.RandRange(cfg.TypingPauseRange)
	}
	if gap < 15 {
		gap = 15
	}
	return gap
}

// KeyHold is how long one key stays down (ms) (keyboard.py: key_hold).
func (s *Sampler) KeyHold() float64 {
	h := s.RandLog(s.Cfg.KeyHold)
	if h < 1 {
		h = 1
	}
	return h
}

// keyEvent is one scheduled item on the typing timeline.
type keyEvent struct {
	atMs   float64
	down   bool
	info   keyInfo
	text   string // character text on keyDown ("" for pure keys)
	mods   int
	insert string // non-empty: an insertText event instead of a key event
}

// TypeTimeline is the full scheduled event list for typing text,
// including mistypes, Shift handling and rollover (a key may go down
// before the previous one comes up — releases are just events on the
// same timeline, clamped so a physical key is never pressed twice).
func (s *Sampler) TypeTimeline(text string) []keyEvent {
	var events []keyEvent
	// Latest scheduled keyUp per physical key, for the same-key clamp.
	lastUp := map[string]*keyEvent{}
	addUp := func(at float64, info keyInfo, mods int) {
		events = append(events, keyEvent{atMs: at, down: false, info: info, mods: mods})
		lastUp[info.physical] = &events[len(events)-1]
	}
	clampKey := func(physical string, downAt float64) {
		if up, ok := lastUp[physical]; ok && up.atMs > downAt {
			up.atMs = downAt - 0.5
		}
	}

	shiftInfo := keyInfo{key: "Shift", code: "ShiftLeft", vk: 16, physical: "ShiftLeft"}
	var prev rune
	prevPress := 0.0
	t := 0.0
	for i, ch := range []rune(text) {
		if i > 0 {
			t = prevPress + s.KeyGap(prev, ch)
		}
		if ch > 127 {
			// Non-ASCII (CJK, emoji): insertText, like the Python path.
			events = append(events, keyEvent{atMs: t, insert: string(ch)})
			prevPress, prev = t, ch
			continue
		}
		info, ok := KeyInfoFor(ch)
		if !ok {
			events = append(events, keyEvent{atMs: t, insert: string(ch)})
			prevPress, prev = t, ch
			continue
		}
		pressAt := t
		// Mistype: hit a neighbour, notice, backspace, then the real key.
		if s.Rng.Float64() < s.Cfg.MistypeChance && isAlnum(ch) {
			if wrong := s.nearbyKey(ch); wrong != ch {
				if wi, wok := KeyInfoFor(wrong); wok && !wi.needsShift {
					clampKey(wi.physical, pressAt)
					events = append(events, keyEvent{atMs: pressAt, down: true, info: wi, text: string(wrong)})
					wUp := pressAt + s.KeyHold()
					addUp(wUp, wi, 0)
					bs := keyInfo{key: "Backspace", code: "Backspace", vk: 8, physical: "Backspace"}
					bsDown := wUp + s.RandRange(s.Cfg.MistypeDelayNotice)
					clampKey(bs.physical, bsDown)
					events = append(events, keyEvent{atMs: bsDown, down: true, info: bs})
					bsUp := bsDown + s.KeyHold()
					addUp(bsUp, bs, 0)
					pressAt = bsUp + s.RandRange(s.Cfg.MistypeDelayCorrect)
				}
			}
		}
		if info.needsShift {
			clampKey(shiftInfo.physical, pressAt)
			events = append(events, keyEvent{atMs: pressAt, down: true, info: shiftInfo, mods: ModifierShift})
			downAt := pressAt + s.RandLog(s.Cfg.ShiftDownDelay)
			clampKey(info.physical, downAt)
			events = append(events, keyEvent{atMs: downAt, down: true, info: info, text: string(ch), mods: ModifierShift})
			upAt := downAt + s.KeyHold()
			addUp(upAt, info, ModifierShift)
			shiftUpAt := upAt + s.RandRange(s.Cfg.ShiftUpDelay)
			if shiftUpAt < downAt {
				shiftUpAt = downAt + 1
			}
			addUp(shiftUpAt, shiftInfo, 0)
			prevPress = downAt
		} else {
			clampKey(info.physical, pressAt)
			events = append(events, keyEvent{atMs: pressAt, down: true, info: info, text: string(ch)})
			addUp(pressAt+s.KeyHold(), info, 0)
			prevPress = pressAt
		}
		prev = ch
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].atMs < events[j].atMs })
	return events
}

func (s *Sampler) nearbyKey(ch rune) rune {
	neighbors, ok := nearbyKeys[lowerRune(ch)]
	if !ok || neighbors == "" {
		return ch
	}
	wrong := rune(neighbors[s.Rng.Intn(len(neighbors))])
	if ch >= 'A' && ch <= 'Z' {
		wrong += 'A' - 'a'
	}
	return wrong
}

// TypeStats summarises one executed Type call.
type TypeStats struct {
	Events   int
	Duration float64 // ms, first to last event
}

// Type types text into the currently focused element by executing the
// planned timeline against the sink (sleeps included).
func (s *Sampler) Type(k KeySink, text string) (TypeStats, error) {
	events := s.TypeTimeline(text)
	if len(events) == 0 {
		return TypeStats{}, nil
	}
	start := events[0].atMs
	last := start
	for _, ev := range events {
		SleepMs(ev.atMs - last)
		last = ev.atMs
		var err error
		if ev.insert != "" {
			err = k.InsertText(ev.insert)
		} else {
			text := ""
			if ev.down {
				text = ev.text
			}
			err = k.DispatchKey(ev.down, ev.info.key, ev.info.code, ev.info.vk, text, ev.mods)
		}
		if err != nil {
			return TypeStats{}, err
		}
	}
	return TypeStats{Events: len(events), Duration: last - start}, nil
}
