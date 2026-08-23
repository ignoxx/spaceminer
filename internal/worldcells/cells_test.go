package worldcells

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestGenerationIsStableForSeedAndCell(t *testing.T) {
	config := Config{Seed: 42, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Second}
	template := Template{ID: "foundation-static", FamilyID: "foundation", Position: movement.Point{X: 10, Y: 20}, MaxHP: 10}
	now := time.Unix(100, 0)
	first := New(config, []Template{template})
	second := New(config, []Template{template})
	first.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	second.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	if !reflect.DeepEqual(first.Asteroids(), second.Asteroids()) {
		t.Fatalf("same seed and cell generated different baselines:\n%+v\n%+v", first.Asteroids(), second.Asteroids())
	}
	differentSeed := New(Config{Seed: 43, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Second}, []Template{template})
	differentSeed.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	for id := range first.Asteroids() {
		if _, collision := differentSeed.Asteroids()[id]; collision {
			t.Fatalf("different world seed reproduced entity id %q", id)
		}
	}
}

func TestAuthoredGenerationProducesStableVariedSeparatedFields(t *testing.T) {
	config := Config{Seed: 42, CellSize: 1000, InterestRadius: 1}
	templates := []Template{
		{ID: "static", FamilyID: "fallback", Weight: 1, MaxHP: 10},
		{ID: "orbital", FamilyID: "fallback", Weight: 1, MaxHP: 20, Orbit: &mining.Orbit{SemiMajorAxis: 20, SemiMinorAxis: 10, Period: time.Minute}},
	}
	world := World{Generation: Generation{
		MinAsteroids: 8, MaxAsteroids: 12, PlacementMarginRatio: .1, MinimumSeparationRatio: .08,
		StaticWeight: 3, OrbitalWeight: 1,
	}}
	biomes := []Biome{{ID: "weighted", MinDistance: 0, MaxDistance: 10000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "common", Weight: 9}, {FamilyID: "rare", Weight: 1}}}}
	build := func(seed uint64, players []movement.Point) *Manager {
		cfg := config
		cfg.Seed = seed
		manager := New(cfg, templates)
		manager.SetWorldRules(world, biomes)
		manager.Reconcile(players, time.Unix(100, 0))
		return manager
	}

	first := build(42, []movement.Point{{X: 500, Y: 500}})
	second := build(42, []movement.Point{{X: 500, Y: 500}})
	if !reflect.DeepEqual(first.Asteroids(), second.Asteroids()) {
		t.Fatal("same seed, cell, and content did not reproduce the generated field")
	}
	if got := len(first.Asteroids()); got < 8 || got > 12 {
		t.Fatalf("asteroid count = %d, want authored range [8,12]", got)
	}
	var positions []movement.Point
	static, orbital := false, false
	for _, asteroid := range first.Asteroids() {
		anchor := asteroid.Position
		if asteroid.Orbit != nil {
			anchor = asteroid.Orbit.Center
			orbital = true
		} else {
			static = true
		}
		if anchor.X < 100 || anchor.X > 900 || anchor.Y < 100 || anchor.Y > 900 {
			t.Fatalf("generated anchor %+v exceeds authored placement margin", anchor)
		}
		if !separated(anchor, positions, 80) {
			t.Fatalf("generated anchor %+v violates authored minimum separation: %v", anchor, positions)
		}
		positions = append(positions, anchor)
		if asteroid.FamilyID != "common" && asteroid.FamilyID != "rare" {
			t.Fatalf("family %q did not come from biome weights", asteroid.FamilyID)
		}
	}
	if !static || !orbital {
		t.Fatalf("authored motion weights produced static=%v orbital=%v", static, orbital)
	}

	differentCell := build(42, []movement.Point{{X: 1500, Y: 500}})
	differentSeed := build(43, []movement.Point{{X: 500, Y: 500}})
	if reflect.DeepEqual(relativeAnchors(first), relativeAnchors(differentCell)) {
		t.Fatal("different cells reproduced an identical relative layout")
	}
	if reflect.DeepEqual(relativeAnchors(first), relativeAnchors(differentSeed)) {
		t.Fatal("different seeds reproduced an identical relative layout")
	}
}

