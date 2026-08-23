package simulation

import (
	"math"
	"sort"
)

// SensitivityReport uses paired scenarios and deterministic seeds to show
// which player outcomes are fragile when one authored balance axis moves.
// Variant simulations still execute the production movement, mining,
// radiation, and world-generation rules through Engine.RunExpedition.
type SensitivityReport struct {
	BaselineParameters ReportParameters           `json:"baseline_parameters"`
	BaselineExperience ExperienceAudit            `json:"baseline_experience_audit"`
	RunsPerScenario    int                        `json:"runs_per_scenario"`
	ScenarioCount      int                        `json:"scenario_count"`
	Baseline           SensitivityEvidence        `json:"baseline"`
	BaselineShips      []ShipPerformanceAudit     `json:"baseline_ship_performance"`
	Variants           []SensitivityVariantReport `json:"variants"`
}

type SensitivityVariantReport struct {
	Name       string                 `json:"name"`
	Hypothesis string                 `json:"hypothesis"`
	Parameters ReportParameters       `json:"parameters"`
	Evidence   SensitivityEvidence    `json:"evidence"`
	Delta      SensitivityDelta       `json:"delta_from_baseline"`
	ByShip     []SensitivitySlice     `json:"by_ship"`
	ByBiome    []SensitivitySlice     `json:"by_biome"`
	ByPolicy   []SensitivitySlice     `json:"by_policy"`
	Hotspots   []SensitivityHotspot   `json:"largest_scenario_changes"`
	Ships      []ShipPerformanceAudit `json:"ship_performance"`
	Experience ExperienceAudit        `json:"experience_audit"`
}

type SensitivityEvidence struct {
	Runs                           int     `json:"runs"`
	CompletionRate                 float64 `json:"completion_rate"`
	ProductiveReturnRate           float64 `json:"productive_return_rate"`
	TargetBiomeReachRate           float64 `json:"target_biome_reach_rate"`
	DeathRate                      float64 `json:"death_rate"`
	MeanCreditsPerMinute           float64 `json:"mean_credits_per_real_minute"`
	MedianCreditsPerMinute         float64 `json:"median_credits_per_real_minute"`
	P10CreditsPerMinute            float64 `json:"p10_credits_per_real_minute"`
	P90CreditsPerMinute            float64 `json:"p90_credits_per_real_minute"`
	MeanExpeditionSeconds          float64 `json:"mean_total_expedition_seconds"`
	MedianExpeditionSeconds        float64 `json:"median_total_expedition_seconds"`
	P10ExpeditionSeconds           float64 `json:"p10_total_expedition_seconds"`
	P90ExpeditionSeconds           float64 `json:"p90_total_expedition_seconds"`
	MeanCredits                    float64 `json:"mean_credits"`
	MeanCargoFillPercent           float64 `json:"mean_cargo_fill_percent"`
	MeanTravelSeconds              float64 `json:"mean_travel_seconds"`
	MeanMiningSeconds              float64 `json:"mean_mining_seconds"`
	MeanStationaryEnergyWait       float64 `json:"mean_stationary_energy_wait_seconds"`
	MeanTotalEnergyRecovery        float64 `json:"mean_total_energy_recovery_seconds"`
	MeanEnergyStalls               float64 `json:"mean_energy_stalls"`
	MeanHullLost                   float64 `json:"mean_hull_lost"`
	MeanCargoUnitsLost             float64 `json:"mean_cargo_units_lost"`
	MeanCargoUnitsWastedFullHold   float64 `json:"mean_cargo_units_wasted_full_hold"`
	MeanAsteroidHPLeftFullHold     float64 `json:"mean_asteroid_hp_left_when_hold_filled"`
	MeanTargetSelectionDistance    float64 `json:"mean_target_selection_distance"`
	MeanInRangeTargetSelectionRate float64 `json:"mean_in_range_target_selection_rate"`
	MeanTargetApproachLegs         float64 `json:"mean_target_approach_legs"`
	MeanTargetApproachSeconds      float64 `json:"mean_target_approach_seconds"`
}

