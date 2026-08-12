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
	var mode, format, shipFilter, biomeFilter, policyFilter, pilotProfile string
	var runs, expeditions, workers int
	flag.StringVar(&mode, "mode", "matrix", "simulation mode: matrix, career, or lab")
	flag.StringVar(&format, "format", "text", "report format: text or json")
	flag.StringVar(&shipFilter, "ship", "all", "ship ID or all")
	flag.StringVar(&biomeFilter, "biome", "all", "biome ID or all")
	flag.StringVar(&policyFilter, "policy", "all", "policy name or all")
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
	case "lab":
		runLab(engine, config, runs, format)
	default:
		fatalf("unsupported mode %q", mode)
	}
}

func runMatrix(engine *simulation.Engine, config simulation.Config, shipFilter, biomeFilter string, policies []simulation.Policy, runs, workers int, format string) {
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
					scenario := simulation.Scenario{ShipID: ship.ID, BiomeID: biome.ID, Policy: policy, Seed: simulation.ScenarioSeed(config.Seed, ship.ID, biome.ID, policy, run)}
					scenarios = append(scenarios, scenario)
				}
			}
		}
	}
	if len(scenarios) == 0 {
		fatalf("filters selected no matrix scenarios")
	}
	outcomes, err := runExpeditionsParallel(engine, scenarios, workers)
	if err != nil {
		fatalf("run matrix: %v", err)
	}
	report := simulation.MatrixReport{
		Parameters: engine.ReportParameters(),
		Summaries:  simulation.Summarize(outcomes), Asteroids: simulation.SummarizeAsteroids(outcomes), Ships: engine.ShipAudits(),
	}
	if format == "json" {
		report.Outcomes = outcomes
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s pilot=%s radiation-scale=%g mining-speed-scale=%g ship-speed-scale=%g cargo-scale=%g energy-drain-scale=%g energy-regen-scale=%g\n",
		config.Seed, config.Step, config.PilotProfile, config.RadiationDamageScale, config.MiningSpeedScale,
		config.ShipSpeedScale, config.CargoCapacityScale, config.EnergyDrainScale, config.EnergyRegenerationScale)
	fmt.Printf("%-23s %-16s %-13s %5s %7s %7s %7s %8s %8s %8s %7s %7s %7s %7s %7s %7s %8s %7s %12s  %s\n", "SHIP", "BIOME", "POLICY", "RUNS", "DEATH", "DONE", "PRODUCT", "TOTAL", "TRAVEL", "MINING", "SEARCH", "RECOV", "STALL", "FIRST", "GAP90", "FILL", "CREDITS", "CPM", "RETURN S/N/E", "RADIATION")
	for _, value := range report.Summaries {
		fmt.Printf("%-23s %-16s %-13s %5d %6.1f%% %6.1f%% %6.1f%% %7.1fs %7.1fs %7.1fs %6.1fs %6.1fs %7.1f %6.1fs %6.1fs %6.1f%% %8.1f %7.1f %3.0f/%3.0f/%3.0f%%  %s\n",
			value.ShipID, value.BiomeID, value.Policy, value.Runs, value.DeathRate*100, value.CompletionRate*100, value.ProductiveReturnRate*100,
			value.MedianGameSeconds, value.MedianTravelSeconds, value.MedianMiningSeconds, value.MedianSearchSeconds, value.MedianEnergyRecovery, value.MedianEnergyStalls,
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
		fmt.Printf("\n%s — %d careers × %d expeditions; median %.1f wall min, %.0f lifetime credits (p10 %.0f / p90 %.0f), death %.1f%%, %.1f trips/hour, %.1f ships, income %.1f→%.1f cr/min\n",
			strings.ToUpper(string(summary.Policy)), summary.Runs, summary.ExpeditionsPerRun, summary.MedianWallMinutes,
			summary.MedianLifetimeCredits, summary.P10LifetimeCredits, summary.P90LifetimeCredits,
			summary.DeathRatePerExpedition*100, summary.MedianStationTripsPerHour, summary.MedianShipsOwned,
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
