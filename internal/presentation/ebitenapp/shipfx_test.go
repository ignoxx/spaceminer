package ebitenapp

import (
	"math"
	"testing"
)

func TestShipFXThrottleEnvelope(t *testing.T) {
	fx := newShipFX("ship")
	for i := 0; i < 120; i++ {
		fx.advance(true, 1.0/60, false)
	}
	if fx.throttle < 0.99 {
		t.Fatalf("throttle should spool up to ~1 while flying, got %v", fx.throttle)
	}
	peaked := fx.throttle
	fx.advance(false, 1.0/60, false)
	if fx.throttle >= peaked {
		t.Fatalf("throttle should start decaying when flight stops, got %v", fx.throttle)
	}
	if fx.throttle < 0.5 {
		t.Fatalf("spin-down should be gradual, got %v after one frame", fx.throttle)
	}
	for i := 0; i < 1200; i++ {
		fx.advance(false, 1.0/60, false)
	}
	if fx.throttle > 0.01 {
		t.Fatalf("throttle should settle near 0 when idle, got %v", fx.throttle)
	}
	if fx.throttle < 0 || fx.throttle > 1 {
		t.Fatalf("throttle out of bounds: %v", fx.throttle)
	}
}

func TestShipFXHoverEnvelope(t *testing.T) {
	fx := newShipFX("ship")
	fx.advance(false, 1.0/60, false)
	if fx.hoverAmp <= 0 {
		t.Fatal("hover should fade in when idle")
	}
	flying := newShipFX("ship")
	for i := 0; i < 600; i++ {
		flying.advance(true, 1.0/60, false)
	}
	if flying.hoverAmp > 0.01 {
		t.Fatalf("hover should stay off while flying, got %v", flying.hoverAmp)
	}
	reduced := newShipFX("ship")
	for i := 0; i < 600; i++ {
		reduced.advance(false, 1.0/60, true)
	}
	if reduced.hoverAmp != 0 {
		t.Fatalf("reduced effects must disable hover, got %v", reduced.hoverAmp)
	}
}

func TestShipFXBobOffsetBounded(t *testing.T) {
	fx := newShipFX("ship")
	fx.hoverAmp = 1
	for i := 0; i < 600; i++ {
		fx.advance(false, 1.0/60, false)
		if got := math.Abs(float64(fx.bobOffset(160))); got > 160*hoverAmplitude+1e-4 {
			t.Fatalf("bob exceeds amplitude: %v", got)
		}
	}
}

func TestShipFXEmitPuff(t *testing.T) {
	fx := newShipFX("ship")
	fx.throttle = 1
	for i := 0; i < 120; i++ {
		fx.advance(true, 1.0/60, false)
		fx.emitPuff(float32(i), 0, -1, 0, 72, false)
	}
	if fx.count == 0 {
		t.Fatal("full throttle should emit puffs")
	}
	// ~2s at 45ms base interval: far fewer than one per frame.
	if fx.count > 60 {
		t.Fatalf("emission should be rate limited, got %d", fx.count)
	}
	// Low throttle stops emission entirely.
	fx.throttle = 0.1
	before := fx.count
	fx.advance(false, 1.0/60, false)
	fx.emitPuff(0, 0, -1, 0, 72, false)
	if fx.count != before {
		t.Fatal("puffs must stop below the throttle floor")
	}
	// Ring never overflows.
	fx.throttle = 1
	for i := 0; i < 2000; i++ {
		fx.advance(true, 1.0/60, false)
		fx.emitPuff(float32(i), 0, -1, 0, 72, false)
	}
	if fx.count != puffCap {
		t.Fatalf("ring should cap at puffCap, got %d", fx.count)
	}
}

func TestEngineAnchorTable(t *testing.T) {
	for frame, a := range engineAnchor {
		d := math.Hypot(float64(a.x), float64(a.y))
		if d < 40 || d > 140 {
			t.Fatalf("frame %d anchor off the hull: %v", frame, d)
		}
		// The anchor must sit on the ship's rear axis (-facing in screen
		// space) so the flame is centered for every rotation.
		theta := float64(frame) * 2 * math.Pi / 60
		dot := float64(a.x)*-math.Cos(theta) + float64(a.y)*math.Sin(theta)
		if math.Abs(dot-d) > 0.5 {
			t.Fatalf("frame %d anchor off the rear axis: dot=%v dist=%v", frame, dot, d)
		}
	}
}

func TestEngineEmittersUseHullSpecificSocketsAndRotateAroundSharedPivot(t *testing.T) {
	starterX, starterY := engineEmitter("starter", 0, 256)
	haulerX, _ := engineEmitter("prototype_hauler", 0, 256)
	minerX, _ := engineEmitter("prototype_deep_miner", 0, 256)
	if math.Abs(float64(starterX+60.16)) > .02 || math.Abs(float64(starterY-3.84)) > .02 {
		t.Fatalf("starter emitter = %.2f,%.2f", starterX, starterY)
	}
	if !(minerX < haulerX && haulerX < starterX) {
		t.Fatalf("hull-specific rear reach miner=%.2f hauler=%.2f starter=%.2f", minerX, haulerX, starterX)
	}
	upX, upY := engineEmitter("starter", spriteSheetFrames/4, 256)
	if math.Abs(float64(upX-3.84)) > .02 || math.Abs(float64(upY-60.16)) > .02 {
		t.Fatalf("rotated starter emitter = %.2f,%.2f", upX, upY)
	}
	dirX, dirY := engineDirection(spriteSheetFrames / 4)
	if math.Abs(float64(dirX)) > .001 || math.Abs(float64(dirY-1)) > .001 {
		t.Fatalf("up-facing rear direction = %.3f,%.3f", dirX, dirY)
	}
}

func TestBuildFlameMesh(t *testing.T) {
	verts, indices := buildFlameMesh(0, 0, -1, 0, 160, 1, 0.3, 10)
	// 2 layers x 5 spine points x 2 verts; 6 indices per segment per layer.
	if len(verts) != 2*5*2 {
		t.Fatalf("vertex count %d", len(verts))
	}
	if len(indices) != 2*4*6 {
		t.Fatalf("index count %d", len(indices))
	}
	// The nozzle is pinned: at u=0 only the width offset may move verts.
	for _, v := range verts[:2] {
		if math.Abs(float64(v.DstX)) > 0.01 {
			t.Fatalf("nozzle should stay pinned, got x=%v", v.DstX)
		}
	}
	// Alpha fades toward the tip for every layer pair.
	for pair := 0; pair < 2; pair++ {
		base := pair * 2 * 5
		if verts[base].ColorA <= verts[base+2*4].ColorA {
			t.Fatalf("flame should fade toward the tip (layer %d)", pair)
		}
	}
	// Zero throttle means an invisible flame; drawTrail skips it earlier.
	verts, _ = buildFlameMesh(0, 0, -1, 0, 160, 0, 0.3, 10)
	for _, v := range verts {
		if v.ColorA != 0 {
			t.Fatal("zero throttle must produce zero alpha")
		}
	}
}
