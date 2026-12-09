// Package human is the minimal Go port of CloakBrowser's humanize engine
// (cloakbrowser/human, MIT). Phase 1 ports the algorithm core only:
// mouse Bezier strokes with Fitts-law timing and overshoot correction,
// and the per-character typing delay model with rollover. Wheel physics
// is interface-only here; it lands in phase 2.
//
// All human timings are log-normal, never uniform — that is the first
// principle of the parameter set (config.py, Dhakal et al. CHI 2018,
// 136M Keystrokes dataset).
package human

import (
	"math"
	"math/rand"
	"time"
)

// Range is an inclusive [lo, hi] interval, mirroring the Python Range.
type Range struct{ Lo, Hi float64 }

// Config mirrors human/config.py's HumanConfig (mouse/keyboard/click
// subset plus scroll parameters, which are carried for table fidelity
// even though wheel emission is phase 2).
type Config struct {
	TypingDelay         float64
	TypingDelaySpread   float64
	TypingPauseChance   float64
	TypingPauseRange    Range
	ShiftDownDelay      Range
	ShiftUpDelay        Range
	KeyHold             Range
	MistypeChance       float64
	MistypeDelayNotice  Range
	MistypeDelayCorrect Range
	FieldSwitchDelay    Range

	MouseTimeBase        float64
	MouseTimePerBit      float64
	MouseTimeSpread      float64
	MouseMinSteps        int
	MouseMaxSteps        int
	MouseWobbleMax       float64
	MouseOvershootChance float64
	MouseOvershootPx     Range

	ClickAimDelayInput  Range
	ClickAimDelayButton Range
	ClickHoldInput      Range
	ClickHoldButton     Range
	ClickInputXRange    Range

	IdleDriftPx    float64
	IdlePauseRange Range

	ScrollNotchPx         float64
	ScrollPauseFast       Range
	ScrollPauseSlow       Range
	ScrollAccelSteps      Range
	ScrollDecelSteps      Range
	ScrollOvershootChance float64
	ScrollOvershootPx     Range
	ScrollSettleDelay     Range
	ScrollTargetZone      Range
	ScrollPreMoveDelay    Range

	InitialCursorX Range
	InitialCursorY Range

	IdleBetweenActions  bool
	IdleBetweenDuration Range
}

// Default is the "default" preset from config.py, value for value.
func Default() Config {
	return Config{
		TypingDelay:         150,
		TypingDelaySpread:   70,
		TypingPauseChance:   0.15,
		TypingPauseRange:    Range{300, 1000},
		ShiftDownDelay:      Range{60, 220},
		ShiftUpDelay:        Range{-60, 30},
		KeyHold:             Range{60, 175},
		MistypeChance:       0.04,
		MistypeDelayNotice:  Range{100, 300},
		MistypeDelayCorrect: Range{50, 150},
		FieldSwitchDelay:    Range{800, 1500},

		MouseTimeBase:        160,
		MouseTimePerBit:      75,
		MouseTimeSpread:      0.3,
		MouseMinSteps:        2,
		MouseMaxSteps:        200,
		MouseWobbleMax:       1.5,
		MouseOvershootChance: 0.35,
		MouseOvershootPx:     Range{2, 6},

		ClickAimDelayInput:  Range{60, 140},
		ClickAimDelayButton: Range{80, 200},
		ClickHoldInput:      Range{40, 100},
		ClickHoldButton:     Range{60, 150},
		ClickInputXRange:    Range{0.05, 0.30},

		IdleDriftPx:    3,
		IdlePauseRange: Range{300, 1000},

		ScrollNotchPx:         0,
		ScrollPauseFast:       Range{30, 80},
		ScrollPauseSlow:       Range{80, 200},
		ScrollAccelSteps:      Range{2, 3},
		ScrollDecelSteps:      Range{2, 3},
		ScrollOvershootChance: 0.1,
		ScrollOvershootPx:     Range{50, 150},
		ScrollSettleDelay:     Range{300, 600},
		ScrollTargetZone:      Range{0.20, 0.80},
		ScrollPreMoveDelay:    Range{100, 300},

		InitialCursorX: Range{400, 700},
		InitialCursorY: Range{45, 60},

		IdleBetweenActions:  false,
		IdleBetweenDuration: Range{0.3, 0.8},
	}
}

