package simulation

import (
	"fmt"
	"math"
	"slices"
	"sort"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/server"
)

type performanceCell struct {
	biome  string
	policy Policy
}

type Summary struct {
	ShipID                       string  `json:"ship_id"`
	BiomeID                      string  `json:"biome_id"`
	Policy                       Policy  `json:"policy"`
	Runs                         int     `json:"runs"`
	CompletionRate               float64 `json:"completion_rate"`
	ProductiveReturnRate         float64 `json:"productive_return_rate"`
	RewardAcquisitionRate        float64 `json:"reward_acquisition_rate"`
	VisibleAsteroidRate          float64 `json:"visible_asteroid_rate"`
	DeathRate                    float64 `json:"death_rate"`
	TimeoutRate                  float64 `json:"timeout_rate"`
	SafeReturnRate               float64 `json:"safe_return_rate"`
	NarrowReturnRate             float64 `json:"narrow_return_rate"`
	EarlyReturnRate              float64 `json:"early_return_rate"`
	NoReturnBoundaryRate         float64 `json:"no_return_boundary_rate"`
	MedianGameSeconds            float64 `json:"median_game_seconds"`
	MeanGameSeconds              float64 `json:"mean_game_seconds"`
	P10GameSeconds               float64 `json:"p10_game_seconds"`
	P90GameSeconds               float64 `json:"p90_game_seconds"`
	P95GameSeconds               float64 `json:"p95_game_seconds"`
	MedianTravelSeconds          float64 `json:"median_travel_seconds"`
	MedianOutboundSeconds        float64 `json:"median_outbound_travel_seconds"`
	MedianRepositionSeconds      float64 `json:"median_reposition_travel_seconds"`
	MedianReturnSeconds          float64 `json:"median_return_travel_seconds"`
	MedianMiningSeconds          float64 `json:"median_mining_seconds"`
	MedianEnergyWaitSeconds      float64 `json:"median_energy_wait_seconds"`
	MedianEnergyRecovery         float64 `json:"median_energy_recovery_seconds"`
	MedianEnergyRecoveryTrip     float64 `json:"median_energy_recovery_travel_seconds"`
	MedianEnergyRepositions      float64 `json:"median_energy_repositions"`
	MedianRadiationSeconds       float64 `json:"median_radiation_seconds"`
	MedianHullLost               float64 `json:"median_hull_lost"`
	MedianMinimumHull            float64 `json:"median_minimum_hull"`
	TargetBiomeReachRate         float64 `json:"target_biome_reach_rate"`
	MedianTimeToTargetBiome      float64 `json:"median_time_to_target_biome_seconds"`
	MedianHullOnArrival          float64 `json:"median_hull_on_target_biome_arrival"`
	MedianHullOnReturn           float64 `json:"median_hull_on_return"`
	MedianSafetyMarginSeconds    float64 `json:"median_safety_margin_seconds"`
	MedianCargoUnits             float64 `json:"median_cargo_units"`
	MedianCredits                float64 `json:"median_credits"`
	MeanCredits                  float64 `json:"mean_credits"`
	P10Credits                   float64 `json:"p10_credits"`
	P90Credits                   float64 `json:"p90_credits"`
	P95Credits                   float64 `json:"p95_credits"`
	MedianCreditsPerGameMin      float64 `json:"median_credits_per_game_minute"`
	MedianCreditsPerRealMin      float64 `json:"median_credits_per_real_minute"`
	MedianCargoUnitsPerGameMin   float64 `json:"median_cargo_units_per_game_minute"`
	MedianCargoUnitsPerMiningMin float64 `json:"median_cargo_units_per_mining_minute"`
	MedianTimeToFirstResource    float64 `json:"median_time_to_first_resource_seconds"`
	MedianTimeToFirstVisible     float64 `json:"median_time_to_first_visible_asteroid_seconds"`
	MedianExtractionAttempts     float64 `json:"median_extraction_attempts"`
	MedianExtractionHitRate      float64 `json:"median_extraction_hit_rate"`
	P90LongestMissStreak         float64 `json:"p90_longest_miss_streak"`
	MedianCargoExtracted         float64 `json:"median_cargo_units_extracted"`
	MedianCargoLost              float64 `json:"median_cargo_units_lost"`
	MedianGrossCargoValue        float64 `json:"median_gross_cargo_value"`
	HoldLimitedAsteroidRate      float64 `json:"hold_limited_asteroid_rate"`
	MedianAsteroidHPLeftFullHold float64 `json:"median_asteroid_hp_left_when_hold_filled"`
	MedianEnergyStalls           float64 `json:"median_energy_stalls"`
	MedianRewardEvents           float64 `json:"median_reward_events"`
	MedianRewardInterval         float64 `json:"median_reward_interval_seconds"`
	P90LongestRewardGap          float64 `json:"p90_longest_reward_gap_seconds"`
	P90MiningDrySpell            float64 `json:"p90_longest_mining_dry_seconds"`
	MedianDecisionSeconds        float64 `json:"median_decision_seconds"`
	MedianDecisionCount          float64 `json:"median_decision_count"`
	MedianSelectionDistance      float64 `json:"median_target_selection_distance"`
	MedianInRangeSelectionRate   float64 `json:"median_in_range_target_selection_rate"`
	MedianApproachLegs           float64 `json:"median_target_approach_legs"`
	MedianApproachSeconds        float64 `json:"median_target_approach_seconds"`
	MedianApproachDistance       float64 `json:"median_target_approach_distance"`
	MedianApproachSecondsPerLeg  float64 `json:"median_target_approach_seconds_per_leg"`
	MedianVisibleTargetOptions   float64 `json:"median_visible_target_options"`
	MedianWellMatchedOptions     float64 `json:"median_well_matched_target_options"`
	MedianAlternativeChoiceRate  float64 `json:"median_target_choice_with_alternatives_rate"`
	MedianNearestAlternative     float64 `json:"median_nearest_alternative_distance"`
	MedianSearchSeconds          float64 `json:"median_search_seconds"`
	MedianSearchLegs             float64 `json:"median_search_legs"`
	MedianTravelMiningRatio      float64 `json:"median_travel_to_mining_ratio"`
	MedianNonProductiveShare     float64 `json:"median_non_productive_time_share"`
	MedianAsteroidsVisited       float64 `json:"median_asteroids_visited"`
	MedianAsteroidsDepleted      float64 `json:"median_asteroids_depleted"`
	MedianAsteroidsAbandoned     float64 `json:"median_asteroids_abandoned"`
	MedianCargoFillPercent       float64 `json:"median_cargo_fill_percent"`
	RadiationAssessment          string  `json:"radiation_assessment"`
}

