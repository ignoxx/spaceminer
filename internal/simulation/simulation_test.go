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
	if outcome.TargetDecisions == 0 || outcome.AverageVisibleOptions < 1 || outcome.AverageWellMatchedOptions < 1 {
		t.Fatalf("target-choice richness evidence missing: %+v", outcome)
	}
	if outcome.AverageSelectionDistance <= 0 || outcome.TargetApproachLegs == 0 || outcome.TargetApproachSeconds <= 0 || outcome.TargetApproachDistance <= 0 {
		t.Fatalf("target-approach friction evidence missing: %+v", outcome)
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

func TestCareerCarriesPartialStationRepairIntoNextDeparture(t *testing.T) {
	engine := testEngine(t)
	config := engine.config
	config.StationServiceDuration = 0
	shortTurnaround, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	career, err := shortTurnaround.RunCareer(Explorer, 77, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(career.Events) != 2 || career.Events[0].HullOnReturn <= 0 || career.Events[0].HullOnReturn >= shortTurnaround.ships[career.Events[0].ShipID].MaxHull {
		t.Fatalf("test career did not return with repairable damage: %+v", career.Events)
	}
	want := career.Events[0].HullOnReturn
	if math.Abs(career.Events[0].HullAfterService-want) > 1e-9 || math.Abs(career.Events[1].StartingHull-want) > 1e-9 {
		t.Fatalf("partial recovery was reset between expeditions: first=%+v second=%+v want=%v", career.Events[0], career.Events[1], want)
	}
	shortSummary := SummarizeCareers([]Career{career}, shortTurnaround.public.Ships)[0]
	if shortSummary.PartialHullDepartureRate == 0 || shortSummary.PartialPreparedHullRate == 0 {
		t.Fatalf("career summary hid partial repair: %+v", shortSummary)
	}

	defaultCareer, err := engine.RunCareer(Explorer, 77, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, full := defaultCareer.Events[1].StartingHull, engine.ships[defaultCareer.Events[1].ShipID].MaxHull; math.Abs(got-full) > 1e-9 {
		t.Fatalf("default station service did not fully repair: got=%v full=%v events=%+v", got, full, defaultCareer.Events)
	}
	if summary := SummarizeCareers([]Career{defaultCareer}, engine.public.Ships)[0]; summary.PartialHullDepartureRate != 0 || summary.PartialPreparedHullRate != 0 {
		t.Fatalf("default station service unexpectedly left partial hull: %+v", summary)
	}
}

func TestReportParametersDeclareTimeBoundaries(t *testing.T) {
	engine := testEngine(t)
	parameters := engine.ReportParameters()
	if parameters.MaxExpeditionSeconds != engine.config.MaxExpeditionDuration.Seconds() ||
		parameters.StationServiceSeconds != engine.config.StationServiceDuration.Seconds() ||
		parameters.MiningRangeScale != engine.config.MiningRangeScale {
		t.Fatalf("report omitted simulation time boundaries: %+v", parameters)
	}
}

func TestExperienceAuditUsesOwnerPlaytestCalibration(t *testing.T) {
	engine := testEngine(t)
	audit := engine.ExperienceAudit()
	if audit.PresentationMotionSimulated || !audit.AutomaticTargetApproach || audit.HumanApproachInputSimulated || len(audit.Warnings) != 0 {
		t.Fatalf("authored ships failed the static experience audit: %+v", audit)
	}
	if audit.MinimumComfortableSpeed != 120 || audit.MinimumComfortableRange != 250 {
		t.Fatalf("owner calibration was not declared: %+v", audit)
	}
	for _, ship := range audit.Ships {
		if ship.SecondsPer1000GU <= 0 || ship.ReferenceScreenCrossingSeconds <= 0 || ship.RangeShareOfScreenHeight <= 0 {
			t.Errorf("ship %q is missing understandable feel proxies: %+v", ship.ShipID, ship)
		}
	}
}

func TestMiningRangeSensitivityMeasuresApproachFriction(t *testing.T) {
	engine := testEngine(t)
	config := engine.config
	config.MiningRangeScale = .5
	shortRange, err := Load(config)
	if err != nil {
		t.Fatal(err)
	}
	scenario := Scenario{ShipID: "starter", BiomeID: "safe_belt", Policy: Opportunist, Seed: 42}
	baseline, err := engine.RunExpedition(scenario)
	if err != nil {
		t.Fatal(err)
	}
	short, err := shortRange.RunExpedition(scenario)
	if err != nil {
		t.Fatal(err)
	}
	if short.TargetApproachSeconds <= baseline.TargetApproachSeconds || short.InRangeTargetSelectionRate > baseline.InRangeTargetSelectionRate {
		t.Fatalf("shorter range did not expose greater approach friction: baseline=%+v short=%+v", baseline, short)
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

func TestContentionLabUsesSharedAuthoritativeAsteroid(t *testing.T) {
	engine := testEngine(t)
	report, err := engine.RunContentionLab(10)
	if err != nil {
		t.Fatal(err)
	}
	wantHomogeneous := len(engine.public.Ships) * len(engine.public.Asteroids) * 3
	wantPairs := len(engine.public.Ships) * (len(engine.public.Ships) - 1) / 2 * len(engine.public.Asteroids)
	if len(report.Homogeneous) != wantHomogeneous || len(report.MixedPairs) != wantPairs {
		t.Fatalf("contention matrix incomplete: homogeneous=%d/%d mixed=%d/%d", len(report.Homogeneous), wantHomogeneous, len(report.MixedPairs), wantPairs)
	}
	var solo, group *ContentionMatchup
	for index := range report.Homogeneous {
		matchup := &report.Homogeneous[index]
		if matchup.ShipIDs[0] != "starter" || matchup.TemplateID != "prototype-fragile-static" {
			continue
		}
		switch matchup.MinerCount {
		case 1:
			solo = matchup
		case 4:
			group = matchup
		}
	}
	if solo == nil || group == nil || solo.DepletionRate != 1 || group.DepletionRate != 1 {
		t.Fatalf("starter contention evidence missing: solo=%+v group=%+v", solo, group)
	}
	if group.SpeedupVersusSolo <= 3 || group.ParallelEfficiency <= .75 || group.MedianTopMinerShare > .35 {
		t.Fatalf("shared mining did not scale or distribute plausibly: %+v", *group)
	}
	if group.Participants[0].MeanCargoUnits*4 != float64(group.AsteroidHP) {
		t.Fatalf("shared cargo does not conserve asteroid HP: %+v", *group)
	}
}

func TestSensitivityComparisonUsesPairedOutcomeEvidence(t *testing.T) {
	baseline := []Outcome{
		{Scenario: Scenario{ShipID: "a", BiomeID: "belt", Policy: Cautious, Seed: 1}, Completed: true, ReachedTargetBiome: true, CreditsReturned: 10, CreditsPerRealMinute: 10, TotalExpeditionSeconds: 60, TargetDecisions: 1, AverageSelectionDistance: 100, TargetApproachLegs: 1, TargetApproachSeconds: 10},
		{Scenario: Scenario{ShipID: "a", BiomeID: "belt", Policy: Cautious, Seed: 2}, Died: true, CreditsPerRealMinute: 0, TotalExpeditionSeconds: 60, TargetDecisions: 1, AverageSelectionDistance: 100, TargetApproachLegs: 1, TargetApproachSeconds: 10},
	}
	variant := []Outcome{
		{Scenario: baseline[0].Scenario, Completed: true, ReachedTargetBiome: true, CreditsReturned: 20, CreditsPerRealMinute: 20, TotalExpeditionSeconds: 54, TargetDecisions: 1, AverageSelectionDistance: 80, InRangeTargetSelectionRate: 1, TargetApproachSeconds: 5},
		{Scenario: baseline[1].Scenario, Completed: true, ReachedTargetBiome: true, CreditsReturned: 20, CreditsPerRealMinute: 20, TotalExpeditionSeconds: 54, TargetDecisions: 1, AverageSelectionDistance: 80, InRangeTargetSelectionRate: 1, TargetApproachSeconds: 5},
	}
	report := CompareSensitivityVariant("test", "paired", ReportParameters{}, baseline, variant)
	if report.Evidence.MeanCreditsPerMinute != 20 || report.Delta.MeanCreditsPerMinutePercent != 300 || report.Delta.DeathRatePoints != -50 || report.Delta.ProductiveReturnRatePoints != 50 {
		t.Fatalf("paired sensitivity deltas are incorrect: %+v", report)
	}
	if len(report.Hotspots) != 1 || report.Hotspots[0].ProductiveRatePoints != 50 {
		t.Fatalf("scenario hotspot missing: %+v", report.Hotspots)
	}
	if math.Abs(report.Delta.MeanTargetSelectionDistancePercent+20) > 1e-9 || report.Delta.MeanInRangeTargetSelectionPoints != 100 || report.Delta.MeanTargetApproachSecondsPercent != -50 {
		t.Fatalf("paired approach-friction deltas are incorrect: %+v", report.Delta)
	}
}

func TestShipPerformanceFlagsEmpiricalDominance(t *testing.T) {
	summaries := []Summary{
		{ShipID: "a", BiomeID: "belt", Policy: Cautious, MedianCreditsPerRealMin: 20, ProductiveReturnRate: 1},
		{ShipID: "b", BiomeID: "belt", Policy: Cautious, MedianCreditsPerRealMin: 10, ProductiveReturnRate: .8, DeathRate: .1},
	}
	report := SummarizeShipPerformance(summaries)
	if len(report) != 2 || !slices.Contains(report[1].DominatedBy, "a") || len(report[0].DominatedBy) != 0 {
		t.Fatalf("dominance warning incorrect: %+v", report)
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

func TestCrowdCareersAreDeterministicAndShareDepletion(t *testing.T) {
	engine := testEngine(t)
	config := CrowdConfig{Policies: []Policy{Opportunist}, GroupSizes: []int{1, 3}, Runs: 2, Expeditions: 5}
	first, err := engine.RunCrowd(config)
	if err != nil {
		t.Fatalf("run crowd: %v", err)
	}
	second, err := engine.RunCrowd(config)
	if err != nil {
		t.Fatalf("rerun crowd: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("crowd report is not deterministic for identical seeds")
	}
	if len(first.Groups) != 2 || first.Groups[0].Pilots != 1 || first.Groups[1].Pilots != 3 {
		t.Fatalf("crowd groups = %+v", first.Groups)
	}
	solo, crowd := first.Groups[0], first.Groups[1]
	if solo.PreMinedTargetShare != 0 {
		t.Fatalf("solo world reports asteroids mined by others: %g", solo.PreMinedTargetShare)
	}
	if crowd.PreMinedTargetShare <= 0 {
		t.Fatal("crowded world never observed another pilot's partial mining")
	}
	for _, group := range first.Groups {
		if group.Expeditions != group.Pilots*config.Runs*config.Expeditions {
			t.Fatalf("group %d recorded %d expeditions, want %d", group.Pilots, group.Expeditions, group.Pilots*config.Runs*config.Expeditions)
		}
	}
}

func TestCampaignAsteroidOnlyAttributesRemovedHPToPilot(t *testing.T) {
	engine := &Engine{}
	campaign := newCampaignWorld(42, time.Unix(1_700_000_000, 0), 2)
	campaign.asteroids["shared"] = campaignAsteroid{HP: 99, LastPilot: 1}
	state := &runState{
		campaign: campaign,
		outcome:  Outcome{Scenario: Scenario{Pilot: 0}},
	}
	asteroid := &mining.Asteroid{ID: "shared", MaxHP: 100, HP: 99}

	engine.persistCampaignAsteroid(state, asteroid, 0)
	if got := campaign.asteroids[asteroid.ID].LastPilot; got != 1 {
		t.Fatalf("zero-HP step changed last pilot to %d, want 1", got)
	}

	asteroid.HP--
	engine.persistCampaignAsteroid(state, asteroid, 1)
	if got := campaign.asteroids[asteroid.ID].LastPilot; got != 0 {
		t.Fatalf("extracting step left last pilot at %d, want 0", got)
	}
}
