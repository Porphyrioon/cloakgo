package human

import (
	"math"
)

// MouseSink is the raw mouse event outlet (mouse.py: RawMouse).
// The Go implementation dispatches CDP Input.dispatchMouseEvent.
type MouseSink interface {
	Move(x, y float64) error
	Down() error
	Up() error
	// Wheel is declared for phase 2 (whole-notch scroll physics);
	// phase 1 does not emit wheel events.
	Wheel(deltaX, deltaY float64) error
}

// Point is a viewport coordinate.
type Point struct{ X, Y float64 }

// Step is one planned pointer event: a position and the delay (ms)
// since the previous event (mouse.py: plan_stroke's triples).
type Step struct {
	X, Y  float64
	Delay float64
}

const frameMs = 1000.0 / 60.0 // pointer events arrive ~once per frame

var peakRange = Range{0.22, 0.38} // where stroke speed peaks (fraction)

func bezier(p0, p1, p2, p3 Point, t float64) Point {
	u := 1 - t
	uu, tt := u*u, t*t
	return Point{
		X: uu*u*p0.X + 3*uu*t*p1.X + 3*u*tt*p2.X + tt*t*p3.X,
		Y: uu*u*p0.Y + 3*uu*t*p1.Y + 3*u*tt*p2.Y + tt*t*p3.Y,
	}
}

// randomControlPoints bends both control points the same way 80% of the
// time: a hand sweeps an arc, it rarely draws an S (mouse.py).
func (s *Sampler) randomControlPoints(start, end Point, curvature float64) (Point, Point) {
	dx, dy := end.X-start.X, end.Y-start.Y
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		dist = 1
	}
	px, py := -dy/dist, dx/dist
	bias1 := s.Rand(-curvature, curvature) * dist
	var bias2 float64
	if s.Rng.Float64() < 0.8 {
		bias2 = bias1 * s.Rand(0.2, 1.2)
	} else {
		bias2 = s.Rand(-curvature, curvature) * dist
	}
	return Point{start.X + dx*0.25 + px*bias1, start.Y + dy*0.25 + py*bias1},
		Point{start.X + dx*0.75 + px*bias2, start.Y + dy*0.75 + py*bias2}
}

// progressCurve is a time-warped minimum-jerk profile: speed peaks at
// `peak` of the stroke time (fast main stroke, long slow approach).
func progressCurve(peak float64) func(float64) float64 {
	k := math.Log(0.5) / math.Log(peak) // u = t**k puts the midpoint at peak
	return func(t float64) float64 {
		u := math.Pow(t, k)
		return u * u * u * (10 - 15*u + 6*u*u)
	}
}

// StrokeDuration is the Fitts-law duration (ms) of a dist-px stroke:
// median = base + perBit*log2(1+dist/8), log-normal spread.
func (s *Sampler) StrokeDuration(dist float64) float64 {
	median := s.Cfg.MouseTimeBase + s.Cfg.MouseTimePerBit*math.Log2(1+dist/8)
	d := s.RandLognormal(median, s.Cfg.MouseTimeSpread)
	if d < frameMs*2 {
		d = frameMs * 2
	}
	return d
}

// PlanStroke plans one stroke as steps; the last step lands exactly on
// the target and consecutive points always differ (a real mouse does
// not report a move without movement).
func (s *Sampler) PlanStroke(sx, sy, ex, ey float64, duration *float64) []Step {
	cfg := s.Cfg
	dist := math.Hypot(ex-sx, ey-sy)
	if dist < 0.5 {
		return nil
	}
	total := s.StrokeDuration(dist)
	if duration != nil {
		total = *duration
	}
	n := int(math.Round(total / frameMs))
	if n < cfg.MouseMinSteps {
		n = cfg.MouseMinSteps
	}
	if n > cfg.MouseMaxSteps {
		n = cfg.MouseMaxSteps
	}
	if n < 1 {
		n = 1
	}
	start, end := Point{sx, sy}, Point{ex, ey}
	cp1, cp2 := s.randomControlPoints(start, end, 0.12)
	curve := progressCurve(s.Rand(peakRange.Lo, peakRange.Hi))
	// Low-frequency sideways drift (a hand is not a ruler), zero at ends.
	ux, uy := (ex-sx)/dist, (ey-sy)/dist
	amp := math.Min(cfg.MouseWobbleMax, dist*0.02) * s.Rand(-1, 1)
	waves := s.Rand(0.5, 1.5)
	phase := s.Rand(0, math.Pi)

	var out []Step
	lx, ly := sx, sy
	tPrev := 0.0
	for i := 1; i <= n; i++ {
		jitter := 0.0
		if i < n {
			jitter = s.Rand(-0.2, 0.2)
		}
		t := math.Min(1.0, (float64(i)+jitter)/float64(n))
		var x, y float64
		if i == n {
			x, y = ex, ey
			if math.Abs(x-lx) < 1 && math.Abs(y-ly) < 1 {
				if len(out) == 0 {
					break // already there: nothing to report
				}
				last := out[len(out)-1]
				out[len(out)-1] = Step{x, y, last.Delay + (t-tPrev)*total}
				break
			}
		} else {
			p := bezier(start, cp1, cp2, end, curve(t))
			w := amp * math.Sin(math.Pi*t) * math.Sin(phase+2*math.Pi*waves*t)
			x, y = math.Round(p.X-uy*w), math.Round(p.Y+ux*w)
			if math.Abs(x-lx) < 1 && math.Abs(y-ly) < 1 {
				continue
			}
		}
		dt := (t - tPrev) * total
		tPrev = t
		out = append(out, Step{x, y, dt})
		lx, ly = x, y
	}
	return out
}

