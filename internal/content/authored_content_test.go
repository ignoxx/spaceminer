package content

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
)

func loadAuthoredContent(t *testing.T) *Snapshot {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate authored content from test source")
	}
	repositoryRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	snapshot, err := Load(filepath.Join(repositoryRoot, "content", "src"), filepath.Join(repositoryRoot, "content", "assets"))
	if err != nil {
		t.Fatalf("load authored content: %v", err)
	}
	return snapshot
}

func TestAuthoredAsteroidRespawnCooldownDiscouragesStationLoops(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	want := map[string]bool{"foundation-static": false, "foundation-orbital": false}
	for _, asteroid := range snapshot.Public().Asteroids {
		if _, foundation := want[asteroid.ID]; !foundation {
			continue
		}
		want[asteroid.ID] = true
		if asteroid.RespawnSeconds < 1200 {
			t.Errorf("asteroid %q respawn_seconds = %g, want at least 1200", asteroid.ID, asteroid.RespawnSeconds)
		}
	}
	for id, found := range want {
		if !found {
			t.Errorf("foundation asteroid %q was not loaded", id)
		}
	}
}

func TestAuthoredPlaceholderTrancheExercisesHorizontalProgression(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	public := snapshot.Public()
	ships := make(map[string]Ship, len(public.Ships))
	for _, ship := range public.Ships {
		ships[ship.ID] = ship
	}
	starter, starterOK := ships["starter"]
	scout, scoutOK := ships["prototype_scout"]
	hauler, haulerOK := ships["prototype_hauler"]
	deepMiner, deepMinerOK := ships["prototype_deep_miner"]
	if !starterOK || !scoutOK || !haulerOK || !deepMinerOK {
		t.Fatalf("placeholder ship tranche is incomplete: %v", ships)
	}
	if scout.Speed <= starter.Speed || scout.CargoCapacity >= starter.CargoCapacity {
		t.Fatalf("scout tradeoff is not visible: starter=%+v scout=%+v", starter, scout)
	}
	if hauler.CargoCapacity <= starter.CargoCapacity || hauler.MiningRange >= starter.MiningRange || hauler.EnergyRegeneration >= starter.EnergyRegeneration {
		t.Fatalf("hauler tradeoff is not visible: starter=%+v hauler=%+v", starter, hauler)
	}
	if deepMiner.DrillStrength <= starter.DrillStrength || deepMiner.RadiationResistance <= starter.RadiationResistance || deepMiner.CargoCapacity >= hauler.CargoCapacity {
		t.Fatalf("deep miner tradeoff is not visible: starter=%+v deepMiner=%+v", starter, deepMiner)
	}
	for _, ship := range []Ship{scout, hauler, deepMiner} {
		if ship.CreditCost == 0 || ship.RequiredAchievementID == "" {
			t.Errorf("non-starter ship %q must require credits and an achievement", ship.ID)
		}
	}
	if len(public.Resources) < 5 || len(public.Achievements) < 5 {
		t.Fatalf("placeholder collection/progression is too small: resources=%d achievements=%d", len(public.Resources), len(public.Achievements))
	}
	minResistance, maxResistance := public.Asteroids[0].Resistance, public.Asteroids[0].Resistance
	for _, asteroid := range public.Asteroids[1:] {
		minResistance = min(minResistance, asteroid.Resistance)
		maxResistance = max(maxResistance, asteroid.Resistance)
	}
	if minResistance >= starter.DrillStrength || maxResistance <= starter.DrillStrength || maxResistance > deepMiner.DrillStrength {
		t.Fatalf("asteroid resistance does not exercise both starter inefficiency and deep-miner specialization: min=%g max=%g", minResistance, maxResistance)
	}
}

func TestAuthoredShipsMeetPlaytestedMovementComfortFloors(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	const minimumSpeed, minimumMiningRange = 120.0, 250.0
	for _, ship := range snapshot.Public().Ships {
		if ship.Speed < minimumSpeed {
			t.Errorf("ship %q speed = %g, below owner-playtested comfort floor %g", ship.ID, ship.Speed, minimumSpeed)
		}
		if ship.MiningRange < minimumMiningRange {
			t.Errorf("ship %q mining range = %g, below owner-playtested comfort floor %g", ship.ID, ship.MiningRange, minimumMiningRange)
		}
	}
}