type MatrixReport struct {
	Parameters      ReportParameters       `json:"parameters"`
	Experience      ExperienceAudit        `json:"experience_audit"`
	Outcomes        []Outcome              `json:"outcomes,omitempty"`
	Summaries       []Summary              `json:"summaries"`
	Asteroids       []AsteroidSummary      `json:"asteroid_summaries"`
	Ships           []ShipAudit            `json:"ship_audits"`
	ShipPerformance []ShipPerformanceAudit `json:"ship_performance"`
}

// ShipPerformanceAudit looks for an empirical niche rather than assuming a
// higher price is a vertical upgrade. A dominance warning means another ship
// matched or beat this one on income, productive-return rate, survival, reach,
// arrival time, and first-reward performance in every selected biome/policy
// cell, with a material advantage somewhere.
type ShipPerformanceAudit struct {
	ShipID                   string   `json:"ship_id"`
	ScenarioCells            int      `json:"scenario_cells"`
	MedianCreditsPerMinute   float64  `json:"median_credits_per_minute_across_cells"`
	P10CreditsPerMinute      float64  `json:"p10_credits_per_minute_across_cells"`
	P90CreditsPerMinute      float64  `json:"p90_credits_per_minute_across_cells"`
	MeanProductiveReturnRate float64  `json:"mean_productive_return_rate"`
	MeanDeathRate            float64  `json:"mean_death_rate"`
	IncomeWins               int      `json:"income_wins"`
	FastArrivalWins          int      `json:"fast_target_arrival_wins"`
	FirstRewardWins          int      `json:"first_reward_wins"`
	ReachWins                int      `json:"target_reach_wins"`
	NearBestIncomeCells      int      `json:"near_best_income_cells"`
	NearBestIncomeShare      float64  `json:"near_best_income_share"`
	NicheCells               []string `json:"niche_cells,omitempty"`
	DominatedBy              []string `json:"dominated_by,omitempty"`
}

