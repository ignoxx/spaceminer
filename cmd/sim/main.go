package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ignoxx/spaceminer/internal/simulation"
)

func main() {
	config := simulation.DefaultConfig()
	var mode, format, shipFilter, biomeFilter, policyFilter string
	var runs, expeditions int
	flag.StringVar(&mode, "mode", "matrix", "simulation mode: matrix or career")
	flag.StringVar(&format, "format", "text", "report format: text or json")
	flag.StringVar(&shipFilter, "ship", "all", "ship ID or all")
	flag.StringVar(&biomeFilter, "biome", "all", "biome ID or all")
	flag.StringVar(&policyFilter, "policy", "all", "policy name or all")
	flag.IntVar(&runs, "runs", 30, "deterministic runs per matrix scenario")
	flag.IntVar(&expeditions, "expeditions", 12, "expeditions per career")
	flag.Uint64Var(&config.Seed, "seed", config.Seed, "base deterministic seed")
	flag.DurationVar(&config.Step, "step", config.Step, "virtual simulation step")
	flag.DurationVar(&config.MaxExpeditionDuration, "max-expedition", config.MaxExpeditionDuration, "maximum virtual expedition duration")
	flag.DurationVar(&config.StationServiceDuration, "station-service", config.StationServiceDuration, "modeled station turnaround per career expedition")
	flag.Float64Var(&config.RadiationDamageScale, "radiation-scale", config.RadiationDamageScale, "hypothesis multiplier for authored radiation damage")
	flag.Float64Var(&config.MiningSpeedScale, "mining-speed-scale", config.MiningSpeedScale, "hypothesis multiplier for authored ship mining speed")
	flag.StringVar(&config.ContentRoot, "content", config.ContentRoot, "authored content root")
	flag.StringVar(&config.AssetRoot, "assets", config.AssetRoot, "content asset root")
	flag.Parse()
	if runs <= 0 || expeditions <= 0 {
		fatalf("runs and expeditions must be positive")
	}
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
		runMatrix(engine, config, shipFilter, biomeFilter, policies, runs, format)
	case "career":
		runCareers(engine, config.Seed, policies, expeditions, format)
	default:
		fatalf("unsupported mode %q", mode)
	}
}

func runMatrix(engine *simulation.Engine, config simulation.Config, shipFilter, biomeFilter string, policies []simulation.Policy, runs int, format string) {
	public := engine.Public()
	var outcomes []simulation.Outcome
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
					outcome, err := engine.RunExpedition(scenario)
					if err != nil {
						fatalf("run %+v: %v", scenario, err)
					}
					outcomes = append(outcomes, outcome)
				}
			}
		}
	}
	if len(outcomes) == 0 {
		fatalf("filters selected no matrix scenarios")
	}
	report := simulation.MatrixReport{
		Parameters: simulation.ReportParameters{
			Seed: config.Seed, StepMilliseconds: config.Step.Milliseconds(),
			RadiationDamageScale: config.RadiationDamageScale, MiningSpeedScale: config.MiningSpeedScale,
		},
		Summaries: simulation.Summarize(outcomes), Asteroids: simulation.SummarizeAsteroids(outcomes),
	}
	if format == "json" {
		report.Outcomes = outcomes
		writeJSON(report)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	fmt.Printf("seed=%d step=%s radiation-scale=%g mining-speed-scale=%g\n", config.Seed, config.Step, config.RadiationDamageScale, config.MiningSpeedScale)
	fmt.Printf("%-23s %-16s %-13s %5s %7s %7s %7s %8s %8s %8s %7s %7s %7s %8s %7s %12s  %s\n", "SHIP", "BIOME", "POLICY", "RUNS", "DEATH", "DONE", "PRODUCT", "TOTAL", "TRAVEL", "MINING", "FILL", "STALL", "FIRST", "CREDITS", "CPM", "RETURN S/N/E", "RADIATION")
	for _, value := range report.Summaries {
		fmt.Printf("%-23s %-16s %-13s %5d %6.1f%% %6.1f%% %6.1f%% %7.1fs %7.1fs %7.1fs %6.1f%% %7.1f %6.1fs %8.1f %7.1f %3.0f/%3.0f/%3.0f%%  %s\n",
			value.ShipID, value.BiomeID, value.Policy, value.Runs, value.DeathRate*100, value.CompletionRate*100, value.ProductiveReturnRate*100,
			value.MedianGameSeconds, value.MedianTravelSeconds, value.MedianMiningSeconds, value.MedianCargoFillPercent, value.MedianEnergyStalls,
			value.MedianTimeToFirstResource, value.MedianCredits, value.MedianCreditsPerRealMin,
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
}

func runCareers(engine *simulation.Engine, seed uint64, policies []simulation.Policy, expeditions int, format string) {
	careers := make([]simulation.Career, 0, len(policies))
	for index, policy := range policies {
		career, err := engine.RunCareer(policy, seed+uint64(index)*104729, expeditions)
		if err != nil {
			fatalf("run %s career: %v", policy, err)
		}
		careers = append(careers, career)
	}
	if format == "json" {
		writeJSON(careers)
		return
	}
	if format != "text" {
		fatalf("unsupported format %q", format)
	}
	for _, career := range careers {
		fmt.Printf("\n%s career — %.1f expedition minutes / %.1f wall minutes, %d credits, %d lifetime, %d deaths\n", strings.ToUpper(string(career.Policy)), career.GameSeconds/60, career.WallSeconds/60, career.Credits, career.Lifetime, career.Deaths)
		fmt.Printf("ships=%s discoveries=%s achievements=%s\n", strings.Join(career.Ships, ","), strings.Join(career.Discoveries, ","), strings.Join(career.Achievements, ","))
		for _, event := range career.Events {
			fmt.Printf("  #%02d %-22s %-16s %6.1fs +%4.0fs station earned=%-4d balance=%-4d died=%-5v achievements=%s purchases=%s\n",
				event.Expedition, event.ShipID, event.BiomeID, event.GameSeconds, event.StationSeconds, event.CreditsEarned, event.CreditBalance, event.Died,
				strings.Join(event.NewAchievements, ","), strings.Join(event.PurchasedShips, ","))
		}
	}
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
