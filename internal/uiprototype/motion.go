package uiprototype

import (
	"hash/fnv"
	"image/color"
	"math"
	"time"
)

// motionValue is presentation-only retained state. The component model stays
// immediate-mode and deterministic; this tiny cache merely lets visible state
// changes ease instead of flashing between colours and positions.
type motionValue struct {
	value    float32
	updated  time.Time
	lastSeen uint64
}

func motionKey(kind string, bounds rect) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(kind))
	for _, value := range []float32{bounds.x, bounds.y, bounds.w, bounds.h} {
		bits := math.Float32bits(float32(math.Round(float64(value))))
		_, _ = h.Write([]byte{byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24)})
	}
	return h.Sum64()
}

func (a *App) animate(key uint64, target float32, duration time.Duration) float32 {
	if duration <= 0 || a.toggles[1] {
		return target
	}
	if a.motion == nil {
		a.motion = make(map[uint64]motionValue)
	}
	now := time.Now()
	state, exists := a.motion[key]
	if !exists {
		state = motionValue{value: target, updated: now}
	}
	delta := now.Sub(state.updated)
	if delta > 100*time.Millisecond {
		delta = 100 * time.Millisecond
	}
	// Exponential convergence is stable at any frame rate and never overshoots.
	t := float32(1 - math.Exp(-5*float64(delta)/float64(duration)))
	state.value += (target - state.value) * t
	if absFloat(target-state.value) < .002 {
		state.value = target
	}
	state.updated, state.lastSeen = now, a.frame
	a.motion[key] = state
	return state.value
}

func mixColor(from, to color.RGBA, amount float32) color.RGBA {
	amount = max(float32(0), min(float32(1), amount))
	mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*amount + .5) }
	return color.RGBA{R: mix(from.R, to.R), G: mix(from.G, to.G), B: mix(from.B, to.B), A: mix(from.A, to.A)}
}

func (a *App) pruneMotion() {
	if len(a.motion) < 128 || a.frame%120 != 0 {
		return
	}
	for key, value := range a.motion {
		if a.frame-value.lastSeen > 240 {
			delete(a.motion, key)
		}
	}
}
