package simulation

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/mining"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/server"
	"github.com/ignoxx/spaceminer/internal/worldcells"
)

// MiningLabReport isolates mining from travel and radiation. It is the clean
// resistance/energy experiment; expedition asteroid summaries remain the
// evidence for what policies actually encounter in the procedural world.
type MiningLabReport struct {
	Parameters     ReportParameters        `json:"parameters"`
	RunsPerMatch   int                     `json:"runs_per_matchup"`
	Matchups       []MiningLabMatchup      `json:"matchups"`
	LootFamilies   []LootFamilyEvidence    `json:"loot_family_evidence"`
	AsteroidValues []AsteroidValueEvidence `json:"asteroid_value_evidence"`
	BiomeFields    []BiomeFieldEvidence    `json:"biome_field_evidence"`
}

type MiningLabMatchup struct {
	ShipID                        string         `json:"ship_id"`
	TemplateID                    string         `json:"template_id"`
	FamilyID                      string         `json:"family_id"`
	AsteroidHP                    uint32         `json:"asteroid_hp"`
	Resistance                    float64        `json:"resistance"`
	DrillStrength                 float64        `json:"drill_strength"`
	MiningSpeed                   float64        `json:"mining_speed"`
	ResistanceEfficiency          float64        `json:"resistance_efficiency"`
	EffectiveMiningSpeed          float64        `json:"effective_mining_speed"`
	ContinuousDepletionSeconds    float64        `json:"continuous_depletion_seconds"`
	BatteryMiningSeconds          float64        `json:"battery_mining_seconds"`
	LockRecoverySeconds           float64        `json:"lock_recovery_seconds"`
	FullDepletion                 MiningLabStats `json:"full_depletion"`
	AuthoredHold                  MiningLabStats `json:"authored_hold"`
	HoldFillsBeforeDepletion      bool           `json:"hold_fills_before_depletion"`
	AsteroidHPRemainingAtFullHold uint32         `json:"asteroid_hp_remaining_at_full_hold"`
}

type MiningLabStats struct {
	Runs                    int     `json:"runs"`
	CargoCapacity           uint32  `json:"cargo_capacity"`
	CompletionRate          float64 `json:"completion_rate"`
	MedianElapsedSeconds    float64 `json:"median_elapsed_seconds"`
	P10ElapsedSeconds       float64 `json:"p10_elapsed_seconds"`
	P90ElapsedSeconds       float64 `json:"p90_elapsed_seconds"`
	MedianActiveSeconds     float64 `json:"median_active_seconds"`
	MedianEnergyWaitSeconds float64 `json:"median_energy_wait_seconds"`
	MedianEnergyStalls      float64 `json:"median_energy_stalls"`
	MedianTimeToFirstReward float64 `json:"median_time_to_first_reward_seconds"`
	MedianRewardInterval    float64 `json:"median_reward_interval_seconds"`
	P90LongestRewardGap     float64 `json:"p90_longest_reward_gap_seconds"`
	MedianHPRemoved         float64 `json:"median_hp_removed"`
	MedianCargoUnits        float64 `json:"median_cargo_units"`
	MeanCredits             float64 `json:"mean_credits"`
	P10Credits              float64 `json:"p10_credits"`
	MedianCredits           float64 `json:"median_credits"`
	P90Credits              float64 `json:"p90_credits"`
}

// LootFamilyEvidence is designer-only evidence derived from server-hidden loot
// tables. Client-facing content and protocol snapshots must never expose it.
type LootFamilyEvidence struct {
	FamilyID               string  `json:"family_id"`
	ExpectedCreditsPerUnit float64 `json:"expected_credits_per_unit"`
	MinimumCreditsPerUnit  uint32  `json:"minimum_credits_per_unit"`
	MaximumCreditsPerUnit  uint32  `json:"maximum_credits_per_unit"`
}

type AsteroidValueEvidence struct {
	FamilyID        string  `json:"family_id"`
	TemplateID      string  `json:"template_id"`
	AsteroidHP      uint32  `json:"asteroid_hp"`
	ExpectedCredits float64 `json:"expected_credits"`
	MeanCredits     float64 `json:"mean_credits"`
	P10Credits      float64 `json:"p10_credits"`
	MedianCredits   float64 `json:"median_credits"`
	P90Credits      float64 `json:"p90_credits"`
}