type ShipAudit struct {
	ShipID                string            `json:"ship_id"`
	Speed                 float64           `json:"speed"`
	CargoCapacity         uint32            `json:"cargo_capacity"`
	BatteryCapacity       float64           `json:"battery_capacity"`
	EnergyRegeneration    float64           `json:"energy_regeneration"`
	MiningSpeed           float64           `json:"mining_speed"`
	MiningEnergyPerSecond float64           `json:"mining_energy_per_second"`
	MiningRange           float64           `json:"mining_range"`
	DrillStrength         float64           `json:"drill_strength"`
	RadiationResistance   float64           `json:"radiation_resistance"`
	MaxHull               float64           `json:"max_hull"`
	CreditCost            uint64            `json:"credit_cost"`
	RequiredAchievementID string            `json:"required_achievement_id"`
	InsuranceMode         string            `json:"insurance_mode"`
	InsuranceCost         uint64            `json:"insurance_cost"`
	FirstLossRecovered    bool              `json:"first_loss_recovered"`
	RecoveryHull          float64           `json:"recovery_hull"`
	RecoveryEnergy        float64           `json:"recovery_energy"`
	BiomeTravel           []ShipBiomeTravel `json:"biome_travel"`
}

type ShipBiomeTravel struct {
	BiomeID                       string  `json:"biome_id"`
	Comfortable                   bool    `json:"comfortable"`
	OutboundSeconds               float64 `json:"outbound_seconds"`
	RoundTripSeconds              float64 `json:"round_trip_seconds"`
	HarmfulTravelSeconds          float64 `json:"harmful_travel_seconds"`
	RoundTripTravelHullDamage     float64 `json:"round_trip_travel_hull_damage"`
	TravelSurvivableWithoutMining bool    `json:"travel_survivable_without_mining"`
}