func TestAuthoredGenerationCreatesRecognizableBeltsAndScatteredAsteroids(t *testing.T) {
	config := Config{Seed: 42, CellSize: 1000}
	generation := Generation{
		MinAsteroids: 32, MaxAsteroids: 32, PlacementMarginRatio: .08, MinimumSeparationRatio: .035,
		BeltAsteroidRatio: .75, BeltLengthRatio: .72, BeltThicknessRatio: .10,
		StaticWeight: 1,
	}
	positions := generatedPositions(config, Coordinate{X: 3, Y: -2}, 32, generation)
	if len(positions) != 32 {
		t.Fatalf("generated positions = %d, want 32", len(positions))
	}
	beltCount := 24
	var mean movement.Point
	for _, point := range positions[:beltCount] {
		mean.X += point.X
		mean.Y += point.Y
	}
	mean.X /= float64(beltCount)
	mean.Y /= float64(beltCount)
	var xx, xy, yy float64
	for _, point := range positions[:beltCount] {
		dx, dy := point.X-mean.X, point.Y-mean.Y
		xx += dx * dx
		xy += dx * dy
		yy += dy * dy
	}
	discriminant := math.Sqrt((xx-yy)*(xx-yy) + 4*xy*xy)
	major, minor := (xx+yy+discriminant)/2, (xx+yy-discriminant)/2
	if minor <= 0 || major < minor*12 {
		t.Fatalf("belt covariance major/minor = %.1f/%.1f; generated grouping is not visibly elongated", major, minor)
	}

	angle := unitHash(config.Seed, Coordinate{X: 3, Y: -2}, "belt:angle") * 2 * math.Pi
	normal := movement.Point{X: -math.Sin(angle), Y: math.Cos(angle)}
	outsideBelt := false
	for _, point := range positions[beltCount:] {
		across := math.Abs((point.X-mean.X)*normal.X + (point.Y-mean.Y)*normal.Y)
		if across > generation.BeltThicknessRatio*config.CellSize {
			outsideBelt = true
			break
		}
	}
	if !outsideBelt {
		t.Fatal("authored scattered share left no asteroid visibly outside the belt")
	}
	for i, point := range positions {
		if point.X < 80 || point.X > 920 || point.Y < 80 || point.Y > 920 {
			t.Fatalf("position %d = %+v exceeds authored placement margin", i, point)
		}
		if !separated(point, positions[:i], 35) {
			t.Fatalf("position %d = %+v violates authored minimum separation", i, point)
		}
	}
}

func relativeAnchors(manager *Manager) []movement.Point {
	result := make([]movement.Point, 0, len(manager.Asteroids()))
	for _, asteroid := range manager.Asteroids() {
		position := asteroid.Position
		if asteroid.Orbit != nil {
			position = asteroid.Orbit.Center
		}
		result = append(result, movement.Point{X: position.X - asteroid.CellOrigin.X, Y: position.Y - asteroid.CellOrigin.Y})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].X == result[j].X {
			return result[i].Y < result[j].Y
		}
		return result[i].X < result[j].X
	})
	return result
}