type SensitivityDelta struct {
	CompletionRatePoints               float64 `json:"completion_rate_points"`
	ProductiveReturnRatePoints         float64 `json:"productive_return_rate_points"`
	TargetBiomeReachRatePoints         float64 `json:"target_biome_reach_rate_points"`
	DeathRatePoints                    float64 `json:"death_rate_points"`
	MeanCreditsPerMinutePercent        float64 `json:"mean_credits_per_minute_percent"`
	MedianCreditsPerMinutePercent      float64 `json:"median_credits_per_minute_percent"`
	MeanExpeditionSecondsPercent       float64 `json:"mean_expedition_seconds_percent"`
	MeanCreditsPercent                 float64 `json:"mean_credits_percent"`
	MeanCargoFillPercentPoints         float64 `json:"mean_cargo_fill_percent_points"`
	MeanTravelSecondsPercent           float64 `json:"mean_travel_seconds_percent"`
	MeanMiningSecondsPercent           float64 `json:"mean_mining_seconds_percent"`
	StationaryEnergyWaitSeconds        float64 `json:"stationary_energy_wait_seconds"`
	TotalEnergyRecoverySeconds         float64 `json:"total_energy_recovery_seconds"`
	MeanEnergyStalls                   float64 `json:"mean_energy_stalls"`
	MeanHullLost                       float64 `json:"mean_hull_lost"`
	MeanCargoUnitsLost                 float64 `json:"mean_cargo_units_lost"`
	MeanCargoUnitsWastedFullHold       float64 `json:"mean_cargo_units_wasted_full_hold"`
	MeanAsteroidHPLeftFullHold         float64 `json:"mean_asteroid_hp_left_when_hold_filled"`
	MeanTargetSelectionDistancePercent float64 `json:"mean_target_selection_distance_percent"`
	MeanInRangeTargetSelectionPoints   float64 `json:"mean_in_range_target_selection_rate_points"`
	MeanTargetApproachLegs             float64 `json:"mean_target_approach_legs"`
	MeanTargetApproachSecondsPercent   float64 `json:"mean_target_approach_seconds_percent"`
}

type SensitivitySlice struct {
	ID                       string  `json:"id"`
	Runs                     int     `json:"runs"`
	BaselineCreditsPerMinute float64 `json:"baseline_mean_credits_per_minute"`
	VariantCreditsPerMinute  float64 `json:"variant_mean_credits_per_minute"`
	CreditsPerMinutePercent  float64 `json:"credits_per_minute_percent"`
	ProductiveRatePoints     float64 `json:"productive_return_rate_points"`
	DeathRatePoints          float64 `json:"death_rate_points"`
	ExpeditionSecondsPercent float64 `json:"expedition_seconds_percent"`
}

type SensitivityHotspot struct {
	ShipID                   string  `json:"ship_id"`
	BiomeID                  string  `json:"biome_id"`
	Policy                   Policy  `json:"policy"`
	BaselineCreditsPerMinute float64 `json:"baseline_median_credits_per_minute"`
	VariantCreditsPerMinute  float64 `json:"variant_median_credits_per_minute"`
	CreditsPerMinutePercent  float64 `json:"credits_per_minute_percent"`
	ProductiveRatePoints     float64 `json:"productive_return_rate_points"`
	DeathRatePoints          float64 `json:"death_rate_points"`
	ExpeditionSecondsPercent float64 `json:"expedition_seconds_percent"`
	NewlyProductive          bool    `json:"newly_productive"`
	LostProductivity         bool    `json:"lost_productivity"`
	severity                 float64
}

func NewSensitivityReport(parameters ReportParameters, runsPerScenario int, baseline []Outcome) SensitivityReport {
	summaries := Summarize(baseline)
	return SensitivityReport{
		BaselineParameters: parameters,
		RunsPerScenario:    runsPerScenario,
		ScenarioCount:      len(summaries),
		Baseline:           summarizeSensitivityEvidence(baseline),
		BaselineShips:      SummarizeShipPerformance(summaries),
	}
}

