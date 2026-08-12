package simulation

import (
	"math"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/persistence"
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

func TestMiningLabSeparatesResistanceEnergyAndHoldLimits(t *testing.T) {
	engine := testEngine(t)
	report, err := engine.RunMiningLab(5)
	if err != nil {
		t.Fatal(err)
	}
	var starterDense, lanceDense *MiningLabMatchup
	for index := range report.Matchups {
		matchup := &report.Matchups[index]
		if matchup.TemplateID != "prototype-dense-static" {
			continue
		}
		switch matchup.ShipID {
		case "starter":
			starterDense = matchup
		case "void_lance":
			lanceDense = matchup
		}
	}
	if starterDense == nil || lanceDense == nil {
		t.Fatal("dense matchup evidence missing")
	}
	if starterDense.ResistanceEfficiency >= lanceDense.ResistanceEfficiency || starterDense.FullDepletion.MedianElapsedSeconds <= lanceDense.FullDepletion.MedianElapsedSeconds {
		t.Fatalf("resistance distinction missing: starter=%+v lance=%+v", *starterDense, *lanceDense)
	}
	if starterDense.FullDepletion.CompletionRate != 1 || starterDense.FullDepletion.MedianEnergyStalls == 0 {
		t.Fatalf("weaker drill must still deplete with visible inefficiency: %+v", *starterDense)
	}
	if !starterDense.HoldFillsBeforeDepletion || starterDense.AuthoredHold.MedianCargoUnits != float64(engine.ships["starter"].CargoCapacity) {
		t.Fatalf("authored hold pressure missing: %+v", *starterDense)
	}
	if len(report.AsteroidValues) != len(engine.public.AsteroidFamilies)*len(engine.public.Asteroids) {
		t.Fatalf("loot family/size evidence incomplete: %d", len(report.AsteroidValues))
	}
	if len(report.BiomeFields) != len(engine.public.Biomes) {
		t.Fatalf("biome generator evidence incomplete: %d", len(report.BiomeFields))
	}
	for _, field := range report.BiomeFields {
		if field.BiomeID == "safe_belt" && math.Abs(field.MeanExpectedCreditsPerAsteroid-field.MeanHP) > 1e-9 {
			t.Fatalf("foundation-only safe belt value drifted from generated HP: %+v", field)
		}
	}
}

func TestSummaryExcludesUnrewardedRunsFromFirstRewardTiming(t *testing.T) {
	outcomes := []Outcome{
		{Scenario: Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Cautious}, GameSeconds: 10},
		{Scenario: Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Cautious}, GameSeconds: 10, TimeToFirstResource: 8},
	}
	summary := Summarize(outcomes)[0]
	if summary.RewardAcquisitionRate != .5 || summary.MedianTimeToFirstResource != 8 {
		t.Fatalf("unrewarded run biased first-reward evidence: %+v", summary)
	}
}

func TestCareerPurchasesAtMostOneShipPerStationVisit(t *testing.T) {
	engine := testEngine(t)
	career, err := engine.RunCareer(Cautious, 77, 40)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range career.Events {
		if len(event.PurchasedShips) > 1 {
			t.Fatalf("station visit purchased an unrealistic batch: %+v", event)
		}
	}
	for _, event := range career.Events {
		if event.ExtractedCargoUnits >= 100 && !slices.Contains(career.Achievements, "heavy_haul") {
			t.Fatalf("largest-haul production statistic did not unlock its achievement: %+v", career)
		}
	}
}

func TestCareerRecordsAuthoritativeCargoProgressionStatistics(t *testing.T) {
	account := persistence.Account{}
	recordCareerExpedition(&account, Outcome{CargoUnitsExtracted: 125, GameSeconds: 30, Distance: 500, FurthestDistance: 300})
	recordCareerExpedition(&account, Outcome{CargoUnitsExtracted: 25, GameSeconds: 10, Distance: 100, FurthestDistance: 50})
	if account.Statistics.Expeditions != 2 || account.Statistics.CargoUnits != 150 || account.Statistics.LargestCargoHaul != 125 {
		t.Fatalf("career statistics drifted from production facts: %+v", account.Statistics)
	}
}

