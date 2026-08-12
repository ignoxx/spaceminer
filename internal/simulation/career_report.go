package simulation

import (
	"sort"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
)

type CareerReport struct {
	Parameters ReportParameters `json:"parameters"`
	Careers    []Career         `json:"careers,omitempty"`
	Summaries  []CareerSummary  `json:"summaries"`
}

type CareerSummary struct {
	Policy                    Policy                         `json:"policy"`
	Runs                      int                            `json:"runs"`
	ExpeditionsPerRun         int                            `json:"expeditions_per_run"`
	MedianWallMinutes         float64                        `json:"median_wall_minutes"`
	P10WallMinutes            float64                        `json:"p10_wall_minutes"`
	P90WallMinutes            float64                        `json:"p90_wall_minutes"`
	MedianLifetimeCredits     float64                        `json:"median_lifetime_credits"`
	P10LifetimeCredits        float64                        `json:"p10_lifetime_credits"`
	P90LifetimeCredits        float64                        `json:"p90_lifetime_credits"`
	DeathRatePerExpedition    float64                        `json:"death_rate_per_expedition"`
	RecoveryRatePerDeath      float64                        `json:"insurance_recovery_rate_per_death"`
	ShipLossRatePerDeath      float64                        `json:"ship_loss_rate_per_death"`
	MedianStationTripsPerHour float64                        `json:"median_station_trips_per_hour"`
	P10StationTripsPerHour    float64                        `json:"p10_station_trips_per_hour"`
	P90StationTripsPerHour    float64                        `json:"p90_station_trips_per_hour"`
	MedianExpeditionMinutes   float64                        `json:"median_expedition_minutes"`
	P10ExpeditionMinutes      float64                        `json:"p10_expedition_minutes"`
	P90ExpeditionMinutes      float64                        `json:"p90_expedition_minutes"`
	MedianEarlyCreditsPerMin  float64                        `json:"median_early_credits_per_minute"`
	MedianLateCreditsPerMin   float64                        `json:"median_late_credits_per_minute"`
	MedianIncomeGrowth        float64                        `json:"median_late_to_early_income_ratio"`
	MedianShipsOwned          float64                        `json:"median_ships_owned"`
	MedianDiscoveries         float64                        `json:"median_discoveries"`
	MedianAchievements        float64                        `json:"median_achievements"`
	PartialHullDepartureRate  float64                        `json:"partial_hull_departure_rate"`
	PartialPreparedHullRate   float64                        `json:"partial_prepared_hull_rate"`
	MedianStartingHullPercent float64                        `json:"median_starting_hull_percent"`
	ShipMilestones            []CareerShipMilestoneSummary   `json:"ship_milestones"`
	ShipUsage                 []CareerShipUsage              `json:"ship_usage"`
	BiomeAttempts             []CareerBiomeAttempt           `json:"biome_attempts"`
	DiscoveryCurve            []CareerDiscoveryPoint         `json:"discovery_curve"`
	AchievementAcquisition    []CareerAchievementAcquisition `json:"achievement_acquisition"`
}

type CareerShipMilestoneSummary struct {
	ShipID                      string  `json:"ship_id"`
	UnlockRate                  float64 `json:"unlock_rate"`
	MedianUnlockExpedition      float64 `json:"median_unlock_expedition"`
	MedianUnlockWallMinutes     float64 `json:"median_unlock_wall_minutes"`
	AffordabilityRate           float64 `json:"affordability_rate"`
	MedianAffordableExpedition  float64 `json:"median_affordable_expedition"`
	MedianAffordableWallMinutes float64 `json:"median_affordable_wall_minutes"`
	PurchaseRate                float64 `json:"purchase_rate"`
	MedianPurchaseExpedition    float64 `json:"median_purchase_expedition"`
	P10PurchaseExpedition       float64 `json:"p10_purchase_expedition"`
	P90PurchaseExpedition       float64 `json:"p90_purchase_expedition"`
	MedianPurchaseWallMinutes   float64 `json:"median_purchase_wall_minutes"`
}