func TestGeneratedFieldsAreIndependentOfMaterializationOrder(t *testing.T) {
	config := Config{Seed: 77, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Hour}
	template := Template{ID: "static", Weight: 1, MaxHP: 10}
	world := World{Generation: Generation{MinAsteroids: 3, MaxAsteroids: 5, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, StaticWeight: 1}}
	build := func(players []movement.Point) *Manager {
		manager := New(config, []Template{template})
		manager.SetWorldRules(world, []Biome{{ID: "biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "family", Weight: 1}}}})
		for _, player := range players {
			manager.Reconcile([]movement.Point{player}, time.Unix(1, 0))
		}
		return manager
	}
	leftThenRight := build([]movement.Point{{X: 50, Y: 50}, {X: 150, Y: 50}})
	rightThenLeft := build([]movement.Point{{X: 150, Y: 50}, {X: 50, Y: 50}})
	if !reflect.DeepEqual(leftThenRight.Asteroids(), rightThenLeft.Asteroids()) {
		t.Fatal("cell visitation order changed generated asteroid identities or baselines")
	}
}

func TestBiomeOverridesGeneratedDensityAndTemplateDistribution(t *testing.T) {
	config := Config{Seed: 77, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Hour}
	templates := []Template{
		{ID: "small", Weight: 1, MaxHP: 10},
		{ID: "large-orbital", Weight: 1, MaxHP: 100, Orbit: &mining.Orbit{SemiMajorAxis: 5, SemiMinorAxis: 3, Period: time.Minute}},
	}
	manager := New(config, templates)
	manager.SetWorldRules(
		World{Generation: Generation{MinAsteroids: 2, MaxAsteroids: 2, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, StaticWeight: 1}},
		[]Biome{{
			ID: "biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360,
			MinAsteroids: 4, MaxAsteroids: 4,
			FamilyWeights:   []FamilyWeight{{FamilyID: "family", Weight: 1}},
			TemplateWeights: []TemplateWeight{{TemplateID: "large-orbital", Weight: 1}},
		}},
	)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, time.Unix(1, 0)).Loaded
	if len(loaded) != 4 {
		t.Fatalf("biome density override generated %d asteroids, want 4", len(loaded))
	}
	for _, asteroid := range loaded {
		if asteroid.TemplateID != "large-orbital" || asteroid.Orbit == nil || asteroid.MaxHP != 100 {
			t.Fatalf("biome template override was not authoritative: %+v", asteroid)
		}
	}
}

func TestGeneratedFieldReloadPreservesStableDepletion(t *testing.T) {
	config := Config{Seed: 7, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Second}
	manager := New(config, []Template{{ID: "static", Weight: 1, MaxHP: 10}})
	manager.SetWorldRules(
		World{Generation: Generation{MinAsteroids: 2, MaxAsteroids: 2, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, StaticWeight: 1}},
		[]Biome{{ID: "biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "family", Weight: 1}}}},
	)
	now := time.Unix(100, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	depleted := loaded.Loaded[0]
	depleted.HP = 3
	manager.Reconcile(nil, now)
	manager.Reconcile(nil, now.Add(time.Second))
	reloaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now.Add(2*time.Second))
	for _, asteroid := range reloaded.Loaded {
		if asteroid.ID == depleted.ID {
			if asteroid.HP != 3 {
				t.Fatalf("reloaded HP = %d, want 3", asteroid.HP)
			}
			return
		}
	}
	t.Fatalf("stable asteroid %q was not reconstructed: %+v", depleted.ID, reloaded.Loaded)
}

func TestGeneratedWeightReloadPreservesSlotIdentityAndDepletion(t *testing.T) {
	config := Config{Seed: 7, CellSize: 100, InterestRadius: 1, UnloadCooldown: time.Second}
	templates := []Template{
		{ID: "static", Weight: 1, MaxHP: 10},
		{ID: "orbital", Weight: 1, MaxHP: 20, Orbit: &mining.Orbit{SemiMajorAxis: 5, SemiMinorAxis: 3, Period: time.Minute}},
	}
	staticRules := World{Generation: Generation{
		MinAsteroids: 1, MaxAsteroids: 1, PlacementMarginRatio: .1, MinimumSeparationRatio: .2,
		StaticWeight: 1,
	}}
	orbitalRules := staticRules
	orbitalRules.Generation.StaticWeight = 0
	orbitalRules.Generation.OrbitalWeight = 1
	biomes := []Biome{{ID: "biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "family", Weight: 1}}}}

	manager := New(config, templates)
	manager.SetWorldRules(staticRules, biomes)
	now := time.Unix(100, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	if len(loaded.Loaded) != 1 || loaded.Loaded[0].TemplateID != "static" {
		t.Fatalf("initial generated asteroid = %+v", loaded.Loaded)
	}
	loaded.Loaded[0].HP = 3
	id := loaded.Loaded[0].ID

	manager.SetWorldRules(orbitalRules, biomes)
	refreshed := manager.RematerializeActive(now.Add(time.Second))
	if len(refreshed.Loaded) != 1 {
		t.Fatalf("rematerialized asteroids = %d, want 1", len(refreshed.Loaded))
	}
	got := refreshed.Loaded[0]
	if got.ID != id || got.TemplateID != "orbital" || got.HP != 3 || got.Orbit == nil {
		t.Fatalf("weight-rematerialized asteroid = %+v, want id %q with orbital template and 3 HP", got, id)
	}

	manager.Reconcile(nil, now.Add(time.Second))
	manager.Reconcile(nil, now.Add(2*time.Second))
	reloaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now.Add(3*time.Second))
	if len(reloaded.Loaded) != 1 || reloaded.Loaded[0].ID != id || reloaded.Loaded[0].TemplateID != "orbital" || reloaded.Loaded[0].HP != 3 {
		t.Fatalf("reloaded asteroid = %+v, want stable orbital id %q with 3 HP", reloaded.Loaded, id)
	}
}

func TestGeneratedCountReloadPrunesRemovedSlotOverride(t *testing.T) {
	config := Config{Seed: 7, CellSize: 100, InterestRadius: 1}
	biomes := []Biome{{ID: "biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "family", Weight: 1}}}}
	manager := New(config, []Template{{ID: "static", Weight: 1, MaxHP: 10}})
	manager.SetWorldRules(
		World{Generation: Generation{MinAsteroids: 2, MaxAsteroids: 2, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, StaticWeight: 1}},
		biomes,
	)
	now := time.Unix(100, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	for _, asteroid := range loaded.Loaded {
		asteroid.HP = 3
	}
	manager.Reconcile(nil, now)
	if len(manager.overrides) != 2 {
		t.Fatalf("unloaded overrides = %d, want 2", len(manager.overrides))
	}

	manager.SetWorldRules(
		World{Generation: Generation{MinAsteroids: 1, MaxAsteroids: 1, PlacementMarginRatio: .1, MinimumSeparationRatio: .2, StaticWeight: 1}},
		biomes,
	)
	reloaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now.Add(time.Second))
	if len(reloaded.Loaded) != 1 || reloaded.Loaded[0].HP != 3 {
		t.Fatalf("reloaded asteroids = %+v, want one retained partial asteroid", reloaded.Loaded)
	}
	if len(manager.overrides) != 1 {
		t.Fatalf("count reload retained %d overrides, want only the generated slot", len(manager.overrides))
	}
}

func TestGeneratedBiomeWeightsInfluenceFamilySelection(t *testing.T) {
	config := Config{Seed: 42, CellSize: 1000, InterestRadius: 1}
	world := World{Generation: Generation{
		MinAsteroids: 100, MaxAsteroids: 100, MinimumSeparationRatio: .01,
		StaticWeight: 1,
	}}
	buildCounts := func(weights []FamilyWeight) map[string]int {
		manager := New(config, []Template{{ID: "static", Weight: 1, MaxHP: 1}})
		manager.SetWorldRules(world, []Biome{{
			ID: "weighted", MinDistance: 0, MaxDistance: 10000, ArcDegrees: 360,
			FamilyWeights: weights,
		}})
		manager.Reconcile([]movement.Point{{X: 500, Y: 500}}, time.Unix(1, 0))
		counts := make(map[string]int)
		for _, asteroid := range manager.Asteroids() {
			counts[asteroid.FamilyID]++
		}
		return counts
	}

	commonWeighted := buildCounts([]FamilyWeight{{FamilyID: "common", Weight: 9}, {FamilyID: "rare", Weight: 1}})
	rareWeighted := buildCounts([]FamilyWeight{{FamilyID: "common", Weight: 1}, {FamilyID: "rare", Weight: 9}})
	if commonWeighted["common"] <= commonWeighted["rare"] || commonWeighted["rare"] == 0 {
		t.Fatalf("9:1 common weighting produced %v", commonWeighted)
	}
	if rareWeighted["rare"] <= rareWeighted["common"] || rareWeighted["common"] == 0 {
		t.Fatalf("1:9 common weighting produced %v", rareWeighted)
	}
}

func TestUnloadCooldownAndReloadApplyOverride(t *testing.T) {
	config := Config{Seed: 7, CellSize: 100, InterestRadius: 1, UnloadCooldown: 30 * time.Second}
	manager := New(config, []Template{{ID: "static", MaxHP: 10}})
	now := time.Unix(100, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	if len(loaded.Loaded) != 1 {
		t.Fatalf("loaded asteroids = %d, want 1", len(loaded.Loaded))
	}
	id := loaded.Loaded[0].ID
	loaded.Loaded[0].HP = 3
	manager.Reconcile(nil, now)
	manager.Reconcile(nil, now.Add(29*time.Second))
	if manager.ActiveCellCount() != 1 {
		t.Fatal("cell unloaded before cooldown")
	}
	unloaded := manager.Reconcile(nil, now.Add(30*time.Second))
	if len(unloaded.Unloaded) != 1 || manager.ActiveCellCount() != 0 {
		t.Fatalf("unload change = %+v, active cells = %d", unloaded, manager.ActiveCellCount())
	}
	reloaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now.Add(31*time.Second))
	if len(reloaded.Loaded) != 1 || reloaded.Loaded[0].ID != id || reloaded.Loaded[0].HP != 3 {
		t.Fatalf("reloaded asteroid = %+v, want id %q with 3 HP", reloaded.Loaded, id)
	}
}

func TestUnloadingPristineCellsDoesNotRetainOverrides(t *testing.T) {
	manager := New(Config{Seed: 7, CellSize: 100, InterestRadius: 1}, []Template{{ID: "static", MaxHP: 10}})
	now := time.Unix(100, 0)
	manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	manager.Reconcile(nil, now)
	if len(manager.overrides) != 0 {
		t.Fatalf("pristine cell retained %d overrides", len(manager.overrides))
	}
}

func TestExpiredDepletionOverrideIsPrunedWithoutReload(t *testing.T) {
	manager := New(Config{Seed: 7, CellSize: 100, InterestRadius: 1}, []Template{{ID: "static", MaxHP: 10}})
	now := time.Unix(100, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	loaded.Loaded[0].HP = 0
	loaded.Loaded[0].RespawnAt = now.Add(time.Second)
	manager.Reconcile(nil, now)
	if len(manager.overrides) != 1 {
		t.Fatalf("live depletion retained %d overrides, want 1", len(manager.overrides))
	}
	manager.Reconcile(nil, now.Add(time.Second))
	if len(manager.overrides) != 0 {
		t.Fatalf("expired depletion retained %d overrides", len(manager.overrides))
	}
}

func TestAbsoluteTimeOrbitPositionDoesNotDependOnMaterializationHistory(t *testing.T) {
	orbit := &mining.Orbit{Center: movement.Point{X: 20, Y: 30}, SemiMajorAxis: 10, SemiMinorAxis: 5, Period: 40 * time.Second, PhaseRadians: .25}
	config := Config{Seed: 1, CellSize: 100, InterestRadius: 1, UnloadCooldown: 0}
	target := time.Unix(1234, 0)
	continuous := New(config, []Template{{ID: "orbital", MaxHP: 10, Orbit: orbit}})
	continuous.Reconcile([]movement.Point{{X: 50, Y: 50}}, time.Unix(0, 0))
	var first *mining.Asteroid
	for _, asteroid := range continuous.Asteroids() {
		first = asteroid
	}
	first.UpdatePosition(target)

	reloaded := New(config, []Template{{ID: "orbital", MaxHP: 10, Orbit: orbit}})
	change := reloaded.Reconcile([]movement.Point{{X: 50, Y: 50}}, target)
	if len(change.Loaded) != 1 || change.Loaded[0].Position != first.Position {
		t.Fatalf("reloaded position = %+v, continuous = %+v", change.Loaded, first.Position)
	}
}

func TestInterestEnvelopeIncludesCellsAcrossBoundariesAndPrefetch(t *testing.T) {
	config := Config{Seed: 1, CellSize: 100, InterestRadius: 10, PrefetchMargin: 5, UnloadCooldown: time.Second}
	manager := New(config, []Template{{ID: "static", MaxHP: 1}})
	manager.Reconcile([]movement.Point{{X: 99, Y: 50}}, time.Unix(1, 0))
	if got := manager.ActiveCellCount(); got != 2 {
		t.Fatalf("boundary interest materialized %d cells, want 2", got)
	}
}

func TestWorldFactsAndDirectionalBiomeBoundaries(t *testing.T) {
	manager := New(Config{Seed: 1, CellSize: 100}, nil)
	manager.SetWorldRules(World{StationID: "central", Station: movement.Point{}, SafeZoneRadius: 100}, []Biome{
		{ID: "safe", MinDistance: 0, MaxDistance: 100, ArcDegrees: 360},
		{ID: "east", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 0, ArcDegrees: 180},
		{ID: "west", MinDistance: 100, MaxDistance: 1000, DirectionDegrees: 180, ArcDegrees: 180},
	})
	if !manager.IsSafe(movement.Point{X: 100}) || manager.IsSafe(movement.Point{X: 100.01}) {
		t.Fatal("safe-zone boundary classification is not inclusive and stable")
	}
	checks := map[movement.Point]string{{X: 99}: "safe", {X: 100}: "east", {X: -100}: "west"}
	for point, want := range checks {
		got, ok := manager.BiomeAt(point)
		if !ok || got.ID != want {
			t.Fatalf("BiomeAt(%+v) = %q, %v; want %q", point, got.ID, ok, want)
		}
	}
}

func TestBiomeWeightedFamilySelectionAndFieldIdentityAreDeterministic(t *testing.T) {
	config := Config{Seed: 42, CellSize: 100, InterestRadius: 1}
	templates := make([]Template, 100)
	for i := range templates {
		templates[i] = Template{ID: fmt.Sprintf("slot-%03d", i), MaxHP: 1}
	}
	build := func() *Manager {
		manager := New(config, templates)
		manager.SetWorldRules(World{}, []Biome{{ID: "weighted", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "common", Weight: 9}, {FamilyID: "rare", Weight: 1}}}})
		manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, time.Unix(1, 0))
		return manager
	}
	first, second := build(), build()
	if !reflect.DeepEqual(first.Asteroids(), second.Asteroids()) {
		t.Fatal("same seed and cell did not reproduce biome, field, and entities")
	}
	counts, fields := map[string]int{}, map[string]struct{}{}
	for _, asteroid := range first.Asteroids() {
		counts[asteroid.FamilyID]++
		fields[asteroid.FieldID] = struct{}{}
		if asteroid.BiomeID != "weighted" {
			t.Fatalf("biome = %q", asteroid.BiomeID)
		}
	}
	if counts["common"] <= counts["rare"] || counts["rare"] == 0 {
		t.Fatalf("weighted selection counts = %v", counts)
	}
	if len(fields) != 1 {
		t.Fatalf("field identities = %v, want one per cell", fields)
	}
}

func TestRematerializeActiveAppliesNewBiomeFactsAndPreservesDepletion(t *testing.T) {
	manager := New(Config{Seed: 9, CellSize: 100, InterestRadius: 1}, []Template{{ID: "slot", FamilyID: "old", MaxHP: 10}})
	manager.SetWorldRules(World{}, []Biome{{ID: "old-biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "old", Weight: 1}}}})
	now := time.Unix(10, 0)
	loaded := manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, now)
	loaded.Loaded[0].HP = 3
	oldID, oldField := loaded.Loaded[0].ID, loaded.Loaded[0].FieldID
	manager.SetWorldRules(World{}, []Biome{{ID: "new-biome", MinDistance: 0, MaxDistance: 1000, ArcDegrees: 360, FamilyWeights: []FamilyWeight{{FamilyID: "new", Weight: 1}}}})
	refreshed := manager.RematerializeActive(now.Add(time.Second))
	if len(refreshed.Loaded) != 1 {
		t.Fatalf("rematerialized = %d, want 1", len(refreshed.Loaded))
	}
	got := refreshed.Loaded[0]
	if got.ID != oldID || got.HP != 3 {
		t.Fatalf("identity/depletion = %q/%d, want %q/3", got.ID, got.HP, oldID)
	}
	if got.BiomeID != "new-biome" || got.FamilyID != "new" || got.FieldID == oldField {
		t.Fatalf("refreshed facts = %+v, old field %q", got, oldField)
	}
}

func TestRematerializeActiveAppliesNewBeltGeometry(t *testing.T) {
	config := Config{Seed: 42, CellSize: 1000, InterestRadius: 1}
	templates := []Template{{ID: "static", FamilyID: "foundation", Weight: 1, MaxHP: 10}}
	manager := New(config, templates)
	manager.SetWorldRules(World{Generation: Generation{
		MinAsteroids: 12, MaxAsteroids: 12, PlacementMarginRatio: .08, MinimumSeparationRatio: .035,
		StaticWeight: 1,
	}}, nil)
	now := time.Unix(10, 0)
	manager.Reconcile([]movement.Point{{X: 500, Y: 500}}, now)
	before := relativeAnchors(manager)

	manager.SetWorldRules(World{Generation: Generation{
		MinAsteroids: 12, MaxAsteroids: 12, PlacementMarginRatio: .08, MinimumSeparationRatio: .035,
		BeltAsteroidRatio: .75, BeltLengthRatio: .72, BeltThicknessRatio: .10, StaticWeight: 1,
	}}, nil)
	change := manager.RematerializeActive(now.Add(time.Second))
	if len(change.Loaded) != 12 {
		t.Fatalf("rematerialized asteroids = %d, want 12", len(change.Loaded))
	}
	if reflect.DeepEqual(before, relativeAnchors(manager)) {
		t.Fatal("belt rule activation retained the previous field geometry")
	}
}

func TestBeltGeometryIsStableAcrossUnloadAndReload(t *testing.T) {
	config := Config{Seed: 42, CellSize: 1000, InterestRadius: 1, UnloadCooldown: time.Second}
	manager := New(config, []Template{{ID: "static", FamilyID: "foundation", Weight: 1, MaxHP: 10}})
	manager.SetWorldRules(World{Generation: Generation{
		MinAsteroids: 12, MaxAsteroids: 12, PlacementMarginRatio: .08, MinimumSeparationRatio: .035,
		BeltAsteroidRatio: .75, BeltLengthRatio: .72, BeltThicknessRatio: .10, StaticWeight: 1,
	}}, nil)
	now := time.Unix(10, 0)
	manager.Reconcile([]movement.Point{{X: 500, Y: 500}}, now)
	want := relativeAnchors(manager)
	manager.Reconcile(nil, now.Add(time.Second))
	manager.Reconcile(nil, now.Add(2*time.Second))
	if len(manager.Asteroids()) != 0 {
		t.Fatal("belt cell remained loaded after its cooldown")
	}
	manager.Reconcile([]movement.Point{{X: 500, Y: 500}}, now.Add(3*time.Second))
	if got := relativeAnchors(manager); !reflect.DeepEqual(got, want) {
		t.Fatalf("reloaded belt geometry changed:\n got %v\nwant %v", got, want)
	}
}

func TestRematerializeActiveReportsRemovedTemplates(t *testing.T) {
	manager := New(Config{Seed: 2, CellSize: 100, InterestRadius: 1}, []Template{{ID: "keep", MaxHP: 1}, {ID: "remove", MaxHP: 1}})
	manager.Reconcile([]movement.Point{{X: 50, Y: 50}}, time.Unix(1, 0))
	manager.SetTemplates([]Template{{ID: "keep", MaxHP: 1}})
	change := manager.RematerializeActive(time.Unix(2, 0))
	if len(change.Loaded) != 1 || len(change.Unloaded) != 1 || change.Unloaded[0].TemplateID != "remove" {
		t.Fatalf("rematerialization change = %+v", change)
	}
	if _, exists := manager.Asteroids()[change.Unloaded[0].ID]; exists {
		t.Fatal("removed template remained authoritative")
	}
}
