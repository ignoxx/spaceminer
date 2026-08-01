package simulation

import (
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate repository")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	config := DefaultConfig()
	config.ContentRoot = filepath.Join(root, "content", "src")
	config.AssetRoot = filepath.Join(root, "content", "assets")
	engine, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestExpeditionIsDeterministicAndUsesAcceleratedGameTime(t *testing.T) {
	engine := testEngine(t)
	scenario := Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Cautious, Seed: 42}
	first, err := engine.RunExpedition(scenario)
	if err != nil {
		t.Fatal(err)
	}
	second, err := engine.RunExpedition(scenario)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed produced different outcomes:\n%+v\n%+v", first, second)
	}
	if !first.Completed || first.Died || first.GameSeconds <= 0 || first.TravelSeconds <= 0 || first.CargoUnits == 0 || first.CreditsReturned == 0 {
		t.Fatalf("safe-belt expedition did not complete the loop: %+v", first)
	}
}

func TestCareerExercisesSellingAchievementsAndPurchases(t *testing.T) {
	engine := testEngine(t)
	career, err := engine.RunCareer(Progression, 77, 50)
	if err != nil {
		t.Fatal(err)
	}
	if career.Lifetime == 0 || len(career.Discoveries) < 5 || len(career.Achievements) < 5 || len(career.Ships) < 4 {
		t.Fatalf("career did not exercise progression loop: %+v", career)
	}
	if !slices.Contains(career.Achievements, "first_departure") || !slices.Contains(career.Achievements, "prototype_regular") {
		t.Fatalf("career missed authored progression milestones: %+v", career.Achievements)
	}
	if career.WallSeconds <= career.GameSeconds {
		t.Fatalf("career wall time %.1f did not include station service beyond %.1f expedition time", career.WallSeconds, career.GameSeconds)
	}
}

func TestGreedyCareerTakesProfitableStarterRunsBeforeRadiationRisks(t *testing.T) {
	engine := testEngine(t)
	career, err := engine.RunCareer(Greedy, 77, 10)
	if err != nil {
		t.Fatal(err)
	}
	if career.Lifetime == 0 || career.Deaths == 10 {
		t.Fatalf("greedy starter career was an unplayable guaranteed-death loop: %+v", career)
	}
}
