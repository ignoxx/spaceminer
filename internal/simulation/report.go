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
	SafeReturnRate            float64 `json:"safe_return_rate"`
	NarrowReturnRate          float64 `json:"narrow_return_rate"`
	EarlyReturnRate           float64 `json:"early_return_rate"`
	NoReturnBoundaryRate      float64 `json:"no_return_boundary_rate"`
	MedianGameSeconds         float64 `json:"median_game_seconds"`
	MeanGameSeconds           float64 `json:"mean_game_seconds"`
	P10GameSeconds            float64 `json:"p10_game_seconds"`
	P90GameSeconds            float64 `json:"p90_game_seconds"`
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
	MeanCredits               float64 `json:"mean_credits"`
	P10Credits                float64 `json:"p10_credits"`
	P90Credits                float64 `json:"p90_credits"`
	P95Credits                float64 `json:"p95_credits"`
	MedianCreditsPerGameMin   float64 `json:"median_credits_per_game_minute"`
	MedianCreditsPerRealMin   float64 `json:"median_credits_per_real_minute"`
	MedianMiningUnitsPerMin   float64 `json:"median_mining_units_per_minute"`
	MedianTimeToFirstResource float64 `json:"median_time_to_first_resource_seconds"`
	MedianEnergyStalls        float64 `json:"median_energy_stalls"`
	MedianAsteroidsVisited    float64 `json:"median_asteroids_visited"`
	MedianAsteroidsDepleted   float64 `json:"median_asteroids_depleted"`
	MedianAsteroidsAbandoned  float64 `json:"median_asteroids_abandoned"`
	MedianCargoFillPercent    float64 `json:"median_cargo_fill_percent"`
	RadiationAssessment       string  `json:"radiation_assessment"`
}

type MatrixReport struct {
	Parameters ReportParameters  `json:"parameters"`
	Outcomes   []Outcome         `json:"outcomes,omitempty"`
	Summaries  []Summary         `json:"summaries"`
	Asteroids  []AsteroidSummary `json:"asteroid_summaries"`
}

type AsteroidSummary struct {
	ShipID               string  `json:"ship_id"`
	TemplateID           string  `json:"template_id"`
	MaxHP                uint32  `json:"max_hp"`
	Resistance           float64 `json:"resistance"`
	Samples              int     `json:"samples"`
	DepletionRate        float64 `json:"depletion_rate"`
	AbandonmentRate      float64 `json:"abandonment_rate"`
	MedianEffectiveSpeed float64 `json:"median_effective_mining_speed"`
	MedianMiningSeconds  float64 `json:"median_mining_seconds"`
	MedianDepletionTime  float64 `json:"median_depletion_seconds"`
	MedianEnergyWait     float64 `json:"median_energy_wait_seconds"`
	MedianEnergyStalls   float64 `json:"median_energy_stalls"`
	MedianHPRemoved      float64 `json:"median_hp_removed"`
	MedianCargoUnits     float64 `json:"median_cargo_units"`
	MedianCredits        float64 `json:"median_credits"`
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
		var completed, productive, died, timedOut, noReturn, safe, narrow, early int
		game, travel, mined, energy, radiation := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		hullLost, minHull, margin := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		cargo, credits, creditRate, realCreditRate, miningRate := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		firstResource, energyStalls, visited, depleted, abandoned, cargoFill := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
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
			switch value.ReturnQuality {
			case "safe":
				safe++
			case "narrow":
				narrow++
			case "too_early":
				early++
			}
			game, travel, mined = append(game, value.GameSeconds), append(travel, value.TravelSeconds), append(mined, value.MiningSeconds)
			energy, radiation = append(energy, value.EnergyWaitSeconds), append(radiation, value.RadiationSeconds)
			hullLost, minHull, margin = append(hullLost, value.HullLost), append(minHull, value.MinimumHull), append(margin, value.MinimumSafetyMargin)
			cargo, credits = append(cargo, float64(value.CargoUnits)), append(credits, float64(value.CreditsReturned))
			firstResource, energyStalls = append(firstResource, value.TimeToFirstResource), append(energyStalls, float64(value.EnergyStalls))
			visited, depleted, abandoned = append(visited, float64(value.AsteroidsVisited)), append(depleted, float64(value.AsteroidsDepleted)), append(abandoned, float64(value.AsteroidsAbandoned))
			cargoFill = append(cargoFill, value.CargoFillPercent)
			creditsPerMinute := 0.0
			if value.GameSeconds > 0 {
				creditsPerMinute = float64(value.CreditsReturned) / value.GameSeconds * 60
			}
			creditRate, realCreditRate = append(creditRate, creditsPerMinute), append(realCreditRate, value.CreditsPerRealMinute)
			miningRate = append(miningRate, value.MiningUnitsPerGameMinute)
		}
		runs := float64(len(values))
		summary.CompletionRate, summary.DeathRate, summary.TimeoutRate = float64(completed)/runs, float64(died)/runs, float64(timedOut)/runs
		summary.ProductiveReturnRate = float64(productive) / runs
		summary.NoReturnBoundaryRate = float64(noReturn) / runs
		summary.SafeReturnRate, summary.NarrowReturnRate, summary.EarlyReturnRate = float64(safe)/runs, float64(narrow)/runs, float64(early)/runs
		summary.MedianGameSeconds, summary.MeanGameSeconds = quantile(game, .5), mean(game)
		summary.P10GameSeconds, summary.P90GameSeconds, summary.P95GameSeconds = quantile(game, .1), quantile(game, .9), quantile(game, .95)
		summary.MedianTravelSeconds, summary.MedianMiningSeconds = quantile(travel, .5), quantile(mined, .5)
		summary.MedianEnergyWaitSeconds, summary.MedianRadiationSeconds = quantile(energy, .5), quantile(radiation, .5)
		summary.MedianHullLost, summary.MedianMinimumHull = quantile(hullLost, .5), quantile(minHull, .5)
		summary.MedianSafetyMarginSeconds = quantile(margin, .5)
		summary.MedianCargoUnits, summary.MedianCredits, summary.MeanCredits = quantile(cargo, .5), quantile(credits, .5), mean(credits)
		summary.P10Credits, summary.P90Credits, summary.P95Credits = quantile(credits, .1), quantile(credits, .9), quantile(credits, .95)
		summary.MedianCreditsPerGameMin, summary.MedianMiningUnitsPerMin = quantile(creditRate, .5), quantile(miningRate, .5)
		summary.MedianCreditsPerRealMin = quantile(realCreditRate, .5)
		summary.MedianTimeToFirstResource, summary.MedianEnergyStalls = quantile(firstResource, .5), quantile(energyStalls, .5)
		summary.MedianAsteroidsVisited, summary.MedianAsteroidsDepleted = quantile(visited, .5), quantile(depleted, .5)
		summary.MedianAsteroidsAbandoned, summary.MedianCargoFillPercent = quantile(abandoned, .5), quantile(cargoFill, .5)
		summary.RadiationAssessment = assessRadiation(summary)
		result = append(result, summary)
	}
	return result
}