// BiomeFieldEvidence samples the production procedural generator. It exposes
// whether authored biome promises are supported by actual density, motion,
// resistance, size, spacing, family, and value distributions.
type BiomeFieldEvidence struct {
	BiomeID                          string              `json:"biome_id"`
	Seeds                            int                 `json:"seeds"`
	AsteroidsSampled                 int                 `json:"asteroids_sampled"`
	MeanAsteroidsPerCell             float64             `json:"mean_asteroids_per_cell"`
	P10AsteroidsPerCell              float64             `json:"p10_asteroids_per_cell"`
	P90AsteroidsPerCell              float64             `json:"p90_asteroids_per_cell"`
	MeanVisibleAsteroids             float64             `json:"mean_asteroids_in_client_view"`
	P10VisibleAsteroids              float64             `json:"p10_asteroids_in_client_view"`
	P90VisibleAsteroids              float64             `json:"p90_asteroids_in_client_view"`
	StaticRate                       float64             `json:"static_rate"`
	OrbitalRate                      float64             `json:"orbital_rate"`
	MeanHP                           float64             `json:"mean_hp"`
	P10HP                            float64             `json:"p10_hp"`
	MedianHP                         float64             `json:"median_hp"`
	P90HP                            float64             `json:"p90_hp"`
	MeanResistance                   float64             `json:"mean_resistance"`
	P10Resistance                    float64             `json:"p10_resistance"`
	MedianResistance                 float64             `json:"median_resistance"`
	P90Resistance                    float64             `json:"p90_resistance"`
	MeanNearestNeighbor              float64             `json:"mean_nearest_neighbor_distance"`
	P10NearestNeighbor               float64             `json:"p10_nearest_neighbor_distance"`
	P90NearestNeighbor               float64             `json:"p90_nearest_neighbor_distance"`
	MeanExpectedCreditsPerAsteroid   float64             `json:"mean_expected_credits_per_asteroid"`
	P10ExpectedCreditsPerAsteroid    float64             `json:"p10_expected_credits_per_asteroid"`
	MedianExpectedCreditsPerAsteroid float64             `json:"median_expected_credits_per_asteroid"`
	P90ExpectedCreditsPerAsteroid    float64             `json:"p90_expected_credits_per_asteroid"`
	Families                         []DistributionShare `json:"family_distribution"`
	Templates                        []DistributionShare `json:"template_distribution"`
}

type DistributionShare struct {
	ID    string  `json:"id"`
	Share float64 `json:"share"`
}

type miningLabRun struct {
	completed, elapsed, active, wait, firstReward, rewardInterval, longestGap, hpRemoved, cargo, credits float64
	stalls                                                                                               float64
}