func CompareSensitivityVariant(name, hypothesis string, parameters ReportParameters, baseline, variant []Outcome) SensitivityVariantReport {
	baselineEvidence := summarizeSensitivityEvidence(baseline)
	variantEvidence := summarizeSensitivityEvidence(variant)
	variantSummaries := Summarize(variant)
	return SensitivityVariantReport{
		Name: name, Hypothesis: hypothesis, Parameters: parameters,
		Evidence: variantEvidence, Delta: sensitivityDelta(baselineEvidence, variantEvidence),
		ByShip:   compareSensitivityGroups(baseline, variant, func(outcome Outcome) string { return outcome.Scenario.ShipID }),
		ByBiome:  compareSensitivityGroups(baseline, variant, func(outcome Outcome) string { return outcome.Scenario.BiomeID }),
		ByPolicy: compareSensitivityGroups(baseline, variant, func(outcome Outcome) string { return string(outcome.Scenario.Policy) }),
		Hotspots: sensitivityHotspots(Summarize(baseline), variantSummaries, 20),
		Ships:    SummarizeShipPerformance(variantSummaries),
	}
}

func summarizeSensitivityEvidence(outcomes []Outcome) SensitivityEvidence {
	evidence := SensitivityEvidence{Runs: len(outcomes)}
	if len(outcomes) == 0 {
		return evidence
	}
	var completed, productive, reached, deaths int
	creditsPerMinute := make([]float64, 0, len(outcomes))
	expeditionSeconds := make([]float64, 0, len(outcomes))
	var credits, cargoFill, travel, mined, wait, recovery, stalls, hullLost, cargoLost, cargoWasted, hpLeftFull []float64
	var selectionDistance, inRangeSelection, approachLegs, approachSeconds []float64
	for _, outcome := range outcomes {
		if outcome.Completed {
			completed++
		}
		if outcome.Completed && outcome.CreditsReturned > 0 {
			productive++
		}
		if outcome.ReachedTargetBiome {
			reached++
		}
		if outcome.Died {
			deaths++
		}
		creditsPerMinute = append(creditsPerMinute, outcome.CreditsPerRealMinute)
		expeditionSeconds = append(expeditionSeconds, outcome.TotalExpeditionSeconds)
		credits = append(credits, float64(outcome.CreditsReturned))
		cargoFill = append(cargoFill, outcome.CargoFillPercent)
		travel, mined = append(travel, outcome.TravelSeconds), append(mined, outcome.MiningSeconds)
		wait, recovery = append(wait, outcome.EnergyWaitSeconds), append(recovery, outcome.EnergyRecoverySeconds)
		stalls, hullLost = append(stalls, float64(outcome.EnergyStalls)), append(hullLost, outcome.HullLost)
		cargoLost, cargoWasted = append(cargoLost, float64(outcome.CargoUnitsLost)), append(cargoWasted, float64(outcome.CargoUnitsWasted))
		hpLeftFull = append(hpLeftFull, float64(outcome.AsteroidHPLeftAtFullHold))
		if outcome.TargetDecisions > 0 {
			selectionDistance = append(selectionDistance, outcome.AverageSelectionDistance)
			inRangeSelection = append(inRangeSelection, outcome.InRangeTargetSelectionRate)
		}
		approachLegs = append(approachLegs, float64(outcome.TargetApproachLegs))
		approachSeconds = append(approachSeconds, outcome.TargetApproachSeconds)
	}
	runs := float64(len(outcomes))
	evidence.CompletionRate, evidence.ProductiveReturnRate = float64(completed)/runs, float64(productive)/runs
	evidence.TargetBiomeReachRate, evidence.DeathRate = float64(reached)/runs, float64(deaths)/runs
	evidence.MeanCreditsPerMinute, evidence.MedianCreditsPerMinute = mean(creditsPerMinute), quantile(creditsPerMinute, .5)
	evidence.P10CreditsPerMinute, evidence.P90CreditsPerMinute = quantile(creditsPerMinute, .1), quantile(creditsPerMinute, .9)
	evidence.MeanExpeditionSeconds, evidence.MedianExpeditionSeconds = mean(expeditionSeconds), quantile(expeditionSeconds, .5)
	evidence.P10ExpeditionSeconds, evidence.P90ExpeditionSeconds = quantile(expeditionSeconds, .1), quantile(expeditionSeconds, .9)
	evidence.MeanCredits, evidence.MeanCargoFillPercent = mean(credits), mean(cargoFill)
	evidence.MeanTravelSeconds, evidence.MeanMiningSeconds = mean(travel), mean(mined)
	evidence.MeanStationaryEnergyWait, evidence.MeanTotalEnergyRecovery = mean(wait), mean(recovery)
	evidence.MeanEnergyStalls, evidence.MeanHullLost = mean(stalls), mean(hullLost)
	evidence.MeanCargoUnitsLost, evidence.MeanCargoUnitsWastedFullHold = mean(cargoLost), mean(cargoWasted)
	evidence.MeanAsteroidHPLeftFullHold = mean(hpLeftFull)
	evidence.MeanTargetSelectionDistance = mean(selectionDistance)
	evidence.MeanInRangeTargetSelectionRate = mean(inRangeSelection)
	evidence.MeanTargetApproachLegs = mean(approachLegs)
	evidence.MeanTargetApproachSeconds = mean(approachSeconds)
	return evidence
}