func (e *Engine) ShipAudits() []ShipAudit {
	ships := make([]gamecontent.Ship, 0, len(e.ships))
	for _, ship := range e.ships {
		ships = append(ships, ship)
	}
	sort.Slice(ships, func(i, j int) bool { return ships[i].ID < ships[j].ID })
	result := make([]ShipAudit, 0, len(ships))
	biomes := slices.Clone(e.public.Biomes)
	sort.Slice(biomes, func(i, j int) bool { return biomes[i].MinDistance < biomes[j].MinDistance })
	for _, ship := range ships {
		station := movement.Point{X: e.public.World.StationX, Y: e.public.World.StationY}
		recovered, _ := server.SimulationInsuranceOutcome(ship.InsuranceMode, true)
		audit := ShipAudit{
			ShipID: ship.ID, Speed: ship.Speed, CargoCapacity: ship.CargoCapacity,
			BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration,
			MiningSpeed: ship.MiningSpeed, MiningEnergyPerSecond: ship.MiningEnergyPerSecond,
			MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength,
			RadiationResistance: ship.RadiationResistance, MaxHull: ship.MaxHull,
			CreditCost: ship.CreditCost, RequiredAchievementID: ship.RequiredAchievementID,
			InsuranceMode: ship.InsuranceMode, InsuranceCost: gamecontent.InsuranceCost(ship),
			FirstLossRecovered: recovered, RecoveryHull: ship.MaxHull * ship.RecoveryHullPercent,
			RecoveryEnergy: ship.BatteryCapacity * ship.RecoveryEnergyPercent,
		}
		for _, biome := range biomes {
			waypoint := biomeWaypoint(station, biome)
			destinationRadius := distance(station, waypoint)
			outbound := destinationRadius / ship.Speed
			var harmful, damage float64
			for _, crossed := range e.public.Biomes {
				if crossed.Radiation <= ship.RadiationResistance || crossed.RadiationDamagePerSecond <= 0 {
					continue
				}
				segment := max(0, min(destinationRadius, crossed.MaxDistance)-crossed.MinDistance)
				harmful += segment / ship.Speed
				damage += segment / ship.Speed * crossed.RadiationDamagePerSecond
			}
			audit.BiomeTravel = append(audit.BiomeTravel, ShipBiomeTravel{
				BiomeID: biome.ID, Comfortable: biome.Radiation <= ship.RadiationResistance,
				OutboundSeconds: outbound, RoundTripSeconds: outbound * 2,
				HarmfulTravelSeconds: harmful * 2, RoundTripTravelHullDamage: damage * 2,
				TravelSurvivableWithoutMining: damage*2 < ship.MaxHull,
			})
		}
		result = append(result, audit)
	}
	return result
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
	Seed                    uint64       `json:"seed"`
	StepMilliseconds        int64        `json:"step_milliseconds"`
	MaxExpeditionSeconds    float64      `json:"max_expedition_seconds"`
	StationServiceSeconds   float64      `json:"station_service_seconds"`
	RadiationDamageScale    float64      `json:"radiation_damage_scale"`
	MiningSpeedScale        float64      `json:"mining_speed_scale"`
	MiningRangeScale        float64      `json:"mining_range_scale"`
	ShipSpeedScale          float64      `json:"ship_speed_scale"`
	CargoCapacityScale      float64      `json:"cargo_capacity_scale"`
	EnergyDrainScale        float64      `json:"energy_drain_scale"`
	EnergyRegenerationScale float64      `json:"energy_regeneration_scale"`
	PilotProfile            PilotProfile `json:"pilot_profile"`
}