func (e *Engine) RunMiningLab(runs int) (MiningLabReport, error) {
	if runs <= 0 {
		return MiningLabReport{}, fmt.Errorf("mining lab runs must be positive")
	}
	report := MiningLabReport{
		Parameters:   e.ReportParameters(),
		RunsPerMatch: runs,
	}
	ships := append([]gamecontent.Ship(nil), e.public.Ships...)
	templates := append([]gamecontent.Asteroid(nil), e.public.Asteroids...)
	sort.Slice(ships, func(i, j int) bool { return ships[i].ID < ships[j].ID })
	sort.Slice(templates, func(i, j int) bool { return templates[i].ID < templates[j].ID })
	for _, ship := range ships {
		ship = scaledShip(ship, e.config)
		for _, template := range templates {
			loot, ok := e.miningLoot(template.FamilyID)
			if !ok {
				return MiningLabReport{}, fmt.Errorf("asteroid family %q has no hidden loot table", template.FamilyID)
			}
			fullRuns := make([]miningLabRun, 0, runs)
			holdRuns := make([]miningLabRun, 0, runs)
			for run := 0; run < runs; run++ {
				seed := ScenarioSeed(e.config.Seed, ship.ID, template.ID, Policy("lab"), run)
				fullRuns = append(fullRuns, e.runMiningLabCase(ship, template, loot, template.MaxHP, seed))
				holdRuns = append(holdRuns, e.runMiningLabCase(ship, template, loot, ship.CargoCapacity, seed))
			}
			efficiency := min(1, ship.DrillStrength/template.Resistance)
			effectiveSpeed := ship.MiningSpeed * efficiency
			matchup := MiningLabMatchup{
				ShipID: ship.ID, TemplateID: template.ID, FamilyID: template.FamilyID,
				AsteroidHP: template.MaxHP, Resistance: template.Resistance, DrillStrength: ship.DrillStrength,
				MiningSpeed: ship.MiningSpeed, ResistanceEfficiency: efficiency, EffectiveMiningSpeed: effectiveSpeed,
				ContinuousDepletionSeconds: float64(template.MaxHP) / effectiveSpeed,
				FullDepletion:              summarizeMiningLabRuns(fullRuns, template.MaxHP),
				AuthoredHold:               summarizeMiningLabRuns(holdRuns, ship.CargoCapacity),
			}
			if ship.MiningEnergyPerSecond > 0 {
				matchup.BatteryMiningSeconds = ship.BatteryCapacity / ship.MiningEnergyPerSecond
			}
			if ship.EnergyRegeneration > 0 {
				matchup.LockRecoverySeconds = ship.BatteryCapacity * .25 / ship.EnergyRegeneration
			}
			matchup.HoldFillsBeforeDepletion = ship.CargoCapacity < template.MaxHP
			if matchup.HoldFillsBeforeDepletion {
				matchup.AsteroidHPRemainingAtFullHold = template.MaxHP - ship.CargoCapacity
			}
			report.Matchups = append(report.Matchups, matchup)
		}
	}
	for _, family := range e.public.AsteroidFamilies {
		table, ok := e.snapshot.LootTableForFamily(family.ID)
		if !ok || len(table.Entries) == 0 {
			continue
		}
		var totalWeight, weightedCredits float64
		minimum := ^uint32(0)
		var maximum uint32
		for _, entry := range table.Entries {
			value := e.resources[entry.ResourceID].CreditValue
			totalWeight += entry.Weight
			weightedCredits += entry.Weight * float64(value)
			minimum = min(minimum, value)
			maximum = max(maximum, value)
		}
		report.LootFamilies = append(report.LootFamilies, LootFamilyEvidence{
			FamilyID: family.ID, ExpectedCreditsPerUnit: weightedCredits / totalWeight,
			MinimumCreditsPerUnit: minimum, MaximumCreditsPerUnit: maximum,
		})
		loot, _ := e.miningLoot(family.ID)
		for _, template := range templates {
			values := make([]float64, 0, runs)
			for run := 0; run < runs; run++ {
				seed := ScenarioSeed(e.config.Seed, family.ID, template.ID, Policy("value"), run)
				values = append(values, e.rollAsteroidValue(template, loot, seed))
			}
			report.AsteroidValues = append(report.AsteroidValues, AsteroidValueEvidence{
				FamilyID: family.ID, TemplateID: template.ID, AsteroidHP: template.MaxHP,
				ExpectedCredits: float64(template.MaxHP) * weightedCredits / totalWeight,
				MeanCredits:     mean(values), P10Credits: quantile(values, .1), MedianCredits: quantile(values, .5), P90Credits: quantile(values, .9),
			})
		}
	}
	sort.Slice(report.LootFamilies, func(i, j int) bool { return report.LootFamilies[i].FamilyID < report.LootFamilies[j].FamilyID })
	sort.Slice(report.AsteroidValues, func(i, j int) bool {
		if report.AsteroidValues[i].FamilyID != report.AsteroidValues[j].FamilyID {
			return report.AsteroidValues[i].FamilyID < report.AsteroidValues[j].FamilyID
		}
		return report.AsteroidValues[i].TemplateID < report.AsteroidValues[j].TemplateID
	})
	report.BiomeFields = e.sampleBiomeFields(runs)
	return report, nil
}

