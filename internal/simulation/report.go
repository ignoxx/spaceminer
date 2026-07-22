package simulation

import (
	"math"
	"slices"
	"sort"
)

type Summary struct {
	ShipID                    string  `json:"ship_id"`
	BiomeID                   string  `json:"biome_id"`
	Policy                    Policy  `json:"policy"`
	Runs                      int     `json:"runs"`
	CompletionRate            float64 `json:"completion_rate"`
	ProductiveReturnRate      float64 `json:"productive_return_rate"`
	DeathRate                 float64 `json:"death_rate"`
	TimeoutRate               float64 `json:"timeout_rate"`
	NoReturnBoundaryRate      float64 `json:"no_return_boundary_rate"`
	MedianGameSeconds         float64 `json:"median_game_seconds"`
	P95GameSeconds            float64 `json:"p95_game_seconds"`
	MedianTravelSeconds       float64 `json:"median_travel_seconds"`
	MedianMiningSeconds       float64 `json:"median_mining_seconds"`
	MedianEnergyWaitSeconds   float64 `json:"median_energy_wait_seconds"`
	MedianRadiationSeconds    float64 `json:"median_radiation_seconds"`
	MedianHullLost            float64 `json:"median_hull_lost"`
	MedianMinimumHull         float64 `json:"median_minimum_hull"`
	MedianSafetyMarginSeconds float64 `json:"median_safety_margin_seconds"`
	MedianCargoUnits          float64 `json:"median_cargo_units"`
	MedianCredits             float64 `json:"median_credits"`
	P95Credits                float64 `json:"p95_credits"`
	MedianCreditsPerGameMin   float64 `json:"median_credits_per_game_minute"`
	MedianMiningUnitsPerMin   float64 `json:"median_mining_units_per_minute"`
	RadiationAssessment       string  `json:"radiation_assessment"`
}

type MatrixReport struct {
	Parameters ReportParameters `json:"parameters"`
	Outcomes   []Outcome        `json:"outcomes,omitempty"`
	Summaries  []Summary        `json:"summaries"`
}

type ReportParameters struct {
	Seed                 uint64  `json:"seed"`
	StepMilliseconds     int64   `json:"step_milliseconds"`
	RadiationDamageScale float64 `json:"radiation_damage_scale"`
	MiningSpeedScale     float64 `json:"mining_speed_scale"`
}

func Summarize(outcomes []Outcome) []Summary {
	groups := make(map[Scenario][]Outcome)
	for _, outcome := range outcomes {
		key := outcome.Scenario
		key.Seed = 0
		groups[key] = append(groups[key], outcome)
	}
	keys := make([]Scenario, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ShipID != keys[j].ShipID {
			return keys[i].ShipID < keys[j].ShipID
		}
		if keys[i].BiomeID != keys[j].BiomeID {
			return keys[i].BiomeID < keys[j].BiomeID
		}
		return keys[i].Policy < keys[j].Policy
	})
	result := make([]Summary, 0, len(keys))
	for _, key := range keys {
		values := groups[key]
		summary := Summary{ShipID: key.ShipID, BiomeID: key.BiomeID, Policy: key.Policy, Runs: len(values)}
		var completed, productive, died, timedOut, noReturn int
		game, travel, mined, energy, radiation := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		hullLost, minHull, margin := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		cargo, credits, creditRate, miningRate := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		for _, value := range values {
			if value.Completed {
				completed++
			}
			if value.Completed && value.CreditsReturned > 0 {
				productive++
			}
			if value.Died {
				died++
			}
			if value.TimedOut {
				timedOut++
			}
			if value.CrossedNoReturnBoundary {
				noReturn++
			}
			game, travel, mined = append(game, value.GameSeconds), append(travel, value.TravelSeconds), append(mined, value.MiningSeconds)
			energy, radiation = append(energy, value.EnergyWaitSeconds), append(radiation, value.RadiationSeconds)
			hullLost, minHull, margin = append(hullLost, value.HullLost), append(minHull, value.MinimumHull), append(margin, value.MinimumSafetyMargin)
			cargo, credits = append(cargo, float64(value.CargoUnits)), append(credits, float64(value.CreditsReturned))
			creditsPerMinute := 0.0
			if value.GameSeconds > 0 {
				creditsPerMinute = float64(value.CreditsReturned) / value.GameSeconds * 60
			}
			creditRate, miningRate = append(creditRate, creditsPerMinute), append(miningRate, value.MiningUnitsPerGameMinute)
		}
		runs := float64(len(values))
		summary.CompletionRate, summary.DeathRate, summary.TimeoutRate = float64(completed)/runs, float64(died)/runs, float64(timedOut)/runs
		summary.ProductiveReturnRate = float64(productive) / runs
		summary.NoReturnBoundaryRate = float64(noReturn) / runs
		summary.MedianGameSeconds, summary.P95GameSeconds = quantile(game, .5), quantile(game, .95)
		summary.MedianTravelSeconds, summary.MedianMiningSeconds = quantile(travel, .5), quantile(mined, .5)
		summary.MedianEnergyWaitSeconds, summary.MedianRadiationSeconds = quantile(energy, .5), quantile(radiation, .5)
		summary.MedianHullLost, summary.MedianMinimumHull = quantile(hullLost, .5), quantile(minHull, .5)
		summary.MedianSafetyMarginSeconds = quantile(margin, .5)
		summary.MedianCargoUnits, summary.MedianCredits, summary.P95Credits = quantile(cargo, .5), quantile(credits, .5), quantile(credits, .95)
		summary.MedianCreditsPerGameMin, summary.MedianMiningUnitsPerMin = quantile(creditRate, .5), quantile(miningRate, .5)
		summary.RadiationAssessment = assessRadiation(summary)
		result = append(result, summary)
	}
	return result
}

func quantile(values []float64, percentile float64) float64 {
	if len(values) == 0 {
		return 0
	}
	ordered := slices.Clone(values)
	sort.Float64s(ordered)
	if len(ordered) == 1 {
		return ordered[0]
	}
	position := percentile * float64(len(ordered)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return ordered[lower]
	}
	weight := position - float64(lower)
	return ordered[lower]*(1-weight) + ordered[upper]*weight
}

func assessRadiation(summary Summary) string {
	if summary.MedianRadiationSeconds == 0 && summary.DeathRate == 0 {
		return "no harmful exposure"
	}
	if summary.ProductiveReturnRate < .5 {
		return "mostly unproductive exposure"
	}
	if summary.Policy == Cautious {
		if summary.DeathRate > .05 || summary.NoReturnBoundaryRate > .05 {
			return "too aggressive for cautious play"
		}
		if summary.MedianHullLost < 5 {
			return "low pressure"
		}
		return "recoverable pressure"
	}
	if summary.DeathRate > .35 {
		return "highly lethal"
	}
	if summary.DeathRate >= .05 {
		return "meaningful risk"
	}
	if summary.MedianHullLost < 5 {
		return "low pressure"
	}
	return "manageable risk"
}
