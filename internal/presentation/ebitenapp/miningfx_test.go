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
	for head := 0; head < maxMiningBeams; head++ {
		var previousX, previousY float32
		for i := 0; i < 400; i++ {
			x, y := fx.impactAtHead(float64(i)*0.05, radius, head)
			if d := math.Hypot(float64(x), float64(y)); d > float64(radius)*0.55 {
				t.Fatalf("head %d impact escaped the rock: %v", head, d)
			}
			if i > 0 {
				if step := math.Hypot(float64(x-previousX), float64(y-previousY)); step > float64(radius)*.15 {
					t.Fatalf("head %d teleported %.2f pixels between samples", head, step)
				}
			}
			previousX, previousY = x, y
		}
	}
}

func TestMiningFXHeadsFollowIndependentPaths(t *testing.T) {
	fx := newMiningFX("ship→many-heads")
	aX, aY := fx.impactAtHead(1.25, 80, 0)
	bX, bY := fx.impactAtHead(1.25, 80, 1)
	if aX == bX && aY == bY {
		t.Fatal("independent mining heads shared one impact path")
	}
}

func TestMiningBeamCountReflectsAuthoredMiningCapability(t *testing.T) {
	if got := miningBeamCount(3.5, 8); got != 1 {
		t.Fatalf("starter beam count = %d", got)
	}
	if got := miningBeamCount(4.5, 12); got != 2 {
		t.Fatalf("hauler beam count = %d", got)
	}
	if got := miningBeamCount(7, 30); got != 3 {
		t.Fatalf("deep miner beam count = %d", got)
	}
}

func TestBiomeMiningStylesAreDistinct(t *testing.T) {
	ids := []string{"safe_belt", "crystal_reach", "ember_expanse", "iron_frontier", "ion_bloom", "ashfall_verge", "verdigris_shoals", "eventide_halo"}
	seen := map[miningVisualStyle]string{}
	for _, id := range ids {
		style := miningVisualStyleFor(id, "foundation")
		if previous := seen[style]; previous != "" {
			t.Fatalf("%s and %s share a mining style", id, previous)
		}
		seen[style] = id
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

func TestMiningFXSurfaceScarsFollowActualImpactAndFade(t *testing.T) {
	fx := newMiningFX("ship→cuttable-rock")
	fx.astX, fx.astY = 100, 200
	fx.advance(.05, 0, 0, 104, 202, miningStagePristine, 0, true)
	fx.advance(.05, 0, 0, 109, 205, miningStagePristine, .05, true)

	var scar *surfaceScar
	for i := range fx.scars {
		if fx.scars[i].alive {
			scar = &fx.scars[i]
			break
		}
	}
	if scar == nil {
		t.Fatal("moving impact did not leave a surface scar")
	}
	if scar.x0 != 4 || scar.y0 != 2 || scar.x1 != 9 || scar.y1 != 5 {
		t.Fatalf("scar = (%v,%v)→(%v,%v), want actual asteroid-local impact path (4,2)→(9,5)",
			scar.x0, scar.y0, scar.x1, scar.y1)
	}

	fx.advance(.4, 0, 0, 109, 205, miningStagePristine, .45, false)
	if !scar.alive {
		t.Fatal("surface scar vanished immediately when mining stopped")
	}
	fx.advance(3.7, 0, 0, 109, 205, miningStagePristine, 4.15, false)
	if scar.alive {
		t.Fatal("surface scar did not cool and fade")
	}
}

func TestAdditionalMiningHeadsLeaveIndependentScars(t *testing.T) {
	fx := newMiningFX("ship→multi-cut")
	fx.astX, fx.astY = 100, 200
	var impacts [maxMiningBeams][2]float32
	impacts[1] = [2]float32{106, 204}
	fx.recordAdditionalBeamImpacts(.05, impacts, 2)
	impacts[1] = [2]float32{111, 208}
	fx.recordAdditionalBeamImpacts(.05, impacts, 2)
	alive := 0
	for i := range fx.scars {
		if fx.scars[i].alive {
			alive++
		}
	}
	if alive == 0 {
		t.Fatal("secondary mining head left no surface cut")
	}
}

func TestMiningFXDepletionBurstIsDistinctAndIdempotent(t *testing.T) {
	fx := newMiningFX("ship→depleted-rock")
	fx.triggerDepletionBurst(50, 60)
	if fx.depletion < 0 || !fx.depletedOnce {
		t.Fatal("depletion burst did not enter its dedicated presentation state")
	}
	sparks := 0
	for i := range fx.sparks {
		if fx.sparks[i].alive {
			sparks++
		}
	}
	if sparks != maxSparks {
		t.Fatalf("depletion burst sparks = %d, want %d", sparks, maxSparks)
	}
	fx.depletion = .2
	fx.triggerDepletionBurst(70, 80)
	if fx.depletion != .2 || fx.ringX != 50 || fx.ringY != 60 {
		t.Fatal("duplicate depleted snapshots restarted the burst")
	}
	for i := 0; i < 180; i++ {
		fx.advance(1.0/60, 0, 0, 50, 60, miningStageCrumbling, float64(i)/60, false)
	}
	if !fx.depleted() {
		t.Fatal("depletion burst did not drain")
	}
}

func TestMiningFXDepletionBurstScalesWithAsteroidSizeAndClearsCuts(t *testing.T) {
	small := newMiningFX("small")
	small.scars[0] = surfaceScar{alive: true}
	small.triggerDepletionBurstSized(0, 0, 30)
	large := newMiningFX("large")
	large.triggerDepletionBurstSized(0, 0, 110)
	if small.scars[0].alive {
		t.Fatal("depletion retained a laser scar on a disintegrated asteroid")
	}
	if large.depletionScale <= small.depletionScale {
		t.Fatalf("large burst scale %.2f <= small %.2f", large.depletionScale, small.depletionScale)
	}
	if large.chunks[0].size <= small.chunks[0].size {
		t.Fatalf("large asteroid chunk %.2f <= small %.2f", large.chunks[0].size, small.chunks[0].size)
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
