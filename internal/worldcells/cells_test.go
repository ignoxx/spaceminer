package worldcells

import (
	"fmt"
	"reflect"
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