func TestPilotProfilesExposeDecisionTimeAsAssumption(t *testing.T) {
	engine := testEngine(t)
	config := engine.config
	config.PilotProfile = LearnedPilot
	learned, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := learned.RunExpedition(Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Cautious, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.DecisionSeconds <= 0 || outcome.DecisionCount < 3 {
		t.Fatalf("learned pilot decision evidence missing: %+v", outcome)
	}
}

func TestExpeditionReportsReachedBiomeHullAndExclusiveTravelPhases(t *testing.T) {
	engine := testEngine(t)
	outcome, err := engine.RunExpedition(Scenario{ShipID: "starter", BiomeID: "crystal_reach", Policy: Cautious, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.ReachedTargetBiome || outcome.TimeToTargetBiome <= 0 || outcome.HullOnTargetBiomeArrival <= 0 || outcome.HullOnReturn <= 0 {
		t.Fatalf("biome arrival/return evidence missing: %+v", outcome)
	}
	classified := outcome.OutboundTravelSeconds + outcome.RepositionTravelSeconds + outcome.ReturnTravelSeconds
	if math.Abs(classified-outcome.TravelSeconds) > 1e-6 {
		t.Fatalf("travel phases overlap or omit time: classified=%v total=%v", classified, outcome.TravelSeconds)
	}

	underprepared, err := engine.RunExpedition(Scenario{ShipID: "starter", BiomeID: "eventide_halo", Policy: Cautious, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if underprepared.ReachedTargetBiome || underprepared.ReturnReason != "radiation_margin" {
		t.Fatalf("requested biome was incorrectly reported as reached: %+v", underprepared)
	}
}

func TestTargetSelectionCannotUsePrefetchedUndisclosedAsteroid(t *testing.T) {
	engine := testEngine(t)
	ship := engine.ships["starter"]
	world, biomes := server.SimulationWorldRules(engine.public)
	serverConfig := server.DefaultConfig()
	start := time.Unix(1_700_000_000, 0)
	state := &runState{
		now: start, started: start, ship: ship, policy: Cautious, world: world, biomes: biomes,
		cells: worldcells.New(worldcells.Config{
			Seed: 1, CellSize: serverConfig.World.CellSize, InterestRadius: serverConfig.Interest.FarRadius,
			PrefetchMargin: serverConfig.World.PrefetchMargin, UnloadCooldown: serverConfig.World.UnloadCooldown,
		}, server.SimulationWorldTemplates(engine.public)),
		movement: movement.State{Position: world.Station}, visibleRadius: serverConfig.Interest.FarRadius,
		targetBiome: engine.public.Biomes[0], outcome: Outcome{MinimumHull: ship.MaxHull},
	}
	state.cells.SetWorldRules(world, biomes)
	state.cells.Asteroids()["prefetched"] = &mining.Asteroid{
		ID: "prefetched", BiomeID: state.targetBiome.ID, HP: 1, MaxHP: 1,
		Position: movement.Point{X: world.Station.X + serverConfig.Interest.FarRadius + 1},
	}
	if got := engine.chooseAsteroid(state); got != nil {
		t.Fatalf("selected undisclosed asteroid beyond interest radius: %+v", got)
	}
}

func TestShipAuditExposesRouteAndInsuranceImplications(t *testing.T) {
	engine := testEngine(t)
	audits := engine.ShipAudits()
	if len(audits) != len(engine.public.Ships) {
		t.Fatalf("ship audits = %d, want %d", len(audits), len(engine.public.Ships))
	}
	var starter, lance *ShipAudit
	for index := range audits {
		switch audits[index].ShipID {
		case "starter":
			starter = &audits[index]
		case "void_lance":
			lance = &audits[index]
		}
	}
	if starter == nil || lance == nil {
		t.Fatal("starter or void lance audit missing")
	}
	if !starter.FirstLossRecovered || starter.InsuranceCost != 0 || !lance.FirstLossRecovered || lance.InsuranceCost == 0 {
		t.Fatalf("insurance implications missing: starter=%+v lance=%+v", *starter, *lance)
	}
	var starterEventide, lanceEventide ShipBiomeTravel
	for _, route := range starter.BiomeTravel {
		if route.BiomeID == "eventide_halo" {
			starterEventide = route
		}
	}
	for _, route := range lance.BiomeTravel {
		if route.BiomeID == "eventide_halo" {
			lanceEventide = route
		}
	}
	if starterEventide.Comfortable || starterEventide.TravelSurvivableWithoutMining || !lanceEventide.Comfortable || !lanceEventide.TravelSurvivableWithoutMining {
		t.Fatalf("route implications incorrect: starter=%+v lance=%+v", starterEventide, lanceEventide)
	}
}