func (e *Engine) sampleBiomeFields(runs int) []BiomeFieldEvidence {
	serverConfig := server.DefaultConfig()
	world, biomes := server.SimulationWorldRules(e.public)
	templates := server.SimulationWorldTemplates(e.public)
	expectedCredits := e.expectedFamilyCredits()
	now := time.Unix(1_700_000_000, 0)
	result := make([]BiomeFieldEvidence, 0, len(e.public.Biomes))
	for _, authored := range e.public.Biomes {
		center := representativeCellCenter(authored, serverConfig.World.CellSize)
		origin := movement.Point{
			X: math.Floor(center.X/serverConfig.World.CellSize) * serverConfig.World.CellSize,
			Y: math.Floor(center.Y/serverConfig.World.CellSize) * serverConfig.World.CellSize,
		}
		evidence := BiomeFieldEvidence{BiomeID: authored.ID, Seeds: runs}
		var counts, visible, hp, resistance, nearest, values []float64
		families, templateCounts := make(map[string]int), make(map[string]int)
		var static, orbital int
		for run := 0; run < runs; run++ {
			seed := ScenarioSeed(e.config.Seed, authored.ID, "field", Policy("lab"), run)
			manager := worldcells.New(worldcells.Config{
				Seed: seed, CellSize: serverConfig.World.CellSize,
				InterestRadius: serverConfig.Interest.FarRadius,
			}, templates)
			manager.SetWorldRules(world, biomes)
			manager.Reconcile([]movement.Point{center}, now)
			var cellAsteroids []*mining.Asteroid
			var visibleCount int
			for _, asteroid := range manager.Asteroids() {
				if asteroid.BiomeID != authored.ID {
					continue
				}
				if distance(center, asteroid.PositionAt(now)) <= serverConfig.Interest.FarRadius {
					visibleCount++
				}
				if asteroid.CellOrigin != origin {
					continue
				}
				cellAsteroids = append(cellAsteroids, asteroid)
			}
			counts = append(counts, float64(len(cellAsteroids)))
			visible = append(visible, float64(visibleCount))
			for _, asteroid := range cellAsteroids {
				evidence.AsteroidsSampled++
				hp = append(hp, float64(asteroid.MaxHP))
				resistance = append(resistance, asteroid.Resistance)
				families[asteroid.FamilyID]++
				templateCounts[asteroid.TemplateID]++
				if asteroid.Orbit == nil {
					static++
				} else {
					orbital++
				}
				values = append(values, float64(asteroid.MaxHP)*expectedCredits[asteroid.FamilyID])
				if separation, ok := nearestAsteroidDistance(asteroid, manager.Asteroids(), authored.ID, now); ok {
					nearest = append(nearest, separation)
				}
			}
		}
		evidence.MeanAsteroidsPerCell, evidence.P10AsteroidsPerCell, evidence.P90AsteroidsPerCell = mean(counts), quantile(counts, .1), quantile(counts, .9)
		evidence.MeanVisibleAsteroids, evidence.P10VisibleAsteroids, evidence.P90VisibleAsteroids = mean(visible), quantile(visible, .1), quantile(visible, .9)
		if total := static + orbital; total > 0 {
			evidence.StaticRate, evidence.OrbitalRate = float64(static)/float64(total), float64(orbital)/float64(total)
		}
		evidence.MeanHP, evidence.P10HP, evidence.MedianHP, evidence.P90HP = mean(hp), quantile(hp, .1), quantile(hp, .5), quantile(hp, .9)
		evidence.MeanResistance, evidence.P10Resistance, evidence.MedianResistance, evidence.P90Resistance = mean(resistance), quantile(resistance, .1), quantile(resistance, .5), quantile(resistance, .9)
		evidence.MeanNearestNeighbor, evidence.P10NearestNeighbor, evidence.P90NearestNeighbor = mean(nearest), quantile(nearest, .1), quantile(nearest, .9)
		evidence.MeanExpectedCreditsPerAsteroid, evidence.P10ExpectedCreditsPerAsteroid = mean(values), quantile(values, .1)
		evidence.MedianExpectedCreditsPerAsteroid, evidence.P90ExpectedCreditsPerAsteroid = quantile(values, .5), quantile(values, .9)
		evidence.Families = distributionShares(families, evidence.AsteroidsSampled)
		evidence.Templates = distributionShares(templateCounts, evidence.AsteroidsSampled)
		result = append(result, evidence)
	}
	sort.Slice(result, func(i, j int) bool {
		left, right := e.biomeDistance(result[i].BiomeID), e.biomeDistance(result[j].BiomeID)
		return left < right
	})
	return result
}

