package ink

import (
	"math"
	"time"
)

// PreviewStroke builds provisional ink in document space. Prediction never
// participates in pressure, segmentation, dwell, cursor movement or capture.
func (c *InputController) PreviewStroke(style StrokeStyle, prediction bool, horizon time.Duration) *Stroke {
	raw := c.capture.Targets
	if !c.drawing || len(raw) == 0 {
		return nil
	}
	pts := reconstruct(raw, style, false)
	if prediction && !style.LigatureEnabled && !style.Continuous {
		if pred, ok := PredictStrokeTip(raw, horizon); ok {
			last := raw[len(raw)-1].Vec2()
			ahead := limitShift(last, pred.Vec2(), DefaultBeautifyMaxDeviation)
			pred.X, pred.Y = ahead.X, ahead.Y
			pts = append(pts, pred)
		}
	}
	return buildStroke(pts, style, nil, false)
}

// FinishStroke starts from unfiltered targets, not the most recent preview.
// Input is detached from the rendering arrays so a later correction can
// always recover the original coordinates, time and simulated pressure.
func FinishStroke(res InputResult, style StrokeStyle, snapped *SnappedShape, beautify bool) *Stroke {
	if len(res.Points) == 0 {
		return nil
	}
	style.BeautifyEnabled = beautify
	pts := res.Points
	if snapped != nil {
		pts = append([]RawPoint(nil), pts...)
	} else {
		pts = reconstruct(pts, style, beautify)
	}
	st := buildStroke(pts, style, snapped, true)
	st.Input = res.Input.Clone()
	if st.Input != nil {
		st.CreatedAt, st.FinishedAt = st.Input.DownAt, st.Input.UpAt
	}
	return st
}

// Keep a 1:1 mapping to the original samples. A local normal correction
// avoids the lag of causal smoothing along the direction of travel. The
// current tip, either side of a pause and sharp turns are always pinned.
func reconstruct(raw []RawPoint, style StrokeStyle, beautify bool) []RawPoint {
	out := append([]RawPoint(nil), raw...)
	amount := clamp(style.Smoothing, 0, 1)
	if amount == 0 || len(raw) < 3 || style.LigatureEnabled || style.Continuous {
		return out
	}
	var spring *SpringFilter2D
	if style.SpringEnabled {
		spring = NewSpringFilterFromSmoothing(amount)
		spring.Filter(raw[0])
	}
	for i := 1; i+1 < len(raw); i++ {
		a, b, c := raw[i-1], raw[i], raw[i+1]
		p := b.Vec2()
		var filtered Vec2
		if spring != nil {
			filtered = spring.Filter(b).Vec2()
		}
		if pinSample(a, b, c) {
			continue
		}
		if spring == nil {
			chord := c.Vec2().Sub(a.Vec2())
			u := clamp(p.Sub(a.Vec2()).Dot(chord)/chord.LenSq(), 0, 1)
			projected := a.Vec2().Add(chord.Scale(u))
			speed := chord.Len() / clamp(c.T.Sub(a.T).Seconds(), 0.002, 0.1)
			filtered = p.Lerp(projected, amount/(1+speed/900))
		}
		fitted := limitShift(p, filtered, amount*1.25)
		out[i].X, out[i].Y = fitted.X, fitted.Y
	}
	if beautify {
		// Fit bounded windows to avoid a quadratic pause after a long drag.
		// Window boundaries are shared original samples.
		for start := 0; start < len(raw)-2; {
			end := min(start+192, len(raw)-1)
			refineWindow(out[start:end+1], raw[start:end+1], amount)
			start = end
		}
	}
	return out
}

func pinSample(a, b, c RawPoint) bool {
	in, out := b.Vec2().Sub(a.Vec2()), c.Vec2().Sub(b.Vec2())
	return in.LenSq() < 1e-10 || out.LenSq() < 1e-10 ||
		b.T.Sub(a.T) > 60*time.Millisecond || c.T.Sub(b.T) > 60*time.Millisecond ||
		in.Dot(out) <= math.Cos(DefaultBeautifyCornerAngleDeg*math.Pi/180)*math.Sqrt(in.LenSq()*out.LenSq())
}

func limitShift(from, to Vec2, maxDist float64) Vec2 {
	d := to.Sub(from)
	if d.LenSq() > maxDist*maxDist {
		return from.Add(d.Scale(maxDist / d.Len()))
	}
	return to
}

// Project each original sample onto the fitted centerline instead of replacing
// its timestamp and pressure with those of an artificial spline vertex.
func refineWindow(out, raw []RawPoint, amount float64) {
	if polylineLength(raw) < 8 {
		return
	}
	cfg := DefaultBeautifyConfig()
	cfg.MaxDeviation *= amount
	fit := BeautifyStroke(raw, cfg)
	for i := 1; i < len(raw)-1; i++ {
		if pinSample(raw[i-1], raw[i], raw[i+1]) {
			continue
		}
		p := raw[i].Vec2()
		q, _ := closestPointOnRawPolyline(p, fit)
		q = limitShift(p, q, cfg.MaxDeviation)
		q = limitShift(out[i].Vec2(), q, DefaultBeautifyMaxDeviation)
		out[i].X, out[i].Y = q.X, q.Y
	}
}