type CareerShipUsage struct {
	ShipID                 string  `json:"ship_id"`
	Expeditions            int     `json:"expeditions"`
	UsageShare             float64 `json:"usage_share"`
	DeathRate              float64 `json:"death_rate"`
	MedianCredits          float64 `json:"median_credits"`
	MedianMinutes          float64 `json:"median_expedition_minutes"`
	MedianCreditsPerMinute float64 `json:"median_credits_per_minute"`
}

type CareerBiomeAttempt struct {
	BiomeID              string  `json:"biome_id"`
	Attempts             int     `json:"attempts"`
	ReachRate            float64 `json:"reach_rate"`
	ProductiveReturnRate float64 `json:"productive_return_rate"`
	DeathRate            float64 `json:"death_rate"`
	MedianCargoValue     float64 `json:"median_cargo_value"`
}

type CareerDiscoveryPoint struct {
	Expedition        int     `json:"expedition"`
	MeanDiscoveries   float64 `json:"mean_discoveries"`
	MedianDiscoveries float64 `json:"median_discoveries"`
}

type CareerAchievementAcquisition struct {
	AchievementID    string  `json:"achievement_id"`
	AcquisitionRate  float64 `json:"acquisition_rate"`
	MedianExpedition float64 `json:"median_expedition"`
}

func SummarizeCareers(careers []Career, ships []gamecontent.Ship) []CareerSummary {
	groups := make(map[Policy][]Career)
	for _, career := range careers {
		groups[career.Policy] = append(groups[career.Policy], career)
	}
	policies := make([]Policy, 0, len(groups))
	for policy := range groups {
		policies = append(policies, policy)
	}
	sort.Slice(policies, func(i, j int) bool { return policies[i] < policies[j] })
	result := make([]CareerSummary, 0, len(policies))
	for _, policy := range policies {
		values := groups[policy]
		summary := CareerSummary{Policy: policy, Runs: len(values)}
		var wall, lifetime, trips, duration, earlyIncome, lateIncome, incomeGrowth, owned, discoveries, achievements []float64
		var deaths, recoveries, losses, totalExpeditions, partialDepartures, partialPrepared int
		shipMaximums := make(map[string]float64, len(ships))
		for _, ship := range ships {
			shipMaximums[ship.ID] = ship.MaxHull
		}
		var startingHullPercent []float64
		for _, career := range values {
			wall = append(wall, career.WallSeconds/60)
			lifetime = append(lifetime, float64(career.Lifetime))
			trips = append(trips, career.StationTripsPerHour)
			duration = append(duration, career.AverageExpeditionMinutes)
			owned = append(owned, float64(len(career.ShipsCollected)))
			discoveries = append(discoveries, float64(len(career.Discoveries)))
			achievements = append(achievements, float64(len(career.Achievements)))
			early, late := careerIncomeWindows(career)
			earlyIncome, lateIncome = append(earlyIncome, early), append(lateIncome, late)
			if early > 0 {
				incomeGrowth = append(incomeGrowth, late/early)
			}
			deaths += int(career.Deaths)
			recoveries += int(career.InsuranceRecoveries)
			losses += int(career.ShipsLost)
			totalExpeditions += len(career.Events)
			for _, event := range career.Events {
				if maximum := shipMaximums[event.ShipID]; maximum > 0 {
					startingHullPercent = append(startingHullPercent, event.StartingHull/maximum*100)
					if event.StartingHull < maximum-1e-9 {
						partialDepartures++
					}
				}
				if maximum := shipMaximums[event.PreparedShipID]; maximum > 0 && event.HullAfterService < maximum-1e-9 {
					partialPrepared++
				}
			}
		}
		if len(values) > 0 {
			summary.ExpeditionsPerRun = totalExpeditions / len(values)
		}
		summary.MedianWallMinutes = quantile(wall, .5)
		summary.P10WallMinutes, summary.P90WallMinutes = quantile(wall, .1), quantile(wall, .9)
		summary.MedianLifetimeCredits, summary.P10LifetimeCredits, summary.P90LifetimeCredits = quantile(lifetime, .5), quantile(lifetime, .1), quantile(lifetime, .9)
		if totalExpeditions > 0 {
			summary.DeathRatePerExpedition = float64(deaths) / float64(totalExpeditions)
			summary.PartialHullDepartureRate = float64(partialDepartures) / float64(totalExpeditions)
			summary.PartialPreparedHullRate = float64(partialPrepared) / float64(totalExpeditions)
		}
		summary.MedianStartingHullPercent = quantile(startingHullPercent, .5)
		if deaths > 0 {
			summary.RecoveryRatePerDeath = float64(recoveries) / float64(deaths)
			summary.ShipLossRatePerDeath = float64(losses) / float64(deaths)
		}
		summary.MedianStationTripsPerHour, summary.P10StationTripsPerHour, summary.P90StationTripsPerHour = quantile(trips, .5), quantile(trips, .1), quantile(trips, .9)
		summary.MedianExpeditionMinutes, summary.P10ExpeditionMinutes, summary.P90ExpeditionMinutes = quantile(duration, .5), quantile(duration, .1), quantile(duration, .9)
		summary.MedianEarlyCreditsPerMin, summary.MedianLateCreditsPerMin, summary.MedianIncomeGrowth = quantile(earlyIncome, .5), quantile(lateIncome, .5), quantile(incomeGrowth, .5)
		summary.MedianShipsOwned, summary.MedianDiscoveries, summary.MedianAchievements = quantile(owned, .5), quantile(discoveries, .5), quantile(achievements, .5)
		summary.ShipMilestones = summarizeCareerMilestones(values, ships)
		summary.ShipUsage = summarizeCareerShipUsage(values)
		summary.BiomeAttempts = summarizeCareerBiomes(values)
		summary.DiscoveryCurve = summarizeDiscoveryCurve(values)
		summary.AchievementAcquisition = summarizeAchievementAcquisition(values)
		result = append(result, summary)
	}
	return result
}

