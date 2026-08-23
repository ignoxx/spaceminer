package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/ignoxx/spaceminer/internal/simulation"
)

func main() {
	config := simulation.DefaultConfig()
	var mode, format, shipFilter, biomeFilter, policyFilter, sensitivityFilter, pilotProfile, crowdSizes string
	var runs, expeditions, workers int
	flag.StringVar(&mode, "mode", "matrix", "simulation mode: matrix, career, lab, contention, crowd, or sensitivity")
	flag.StringVar(&format, "format", "text", "report format: text or json")
	flag.StringVar(&shipFilter, "ship", "all", "ship ID or all")
	flag.StringVar(&biomeFilter, "biome", "all", "biome ID or all")
	flag.StringVar(&policyFilter, "policy", "all", "policy name or all")
	flag.StringVar(&sensitivityFilter, "sensitivity-variant", "all", "sensitivity variant name, comma-separated names, or all")
	flag.StringVar(&crowdSizes, "pilots", "1,2,4,8", "comma-separated crowd group sizes (mode=crowd)")
	flag.IntVar(&runs, "runs", 30, "deterministic runs per matrix scenario, career policy, or lab matchup")
	flag.IntVar(&expeditions, "expeditions", 12, "expeditions per career")
	flag.IntVar(&workers, "workers", runtime.NumCPU(), "parallel simulation workers")
	flag.StringVar(&pilotProfile, "pilot", string(config.PilotProfile), "decision timing: mechanical, learned, or new")
	flag.Uint64Var(&config.Seed, "seed", config.Seed, "base deterministic seed")
	flag.DurationVar(&config.Step, "step", config.Step, "virtual simulation step")
	flag.DurationVar(&config.MaxExpeditionDuration, "max-expedition", config.MaxExpeditionDuration, "maximum virtual expedition duration")
	flag.DurationVar(&config.StationServiceDuration, "station-service", config.StationServiceDuration, "modeled station turnaround per career expedition")
	flag.Float64Var(&config.RadiationDamageScale, "radiation-scale", config.RadiationDamageScale, "hypothesis multiplier for authored radiation damage")
	flag.Float64Var(&config.MiningSpeedScale, "mining-speed-scale", config.MiningSpeedScale, "hypothesis multiplier for authored ship mining speed")
	flag.Float64Var(&config.MiningRangeScale, "mining-range-scale", config.MiningRangeScale, "hypothesis multiplier for authored ship mining range")
	flag.Float64Var(&config.ShipSpeedScale, "ship-speed-scale", config.ShipSpeedScale, "hypothesis multiplier for authored travel speed")
	flag.Float64Var(&config.CargoCapacityScale, "cargo-scale", config.CargoCapacityScale, "hypothesis multiplier for authored cargo capacity")
	flag.Float64Var(&config.EnergyDrainScale, "energy-drain-scale", config.EnergyDrainScale, "hypothesis multiplier for authored mining energy drain")
	flag.Float64Var(&config.EnergyRegenerationScale, "energy-regen-scale", config.EnergyRegenerationScale, "hypothesis multiplier for authored energy regeneration")
	flag.StringVar(&config.ContentRoot, "content", config.ContentRoot, "authored content root")
	flag.StringVar(&config.AssetRoot, "assets", config.AssetRoot, "content asset root")
	flag.Parse()
	if runs <= 0 || expeditions <= 0 || workers <= 0 {
		fatalf("runs, expeditions, and workers must be positive")
	}
	config.PilotProfile = simulation.PilotProfile(pilotProfile)
	engine, err := simulation.Load(config)
	if err != nil {
		fatalf("load simulator: %v", err)
	}
	policies, err := selectedPolicies(policyFilter)
	if err != nil {
		fatalf("%v", err)
	}
	switch mode {
	case "matrix":
		runMatrix(engine, config, shipFilter, biomeFilter, policies, runs, workers, format)
	case "career":
		runCareers(engine, config, policies, expeditions, runs, workers, format)
	case "crowd":
		runCrowd(engine, config, policies, crowdSizes, expeditions, runs, format)
	case "lab":
		runLab(engine, config, runs, format)
	case "contention":
		runContentionLab(engine, config, runs, format)
	case "sensitivity":
		runSensitivity(engine, config, shipFilter, biomeFilter, policies, sensitivityFilter, runs, workers, format)
	default:
		fatalf("unsupported mode %q", mode)
	}
}