func SummarizeAsteroids(outcomes []Outcome) []AsteroidSummary {
	type key struct{ ship, template string }
	groups := make(map[key][]AsteroidOutcome)
	for _, outcome := range outcomes {
		for _, asteroid := range outcome.Asteroids {
			groups[key{ship: outcome.Scenario.ShipID, template: asteroid.TemplateID}] = append(groups[key{ship: outcome.Scenario.ShipID, template: asteroid.TemplateID}], asteroid)
		}
	}
	keys := make([]key, 0, len(groups))
	for value := range groups {
		keys = append(keys, value)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ship != keys[j].ship {
			return keys[i].ship < keys[j].ship
		}
		return keys[i].template < keys[j].template
	})
	result := make([]AsteroidSummary, 0, len(keys))
	for _, groupKey := range keys {
		values := groups[groupKey]
		summary := AsteroidSummary{ShipID: groupKey.ship, TemplateID: groupKey.template, MaxHP: values[0].MaxHP, Resistance: values[0].Resistance, Samples: len(values)}
		var depleted, abandoned int
		var speed, miningTime, depletionTime, energyWait, energyStalls, removed, cargo, credits []float64
		for _, value := range values {
			if value.Depleted {
				depleted++
				depletionTime = append(depletionTime, value.MiningSeconds+value.EnergyWaitSeconds)
			}
			if value.Abandoned {
				abandoned++
			}
			speed = append(speed, value.EffectiveMiningSpeed)
			miningTime = append(miningTime, value.MiningSeconds)
			energyWait = append(energyWait, value.EnergyWaitSeconds)
			energyStalls = append(energyStalls, float64(value.EnergyStalls))
			removed = append(removed, float64(value.HPRemoved))
			cargo = append(cargo, float64(value.CargoUnits))
			credits = append(credits, float64(value.Credits))
		}
		summary.DepletionRate = float64(depleted) / float64(len(values))
		summary.AbandonmentRate = float64(abandoned) / float64(len(values))
		summary.MedianEffectiveSpeed = quantile(speed, .5)
		summary.MedianMiningSeconds = quantile(miningTime, .5)
		summary.MedianDepletionTime = quantile(depletionTime, .5)
		summary.MedianEnergyWait = quantile(energyWait, .5)
		summary.MedianEnergyStalls = quantile(energyStalls, .5)
		summary.MedianHPRemoved = quantile(removed, .5)
		summary.MedianCargoUnits = quantile(cargo, .5)
		summary.MedianCredits = quantile(credits, .5)
		result = append(result, summary)
	}
	return result
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var total float64
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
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
