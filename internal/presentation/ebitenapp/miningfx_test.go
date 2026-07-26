package ebitenapp

import (
	"math"
	"testing"
)

func TestMiningStageForBoundaries(t *testing.T) {
	cases := []struct {
		fraction float32
		want     int
	}{{1, miningStagePristine}, {0.8, miningStagePristine}, {0.66, miningStageCracked}, {0.5, miningStageCracked}, {0.33, miningStageCrumbling}, {0.05, miningStageCrumbling}, {0, miningStageCrumbling}}
	for _, c := range cases {
		if got := miningStageFor(c.fraction); got != c.want {
			t.Fatalf("stage for %v = %d, want %d", c.fraction, got, c.want)
		}
	}
}

func TestMiningFXImpactStaysOnRock(t *testing.T) {
	fx := newMiningFX("ship→rock")
	radius := float32(69)
	for i := 0; i < 400; i++ {
		x, y := fx.impactAt(float64(i)*0.05, radius)
		if d := math.Hypot(float64(x), float64(y)); d > float64(radius)*0.55 {
			t.Fatalf("impact escaped the rock: %v", d)
		}
	}
}

func TestMiningFXPebblesHomeToShip(t *testing.T) {
	fx := newMiningFX("ship→rock")
	arrived := false
	for i := 0; i < 600 && !arrived; i++ {
		t := float64(i) / 60
		fx.advance(1.0/60, 0, 0, 120, 40, 1, t, true)
		if fx.intake > 0 {
			arrived = true
		}
	}
	if !arrived {
		t.Fatal("no pebble ever reached the ship")
	}
	alive := 0
	for i := range fx.pebbles {
		if fx.pebbles[i].alive {
			alive++
		}
	}
	if alive > maxPebbles {
		t.Fatalf("pebble pool overflow: %d", alive)
	}
}

// When mining stops, the effect must wind down instead of vanishing: no new
// pebbles spawn, but everything already in flight finishes, and only then is
// the effect retired.
func TestMiningFXWindsDownAfterMiningStops(t *testing.T) {
	fx := newMiningFX("ship→rock")
	for i := 0; i < 120; i++ {
		fx.advance(1.0/60, 0, 0, 120, 40, 1, float64(i)/60, true)
	}
	if fx.depleted() {
		t.Fatal("active mining must never report depleted")
	}
	// Interrupt: no new spawns, but flying pebbles keep homing.
	spawnBefore := 0
	for i := range fx.pebbles {
		if fx.pebbles[i].alive {
			spawnBefore++
		}
	}
	fx.advance(1.0/60, 0, 0, 120, 40, 1, 2.0, false)
	spawnAfter := 0
	for i := range fx.pebbles {
		if fx.pebbles[i].alive {
			spawnAfter++
		}
	}
	if spawnAfter > spawnBefore {
		t.Fatalf("wind-down must not spawn new pebbles: %d -> %d", spawnBefore, spawnAfter)
	}
	if fx.depleted() && spawnBefore > 0 {
		t.Fatal("effect must not drain while pebbles are still flying")
	}
	for i := 0; i < 600 && !fx.depleted(); i++ {
		fx.advance(1.0/60, 0, 0, 120, 40, 1, 2.0+float64(i)/60, false)
	}
	if !fx.depleted() {
		t.Fatal("effect should drain fully after all debris finishes")
	}
}

func TestMiningFXStageBurst(t *testing.T) {
	fx := newMiningFX("ship→rock")
	fx.triggerStageBurst(50, 60, 0, true)
	if fx.ring < 0 || fx.flash <= 0 {
		t.Fatal("burst should start the ring and beam flash")
	}
	chunks := 0
	for i := range fx.chunks {
		if fx.chunks[i].alive {
			chunks++
		}
	}
	if chunks < 10 {
		t.Fatalf("big burst should throw many chunks, got %d", chunks)
	}
	for i := 0; i < 120; i++ {
		fx.advance(1.0/60, 0, 0, 50, 60, 0, float64(i)/60, true)
	}
	if fx.ring >= 0 {
		t.Fatal("ring should expire")
	}
	for i := range fx.chunks {
		if fx.chunks[i].alive {
			t.Fatal("chunks should all expire")
		}
	}
}

func TestBuildBeamMesh(t *testing.T) {
	verts, indices := buildBeamMesh(0, 0, 100, 0, 1.2, 0.7, 0, 1)
	// 3 layers x 11 spine points x 2 verts; 6 indices per segment per layer.
	if len(verts) != 3*11*2 {
		t.Fatalf("vertex count %d", len(verts))
	}
	if len(indices) != 3*10*6 {
		t.Fatalf("index count %d", len(indices))
	}
	for _, v := range verts {
		if v.ColorA < 0 {
			t.Fatal("negative alpha in beam mesh")
		}
	}
	if verts, _ := buildBeamMesh(5, 5, 5, 5, 0, 0, 0, 1); verts != nil {
		t.Fatal("zero-length beam must produce no mesh")
	}
}
