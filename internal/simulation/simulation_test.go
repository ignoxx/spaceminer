package simulation

import (
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/server"
	"github.com/ignoxx/spaceminer/internal/worldcells"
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

func TestExpeditionReportsAuthoritativeMiningEvidence(t *testing.T) {
	engine := testEngine(t)
	outcome, err := engine.RunExpedition(Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Cautious, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.ExtractionAttempts == 0 || outcome.ExtractionHits != outcome.ExtractionAttempts || outcome.ExtractionMisses != 0 {
		t.Fatalf("current guaranteed extraction cadence was not reported: %+v", outcome)
	}
	if outcome.AsteroidHPRemoved != outcome.ExtractionHits || outcome.TimeToFirstResource <= 0 || len(outcome.Asteroids) == 0 {
		t.Fatalf("missing mining evidence: %+v", outcome)
	}
	var asteroidCredits uint64
	for _, asteroid := range outcome.Asteroids {
		if asteroid.EffectiveMiningSpeed <= 0 || asteroid.Resistance <= 0 {
			t.Fatalf("missing resistance evidence: %+v", asteroid)
		}
		asteroidCredits += asteroid.Credits
	}
	if asteroidCredits != outcome.CreditsReturned {
		t.Fatalf("per-asteroid value does not reconcile with returned value: asteroids=%d outcome=%d", asteroidCredits, outcome.CreditsReturned)
	}
	if outcome.ReturnReason != "cargo_target" || outcome.ReturnQuality != "safe" || outcome.CreditsPerRealMinute <= 0 {
		t.Fatalf("missing expedition return evidence: %+v", outcome)
	}
}

func TestCareerReportsUnlockAffordabilityAndExpeditionRhythm(t *testing.T) {
	engine := testEngine(t)
	career, err := engine.RunCareer(Progression, 77, 20)
	if err != nil {
		t.Fatal(err)
	}
	if career.StationTripsPerHour <= 0 || career.AverageExpeditionMinutes <= 0 {
		t.Fatalf("missing career rhythm: %+v", career)
	}
	if len(career.UnlockedAt) == 0 || len(career.AffordableAt) == 0 || len(career.PurchasedAt) == 0 {
		t.Fatalf("missing progression milestones: %+v", career)
	}
}

func TestTravelUsesAuthoritativePassiveEnergyRecovery(t *testing.T) {
	engine := testEngine(t)
	ship := engine.ships["starter"]
	world, biomes := server.SimulationWorldRules(engine.public)
	serverConfig := server.DefaultConfig()
	start := time.Unix(1_700_000_000, 0)
	state := &runState{
		now: start, started: start, ship: ship, world: world, biomes: biomes,
		cells:    worldcells.New(worldcells.Config{Seed: 1, CellSize: serverConfig.World.CellSize, InterestRadius: serverConfig.Interest.FarRadius, PrefetchMargin: serverConfig.World.PrefetchMargin, UnloadCooldown: serverConfig.World.UnloadCooldown}, server.SimulationWorldTemplates(engine.public)),
		movement: movement.State{Position: world.Station, Destination: world.Station, UpdatedAt: start},
		miner:    &mining.Player{Energy: 0, BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration, Hull: ship.MaxHull, MaxHull: ship.MaxHull},
		outcome:  Outcome{MinimumHull: ship.MaxHull},
	}
	state.cells.SetWorldRules(world, biomes)
	if !engine.travel(state, movement.Point{X: ship.Speed}) {
		t.Fatal("travel failed")
	}
	if state.miner.Energy <= 0 {
		t.Fatalf("travel did not recharge energy: %v", state.miner.Energy)
	}
}