func sensitivityDelta(baseline, variant SensitivityEvidence) SensitivityDelta {
	return SensitivityDelta{
		CompletionRatePoints:               baselinePoints(variant.CompletionRate, baseline.CompletionRate),
		ProductiveReturnRatePoints:         baselinePoints(variant.ProductiveReturnRate, baseline.ProductiveReturnRate),
		TargetBiomeReachRatePoints:         baselinePoints(variant.TargetBiomeReachRate, baseline.TargetBiomeReachRate),
		DeathRatePoints:                    baselinePoints(variant.DeathRate, baseline.DeathRate),
		MeanCreditsPerMinutePercent:        relativePercent(variant.MeanCreditsPerMinute, baseline.MeanCreditsPerMinute),
		MedianCreditsPerMinutePercent:      relativePercent(variant.MedianCreditsPerMinute, baseline.MedianCreditsPerMinute),
		MeanExpeditionSecondsPercent:       relativePercent(variant.MeanExpeditionSeconds, baseline.MeanExpeditionSeconds),
		MeanCreditsPercent:                 relativePercent(variant.MeanCredits, baseline.MeanCredits),
		MeanCargoFillPercentPoints:         variant.MeanCargoFillPercent - baseline.MeanCargoFillPercent,
		MeanTravelSecondsPercent:           relativePercent(variant.MeanTravelSeconds, baseline.MeanTravelSeconds),
		MeanMiningSecondsPercent:           relativePercent(variant.MeanMiningSeconds, baseline.MeanMiningSeconds),
		StationaryEnergyWaitSeconds:        variant.MeanStationaryEnergyWait - baseline.MeanStationaryEnergyWait,
		TotalEnergyRecoverySeconds:         variant.MeanTotalEnergyRecovery - baseline.MeanTotalEnergyRecovery,
		MeanEnergyStalls:                   variant.MeanEnergyStalls - baseline.MeanEnergyStalls,
		MeanHullLost:                       variant.MeanHullLost - baseline.MeanHullLost,
		MeanCargoUnitsLost:                 variant.MeanCargoUnitsLost - baseline.MeanCargoUnitsLost,
		MeanCargoUnitsWastedFullHold:       variant.MeanCargoUnitsWastedFullHold - baseline.MeanCargoUnitsWastedFullHold,
		MeanAsteroidHPLeftFullHold:         variant.MeanAsteroidHPLeftFullHold - baseline.MeanAsteroidHPLeftFullHold,
		MeanTargetSelectionDistancePercent: relativePercent(variant.MeanTargetSelectionDistance, baseline.MeanTargetSelectionDistance),
		MeanInRangeTargetSelectionPoints:   baselinePoints(variant.MeanInRangeTargetSelectionRate, baseline.MeanInRangeTargetSelectionRate),
		MeanTargetApproachLegs:             variant.MeanTargetApproachLegs - baseline.MeanTargetApproachLegs,
		MeanTargetApproachSecondsPercent:   relativePercent(variant.MeanTargetApproachSeconds, baseline.MeanTargetApproachSeconds),
	}
}