// Careful is the "careful" preset from config.py, value for value.
func Careful() Config {
	c := Default()
	c.TypingDelay = 210
	c.TypingDelaySpread = 100
	c.TypingPauseChance = 0.25
	c.TypingPauseRange = Range{500, 1200}
	c.ShiftDownDelay = Range{80, 260}
	c.ShiftUpDelay = Range{-50, 40}
	c.KeyHold = Range{70, 190}
	c.FieldSwitchDelay = Range{1000, 2000}
	c.MistypeChance = 0.05
	c.MouseTimeBase = 220
	c.MouseTimePerBit = 95
	c.MouseOvershootChance = 0.45
	c.MouseOvershootPx = Range{2, 5}
	c.ClickAimDelayInput = Range{80, 180}
	c.ClickAimDelayButton = Range{120, 280}
	c.ClickHoldInput = Range{60, 140}
	c.ClickHoldButton = Range{80, 200}
	c.ScrollPauseFast = Range{100, 200}
	c.ScrollPauseSlow = Range{250, 600}
	c.ScrollSettleDelay = Range{400, 800}
	c.ScrollPreMoveDelay = Range{150, 400}
	c.IdleBetweenActions = true
	c.IdleBetweenDuration = Range{0.4, 1.0}
	return c
}

// Preset resolves a preset name ("default"/"careful").
func Preset(name string) (Config, bool) {
	switch name {
	case "", "default":
		return Default(), true
	case "careful":
		return Careful(), true
	}
	return Config{}, false
}

// Sampler bundles the config.py sampling helpers around one RNG, so a
// session's behaviour is reproducible from its seed and two sessions
// never share a stream.
type Sampler struct {
	Cfg Config
	Rng *rand.Rand
}

// NewSampler builds a Sampler; seed 0 seeds from the clock.
func NewSampler(cfg Config, seed int64) *Sampler {
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	return &Sampler{Cfg: cfg, Rng: rand.New(rand.NewSource(seed))}
}

// Rand is a uniform float in [lo, hi] (config.py: rand).
func (s *Sampler) Rand(lo, hi float64) float64 {
	return lo + s.Rng.Float64()*(hi-lo)
}

// RandRange is a uniform float from a Range (config.py: rand_range).
func (s *Sampler) RandRange(r Range) float64 { return s.Rand(r.Lo, r.Hi) }

const z95 = 1.6449 // standard normal 95th percentile

// RandLog is a log-normal sample with r as its ~5th/95th percentiles,
// clipped to [lo/2, hi*2] (config.py: rand_log). Falls back to uniform
// when a bound is not positive.
func (s *Sampler) RandLog(r Range) float64 {
	lo, hi := r.Lo, r.Hi
	if hi < lo {
		lo, hi = hi, lo
	}
	if lo <= 0 {
		return s.Rand(lo, hi)
	}
	if hi == lo {
		return lo
	}
	mu := (math.Log(lo) + math.Log(hi)) / 2
	sigma := (math.Log(hi) - math.Log(lo)) / (2 * z95)
	v := math.Exp(s.Rng.NormFloat64()*sigma + mu)
	if v < lo/2 {
		v = lo / 2
	}
	if v > hi*2 {
		v = hi * 2
	}
	return v
}

// RandLognormal is a log-normal sample with the given median and
// log-space sigma (config.py: rand_lognormal).
func (s *Sampler) RandLognormal(median, sigma float64) float64 {
	if median <= 0 {
		return 0
	}
	if sigma <= 0 {
		return median
	}
	return median * math.Exp(s.Rng.NormFloat64()*sigma)
}

// SleepMs sleeps for ms milliseconds (config.py: sleep_ms).
func SleepMs(ms float64) {
	if ms > 0 {
		time.Sleep(time.Duration(ms * float64(time.Millisecond)))
	}
}