// PlanMove plans a whole move: the main stroke, and sometimes a miss
// near the target plus a short corrective stroke onto it.
func (s *Sampler) PlanMove(sx, sy, ex, ey float64) []Step {
	dist := math.Hypot(ex-sx, ey-sy)
	if dist < 0.5 {
		return nil
	}
	if dist > 40 && s.Rng.Float64() < s.Cfg.MouseOvershootChance {
		ang := math.Atan2(ey-sy, ex-sx) + s.Rand(-0.25, 0.25)
		miss := dist*s.Rand(0.01, 0.05) + s.RandRange(s.Cfg.MouseOvershootPx)
		if s.Rng.Float64() < 0.3 {
			miss = -miss // undershoot
		}
		mx, my := math.Round(ex+math.Cos(ang)*miss), math.Round(ey+math.Sin(ang)*miss)
		pts := s.PlanStroke(sx, sy, mx, my, nil)
		corr := math.Hypot(ex-mx, ey-my)
		pause := s.Rand(40, 140)
		dur := s.RandLognormal(90+25*math.Log2(1+corr), 0.3)
		if dur < frameMs*2 {
			dur = frameMs * 2
		}
		tail := s.PlanStroke(mx, my, ex, ey, &dur)
		if len(tail) > 0 {
			tail[0].Delay += pause
		}
		return append(pts, tail...)
	}
	return s.PlanStroke(sx, sy, ex, ey, nil)
}

// MoveTo moves the cursor from (sx, sy) to (ex, ey) along a planned
// human trajectory, sleeping between events as a hand would.
func (s *Sampler) MoveTo(m MouseSink, sx, sy, ex, ey float64) error {
	for _, st := range s.PlanMove(sx, sy, ex, ey) {
		SleepMs(st.Delay)
		if err := m.Move(st.X, st.Y); err != nil {
			return err
		}
	}
	return nil
}

// ClickTarget picks the landing point inside an element box: buttons
// get the central area, inputs get the left-of-centre spot a person
// actually aims at (mouse.py: click_target).
func (s *Sampler) ClickTarget(box Point, w, h float64, isInput bool) Point {
	var xf, yf float64
	if isInput {
		xf = s.RandRange(s.Cfg.ClickInputXRange)
		yf = s.Rand(0.30, 0.70)
	} else {
		xf = s.Rand(0.35, 0.65)
		yf = s.Rand(0.35, 0.65)
	}
	return Point{math.Round(box.X + w*xf), math.Round(box.Y + h*yf)}
}

// Click presses and releases with the human aim pause and hold time
// (mouse.py: human_click). The caller moves to the target first.
func (s *Sampler) Click(m MouseSink, isInput bool) error {
	aim := s.Cfg.ClickAimDelayButton
	hold := s.Cfg.ClickHoldButton
	if isInput {
		aim = s.Cfg.ClickAimDelayInput
		hold = s.Cfg.ClickHoldInput
	}
	SleepMs(s.RandRange(aim))
	if err := m.Down(); err != nil {
		return err
	}
	SleepMs(s.RandRange(hold))
	return m.Up()
}

// InitialCursor is the plausible starting cursor position, as if the
// hand just came from the address-bar area (config.py).
func (s *Sampler) InitialCursor() Point {
	return Point{s.RandRange(s.Cfg.InitialCursorX), s.RandRange(s.Cfg.InitialCursorY)}
}