func compareSensitivityGroups(baseline, variant []Outcome, key func(Outcome) string) []SensitivitySlice {
	baseGroups, variantGroups := make(map[string][]Outcome), make(map[string][]Outcome)
	for _, outcome := range baseline {
		baseGroups[key(outcome)] = append(baseGroups[key(outcome)], outcome)
	}
	for _, outcome := range variant {
		variantGroups[key(outcome)] = append(variantGroups[key(outcome)], outcome)
	}
	ids := make([]string, 0, len(baseGroups))
	for id := range baseGroups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]SensitivitySlice, 0, len(ids))
	for _, id := range ids {
		baseEvidence := summarizeSensitivityEvidence(baseGroups[id])
		variantEvidence := summarizeSensitivityEvidence(variantGroups[id])
		result = append(result, SensitivitySlice{
			ID: id, Runs: len(baseGroups[id]),
			BaselineCreditsPerMinute: baseEvidence.MeanCreditsPerMinute,
			VariantCreditsPerMinute:  variantEvidence.MeanCreditsPerMinute,
			CreditsPerMinutePercent:  relativePercent(variantEvidence.MeanCreditsPerMinute, baseEvidence.MeanCreditsPerMinute),
			ProductiveRatePoints:     baselinePoints(variantEvidence.ProductiveReturnRate, baseEvidence.ProductiveReturnRate),
			DeathRatePoints:          baselinePoints(variantEvidence.DeathRate, baseEvidence.DeathRate),
			ExpeditionSecondsPercent: relativePercent(variantEvidence.MeanExpeditionSeconds, baseEvidence.MeanExpeditionSeconds),
		})
	}
	return result
}

func sensitivityHotspots(baseline, variant []Summary, limit int) []SensitivityHotspot {
	byScenario := make(map[Scenario]Summary, len(variant))
	for _, summary := range variant {
		key := Scenario{ShipID: summary.ShipID, BiomeID: summary.BiomeID, Policy: summary.Policy}
		byScenario[key] = summary
	}
	result := make([]SensitivityHotspot, 0, len(baseline))
	for _, base := range baseline {
		key := Scenario{ShipID: base.ShipID, BiomeID: base.BiomeID, Policy: base.Policy}
		candidate, ok := byScenario[key]
		if !ok {
			continue
		}
		hotspot := SensitivityHotspot{
			ShipID: base.ShipID, BiomeID: base.BiomeID, Policy: base.Policy,
			BaselineCreditsPerMinute: base.MedianCreditsPerRealMin,
			VariantCreditsPerMinute:  candidate.MedianCreditsPerRealMin,
			CreditsPerMinutePercent:  relativePercent(candidate.MedianCreditsPerRealMin, base.MedianCreditsPerRealMin),
			ProductiveRatePoints:     baselinePoints(candidate.ProductiveReturnRate, base.ProductiveReturnRate),
			DeathRatePoints:          baselinePoints(candidate.DeathRate, base.DeathRate),
			ExpeditionSecondsPercent: relativePercent(candidate.MeanGameSeconds, base.MeanGameSeconds),
			NewlyProductive:          base.ProductiveReturnRate == 0 && candidate.ProductiveReturnRate > 0,
			LostProductivity:         base.ProductiveReturnRate > 0 && candidate.ProductiveReturnRate == 0,
		}
		hotspot.severity = math.Abs(hotspot.CreditsPerMinutePercent) + math.Abs(hotspot.ProductiveRatePoints)*5 + math.Abs(hotspot.DeathRatePoints)*5 + math.Abs(hotspot.ExpeditionSecondsPercent)*.25
		if hotspot.NewlyProductive || hotspot.LostProductivity {
			hotspot.severity += 100
		}
		result = append(result, hotspot)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].severity != result[j].severity {
			return result[i].severity > result[j].severity
		}
		if result[i].ShipID != result[j].ShipID {
			return result[i].ShipID < result[j].ShipID
		}
		if result[i].BiomeID != result[j].BiomeID {
			return result[i].BiomeID < result[j].BiomeID
		}
		return result[i].Policy < result[j].Policy
	})
	if len(result) > limit {
		result = result[:limit]
	}
	return result
}

func baselinePoints(candidate, baseline float64) float64 {
	return (candidate - baseline) * 100
}

func relativePercent(candidate, baseline float64) float64 {
	if baseline == 0 {
		return 0
	}
	return (candidate/baseline - 1) * 100
}