func (e *Engine) expectedFamilyCredits() map[string]float64 {
	result := make(map[string]float64, len(e.public.AsteroidFamilies))
	for _, family := range e.public.AsteroidFamilies {
		table, ok := e.snapshot.LootTableForFamily(family.ID)
		if !ok {
			continue
		}
		var total, credits float64
		for _, entry := range table.Entries {
			total += entry.Weight
			credits += entry.Weight * float64(e.resources[entry.ResourceID].CreditValue)
		}
		if total > 0 {
			result[family.ID] = credits / total
		}
	}
	return result
}

func representativeCellCenter(biome gamecontent.Biome, cellSize float64) movement.Point {
	for x := math.Floor(biome.MinDistance / cellSize); ; x++ {
		center := movement.Point{X: x*cellSize + cellSize/2, Y: cellSize / 2}
		radius := math.Hypot(center.X, center.Y)
		if radius >= biome.MinDistance && radius < biome.MaxDistance {
			return center
		}
	}
}

func nearestAsteroidDistance(target *mining.Asteroid, asteroids map[string]*mining.Asteroid, biomeID string, now time.Time) (float64, bool) {
	nearest := math.Inf(1)
	position := target.PositionAt(now)
	for id, asteroid := range asteroids {
		if id == target.ID || asteroid.BiomeID != biomeID {
			continue
		}
		nearest = min(nearest, distance(position, asteroid.PositionAt(now)))
	}
	return nearest, !math.IsInf(nearest, 1)
}