func (e *Engine) ReportParameters() ReportParameters {
	return ReportParameters{
		Seed: e.config.Seed, StepMilliseconds: e.config.Step.Milliseconds(), MaxExpeditionSeconds: e.config.MaxExpeditionDuration.Seconds(),
		StationServiceSeconds: e.config.StationServiceDuration.Seconds(), RadiationDamageScale: e.config.RadiationDamageScale,
		MiningSpeedScale: e.config.MiningSpeedScale, MiningRangeScale: e.config.MiningRangeScale,
		ShipSpeedScale: e.config.ShipSpeedScale, CargoCapacityScale: e.config.CargoCapacityScale,
		EnergyDrainScale: e.config.EnergyDrainScale, EnergyRegenerationScale: e.config.EnergyRegenerationScale, PilotProfile: e.config.PilotProfile,
	}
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
		var completed, productive, rewarded, sawAsteroid, reachedBiome, died, timedOut, noReturn, safe, narrow, early, holdLimited int
		game, travel, mined, energy, radiation := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		outbound, reposition, returned := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		energyRecovery, energyRecoveryTravel, energyRepositions := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		hullLost, minHull, arrivalTime, arrivalHull, returnHull, margin := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		cargo, credits, creditRate, realCreditRate, gameCargoRate, miningCargoRate := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		firstResource, energyStalls, visited, depleted, abandoned, cargoFill := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		firstVisible, attempts, hitRates, missStreaks, cargoExtracted, cargoLost, grossValue, hpLeftFull := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		rewardEvents, rewardIntervals, rewardGaps, miningDry := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		decisionSeconds, decisionCount, searchSeconds, searchLegs, travelMining, nonProductive := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		selectionDistance, inRangeSelection, approachLegs, approachSeconds, approachDistance, approachSecondsPerLeg := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		visibleOptions, matchedOptions, alternativeRates, alternativeDistances := make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values)), make([]float64, 0, len(values))
		for _, value := range values {
			if value.Completed {
				completed++
			}
			if value.Completed && value.CreditsReturned > 0 {
				productive++
			}
			if value.TimeToFirstResource > 0 {
				rewarded++
			}
			if value.SawMineableAsteroid {
				sawAsteroid++
				firstVisible = append(firstVisible, value.TimeToFirstVisible)
			}
			if value.ReachedTargetBiome {
				reachedBiome++
				arrivalTime = append(arrivalTime, value.TimeToTargetBiome)
				arrivalHull = append(arrivalHull, value.HullOnTargetBiomeArrival)
			}
			if value.Completed {
				returnHull = append(returnHull, value.HullOnReturn)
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
			outbound, reposition, returned = append(outbound, value.OutboundTravelSeconds), append(reposition, value.RepositionTravelSeconds), append(returned, value.ReturnTravelSeconds)
			energy, radiation = append(energy, value.EnergyWaitSeconds), append(radiation, value.RadiationSeconds)
			energyRecovery = append(energyRecovery, value.EnergyRecoverySeconds)
			energyRecoveryTravel = append(energyRecoveryTravel, value.EnergyRecoveryTravel)
			energyRepositions = append(energyRepositions, float64(value.EnergyRepositions))
			hullLost, minHull, margin = append(hullLost, value.HullLost), append(minHull, value.MinimumHull), append(margin, value.MinimumSafetyMargin)
			cargo, credits = append(cargo, float64(value.CargoUnits)), append(credits, float64(value.CreditsReturned))
			if value.TimeToFirstResource > 0 {
				firstResource = append(firstResource, value.TimeToFirstResource)
			}
			energyStalls = append(energyStalls, float64(value.EnergyStalls))
			visited, depleted, abandoned = append(visited, float64(value.AsteroidsVisited)), append(depleted, float64(value.AsteroidsDepleted)), append(abandoned, float64(value.AsteroidsAbandoned))
			cargoFill = append(cargoFill, value.CargoFillPercent)
			attempts = append(attempts, float64(value.ExtractionAttempts))
			if value.ExtractionAttempts > 0 {
				hitRates = append(hitRates, float64(value.ExtractionHits)/float64(value.ExtractionAttempts))
			}
			missStreaks = append(missStreaks, float64(value.LongestMissStreak))
			cargoExtracted = append(cargoExtracted, float64(value.CargoUnitsExtracted))
			cargoLost = append(cargoLost, float64(value.CargoUnitsLost))
			grossValue = append(grossValue, float64(value.GrossCargoValue))
			if value.AsteroidsLeftAtFullHold > 0 {
				holdLimited++
				hpLeftFull = append(hpLeftFull, float64(value.AsteroidHPLeftAtFullHold))
			}
			rewardEvents = append(rewardEvents, float64(value.RewardEvents))
			rewardIntervals = append(rewardIntervals, value.MedianRewardInterval)
			rewardGaps = append(rewardGaps, value.LongestRewardGap)
			miningDry = append(miningDry, value.LongestMiningDrySpell)
			decisionSeconds = append(decisionSeconds, value.DecisionSeconds)
			decisionCount = append(decisionCount, float64(value.DecisionCount))
			if value.TargetDecisions > 0 {
				selectionDistance = append(selectionDistance, value.AverageSelectionDistance)
				inRangeSelection = append(inRangeSelection, value.InRangeTargetSelectionRate)
				visibleOptions = append(visibleOptions, value.AverageVisibleOptions)
				matchedOptions = append(matchedOptions, value.AverageWellMatchedOptions)
				alternativeRates = append(alternativeRates, value.ChoiceWithAlternativesRate)
			}
			approachLegs = append(approachLegs, float64(value.TargetApproachLegs))
			approachSeconds = append(approachSeconds, value.TargetApproachSeconds)
			approachDistance = append(approachDistance, value.TargetApproachDistance)
			if value.TargetApproachLegs > 0 {
				approachSecondsPerLeg = append(approachSecondsPerLeg, value.AverageApproachSeconds)
			}
			if value.MeanNearestAlternative > 0 {
				alternativeDistances = append(alternativeDistances, value.MeanNearestAlternative)
			}
			searchSeconds = append(searchSeconds, value.SearchSeconds)
			searchLegs = append(searchLegs, float64(value.SearchLegs))
			travelMining = append(travelMining, value.TravelToMiningRatio)
			nonProductive = append(nonProductive, value.NonProductiveShare)
			creditsPerMinute := 0.0
			if value.GameSeconds > 0 {
				creditsPerMinute = float64(value.CreditsReturned) / value.GameSeconds * 60
			}
			creditRate, realCreditRate = append(creditRate, creditsPerMinute), append(realCreditRate, value.CreditsPerRealMinute)
			gameCargoRate = append(gameCargoRate, value.CargoUnitsPerGameMinute)
			miningCargoRate = append(miningCargoRate, value.CargoUnitsPerMiningMinute)
		}
		runs := float64(len(values))
		summary.CompletionRate, summary.DeathRate, summary.TimeoutRate = float64(completed)/runs, float64(died)/runs, float64(timedOut)/runs
		summary.ProductiveReturnRate = float64(productive) / runs
		summary.RewardAcquisitionRate = float64(rewarded) / runs
		summary.VisibleAsteroidRate = float64(sawAsteroid) / runs
		summary.TargetBiomeReachRate = float64(reachedBiome) / runs
		summary.NoReturnBoundaryRate = float64(noReturn) / runs
		summary.SafeReturnRate, summary.NarrowReturnRate, summary.EarlyReturnRate = float64(safe)/runs, float64(narrow)/runs, float64(early)/runs
		summary.MedianGameSeconds, summary.MeanGameSeconds = quantile(game, .5), mean(game)
		summary.P10GameSeconds, summary.P90GameSeconds, summary.P95GameSeconds = quantile(game, .1), quantile(game, .9), quantile(game, .95)
		summary.MedianTravelSeconds, summary.MedianMiningSeconds = quantile(travel, .5), quantile(mined, .5)
		summary.MedianOutboundSeconds, summary.MedianRepositionSeconds, summary.MedianReturnSeconds = quantile(outbound, .5), quantile(reposition, .5), quantile(returned, .5)
		summary.MedianEnergyWaitSeconds, summary.MedianRadiationSeconds = quantile(energy, .5), quantile(radiation, .5)
		summary.MedianEnergyRecovery = quantile(energyRecovery, .5)
		summary.MedianEnergyRecoveryTrip = quantile(energyRecoveryTravel, .5)
		summary.MedianEnergyRepositions = quantile(energyRepositions, .5)
		summary.MedianHullLost, summary.MedianMinimumHull = quantile(hullLost, .5), quantile(minHull, .5)
		summary.MedianTimeToTargetBiome, summary.MedianHullOnArrival, summary.MedianHullOnReturn = quantile(arrivalTime, .5), quantile(arrivalHull, .5), quantile(returnHull, .5)
		summary.MedianSafetyMarginSeconds = quantile(margin, .5)
		summary.MedianCargoUnits, summary.MedianCredits, summary.MeanCredits = quantile(cargo, .5), quantile(credits, .5), mean(credits)
		summary.P10Credits, summary.P90Credits, summary.P95Credits = quantile(credits, .1), quantile(credits, .9), quantile(credits, .95)
		summary.MedianCreditsPerGameMin = quantile(creditRate, .5)
		summary.MedianCargoUnitsPerGameMin, summary.MedianCargoUnitsPerMiningMin = quantile(gameCargoRate, .5), quantile(miningCargoRate, .5)
		summary.MedianCreditsPerRealMin = quantile(realCreditRate, .5)
		summary.MedianTimeToFirstResource, summary.MedianEnergyStalls = quantile(firstResource, .5), quantile(energyStalls, .5)
		summary.MedianTimeToFirstVisible = quantile(firstVisible, .5)
		summary.MedianExtractionAttempts, summary.MedianExtractionHitRate = quantile(attempts, .5), quantile(hitRates, .5)
		summary.P90LongestMissStreak = quantile(missStreaks, .9)
		summary.MedianCargoExtracted, summary.MedianCargoLost, summary.MedianGrossCargoValue = quantile(cargoExtracted, .5), quantile(cargoLost, .5), quantile(grossValue, .5)
		summary.HoldLimitedAsteroidRate = float64(holdLimited) / runs
		summary.MedianAsteroidHPLeftFullHold = quantile(hpLeftFull, .5)
		summary.MedianRewardEvents, summary.MedianRewardInterval = quantile(rewardEvents, .5), quantile(rewardIntervals, .5)
		summary.P90LongestRewardGap, summary.P90MiningDrySpell = quantile(rewardGaps, .9), quantile(miningDry, .9)
		summary.MedianDecisionSeconds, summary.MedianDecisionCount = quantile(decisionSeconds, .5), quantile(decisionCount, .5)
		summary.MedianSelectionDistance, summary.MedianInRangeSelectionRate = quantile(selectionDistance, .5), quantile(inRangeSelection, .5)
		summary.MedianApproachLegs, summary.MedianApproachSeconds = quantile(approachLegs, .5), quantile(approachSeconds, .5)
		summary.MedianApproachDistance, summary.MedianApproachSecondsPerLeg = quantile(approachDistance, .5), quantile(approachSecondsPerLeg, .5)
		summary.MedianVisibleTargetOptions, summary.MedianWellMatchedOptions = quantile(visibleOptions, .5), quantile(matchedOptions, .5)
		summary.MedianAlternativeChoiceRate, summary.MedianNearestAlternative = quantile(alternativeRates, .5), quantile(alternativeDistances, .5)
		summary.MedianSearchSeconds, summary.MedianSearchLegs = quantile(searchSeconds, .5), quantile(searchLegs, .5)
		summary.MedianTravelMiningRatio, summary.MedianNonProductiveShare = quantile(travelMining, .5), quantile(nonProductive, .5)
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

func SummarizeShipPerformance(summaries []Summary) []ShipPerformanceAudit {
	byShip := make(map[string]map[performanceCell]Summary)
	ships := make(map[string]struct{})
	cells := make(map[performanceCell][]Summary)
	for _, summary := range summaries {
		key := performanceCell{biome: summary.BiomeID, policy: summary.Policy}
		if byShip[summary.ShipID] == nil {
			byShip[summary.ShipID] = make(map[performanceCell]Summary)
		}
		byShip[summary.ShipID][key] = summary
		ships[summary.ShipID] = struct{}{}
		cells[key] = append(cells[key], summary)
	}
	shipIDs := make([]string, 0, len(ships))
	for id := range ships {
		shipIDs = append(shipIDs, id)
	}
	sort.Strings(shipIDs)
	result := make([]ShipPerformanceAudit, 0, len(shipIDs))
	for _, shipID := range shipIDs {
		values := byShip[shipID]
		audit := ShipPerformanceAudit{ShipID: shipID, ScenarioCells: len(values)}
		var rates, productive, deaths []float64
		for key, summary := range values {
			rates = append(rates, summary.MedianCreditsPerRealMin)
			productive = append(productive, summary.ProductiveReturnRate)
			deaths = append(deaths, summary.DeathRate)
			best := 0.0
			bestReach := 0.0
			fastestArrival, fastestReward := math.Inf(1), math.Inf(1)
			for _, candidate := range cells[key] {
				best = max(best, candidate.MedianCreditsPerRealMin)
				bestReach = max(bestReach, candidate.TargetBiomeReachRate)
				if candidate.TargetBiomeReachRate > 0 {
					fastestArrival = min(fastestArrival, candidate.MedianTimeToTargetBiome)
				}
				if candidate.RewardAcquisitionRate > 0 {
					fastestReward = min(fastestReward, candidate.MedianTimeToFirstResource)
				}
			}
			if summary.TargetBiomeReachRate > 0 && math.Abs(summary.MedianTimeToTargetBiome-fastestArrival) <= 1e-9 {
				audit.FastArrivalWins++
			}
			if summary.RewardAcquisitionRate > 0 && math.Abs(summary.MedianTimeToFirstResource-fastestReward) <= 1e-9 {
				audit.FirstRewardWins++
			}
			if math.Abs(summary.TargetBiomeReachRate-bestReach) <= 1e-9 {
				audit.ReachWins++
			}
			if best <= 0 {
				continue
			}
			if math.Abs(summary.MedianCreditsPerRealMin-best) <= 1e-9 {
				audit.IncomeWins++
			}
			if summary.MedianCreditsPerRealMin >= best*.95 {
				audit.NearBestIncomeCells++
				audit.NicheCells = append(audit.NicheCells, fmt.Sprintf("%s/%s", key.biome, key.policy))
			}
		}
		audit.MedianCreditsPerMinute = quantile(rates, .5)
		audit.P10CreditsPerMinute, audit.P90CreditsPerMinute = quantile(rates, .1), quantile(rates, .9)
		audit.MeanProductiveReturnRate, audit.MeanDeathRate = mean(productive), mean(deaths)
		if len(values) > 0 {
			audit.NearBestIncomeShare = float64(audit.NearBestIncomeCells) / float64(len(values))
		}
		sort.Strings(audit.NicheCells)
		for _, candidateID := range shipIDs {
			if candidateID != shipID && empiricallyDominates(byShip[candidateID], values) {
				audit.DominatedBy = append(audit.DominatedBy, candidateID)
			}
		}
		result = append(result, audit)
	}
	return result
}

func empiricallyDominates(candidate, target map[performanceCell]Summary) bool {
	if len(target) == 0 || len(candidate) != len(target) {
		return false
	}
	materialAdvantage := false
	for key, targetValue := range target {
		candidateValue, ok := candidate[key]
		if !ok || candidateValue.MedianCreditsPerRealMin+1e-9 < targetValue.MedianCreditsPerRealMin ||
			candidateValue.ProductiveReturnRate+1e-9 < targetValue.ProductiveReturnRate ||
			candidateValue.DeathRate > targetValue.DeathRate+1e-9 ||
			candidateValue.TargetBiomeReachRate+1e-9 < targetValue.TargetBiomeReachRate ||
			candidateValue.RewardAcquisitionRate+1e-9 < targetValue.RewardAcquisitionRate {
			return false
		}
		if targetValue.TargetBiomeReachRate > 0 && candidateValue.MedianTimeToTargetBiome > targetValue.MedianTimeToTargetBiome+1e-9 {
			return false
		}
		if targetValue.RewardAcquisitionRate > 0 && candidateValue.MedianTimeToFirstResource > targetValue.MedianTimeToFirstResource+1e-9 {
			return false
		}
		incomeThreshold := targetValue.MedianCreditsPerRealMin * 1.05
		if targetValue.MedianCreditsPerRealMin == 0 {
			incomeThreshold = 1
		}
		if candidateValue.MedianCreditsPerRealMin >= incomeThreshold ||
			candidateValue.ProductiveReturnRate >= targetValue.ProductiveReturnRate+.05 ||
			candidateValue.DeathRate <= targetValue.DeathRate-.05 {
			materialAdvantage = true
		}
	}
	return materialAdvantage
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