func summarizeCareerMilestones(careers []Career, ships []gamecontent.Ship) []CareerShipMilestoneSummary {
	result := make([]CareerShipMilestoneSummary, 0, len(ships)-1)
	for _, ship := range ships {
		if ship.ID == "starter" {
			continue
		}
		value := CareerShipMilestoneSummary{ShipID: ship.ID}
		var unlockExp, unlockWall, affordExp, affordWall, purchaseExp, purchaseWall []float64
		for _, career := range careers {
			if milestone, ok := career.UnlockedAt[ship.ID]; ok {
				unlockExp, unlockWall = append(unlockExp, float64(milestone.Expedition)), append(unlockWall, milestone.WallMinutes)
			}
			if milestone, ok := career.AffordableAt[ship.ID]; ok {
				affordExp, affordWall = append(affordExp, float64(milestone.Expedition)), append(affordWall, milestone.WallMinutes)
			}
			if milestone, ok := career.PurchasedAt[ship.ID]; ok {
				purchaseExp, purchaseWall = append(purchaseExp, float64(milestone.Expedition)), append(purchaseWall, milestone.WallMinutes)
			}
		}
		runs := float64(len(careers))
		value.UnlockRate, value.AffordabilityRate, value.PurchaseRate = float64(len(unlockExp))/runs, float64(len(affordExp))/runs, float64(len(purchaseExp))/runs
		value.MedianUnlockExpedition, value.MedianUnlockWallMinutes = quantile(unlockExp, .5), quantile(unlockWall, .5)
		value.MedianAffordableExpedition, value.MedianAffordableWallMinutes = quantile(affordExp, .5), quantile(affordWall, .5)
		value.MedianPurchaseExpedition, value.MedianPurchaseWallMinutes = quantile(purchaseExp, .5), quantile(purchaseWall, .5)
		value.P10PurchaseExpedition, value.P90PurchaseExpedition = quantile(purchaseExp, .1), quantile(purchaseExp, .9)
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ShipID < result[j].ShipID })
	return result
}