func distributionShares(counts map[string]int, total int) []DistributionShare {
	result := make([]DistributionShare, 0, len(counts))
	for id, count := range counts {
		result = append(result, DistributionShare{ID: id, Share: float64(count) / float64(total)})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (e *Engine) biomeDistance(id string) float64 {
	for _, biome := range e.public.Biomes {
		if biome.ID == id {
			return biome.MinDistance
		}
	}
	return math.Inf(1)
}

func (e *Engine) rollAsteroidValue(template gamecontent.Asteroid, loot []mining.LootEntry, seed uint64) float64 {
	now := time.Unix(1_700_000_000, 0)
	asteroid := &mining.Asteroid{ID: "value", FamilyID: template.FamilyID, MaxHP: template.MaxHP, HP: template.MaxHP, Resistance: template.Resistance}
	player := &mining.Player{
		Cargo: make(map[string]uint32), CargoCapacity: template.MaxHP,
		Energy: 1_000_000, BatteryCapacity: 1_000_000,
		MiningSpeed: 1_000_000, MiningEnergyPerSecond: 1, MiningRange: 1, DrillStrength: 1_000_000,
	}
	player.SelectTarget(asteroid.ID)
	player.StartMining()
	random := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	result := mining.Step(player, asteroid, loot, time.Second, now.Add(time.Second), random)
	var credits float64
	for id, quantity := range result.Extracted {
		credits += float64(quantity) * float64(e.resources[id].CreditValue)
	}
	return credits
}

func (e *Engine) miningLoot(familyID string) ([]mining.LootEntry, bool) {
	table, ok := e.snapshot.LootTableForFamily(familyID)
	if !ok {
		return nil, false
	}
	loot := make([]mining.LootEntry, len(table.Entries))
	for i, entry := range table.Entries {
		loot[i] = mining.LootEntry{ResourceID: entry.ResourceID, Weight: entry.Weight}
	}
	return loot, true
}

func (e *Engine) runMiningLabCase(ship gamecontent.Ship, template gamecontent.Asteroid, loot []mining.LootEntry, capacity uint32, seed uint64) miningLabRun {
	now := time.Unix(1_700_000_000, 0)
	asteroid := &mining.Asteroid{
		ID: "lab", TemplateID: template.ID, FamilyID: template.FamilyID,
		Position: movement.Point{}, MaxHP: template.MaxHP, HP: template.MaxHP,
		Resistance: template.Resistance, RespawnDelay: time.Duration(template.RespawnSeconds * float64(time.Second)),
	}
	player := &mining.Player{
		Position: movement.Point{}, Cargo: make(map[string]uint32), CargoCapacity: capacity,
		Energy: ship.BatteryCapacity, BatteryCapacity: ship.BatteryCapacity, EnergyRegeneration: ship.EnergyRegeneration,
		MiningSpeed: ship.MiningSpeed, MiningEnergyPerSecond: ship.MiningEnergyPerSecond,
		MiningRange: ship.MiningRange, DrillStrength: ship.DrillStrength,
	}
	player.SelectTarget(asteroid.ID)
	player.StartMining()
	random := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	result := miningLabRun{}
	lastReward := 0.0
	var intervals []float64
	stalling := false
	for asteroid.HP > 0 && player.CargoUsed < player.CargoCapacity && result.elapsed < e.config.MaxExpeditionDuration.Seconds() {
		now = now.Add(e.config.Step)
		stepResult := mining.Step(player, asteroid, loot, e.config.Step, now, random)
		result.elapsed += e.config.Step.Seconds()
		result.active += stepResult.ActiveSeconds
		result.wait += stepResult.EnergyRecoverySeconds
		if player.EnergyLocked {
			if !stalling {
				result.stalls++
				stalling = true
			}
		} else {
			stalling = false
		}
		var units uint32
		for id, quantity := range stepResult.Extracted {
			units += quantity
			result.credits += float64(quantity) * float64(e.resources[id].CreditValue)
		}
		if units > 0 {
			if result.firstReward == 0 {
				result.firstReward = result.elapsed
			}
			interval := result.elapsed - lastReward
			intervals = append(intervals, interval)
			result.longestGap = max(result.longestGap, interval)
			lastReward = result.elapsed
		}
	}
	result.completed = 0
	if asteroid.HP == 0 {
		result.completed = 1
	}
	result.hpRemoved = float64(template.MaxHP - asteroid.HP)
	result.cargo = float64(player.CargoUsed)
	result.rewardInterval = quantile(intervals, .5)
	return result
}

func summarizeMiningLabRuns(runs []miningLabRun, capacity uint32) MiningLabStats {
	stats := MiningLabStats{Runs: len(runs), CargoCapacity: capacity}
	var completed, elapsed, active, wait, stalls, first, intervals, gaps, removed, cargo, credits []float64
	for _, run := range runs {
		completed = append(completed, run.completed)
		elapsed = append(elapsed, run.elapsed)
		active = append(active, run.active)
		wait = append(wait, run.wait)
		stalls = append(stalls, run.stalls)
		first = append(first, run.firstReward)
		intervals = append(intervals, run.rewardInterval)
		gaps = append(gaps, run.longestGap)
		removed = append(removed, run.hpRemoved)
		cargo = append(cargo, run.cargo)
		credits = append(credits, run.credits)
	}
	stats.CompletionRate = mean(completed)
	stats.MedianElapsedSeconds, stats.P10ElapsedSeconds, stats.P90ElapsedSeconds = quantile(elapsed, .5), quantile(elapsed, .1), quantile(elapsed, .9)
	stats.MedianActiveSeconds, stats.MedianEnergyWaitSeconds = quantile(active, .5), quantile(wait, .5)
	stats.MedianEnergyStalls, stats.MedianTimeToFirstReward = quantile(stalls, .5), quantile(first, .5)
	stats.MedianRewardInterval, stats.P90LongestRewardGap = quantile(intervals, .5), quantile(gaps, .9)
	stats.MedianHPRemoved, stats.MedianCargoUnits = quantile(removed, .5), quantile(cargo, .5)
	stats.MeanCredits, stats.P10Credits, stats.MedianCredits, stats.P90Credits = mean(credits), quantile(credits, .1), quantile(credits, .5), quantile(credits, .9)
	return stats
}