func TestAuthoredMVPContentTargetsHaveMeaningfulCoverage(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	public := snapshot.Public()
	if len(public.Ships) < 8 || len(public.Ships) > 12 {
		t.Fatalf("authored MVP ship roster = %d, want 8–12", len(public.Ships))
	}
	if len(public.AsteroidFamilies) < 15 || len(public.AsteroidFamilies) > 25 {
		t.Fatalf("authored asteroid family roster = %d, want 15–25", len(public.AsteroidFamilies))
	}
	if len(public.Resources) < 20 {
		t.Fatalf("authored resource ecology = %d, want at least 20 credible discoveries", len(public.Resources))
	}
	if len(public.Achievements) < 20 {
		t.Fatalf("authored achievement track = %d, want at least 20 milestones", len(public.Achievements))
	}
	for _, ship := range public.Ships {
		if ship.ID != "starter" && len(ship.VisualVariations) < 2 {
			t.Errorf("ship %q has %d visual variations, want at least 2", ship.ID, len(ship.VisualVariations))
		}
	}
}

func TestAuthoredProvisionalShipsUseRoleSpecificArtAndPalettes(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	ships := make(map[string]Ship, len(snapshot.Public().Ships))
	for _, ship := range snapshot.Public().Ships {
		ships[ship.ID] = ship
	}
	wantVisual := map[string]string{
		"starter":              "images/ships/ship_024.png",
		"prototype_scout":      "images/ships/ship_023.png",
		"prototype_hauler":     "images/ships/ship_021.png",
		"prototype_deep_miner": "images/ships/ship_025.png",
	}
	for id, visual := range wantVisual {
		ship, ok := ships[id]
		if !ok {
			t.Errorf("provisional ship %q is missing", id)
			continue
		}
		if ship.Visual != visual {
			t.Errorf("provisional ship %q visual = %q, want %q", ship.ID, ship.Visual, visual)
		}
		if len(ship.VisualVariations) != 4 {
			t.Errorf("provisional ship %q visual variations = %d, want all 4 preserved prototype palettes", ship.ID, len(ship.VisualVariations))
		}
		if ship.DefaultVisualVariationID == "" {
			t.Errorf("provisional ship %q has no default visual variation", ship.ID)
		}
	}
}

func TestAuthoredMVPBiomesAreContiguousRadialBands(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	biomes := append([]Biome(nil), snapshot.Public().Biomes...)
	sort.Slice(biomes, func(i, j int) bool { return biomes[i].MinDistance < biomes[j].MinDistance })
	if len(biomes) != 8 {
		t.Fatalf("authored MVP biome count = %d, want 8 radial bands", len(biomes))
	}
	for i, biome := range biomes {
		if biome.ArcDegrees != 360 {
			t.Errorf("biome %q arc = %.0f, want 360 degrees", biome.ID, biome.ArcDegrees)
		}
		if i > 0 && biome.MinDistance != biomes[i-1].MaxDistance {
			t.Errorf("gap or overlap between %q and %q: %.0f != %.0f", biomes[i-1].ID, biome.ID, biomes[i-1].MaxDistance, biome.MinDistance)
		}
		if i > 0 && biome.Radiation < biomes[i-1].Radiation {
			t.Errorf("radiation decreases outward from %q to %q", biomes[i-1].ID, biome.ID)
		}
		if biome.MaxDistance-biome.MinDistance <= 1500 {
			t.Errorf("biome %q is too narrow for both 750 GU transition corridors", biome.ID)
		}
	}
}

func TestAuthoredMVPBiomesHaveDistinctPhysicalMiningDistributions(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	biomes := snapshot.Public().Biomes
	signatures := make(map[string]string, len(biomes))
	for _, biome := range biomes {
		if biome.MinAsteroids == 0 || biome.MaxAsteroids < biome.MinAsteroids || len(biome.TemplateWeights) < 2 {
			t.Fatalf("biome %q lacks a complete physical field distribution: %+v", biome.ID, biome)
		}
		signature := fmt.Sprint(biome.MinAsteroids, ":", biome.MaxAsteroids, ":", biome.TemplateWeights)
		if other := signatures[signature]; other != "" {
			t.Errorf("biomes %q and %q have identical density/template distributions", other, biome.ID)
		}
		signatures[signature] = biome.ID
	}
	biomes[0].TemplateWeights[0].Weight = -1
	if snapshot.Public().Biomes[0].TemplateWeights[0].Weight <= 0 {
		t.Fatal("public accessor exposed mutable biome template weights")
	}
}
