package content

import (
	"path/filepath"
	"runtime"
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

func TestAuthoredAsteroidRespawnCooldownIsProvisionalFiveMinutes(t *testing.T) {
	snapshot := loadAuthoredContent(t)
	want := map[string]bool{"foundation-static": false, "foundation-orbital": false}
	for _, asteroid := range snapshot.Public().Asteroids {
		if _, foundation := want[asteroid.ID]; !foundation {
			continue
		}
		want[asteroid.ID] = true
		if asteroid.RespawnSeconds != 300 {
			t.Errorf("asteroid %q respawn_seconds = %g, want provisional 300", asteroid.ID, asteroid.RespawnSeconds)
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
	if hauler.CargoCapacity <= starter.CargoCapacity || hauler.Speed >= starter.Speed {
		t.Fatalf("hauler tradeoff is not visible: starter=%+v hauler=%+v", starter, hauler)
	}
	if deepMiner.DrillStrength <= starter.DrillStrength || deepMiner.RadiationResistance <= starter.RadiationResistance || deepMiner.CargoCapacity >= starter.CargoCapacity {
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
