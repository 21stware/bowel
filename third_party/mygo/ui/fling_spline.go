package ui

import (
	"math"
	"runtime"
	"time"
)

// On Android, flung content goes as Android's own lists do (OverScroller,
// which RecyclerView and ScrollView fling with): as far and for as long
// as its spline says for the speed, slowing down along it, rather than
// decaying as UIKit's do (flingDecay), which on Android goes twice as far
// and keeps creeping for seconds after the platform's would have stopped.
var splineFling = runtime.GOOS == "android"

// OverScroller's constants: the spline's inflexion, the scroll friction of
// ViewConfiguration, and its physical coefficient, the earth's gravity in
// inches a second squared at 160 DIPs an inch, times its 0.84, in DIPs, as
// the speed the spline takes is.
const (
	splineInflexion = 0.35
	splineFriction  = 0.015
	splineCoeff     = 9.80665 * 39.37 * 160 * 0.84
	splineSamples   = 100
)

// splineDecel is OverScroller's DECELERATION_RATE.
var splineDecel = math.Log(0.78) / math.Log(0.9)

// splinePosition is how much of its way a fling went, at each hundredth of
// its time: OverScroller's SPLINE_POSITION, made as it makes it.
var splinePosition = func() (p [splineSamples + 1]float64) {
	const (
		startTension = 0.5
		endTension   = 1.0
		p1           = startTension * splineInflexion
		p2           = 1 - endTension*(1-splineInflexion)
	)
	xMin := 0.0
	for i := 0; i < splineSamples; i++ {
		alpha := float64(i) / splineSamples
		xMax := 1.0
		var x, coef float64
		for {
			x = xMin + (xMax-xMin)/2
			coef = 3 * x * (1 - x)
			tx := coef*((1-x)*p1+x*p2) + x*x*x
			if math.Abs(tx-alpha) < 1e-5 {
				break
			}
			if tx > alpha {
				xMax = x
			} else {
				xMin = x
			}
		}
		p[i] = coef*((1-x)*startTension+x) + x*x*x
	}
	p[splineSamples] = 1
	return p
}()

// splineOf returns how far, in DIPs, and for how long a fling at speed v,
// in DIPs a second, goes.
func splineOf(v float64) (dist float64, dur time.Duration) {
	if v <= 0 {
		return 0, 0
	}
	l := math.Log(splineInflexion * v / (splineFriction * splineCoeff))
	dist = splineFriction * splineCoeff * math.Exp(splineDecel/(splineDecel-1)*l)
	return dist, time.Duration(math.Exp(l/(splineDecel-1)) * float64(time.Second))
}

// splineAt returns how much of its way a fling went at fraction t of its
// time, and how fast it goes there, in its way a second, for a fling
// lasting dur.
func splineAt(t float64, dur time.Duration) (pos, speed float64) {
	if t >= 1 || dur <= 0 {
		return 1, 0
	}
	t = max(t, 0)
	i := int(t * splineSamples)
	t0 := float64(i) / splineSamples
	d0, d1 := splinePosition[i], splinePosition[i+1]
	k := (d1 - d0) * splineSamples
	return d0 + (t-t0)*k, k / dur.Seconds()
}

// startSpline has f, flung at its speed, go along the spline from now.
func (f *fling) startSpline(now time.Time) {
	v := math.Hypot(float64(f.vx), float64(f.vy))
	dist, dur := splineOf(v)
	if v == 0 || dur <= 0 {
		return
	}
	f.spline, f.start, f.dur, f.done = true, now, dur, 0
	f.tx, f.ty = float32(float64(f.vx)/v*dist), float32(float64(f.vy)/v*dist)
}

// splineStep returns how far f moves on to now along its spline, and its
// speed there, and whether it is at its end.
func (f *fling) splineStep(now time.Time) (dx, dy, vx, vy float32, end bool) {
	pos, speed := splineAt(float64(now.Sub(f.start))/float64(f.dur), f.dur)
	d := float32(pos - f.done)
	f.done = pos
	return f.tx * d, f.ty * d, f.tx * float32(speed), f.ty * float32(speed), pos >= 1
}

// stretchOmega is how fast Android's stretch springs back, in radians a
// second: EdgeEffect's natural frequency, about a quarter of a second, half
// a UIScrollView's bounce.
const stretchOmega = 24.657

// linearSamples is how many of a finger's last positions its speed is
// measured over elsewhere: the six it always was.
const linearSamples = 6

// lsq2 returns the finger's speed as it lifts as Android's VelocityTracker
// measures it by default: the slope, at its last position, of the
// parabola nearest its positions over the last tenth of a second (least
// squares, LSQ2), which follows a throw that speeds up to the end, where
// an average over the tenth tells it slower. Against the finger, as
// velocity; false with fewer than three positions.
func (t *touchPan) lsq2(now time.Time) (float32, float32, bool) {
	last := t.samples[0]
	if t.n < 3 || now.Sub(last.t) > 100*time.Millisecond {
		return 0, 0, false
	}
	var ts, xs, ys [len(t.samples)]float64
	n := 0
	for i := 0; i < t.n; i++ {
		s := t.samples[i]
		age := last.t.Sub(s.t)
		if age > 100*time.Millisecond {
			break
		}
		ts[n], xs[n], ys[n] = -age.Seconds(), float64(s.x), float64(s.y)
		n++
	}
	if n < 3 || ts[n-1] > -0.005 {
		return 0, 0, false
	}
	bx, okx := quadSlope(ts[:n], xs[:n])
	by, oky := quadSlope(ts[:n], ys[:n])
	if !okx || !oky {
		return 0, 0, false
	}
	return float32(-bx), float32(-by), true
}

// quadSlope fits v = a + b·t + c·t² to the points by least squares and
// returns b, the slope at t = 0.
func quadSlope(ts, vs []float64) (float64, bool) {
	var s [5]float64 // sums of t^k
	var r [3]float64 // sums of v·t^k
	for i, t := range ts {
		p := 1.0
		for k := 0; k < 5; k++ {
			s[k] += p
			if k < 3 {
				r[k] += vs[i] * p
			}
			p *= t
		}
	}
	// Cramer's rule on the normal equations.
	m := [3][3]float64{{s[0], s[1], s[2]}, {s[1], s[2], s[3]}, {s[2], s[3], s[4]}}
	det := func(m [3][3]float64) float64 {
		return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	}
	d := det(m)
	if math.Abs(d) < 1e-18 {
		return 0, false
	}
	mb := m
	for i := range 3 {
		mb[i][1] = r[i]
	}
	b := det(mb) / d
	if math.IsNaN(b) || math.IsInf(b, 0) {
		return 0, false
	}
	return b, true
}