func runCrowd(engine *simulation.Engine, config simulation.Config, policies []simulation.Policy, sizes string, expeditions, runs int, format string) {
	var groupSizes []int
	for _, value := range strings.Split(sizes, ",") {
		var size int
		if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &size); err != nil {
			fatalf("parse crowd group size %q: %v", value, err)
		}
		groupSizes = append(groupSizes, size)
	}
	report, err := engine.RunCrowd(simulation.CrowdConfig{
		Policies: policies, GroupSizes: groupSizes, Runs: runs, Expeditions: expeditions,
		IncludeObservations: format == "json",
	})
	if err != nil {
		fatalf("run crowd: %v", err)
	}
	if format == "json" {
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s runs=%d expeditions/pilot=%d policies=%s\n",
		config.Seed, config.Step, report.RunsPerGroup, report.ExpeditionsPerPilot,
		strings.Join(policyNames(report.Policies), ","))
	fmt.Println("\nShared-universe crowding (pilots alternate expeditions in one persistent field):")
	fmt.Printf("%6s %8s %9s %9s %9s %10s %10s %9s %8s %8s\n",
		"PILOTS", "EXPEDS", "SEARCH s", "VISITED", "DEPLETED", "PREMINED%", "CR/MIN", "PRODUCT%", "DEATH%", "REACH%")
	for _, group := range report.Groups {
		fmt.Printf("%6d %8d %9.2f %9.2f %9.2f %10.1f %10.1f %9.1f %8.1f %8.1f\n",
			group.Pilots, group.Expeditions, group.MeanSearchSeconds, group.MeanAsteroidsVisited,
			group.MeanAsteroidsDepleted, group.PreMinedTargetShare*100, group.MeanCreditsPerRealMinute,
			group.ProductiveReturnRate*100, group.DeathRate*100, group.BiomeReachRate*100)
	}
	largest := report.Groups[len(report.Groups)-1]
	if len(largest.ByPolicy) > 0 {
		fmt.Println("\nPer-policy slices inside the largest group:")
		fmt.Printf("%-13s %8s %9s %9s %10s %10s\n", "POLICY", "EXPEDS", "SEARCH s", "DEPLETED", "PREMINED%", "CR/MIN")
		for _, slice := range largest.ByPolicy {
			fmt.Printf("%-13s %8d %9.2f %9.2f %10.1f %10.1f\n",
				slice.Policy, slice.Expeditions, slice.MeanSearchSeconds, slice.MeanAsteroidsDepleted,
				slice.PreMinedTargetShare*100, slice.MeanCreditsPerRealMinute)
		}
	}
	if len(largest.BySlot) > 1 {
		fmt.Println("\nDeparture-order effect inside the largest group (slot 0 departs first each round):")
		fmt.Printf("%4s %8s %9s %10s %10s\n", "SLOT", "EXPEDS", "SEARCH s", "PREMINED%", "CR/MIN")
		for _, slice := range largest.BySlot {
			fmt.Printf("%4d %8d %9.2f %10.1f %10.1f\n",
				slice.Slot, slice.Expeditions, slice.MeanSearchSeconds,
				slice.PreMinedTargetShare*100, slice.MeanCreditsPerRealMinute)
		}
	}
}

func policyNames(policies []simulation.Policy) []string {
	names := make([]string, 0, len(policies))
	for _, policy := range policies {
		names = append(names, string(policy))
	}
	return names
}

