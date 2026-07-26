package ebitenapp

import (
	"math"
	"testing"
)

// A target angle hovering near a sprite frame boundary must never flip the
// displayed frame back and forth: the hysteresis dead band absorbs noise far
// larger than any input jitter (mouse sub-pixel drift is ~0.05 frame widths;
// the dead band is 0.6).
func TestAdvanceShipFrameNeverFlapsAtBoundary(t *testing.T) {
	g := &game{shipFrames: map[string]int{}}
	w := 2 * math.Pi / spriteSheetFrames
	boundary := 7*w + w/2 // boundary between frames 7 and 8
	g.advanceShipFrame("ship", 7*w)
	settled := g.shipFrames["ship"]
	for i := 0; i < 240; i++ {
		// Angle wanders all over the dead band around the boundary.
		noise := math.Sin(float64(i)*1.7) * w * 0.28
		g.advanceShipFrame("ship", boundary+noise)
		if g.shipFrames["ship"] != settled {
			t.Fatalf("frame flapped at iteration %d: %d -> %d", i, settled, g.shipFrames["ship"])
		}
	}
	// But a deliberate move past the dead band still switches, once.
	g.advanceShipFrame("ship", boundary+w)
	if g.shipFrames["ship"] != settled+1 {
		t.Fatalf("frame should advance past the dead band, got %d", g.shipFrames["ship"])
	}
	hold := g.shipFrames["ship"]
	for i := 0; i < 240; i++ {
		noise := math.Sin(float64(i)*1.7) * w * 0.28
		g.advanceShipFrame("ship", boundary+w+noise)
		if g.shipFrames["ship"] != hold {
			t.Fatalf("frame flapped after switching at iteration %d", i)
		}
	}
}

// During a continuous spin the selector must keep up with the angle so the
// rotation animation plays: the displayed frame tracks with a lag bounded by
// one frame, and never runs backwards while the angle sweeps forward.
func TestAdvanceShipFrameTracksContinuousRotation(t *testing.T) {
	g := &game{shipFrames: map[string]int{}}
	g.advanceShipFrame("ship", 0)
	angle := 0.0
	previous := 0
	advances := 0
	for step := 0; step < 300; step++ {
		angle += 5.0 / 60 // rotationSpeed at 60 updates per second
		g.advanceShipFrame("ship", angle)
		current := g.shipFrames["ship"]
		delta := (current - previous + spriteSheetFrames) % spriteSheetFrames
		if delta > spriteSheetFrames/2 {
			t.Fatalf("frame ran backwards at step %d: %d -> %d", step, previous, current)
		}
		advances += delta
		previous = current
	}
	if want := angleToFrame(angle); (want-previous+spriteSheetFrames)%spriteSheetFrames > 1 {
		t.Fatalf("frame after spin = %d, want %d (lag > 1 frame)", previous, want)
	}
	// The sweep covers ~239 frames; the selector must have advanced nearly
	// all of them, i.e. the animation is not visibly slowed by hysteresis.
	if advances < 235 {
		t.Fatalf("selector lagged the sweep: %d advances", advances)
	}
}

// A teleport-sized angle jump is caught up immediately by the loop, never
// leaving the sprite stale for several frames.
func TestAdvanceShipFrameCatchesUpLargeJumps(t *testing.T) {
	g := &game{shipFrames: map[string]int{}}
	g.advanceShipFrame("ship", 0)
	g.advanceShipFrame("ship", math.Pi)
	if got := g.shipFrames["ship"]; got != spriteSheetFrames/2 {
		t.Fatalf("frame after 180-degree jump = %d, want %d", got, spriteSheetFrames/2)
	}
}

// The frame used for drawing must map back to its own center angle, so the
// sprite and engine anchor can never disagree by a rounding edge.
func TestShipFrameCenterAngleRoundTrips(t *testing.T) {
	w := 2 * math.Pi / spriteSheetFrames
	for frame := 0; frame < spriteSheetFrames; frame++ {
		if got := angleToFrame(float64(frame) * w); got != frame {
			t.Fatalf("frame %d center maps to %d", frame, got)
		}
	}
}