func summarizeCareerShipUsage(careers []Career) []CareerShipUsage {
	type accumulator struct {
		attempts, deaths        int
		credits, minutes, rates []float64
	}
	groups := make(map[string]*accumulator)
	var total int
	for _, career := range careers {
		for _, event := range career.Events {
			group := groups[event.ShipID]
			if group == nil {
				group = &accumulator{}
				groups[event.ShipID] = group
			}
			group.attempts++
			total++
			if event.Died {
				group.deaths++
			}
			group.credits = append(group.credits, float64(event.CreditsEarned))
			group.minutes = append(group.minutes, event.GameSeconds/60)
			if elapsed := event.GameSeconds + event.StationSeconds; elapsed > 0 {
				group.rates = append(group.rates, float64(event.CreditsEarned)/elapsed*60)
			}
		}
	}
	result := make([]CareerShipUsage, 0, len(groups))
	for id, group := range groups {
		result = append(result, CareerShipUsage{
			ShipID: id, Expeditions: group.attempts, UsageShare: float64(group.attempts) / float64(total),
			DeathRate: float64(group.deaths) / float64(group.attempts), MedianCredits: quantile(group.credits, .5), MedianMinutes: quantile(group.minutes, .5), MedianCreditsPerMinute: quantile(group.rates, .5),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ShipID < result[j].ShipID })
	return result
}

func careerIncomeWindows(career Career) (early, late float64) {
	if len(career.Events) == 0 {
		return 0, 0
	}
	window := min(10, max(1, len(career.Events)/2))
	creditsPerMinute := func(events []CareerEvent) float64 {
		var credits uint64
		var seconds float64
		for _, event := range events {
			credits += event.CreditsEarned
			seconds += event.GameSeconds + event.StationSeconds
		}
		if seconds <= 0 {
			return 0
		}
		return float64(credits) / seconds * 60
	}
	return creditsPerMinute(career.Events[:window]), creditsPerMinute(career.Events[len(career.Events)-window:])
}

func summarizeCareerBiomes(careers []Career) []CareerBiomeAttempt {
	type accumulator struct {
		attempts, reached, productive, deaths int
		values                                []float64
	}
	groups := make(map[string]*accumulator)
	for _, career := range careers {
		for _, event := range career.Events {
			group := groups[event.BiomeID]
			if group == nil {
				group = &accumulator{}
				groups[event.BiomeID] = group
			}
			group.attempts++
			if event.ReachedTargetBiome {
				group.reached++
			}
			if event.CreditsEarned > 0 && !event.Died {
				group.productive++
			}
			if event.Died {
				group.deaths++
			}
			group.values = append(group.values, float64(event.CargoValue))
		}
	}
	result := make([]CareerBiomeAttempt, 0, len(groups))
	for id, group := range groups {
		result = append(result, CareerBiomeAttempt{
			BiomeID: id, Attempts: group.attempts, ReachRate: float64(group.reached) / float64(group.attempts), ProductiveReturnRate: float64(group.productive) / float64(group.attempts),
			DeathRate: float64(group.deaths) / float64(group.attempts), MedianCargoValue: quantile(group.values, .5),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].BiomeID < result[j].BiomeID })
	return result
}

func summarizeDiscoveryCurve(careers []Career) []CareerDiscoveryPoint {
	if len(careers) == 0 {
		return nil
	}
	maximum := 0
	for _, career := range careers {
		maximum = max(maximum, len(career.Events))
	}
	result := make([]CareerDiscoveryPoint, 0, maximum)
	for expedition := 1; expedition <= maximum; expedition++ {
		var counts []float64
		for _, career := range careers {
			if len(career.Events) >= expedition {
				counts = append(counts, float64(career.Events[expedition-1].TotalDiscoveries))
			}
		}
		result = append(result, CareerDiscoveryPoint{Expedition: expedition, MeanDiscoveries: mean(counts), MedianDiscoveries: quantile(counts, .5)})
	}
	return result
}

func summarizeAchievementAcquisition(careers []Career) []CareerAchievementAcquisition {
	acquired := make(map[string][]float64)
	for _, career := range careers {
		seen := make(map[string]struct{})
		for _, event := range career.Events {
			for _, id := range event.NewAchievements {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				acquired[id] = append(acquired[id], float64(event.Expedition))
			}
		}
	}
	result := make([]CareerAchievementAcquisition, 0, len(acquired))
	for id, expeditions := range acquired {
		result = append(result, CareerAchievementAcquisition{
			AchievementID: id, AcquisitionRate: float64(len(expeditions)) / float64(len(careers)), MedianExpedition: quantile(expeditions, .5),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].AchievementID < result[j].AchievementID })
	return result
}