func runContentionLab(engine *simulation.Engine, config simulation.Config, runs int, format string) {
	report, err := engine.RunContentionLab(runs)
	if err != nil {
		fatalf("run contention lab: %v", err)
	}
	if format == "json" {
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s runs=%d; %s\n", config.Seed, config.Step, runs, report.OrderModel)
	fmt.Println("\nFour identical miners on one shared asteroid:")
	fmt.Printf("%-23s %-27s %5s %8s %8s %8s %8s %8s %8s\n", "SHIP", "TEMPLATE", "DONE", "SECONDS", "SPEEDUP", "PAR.EFF", "TOP SHARE", "GINI", "ZERO")
	for _, value := range report.Homogeneous {
		if value.MinerCount != 4 {
			continue
		}
		fmt.Printf("%-23s %-27s %4.0f%% %8.1f %8.2f %7.0f%% %7.1f%% %8.3f %7.1f%%\n",
			value.ShipIDs[0], value.TemplateID, value.DepletionRate*100, value.MedianElapsedSeconds,
			value.SpeedupVersusSolo, value.ParallelEfficiency*100, value.MedianTopMinerShare*100,
			value.MeanCargoGini, value.ZeroRewardMinerRate*100)
	}
	pairs := append([]simulation.ContentionMatchup(nil), report.MixedPairs...)
	sort.Slice(pairs, func(i, j int) bool { return contentionSeverity(pairs[i]) > contentionSeverity(pairs[j]) })
	fmt.Println("\nTwenty mixed-ship matchups with the largest rate-share deviation or exclusion risk:")
	fmt.Printf("%-23s %-23s %-27s %7s %8s %12s %12s %8s\n", "SHIP A", "SHIP B", "TEMPLATE", "SECONDS", "A SHARE", "A EXPECTED", "B SHARE", "ZERO")
	for index, value := range pairs {
		if index == 20 {
			break
		}
		left, right := value.Participants[0], value.Participants[1]
		fmt.Printf("%-23s %-23s %-27s %7.1f %7.1f%% %11.1f%% %11.1f%% %7.1f%%\n",
			left.ShipID, right.ShipID, value.TemplateID, value.MedianElapsedSeconds,
			left.MeanCargoShare*100, left.ExpectedUncontestedShare*100, right.MeanCargoShare*100,
			value.ZeroRewardMinerRate*100)
	}
}

func contentionSeverity(value simulation.ContentionMatchup) float64 {
	severity := value.ZeroRewardMinerRate * 100
	for _, participant := range value.Participants {
		severity += abs(participant.MeanCargoShare-participant.ExpectedUncontestedShare) * 100
	}
	if value.DepletionRate < 1 {
		severity += (1 - value.DepletionRate) * 100
	}
	return severity
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func runMatrix(engine *simulation.Engine, config simulation.Config, shipFilter, biomeFilter string, policies []simulation.Policy, runs, workers int, format string) {
	scenarios := matrixScenarios(engine, config, shipFilter, biomeFilter, policies, runs)
	if len(scenarios) == 0 {
		fatalf("filters selected no matrix scenarios")
	}
	outcomes, err := runExpeditionsParallel(engine, scenarios, workers)
	if err != nil {
		fatalf("run matrix: %v", err)
	}
	summaries := simulation.Summarize(outcomes)
	report := simulation.MatrixReport{
		Parameters: engine.ReportParameters(), Summaries: summaries,
		Experience: engine.ExperienceAudit(),
		Asteroids:  simulation.SummarizeAsteroids(outcomes), Ships: engine.ShipAudits(),
		ShipPerformance: simulation.SummarizeShipPerformance(summaries),
	}
	if format == "json" {
		report.Outcomes = outcomes
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s pilot=%s radiation-scale=%g mining-speed-scale=%g mining-range-scale=%g ship-speed-scale=%g cargo-scale=%g energy-drain-scale=%g energy-regen-scale=%g\n",
		config.Seed, config.Step, config.PilotProfile, config.RadiationDamageScale, config.MiningSpeedScale,
		config.MiningRangeScale, config.ShipSpeedScale, config.CargoCapacityScale, config.EnergyDrainScale, config.EnergyRegenerationScale)
	fmt.Println("\nHuman-calibrated movement and mining comfort (presentation motion and human approach input are not simulated):")
	fmt.Printf("%-23s %6s %-13s %9s %7s %-12s %9s\n", "SHIP", "SPEED", "SPEED FEEL", "SCREEN", "RANGE", "RANGE FEEL", "RANGE/VIEW")
	for _, value := range report.Experience.Ships {
		fmt.Printf("%-23s %6.0f %-13s %8.2fs %7.0f %-12s %8.1f%%\n",
			value.ShipID, value.Speed, value.SpeedBand, value.ReferenceScreenCrossingSeconds,
			value.MiningRange, value.RangeBand, value.RangeShareOfScreenHeight*100)
	}
	for _, warning := range report.Experience.Warnings {
		fmt.Printf("WARNING: %s\n", warning)
	}
	fmt.Println()
	fmt.Printf("%-23s %-16s %-13s %5s %7s %7s %7s %8s %8s %8s %7s %7s %7s %7s %7s %7s %7s %7s %8s %7s %12s  %s\n", "SHIP", "BIOME", "POLICY", "RUNS", "DEATH", "DONE", "PRODUCT", "TOTAL", "TRAVEL", "MINING", "SEARCH", "APPR", "IN RNG", "RECOV", "STALL", "FIRST", "GAP90", "FILL", "CREDITS", "CPM", "RETURN S/N/E", "RADIATION")
	for _, value := range report.Summaries {
		fmt.Printf("%-23s %-16s %-13s %5d %6.1f%% %6.1f%% %6.1f%% %7.1fs %7.1fs %7.1fs %6.1fs %6.1fs %6.1f%% %6.1fs %7.1f %6.1fs %6.1fs %6.1f%% %8.1f %7.1f %3.0f/%3.0f/%3.0f%%  %s\n",
			value.ShipID, value.BiomeID, value.Policy, value.Runs, value.DeathRate*100, value.CompletionRate*100, value.ProductiveReturnRate*100,
			value.MedianGameSeconds, value.MedianTravelSeconds, value.MedianMiningSeconds, value.MedianSearchSeconds,
			value.MedianApproachSeconds, value.MedianInRangeSelectionRate*100, value.MedianEnergyRecovery, value.MedianEnergyStalls,
			value.MedianTimeToFirstResource, value.P90LongestRewardGap, value.MedianCargoFillPercent, value.MedianCredits, value.MedianCreditsPerRealMin,
			value.SafeReturnRate*100, value.NarrowReturnRate*100, value.EarlyReturnRate*100, value.RadiationAssessment)
	}
	fmt.Println("\nResistance and size evidence (all selected biomes/policies):")
	fmt.Printf("%-23s %-27s %4s %6s %7s %8s %8s %8s %8s %7s %7s %7s %7s %8s\n", "SHIP", "TEMPLATE", "HP", "RESIST", "RATE", "DEPL", "ABANDON", "MINE", "DEPLETE", "WAIT", "STALL", "MINED", "CARGO", "VALUE")
	for _, value := range report.Asteroids {
		fmt.Printf("%-23s %-27s %4d %6.1f %7.2f %7.1f%% %7.1f%% %7.1fs %7.1fs %7.1fs %7.1f %7.1f %7.1f %8.1f\n",
			value.ShipID, value.TemplateID, value.MaxHP, value.Resistance, value.MedianEffectiveSpeed,
			value.DepletionRate*100, value.AbandonmentRate*100, value.MedianMiningSeconds, value.MedianDepletionTime,
			value.MedianEnergyWait, value.MedianEnergyStalls, value.MedianHPRemoved, value.MedianCargoUnits, value.MedianCredits)
	}
	fmt.Println("\nEmpirical ship niches across selected biome/policy cells:")
	fmt.Printf("%-23s %5s %9s %9s %8s %8s %8s %8s  %s\n", "SHIP", "CELLS", "CPM P50", "NEAR BEST", "INCOME", "ARRIVAL", "REWARD", "REACH", "DOMINATED BY")
	for _, value := range report.ShipPerformance {
		fmt.Printf("%-23s %5d %9.1f %8.1f%% %8d %8d %8d %8d  %s\n", value.ShipID, value.ScenarioCells, value.MedianCreditsPerMinute,
			value.NearBestIncomeShare*100, value.IncomeWins, value.FastArrivalWins, value.FirstRewardWins, value.ReachWins, strings.Join(value.DominatedBy, ","))
	}
	fmt.Println("\nShip and route audit (authored inner-edge round trips):")
	fmt.Printf("%-23s %5s %5s %5s %5s %5s %5s %5s %5s %-18s %7s\n", "SHIP", "SPEED", "HOLD", "MINE", "DRILL", "RANGE", "BATT", "REGEN", "HULL", "INSURANCE", "INS.COST")
	for _, ship := range report.Ships {
		fmt.Printf("%-23s %5.0f %5d %5.1f %5.0f %5.0f %5.0f %5.1f %5.0f %-18s %7d\n",
			ship.ShipID, ship.Speed, ship.CargoCapacity, ship.MiningSpeed, ship.DrillStrength, ship.MiningRange,
			ship.BatteryCapacity, ship.EnergyRegeneration, ship.MaxHull, ship.InsuranceMode, ship.InsuranceCost)
		for _, route := range ship.BiomeTravel {
			fmt.Printf("  %-21s out=%6.1fs round=%6.1fs harmful=%6.1fs travel-damage=%6.1f comfortable=%-5v survivable=%v\n",
				route.BiomeID, route.OutboundSeconds, route.RoundTripSeconds, route.HarmfulTravelSeconds,
				route.RoundTripTravelHullDamage, route.Comfortable, route.TravelSurvivableWithoutMining)
		}
	}
}

func matrixScenarios(engine *simulation.Engine, config simulation.Config, shipFilter, biomeFilter string, policies []simulation.Policy, runs int) []simulation.Scenario {
	public := engine.Public()
	var scenarios []simulation.Scenario
	for _, ship := range public.Ships {
		if shipFilter != "all" && ship.ID != shipFilter {
			continue
		}
		for _, biome := range public.Biomes {
			if biomeFilter != "all" && biome.ID != biomeFilter {
				continue
			}
			for _, policy := range policies {
				for run := 0; run < runs; run++ {
					scenarios = append(scenarios, simulation.Scenario{
						ShipID: ship.ID, BiomeID: biome.ID, Policy: policy,
						Seed: simulation.ScenarioSeed(config.Seed, ship.ID, biome.ID, policy, run),
					})
				}
			}
		}
	}
	return scenarios
}

func runCareers(engine *simulation.Engine, config simulation.Config, policies []simulation.Policy, expeditions, runs, workers int, format string) {
	type careerJob struct {
		index  int
		policy simulation.Policy
		seed   uint64
	}
	jobs := make([]careerJob, 0, len(policies)*runs)
	for _, policy := range policies {
		for run := 0; run < runs; run++ {
			jobs = append(jobs, careerJob{index: len(jobs), policy: policy, seed: simulation.ScenarioSeed(config.Seed, "career", "all", policy, run)})
		}
	}
	careers := make([]simulation.Career, len(jobs))
	work := make(chan careerJob)
	errCh := make(chan error, len(jobs))
	var wg sync.WaitGroup
	for range min(workers, len(jobs)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range work {
				career, err := engine.RunCareer(job.policy, job.seed, expeditions)
				if err != nil {
					errCh <- fmt.Errorf("run %s career: %w", job.policy, err)
					continue
				}
				careers[job.index] = career
			}
		}()
	}
	for _, job := range jobs {
		work <- job
	}
	close(work)
	wg.Wait()
	close(errCh)
	if err := <-errCh; err != nil {
		fatalf("%v", err)
	}
	report := simulation.CareerReport{
		Parameters: engine.ReportParameters(),
		Summaries:  simulation.SummarizeCareers(careers, engine.Public().Ships),
	}
	if format == "json" {
		report.Careers = careers
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	for _, summary := range report.Summaries {
		fmt.Printf("\n%s — %d careers × %d expeditions; median %.1f wall min, %.0f lifetime credits (p10 %.0f / p90 %.0f), death %.1f%%, partial hull %.1f%%, %.1f trips/hour, %.1f ships, income %.1f→%.1f cr/min\n",
			strings.ToUpper(string(summary.Policy)), summary.Runs, summary.ExpeditionsPerRun, summary.MedianWallMinutes,
			summary.MedianLifetimeCredits, summary.P10LifetimeCredits, summary.P90LifetimeCredits,
			summary.DeathRatePerExpedition*100, summary.PartialHullDepartureRate*100, summary.MedianStationTripsPerHour, summary.MedianShipsOwned,
			summary.MedianEarlyCreditsPerMin, summary.MedianLateCreditsPerMin)
		for _, milestone := range summary.ShipMilestones {
			if milestone.UnlockRate > 0 || milestone.PurchaseRate > 0 {
				fmt.Printf("  %-23s unlock=%3.0f%% @%4.1f  afford=%3.0f%% @%4.1f  buy=%3.0f%% @%4.1f expeditions\n",
					milestone.ShipID, milestone.UnlockRate*100, milestone.MedianUnlockExpedition,
					milestone.AffordabilityRate*100, milestone.MedianAffordableExpedition,
					milestone.PurchaseRate*100, milestone.MedianPurchaseExpedition)
			}
		}
	}
}

func runLab(engine *simulation.Engine, config simulation.Config, runs int, format string) {
	report, err := engine.RunMiningLab(runs)
	if err != nil {
		fatalf("run mining lab: %v", err)
	}
	if format == "json" {
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s runs=%d\n", config.Seed, config.Step, runs)
	fmt.Printf("%-23s %-27s %4s %6s %6s %7s %8s %8s %7s %7s %8s %8s %8s\n", "SHIP", "TEMPLATE", "HP", "RESIST", "EFF", "RATE", "IDEAL", "DEPLETE", "WAIT", "STALL", "HOLD", "REMAIN", "VALUE")
	for _, value := range report.Matchups {
		fmt.Printf("%-23s %-27s %4d %6.1f %5.0f%% %7.2f %7.1fs %7.1fs %6.1fs %7.1f %8.0f %8d %8.0f\n",
			value.ShipID, value.TemplateID, value.AsteroidHP, value.Resistance, value.ResistanceEfficiency*100,
			value.EffectiveMiningSpeed, value.ContinuousDepletionSeconds, value.FullDepletion.MedianElapsedSeconds,
			value.FullDepletion.MedianEnergyWaitSeconds, value.FullDepletion.MedianEnergyStalls,
			value.AuthoredHold.MedianCargoUnits, value.AsteroidHPRemainingAtFullHold, value.FullDepletion.MeanCredits)
	}
	fmt.Println("\nBiome field evidence (production generator across deterministic world seeds):")
	fmt.Printf("%-20s %7s %12s %8s %8s %11s %11s %12s\n", "BIOME", "PER CELL", "CLIENT VIEW", "ORBITAL", "MEAN HP", "MEAN RESIST", "NEAREST", "EXP.VALUE")
	for _, value := range report.BiomeFields {
		fmt.Printf("%-20s %7.1f %12.1f %7.1f%% %8.1f %11.1f %11.0f %12.0f\n",
			value.BiomeID, value.MeanAsteroidsPerCell, value.MeanVisibleAsteroids, value.OrbitalRate*100,
			value.MeanHP, value.MeanResistance, value.MeanNearestNeighbor, value.MeanExpectedCreditsPerAsteroid)
	}
}

type sensitivityVariant struct {
	name, hypothesis string
	config           simulation.Config
}

func runSensitivity(engine *simulation.Engine, config simulation.Config, shipFilter, biomeFilter string, policies []simulation.Policy, sensitivityFilter string, runs, workers int, format string) {
	scenarios := matrixScenarios(engine, config, shipFilter, biomeFilter, policies, runs)
	if len(scenarios) == 0 {
		fatalf("filters selected no sensitivity scenarios")
	}
	baseline, err := runExpeditionsParallel(engine, scenarios, workers)
	if err != nil {
		fatalf("run sensitivity baseline: %v", err)
	}
	report := simulation.NewSensitivityReport(engine.ReportParameters(), runs, baseline)
	report.BaselineExperience = engine.ExperienceAudit()
	experiments, err := selectedSensitivityVariants(config, sensitivityFilter)
	if err != nil {
		fatalf("%v", err)
	}
	for _, experiment := range experiments {
		variantEngine, loadErr := simulation.Load(experiment.config)
		if loadErr != nil {
			fatalf("load sensitivity variant %s: %v", experiment.name, loadErr)
		}
		outcomes, runErr := runExpeditionsParallel(variantEngine, scenarios, workers)
		if runErr != nil {
			fatalf("run sensitivity variant %s: %v", experiment.name, runErr)
		}
		comparison := simulation.CompareSensitivityVariant(
			experiment.name, experiment.hypothesis, variantEngine.ReportParameters(), baseline, outcomes,
		)
		comparison.Experience = variantEngine.ExperienceAudit()
		report.Variants = append(report.Variants, comparison)
	}
	if format == "json" {
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("Paired sensitivity: %d cells × %d seeds = %d baseline outcomes\n", report.ScenarioCount, report.RunsPerScenario, report.Baseline.Runs)
	fmt.Printf("baseline mean/median income %.1f/%.1f cr/min, productive %.1f%%, death %.1f%%, expedition %.1fs, stationary energy wait %.2fs, target approach %.1fs, initially in range %.1f%%\n\n",
		report.Baseline.MeanCreditsPerMinute, report.Baseline.MedianCreditsPerMinute,
		report.Baseline.ProductiveReturnRate*100, report.Baseline.DeathRate*100,
		report.Baseline.MeanExpeditionSeconds, report.Baseline.MeanStationaryEnergyWait,
		report.Baseline.MeanTargetApproachSeconds, report.Baseline.MeanInRangeTargetSelectionRate*100)
	fmt.Printf("%-22s %9s %9s %10s %9s %9s %9s %9s %9s %9s\n", "VARIANT", "CPM", "CPM DELTA", "PRODUCT", "DEATH", "DURATION", "TRAVEL", "APPROACH", "IN RANGE", "WAIT")
	for _, value := range report.Variants {
		fmt.Printf("%-22s %9.1f %+8.1f%% %+9.1fpp %+8.1fpp %+8.1f%% %+8.1f%% %+8.1f%% %+8.1fpp %+8.2fs\n",
			value.Name, value.Evidence.MeanCreditsPerMinute, value.Delta.MeanCreditsPerMinutePercent,
			value.Delta.ProductiveReturnRatePoints, value.Delta.DeathRatePoints,
			value.Delta.MeanExpeditionSecondsPercent, value.Delta.MeanTravelSecondsPercent,
			value.Delta.MeanTargetApproachSecondsPercent, value.Delta.MeanInRangeTargetSelectionPoints,
			value.Delta.StationaryEnergyWaitSeconds)
		if len(value.Experience.Warnings) > 0 {
			fmt.Printf("  comfort warnings: %s\n", strings.Join(value.Experience.Warnings, "; "))
		}
		for index, hotspot := range value.Hotspots {
			if index == 3 {
				break
			}
			fmt.Printf("  %-20s %-18s %-13s CPM %+7.1f%% product %+6.1fpp death %+6.1fpp duration %+7.1f%%\n",
				hotspot.ShipID, hotspot.BiomeID, hotspot.Policy, hotspot.CreditsPerMinutePercent,
				hotspot.ProductiveRatePoints, hotspot.DeathRatePoints, hotspot.ExpeditionSecondsPercent)
		}
	}
}

func selectedSensitivityVariants(base simulation.Config, filter string) ([]sensitivityVariant, error) {
	variants := sensitivityVariants(base)
	if filter == "all" {
		return variants, nil
	}
	wanted := make(map[string]bool)
	for _, name := range strings.Split(filter, ",") {
		wanted[strings.TrimSpace(name)] = true
	}
	selected := make([]sensitivityVariant, 0, len(wanted))
	for _, variant := range variants {
		if wanted[variant.name] {
			selected = append(selected, variant)
			delete(wanted, variant.name)
		}
	}
	if len(wanted) > 0 {
		unknown := make([]string, 0, len(wanted))
		for name := range wanted {
			unknown = append(unknown, name)
		}
		sort.Strings(unknown)
		return nil, fmt.Errorf("unknown sensitivity variant %q", strings.Join(unknown, ","))
	}
	return selected, nil
}

func sensitivityVariants(base simulation.Config) []sensitivityVariant {
	variant := func(name, hypothesis string, mutate func(*simulation.Config)) sensitivityVariant {
		config := base
		mutate(&config)
		return sensitivityVariant{name: name, hypothesis: hypothesis, config: config}
	}
	return []sensitivityVariant{
		variant("speed_-10pct", "Slower flight tests travel and radiation fragility.", func(c *simulation.Config) { c.ShipSpeedScale *= .9 }),
		variant("speed_+10pct", "Faster flight tests whether travel suppresses the core mining loop.", func(c *simulation.Config) { c.ShipSpeedScale *= 1.1 }),
		variant("range_-20pct", "Shorter mining range tests close-approach friction and lost mining convenience.", func(c *simulation.Config) { c.MiningRangeScale *= .8 }),
		variant("range_+20pct", "Longer mining range tests whether stand-off convenience removes meaningful approach time.", func(c *simulation.Config) { c.MiningRangeScale *= 1.2 }),
		variant("cargo_-20pct", "Smaller holds expose station-trip and large-asteroid pressure.", func(c *simulation.Config) { c.CargoCapacityScale *= .8 }),
		variant("cargo_+20pct", "Larger holds test expedition extension and income response.", func(c *simulation.Config) { c.CargoCapacityScale *= 1.2 }),
		variant("mining_-10pct", "Lower extraction speed tests resistance and energy compounding.", func(c *simulation.Config) { c.MiningSpeedScale *= .9 }),
		variant("mining_+10pct", "Higher extraction speed tests whether mining pace dominates travel.", func(c *simulation.Config) { c.MiningSpeedScale *= 1.1 }),
		variant("drain_-20pct", "Lower mining drain tests the value of energy efficiency.", func(c *simulation.Config) { c.EnergyDrainScale *= .8 }),
		variant("drain_+20pct", "Higher mining drain tests downtime and forced-reposition fragility.", func(c *simulation.Config) { c.EnergyDrainScale *= 1.2 }),
		variant("regen_-20pct", "Lower regeneration tests recovery-window dependence.", func(c *simulation.Config) { c.EnergyRegenerationScale *= .8 }),
		variant("regen_+20pct", "Higher regeneration tests whether travel already erases energy pressure.", func(c *simulation.Config) { c.EnergyRegenerationScale *= 1.2 }),
		variant("radiation_-15pct", "Lower radiation tests whether underprepared temptation becomes broadly safe.", func(c *simulation.Config) { c.RadiationDamageScale *= .85 }),
		variant("radiation_+15pct", "Higher radiation tests return-margin and death-rate fragility.", func(c *simulation.Config) { c.RadiationDamageScale *= 1.15 }),
	}
}

func runExpeditionsParallel(engine *simulation.Engine, scenarios []simulation.Scenario, workers int) ([]simulation.Outcome, error) {
	type job struct {
		index    int
		scenario simulation.Scenario
	}
	outcomes := make([]simulation.Outcome, len(scenarios))
	work := make(chan job)
	errCh := make(chan error, len(scenarios))
	var wg sync.WaitGroup
	for range min(workers, len(scenarios)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range work {
				outcome, err := engine.RunExpedition(item.scenario)
				if err != nil {
					errCh <- fmt.Errorf("scenario %+v: %w", item.scenario, err)
					continue
				}
				outcomes[item.index] = outcome
			}
		}()
	}
	for index, scenario := range scenarios {
		work <- job{index: index, scenario: scenario}
	}
	close(work)
	wg.Wait()
	close(errCh)
	if err := <-errCh; err != nil {
		return nil, err
	}
	return outcomes, nil
}

func selectedPolicies(filter string) ([]simulation.Policy, error) {
	if filter == "all" {
		return append([]simulation.Policy(nil), simulation.Policies...), nil
	}
	values := strings.Split(filter, ",")
	selected := make([]simulation.Policy, 0, len(values))
	for _, value := range values {
		policy := simulation.Policy(strings.TrimSpace(value))
		found := false
		for _, candidate := range simulation.Policies {
			if policy == candidate {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown policy %q", value)
		}
		selected = append(selected, policy)
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i] < selected[j] })
	return selected, nil
}

func writeJSON(value any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		fatalf("write report: %v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
